package gamification

import (
	"errors"
	"time"
)

const (
	RPGSagaChapters     = 4
	RPGChapterScenes    = 6
	RPGMinAP            = 1
	RPGMaxAP            = 10
	RPGMaxInventory     = 12
	RPGMaxScars         = 3
	RPGRescueHP         = 25
	RPGDefaultHeroName  = "Viatger del Nord"
	RPGDefaultHeroTitle = "Juramentat de la Marca"

	RPGFactionWolfClan    = "wolf_clan"
	RPGFactionGoldenCrow  = "golden_crow"
	RPGFactionSilverLance = "silver_lance"

	RPGSceneExploration = "exploration"
	RPGSceneCouncil     = "council"
	RPGSceneCombat      = "combat"
	RPGSceneCamp        = "camp"
	RPGSceneBoss        = "boss"

	RPGOutcomeCritical     = "critical"
	RPGOutcomeSuccess      = "success"
	RPGOutcomeComplication = "complication"
)

var (
	ErrRPGTurnNotFound      = errors.New("no s'ha trobat cap torn per avui")
	ErrRPGTurnAlreadyPlayed = errors.New("ja has jugat el torn d'avui")
	ErrRPGOptionNotFound    = errors.New("l'opció seleccionada no existeix")
	ErrRPGInsufficientAP    = errors.New("no tens prou Punts d'Acció (PA) per a aquesta jugada")
	ErrRPGInvalidHeroName   = errors.New("el nom de l'heroi no pot estar buit")
)

// RPGFaction represents one of the noble houses / orders in the realm.
type RPGFaction struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Sigil       string `json:"sigil"`
	Description string `json:"description"`
	Reputation  int    `json:"reputation"`
	Standing    string `json:"standing"`
}

// RPGCompanion represents a member of the player's fellowship.
type RPGCompanion struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Stat    string `json:"stat"`
	Bio     string `json:"bio"`
	Loyalty int    `json:"loyalty"`
}

// RPGItem represents an artifact, weapon, or relic granting a stat bonus.
type RPGItem struct {
	Name      string `json:"name"`
	StatBonus string `json:"stat_bonus"`
	Bonus     int    `json:"bonus"`
	Origin    string `json:"origin"`
}

// RPGScar represents an active wound or complication penalizing a stat until healed by a critical success.
type RPGScar struct {
	Name        string `json:"name"`
	StatPenalty string `json:"stat_penalty"`
	Description string `json:"description"`
	CreatedDate string `json:"created_date"`
}

// RPGAPSource explains one component of yesterday's habits contributing to today's PA pool.
type RPGAPSource struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	AP     int    `json:"ap"`
	Met    bool   `json:"met"`
	Detail string `json:"detail"`
}

// RPGEnemy describes the threat during combat or boss scenes.
type RPGEnemy struct {
	Name   string `json:"name"`
	Threat string `json:"threat"`
	HP     int    `json:"hp"`
}

// RPGOption represents one playable choice (A/B/C/D) for the daily turn.
type RPGOption struct {
	ID                  string `json:"id"`
	Label               string `json:"label"`
	Description         string `json:"description"`
	CostAP              int    `json:"cost_ap"`
	Stat                string `json:"stat"`
	Difficulty          int    `json:"difficulty"`
	Risk                string `json:"risk"`
	FactionID           string `json:"faction_id"`
	SuccessText         string `json:"success_text"`
	FailText            string `json:"fail_text"`
	RewardHint          string `json:"reward_hint"`
	LootItem            string `json:"loot_item"`
	ScarOnFail          string `json:"scar_on_fail"`
	EstimatedSuccessPct int    `json:"estimated_success_pct"`
	Locked              bool   `json:"locked"`
}

// RPGStateDeltas summarizes the deterministic outcome effects applied after playing a turn.
type RPGStateDeltas struct {
	HPDelta          int    `json:"hp_delta"`
	GoldDelta        int    `json:"gold_delta"`
	FactionID        string `json:"faction_id,omitempty"`
	FactionName      string `json:"faction_name,omitempty"`
	FactionDelta     int    `json:"faction_delta,omitempty"`
	ItemGained       string `json:"item_gained,omitempty"`
	ScarAdded        string `json:"scar_added,omitempty"`
	ScarHealed       string `json:"scar_healed,omitempty"`
	Rescued          bool   `json:"rescued,omitempty"`
	ChapterCompleted bool   `json:"chapter_completed,omitempty"`
	SagaCompleted    bool   `json:"saga_completed,omitempty"`
}

