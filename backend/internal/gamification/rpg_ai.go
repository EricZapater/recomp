package gamification

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/gemini"
)

type aiRPGOptionRaw struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	CostAP      int    `json:"cost_ap"`
	Stat        string `json:"stat"`
	Difficulty  int    `json:"difficulty"`
	Risk        string `json:"risk"`
	FactionID   string `json:"faction_id"`
	SuccessText string `json:"success_text"`
	FailText    string `json:"fail_text"`
	RewardHint  string `json:"reward_hint"`
	LootItem    string `json:"loot_item"`
	ScarOnFail  string `json:"scar_on_fail"`
}

type aiRPGTurnRaw struct {
	Title         string           `json:"title"`
	Location      string           `json:"location"`
	YesterdayHook string           `json:"yesterday_hook"`
	Narrative     string           `json:"narrative"`
	EnemyName     string           `json:"enemy_name"`
	EnemyThreat   string           `json:"enemy_threat"`
	Options       []aiRPGOptionRaw `json:"options"`
}

func sanitizeRisk(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "low":
		return "low"
	case "high":
		return "high"
	default:
		return "medium"
	}
}

func sanitizeFactionID(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case RPGFactionWolfClan, RPGFactionGoldenCrow, RPGFactionSilverLance:
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func buildRPGUserPrompt(c *RPGCampaign, p Profile, recentTurns []RPGTurn, yesterday DayData, ap int, breakdown []RPGAPSource) string {
	ch := ChapterInfoFor(c.ChapterNumber)
	sceneType := SceneTypeFor(c.SceneNumber)

	var sb strings.Builder
	fmt.Fprintf(&sb, "Estat de la campanya:\n")
	fmt.Fprintf(&sb, "- Heroi: %s (%s)\n", c.HeroName, c.HeroTitle)
	fmt.Fprintf(&sb, "- Saga %d · Capítol %d/4: %s (Regió: %s, Boss: %s)\n", c.SagaNumber, c.ChapterNumber, ch.Title, ch.Region, ch.Boss)
	fmt.Fprintf(&sb, "- Escena %d/6 · Tipus: %s\n", c.SceneNumber, sceneType)
	fmt.Fprintf(&sb, "- Salut: %d/%d HP · Or: %d · Torns jugats: %d\n", c.HP, c.MaxHP, c.Gold, c.TurnsPlayed)
	fmt.Fprintf(&sb, "- Atributs reals (0-100): STR=%d END=%d VIT=%d REC=%d INT=%d\n", p.STR, p.END, p.VIT, p.REC, p.INT)

	sb.WriteString("- Faccions:\n")
	for _, f := range c.Factions {
		fmt.Fprintf(&sb, "  * %s (%s): %d/100 (%s)\n", f.Name, f.ID, f.Reputation, f.Standing)
	}
	sb.WriteString("- Companyia:\n")
	for _, comp := range c.Companions {
		fmt.Fprintf(&sb, "  * %s (%s, %s, lleialtat %d)\n", comp.Name, comp.Role, comp.Stat, comp.Loyalty)
	}
	if len(c.Inventory) > 0 {
		items := make([]string, 0, len(c.Inventory))
		for _, it := range c.Inventory {
			items = append(items, fmt.Sprintf("%s (+%d %s)", it.Name, it.Bonus, it.StatBonus))
		}
		fmt.Fprintf(&sb, "- Inventari: %s\n", strings.Join(items, ", "))
	}
	if len(c.Scars) > 0 {
		scars := make([]string, 0, len(c.Scars))
		for _, sc := range c.Scars {
			scars = append(scars, fmt.Sprintf("%s (-1 %s)", sc.Name, sc.StatPenalty))
		}
		fmt.Fprintf(&sb, "- Ferides/cicatrius actives: %s\n", strings.Join(scars, ", "))
	} else {
		sb.WriteString("- Ferides/cicatrius actives: cap\n")
	}

	sb.WriteString("\nHàbits reals d'ahir → PA d'avui:\n")
	fmt.Fprintf(&sb, "- Total PA d'avui: %d\n", ap)
	for _, src := range breakdown {
		status := "NO"
		if src.Met {
			status = "SÍ"
		}
		fmt.Fprintf(&sb, "  * %s: %s (+%d PA) — %s\n", src.Label, status, src.AP, src.Detail)
	}
	if yesterday.IsOffDay() || yesterday.IsFlexDay {
		sb.WriteString("  * Dia lliure pactat (nit de descans a la taverna).\n")
	}

	if len(recentTurns) > 0 {
		sb.WriteString("\nResum dels últims torns (continuïtat obligatòria):\n")
		for _, t := range recentTurns {
			out := "pendent"
			if t.Outcome != nil {
				out = *t.Outcome
			}
			chosen := ""
			if t.ChosenOptionID != nil {
				chosen = *t.ChosenOptionID
			}
			res := ""
			if t.ResolutionNarrative != nil {
				res = *t.ResolutionNarrative
			}
			fmt.Fprintf(&sb, "- [%s] Cap.%d Esc.%d «%s» | Opció %s → %s | %s\n",
				t.TurnDate, t.ChapterNumber, t.SceneNumber, t.Title, chosen, out, res)
		}
	}

	sb.WriteString("\nGenera l'escena d'avui respectant estrictament el format JSON i l'escalat de costos PA (A=1, B=2 o 3, C=4 o 5, D=6).")
	return sb.String()
}

// GenerateTurnWithAI creates today's RPG turn using 1 fast AI call, falling back cleanly to deterministic scenes.
func GenerateTurnWithAI(
	ctx context.Context,
	router *ai.Router,
	assetsDir string,
	c *RPGCampaign,
	p Profile,
	recentTurns []RPGTurn,
	yesterday DayData,
	ap int,
	breakdown []RPGAPSource,
	turnDate, sourceDate string,
	timeout time.Duration,
) RPGTurn {
	fallback := BuildDeterministicFallbackTurn(c, p, ap, breakdown, turnDate, sourceDate)
	if router == nil {
		return fallback
	}
	hasG, hasCF := router.Availability()
	if !hasG && !hasCF {
		return fallback
	}

	promptBytes, err := os.ReadFile(filepath.Join(assetsDir, "prompts", "rpg_turn.txt"))
	if err != nil {
		log.Printf("rpg_ai: no s'ha pogut llegir prompts/rpg_turn.txt: %v", err)
		return fallback
	}
	schemaBytes, err := os.ReadFile(filepath.Join(assetsDir, "schemas", "rpg_turn_schema.json"))
	if err != nil {
		log.Printf("rpg_ai: no s'ha pogut llegir schemas/rpg_turn_schema.json: %v", err)
		return fallback
	}

	if timeout <= 0 {
		timeout = 18 * time.Second
	}
	userPrompt := buildRPGUserPrompt(c, p, recentTurns, yesterday, ap, breakdown)
	aiCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	outcomes, err := router.RunStructured(
		aiCtx,
		ai.ModeFallback,
		"coach",
		string(promptBytes),
		[]gemini.Part{{Text: userPrompt}},
		json.RawMessage(schemaBytes),
	)
	if err != nil || len(outcomes) == 0 {
		log.Printf("rpg_ai: fallback determinista per error IA: %v", err)
		return fallback
	}

	chosen := outcomes[0]
	if chosen.Error != "" || len(chosen.RawJSON) == 0 {
		return fallback
	}

	var raw aiRPGTurnRaw
	if err := json.Unmarshal(chosen.RawJSON, &raw); err != nil {
		log.Printf("rpg_ai: JSON invàlid (%s): %v", chosen.Provider, err)
		return fallback
	}

	if len(raw.Options) != 4 {
		log.Printf("rpg_ai: nombre d'opcions inesperat (%d), s'usa fallback", len(raw.Options))
		return fallback
	}

	turn := fallback
	turn.AIProvider = chosen.Provider
	if s := strings.TrimSpace(raw.Title); s != "" {
		turn.Title = s
	}
	if s := strings.TrimSpace(raw.Location); s != "" {
		turn.Location = s
	}
	if s := strings.TrimSpace(raw.YesterdayHook); s != "" {
		turn.YesterdayHook = s
	}
	if s := strings.TrimSpace(raw.Narrative); s != "" {
		turn.Narrative = s
	}

	if turn.SceneType == RPGSceneCombat || turn.SceneType == RPGSceneBoss {
		if strings.TrimSpace(raw.EnemyName) != "" {
			hp := 70
			if turn.SceneType == RPGSceneBoss {
				hp = 100 + (c.ChapterNumber-1)*15
			}
			turn.Enemy = &RPGEnemy{
				Name:   strings.TrimSpace(raw.EnemyName),
				Threat: strings.TrimSpace(raw.EnemyThreat),
				HP:     hp,
			}
		}
	} else {
		turn.Enemy = nil
	}

	expectedIDs := []string{"A", "B", "C", "D"}
	sanitized := make([]RPGOption, 4)
	for i := 0; i < 4; i++ {
		src := raw.Options[i]
		fb := fallback.Options[i]

		cost := src.CostAP
		switch i {
		case 0:
			cost = 1
		case 1:
			if cost < 2 || cost > 3 {
				cost = 2
			}
		case 2:
			if cost < 4 || cost > 5 {
				cost = 4
			}
		case 3:
			if cost != 6 {
				cost = 6
			}
		}

		diff := src.Difficulty
		if diff < 9 {
			diff = 9
		}
		if diff > 17 {
			diff = 17
		}

		label := strings.TrimSpace(src.Label)
		if label == "" {
			label = fb.Label
		}
		desc := strings.TrimSpace(src.Description)
		if desc == "" {
			desc = fb.Description
		}
		succ := strings.TrimSpace(src.SuccessText)
		if succ == "" {
			succ = fb.SuccessText
		}
		fail := strings.TrimSpace(src.FailText)
		if fail == "" {
			fail = fb.FailText
		}

		sanitized[i] = RPGOption{
			ID:          expectedIDs[i],
			Label:       label,
			Description: desc,
			CostAP:      cost,
			Stat:        NormalizeRPGStat(src.Stat),
			Difficulty:  diff,
			Risk:        sanitizeRisk(src.Risk),
			FactionID:   sanitizeFactionID(src.FactionID),
			SuccessText: succ,
			FailText:    fail,
			RewardHint:  strings.TrimSpace(src.RewardHint),
			LootItem:    strings.TrimSpace(src.LootItem),
			ScarOnFail:  strings.TrimSpace(src.ScarOnFail),
		}
	}
	turn.Options = sanitized
	EnrichTurnOptions(&turn, p, c)
	return turn
}