// RPGCampaign mirrors rpg_campaigns.
type RPGCampaign struct {
	UserID        string         `json:"user_id"`
	HeroName      string         `json:"hero_name"`
	HeroTitle     string         `json:"hero_title"`
	SagaNumber    int            `json:"saga_number"`
	ChapterNumber int            `json:"chapter_number"`
	SceneNumber   int            `json:"scene_number"`
	HP            int            `json:"hp"`
	MaxHP         int            `json:"max_hp"`
	Gold          int            `json:"gold"`
	Factions      []RPGFaction   `json:"factions"`
	Companions    []RPGCompanion `json:"companions"`
	Inventory     []RPGItem      `json:"inventory"`
	Scars         []RPGScar      `json:"scars"`
	WorldFlags    []string       `json:"world_flags"`
	TurnsPlayed   int            `json:"turns_played"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// RPGTurn mirrors rpg_turns.
type RPGTurn struct {
	ID                  int64           `json:"id"`
	UserID              string          `json:"user_id"`
	TurnDate            string          `json:"turn_date"`
	SourceDate          string          `json:"source_date"`
	SagaNumber          int             `json:"saga_number"`
	ChapterNumber       int             `json:"chapter_number"`
	SceneNumber         int             `json:"scene_number"`
	SceneType           string          `json:"scene_type"`
	Location            string          `json:"location"`
	Title               string          `json:"title"`
	Narrative           string          `json:"narrative"`
	YesterdayHook       string          `json:"yesterday_hook"`
	Enemy               *RPGEnemy       `json:"enemy,omitempty"`
	APEarned            int             `json:"ap_earned"`
	APBreakdown         []RPGAPSource   `json:"ap_breakdown"`
	Options             []RPGOption     `json:"options"`
	ChosenOptionID      *string         `json:"chosen_option_id,omitempty"`
	RollD20             *int            `json:"roll_d20,omitempty"`
	StatUsed            *string         `json:"stat_used,omitempty"`
	StatBonus           *int            `json:"stat_bonus,omitempty"`
	TotalRoll           *int            `json:"total_roll,omitempty"`
	Difficulty          *int            `json:"difficulty,omitempty"`
	Outcome             *string         `json:"outcome,omitempty"`
	ResolutionNarrative *string         `json:"resolution_narrative,omitempty"`
	StateDeltas         *RPGStateDeltas `json:"state_deltas,omitempty"`
	AIProvider          string          `json:"ai_provider"`
	PlayedAt            *time.Time      `json:"played_at,omitempty"`
	CreatedAt           time.Time       `json:"created_at"`
}

// RPGChapterInfo describes one chapter of the saga for the UI map.
type RPGChapterInfo struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Region      string `json:"region"`
	Boss        string `json:"boss"`
	ScenesTotal int    `json:"scenes_total"`
	Status      string `json:"status"` // "completed" | "current" | "upcoming"
}

// RPGStateResponse is returned by GET /api/rpg/state and POST /api/rpg/play.
type RPGStateResponse struct {
	Campaign  RPGCampaign      `json:"campaign"`
	Profile   Profile          `json:"profile"`
	Level     LevelProgress    `json:"level"`
	TodayTurn RPGTurn          `json:"today_turn"`
	Chapters  []RPGChapterInfo `json:"chapters"`
	Chronicle []RPGTurn        `json:"chronicle"`
}

// RPGPlayInput is the payload for POST /api/rpg/play.
type RPGPlayInput struct {
	OptionID string `json:"option_id"`
}

// RPGHeroUpdateInput is the payload for PATCH /api/rpg/hero.
type RPGHeroUpdateInput struct {
	HeroName  string `json:"hero_name"`
	HeroTitle string `json:"hero_title"`
}

// RPGChaptersCatalog defines Saga I ("La Corona de Cendra i Gel").
var RPGChaptersCatalog = []RPGChapterInfo{
	{
		Number:      1,
		Title:       "Els Fjords de la Boira",
		Region:      "Costa de Gel",
		Boss:        "Jarl Skall i el Llop d'Escarcha",
		ScenesTotal: RPGChapterScenes,
	},
	{
		Number:      2,
		Title:       "El Consell dels Tres Trons",
		Region:      "Fortalesa de Pedra Grisa",
		Boss:        "La Conjura del Corb Negre",
		ScenesTotal: RPGChapterScenes,
	},
	{
		Number:      3,
		Title:       "El Pas de les Runes",
		Region:      "Bosc de Cendra",
		Boss:        "El Guardià de Pedra Antiga",
		ScenesTotal: RPGChapterScenes,
	},
	{
		Number:      4,
		Title:       "El Niuer del Drac d'Obsidiana",
		Region:      "Cim del Foc Fred",
		Boss:        "Vaelgor, el Drac d'Obsidiana",
		ScenesTotal: RPGChapterScenes,
	},
}

// FactionStandingLabel maps a 0..100 reputation score to a Catalan standing label.
func FactionStandingLabel(rep int) string {
	switch {
	case rep >= 85:
		return "Juramentat"
	case rep >= 65:
		return "Aliat"
	case rep >= 45:
		return "Neutral"
	case rep >= 30:
		return "Desconfiat"
	default:
		return "Hostil"
	}
}

// RefreshFactionStandings recalculates Standing labels from current Reputation values.
func RefreshFactionStandings(factions []RPGFaction) {
	for i := range factions {
		if factions[i].Reputation < 0 {
			factions[i].Reputation = 0
		}
		if factions[i].Reputation > 100 {
			factions[i].Reputation = 100
		}
		factions[i].Standing = FactionStandingLabel(factions[i].Reputation)
	}
}

// DefaultRPGCampaign creates the initial Saga I campaign state for a user.
func DefaultRPGCampaign(userID, heroName string) RPGCampaign {
	name := heroName
	if name == "" {
		name = RPGDefaultHeroName
	}
	factions := []RPGFaction{
		{
			ID:          RPGFactionWolfClan,
			Name:        "Clan Llop de Gel",
			Sigil:       "Llop blanc sobre basalt",
			Description: "Guerrers dels fjords del nord que només respecten la força, l'honor i la paraula donada.",
			Reputation:  50,
		},
		{
			ID:          RPGFactionGoldenCrow,
			Name:        "Casa Corb d'Or",
			Sigil:       "Corb daurat sobre negre",
			Description: "Senyors de la Fortalesa de Pedra Grisa: mestres de l'or, els pactes i les intrigues de consell.",
			Reputation:  50,
		},
		{
			ID:          RPGFactionSilverLance,
			Name:        "Orde de la Llança d'Argent",
			Sigil:       "Llança i flama platejada",
			Description: "Antics protectors de la Marca que custodien les runes contra el retorn dels Dracs.",
			Reputation:  50,
		},
	}
	RefreshFactionStandings(factions)

	return RPGCampaign{
		UserID:        userID,
		HeroName:      name,
		HeroTitle:     RPGDefaultHeroTitle,
		SagaNumber:    1,
		ChapterNumber: 1,
		SceneNumber:   1,
		HP:            100,
		MaxHP:         100,
		Gold:          25,
		Factions:      factions,
		Companions: []RPGCompanion{
			{
				ID:      "astrid",
				Name:    "Astrid l'Escudera",
				Role:    "Guerrera dels Fjords",
				Stat:    "STR",
				Bio:     "Jura protegir el mur d'escuts amb la seva destral marcada de runes.",
				Loyalty: 65,
			},
			{
				ID:      "kaelen",
				Name:    "Kaelen el Runemestre",
				Role:    "Erudit de l'Orde",
				Stat:    "INT",
				Bio:     "Llegeix els presagis escrits en pedra antiga i coneix les febleses dels dracs.",
				Loyalty: 60,
			},
			{
				ID:      "theron",
				Name:    "Theron l'Explorador",
				Role:    "Rastrejador de la Marca",
				Stat:    "END",
				Bio:     "Travessa passos nevats sense deixar petjada i descobreix emboscades a temps.",
				Loyalty: 62,
			},
		},
		Inventory: []RPGItem{
			{
				Name:      "Espasa de Ferro Rúnic",
				StatBonus: "STR",
				Bonus:     1,
				Origin:    "Equip inicial del jurament",
			},
		},
		Scars:       []RPGScar{},
		WorldFlags:  []string{},
		TurnsPlayed: 0,
	}
}

// ChapterInfoFor returns the catalog metadata for chapterNumber (1..4).
func ChapterInfoFor(chapterNumber int) RPGChapterInfo {
	if chapterNumber < 1 || chapterNumber > len(RPGChaptersCatalog) {
		return RPGChaptersCatalog[0]
	}
	return RPGChaptersCatalog[chapterNumber-1]
}

// BuildChaptersStatus returns the 4 chapter summaries annotated for the current campaign state.
func BuildChaptersStatus(currentChapter int) []RPGChapterInfo {
	out := make([]RPGChapterInfo, len(RPGChaptersCatalog))
	for i, ch := range RPGChaptersCatalog {
		cp := ch
		switch {
		case cp.Number < currentChapter:
			cp.Status = "completed"
		case cp.Number == currentChapter:
			cp.Status = "current"
		default:
			cp.Status = "upcoming"
		}
		out[i] = cp
	}
	return out
}
