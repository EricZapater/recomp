package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/gemini"
	"recomp/backend/internal/settings"
)

const (
	ProviderConsensus          = "consensus"
	maxCoachBriefingIterations = 3
	maxCoachChatIterations     = 2
	coachDebateRoundTimeout    = 30 * time.Second
)

// CoachConsensusProposal mirrors schemas/coach_consensus_schema.json.
type CoachConsensusProposal struct {
	FinalMessage     string   `json:"final_message"`
	KeyPoints        []string `json:"key_points"`
	Agreed           bool     `json:"agreed"`
	ConsensusComment string   `json:"consensus_comment"`
}

// CoachProviderProposal captures one AI Coach's proposal in a debate round.
type CoachProviderProposal struct {
	Provider         string   `json:"provider"`
	Label            string   `json:"label"`
	Model            string   `json:"model,omitempty"`
	FinalMessage     string   `json:"final_message,omitempty"`
	KeyPoints        []string `json:"key_points,omitempty"`
	Agreed           bool     `json:"agreed"`
	ConsensusComment string   `json:"consensus_comment,omitempty"`
	Error            string   `json:"error,omitempty"`
}

// CoachConsensusRound captures one iteration of the Coach AI debate.
type CoachConsensusRound struct {
	Iteration int                     `json:"iteration"`
	Proposals []CoachProviderProposal `json:"proposals"`
	Agreed    bool                    `json:"agreed"`
	Summary   string                  `json:"summary,omitempty"`
}

// CoachConsensusSummary summarizes the complete Coach debate transcript.
type CoachConsensusSummary struct {
	Iterations    int                   `json:"iterations"`
	MaxIterations int                   `json:"max_iterations"`
	Agreed        bool                  `json:"agreed"`
	Providers     []string              `json:"providers"`
	Rounds        []CoachConsensusRound `json:"rounds"`
}

type coachInitialDraft struct {
	Provider string
	Model    string
	Text     string
	Error    string
}

func truncateForPrompt(s string, maxRunes int) string {
	t := strings.TrimSpace(s)
	r := []rune(t)
	if len(r) <= maxRunes {
		return t
	}
	return string(r[:maxRunes]) + "..."
}

func sanitizeCoachProposal(p *CoachConsensusProposal) {
	p.FinalMessage = strings.TrimSpace(p.FinalMessage)
	p.ConsensusComment = strings.TrimSpace(p.ConsensusComment)
	cleanPts := make([]string, 0, len(p.KeyPoints))
	for _, pt := range p.KeyPoints {
		if trimmed := strings.TrimSpace(pt); trimmed != "" {
			cleanPts = append(cleanPts, trimmed)
		}
	}
	p.KeyPoints = cleanPts
}

func parseCoachOutcome(out ai.StructuredOutcome) (CoachProviderProposal, *CoachConsensusProposal) {
	pp := CoachProviderProposal{
		Provider: out.Provider,
		Label:    out.Label,
		Model:    out.Model,
		Error:    out.Error,
	}
	if out.Error != "" || len(out.RawJSON) == 0 {
		return pp, nil
	}
	var parsed CoachConsensusProposal
	if err := json.Unmarshal(out.RawJSON, &parsed); err != nil {
		pp.Error = fmt.Sprintf("error parsejant resposta de debat de %s: %v", out.Label, err)
		return pp, nil
	}
	sanitizeCoachProposal(&parsed)
	if parsed.FinalMessage == "" {
		pp.Error = fmt.Sprintf("%s no ha retornat final_message vàlid", out.Label)
		return pp, nil
	}
	pp.FinalMessage = parsed.FinalMessage
	pp.KeyPoints = parsed.KeyPoints
	pp.Agreed = parsed.Agreed
	pp.ConsensusComment = parsed.ConsensusComment
	return pp, &parsed
}

func buildCoachDebatePrompt(
	iter, maxIter int,
	taskLabel, contextBlock string,
	selfLabel, selfMsg string,
	peerLabel, peerMsg string,
) string {
	header := fmt.Sprintf("Ronda %d de %d de debat del Coach (%s).", iter, maxIter, taskLabel)
	if iter == maxIter {
		header += " ÚLTIMA RONDA: arriba a un acord definitiu i entrega la resposta unificada més honesta, clara i accionable."
	}
	return fmt.Sprintf(
		"%s\n\nContext / dades reals:\n%s\n\nEl teu esborrany anterior (%s):\n%s\n\nEsborrany de l'altre Coach (%s):\n%s",
		header,
		truncateForPrompt(contextBlock, 6000),
		selfLabel,
		truncateForPrompt(selfMsg, 3500),
		peerLabel,
		truncateForPrompt(peerMsg, 3500),
	)
}

func selectBestCoachMessage(proposals []CoachProviderProposal, fallbackText string) (string, bool) {
	// Prefer an agreed non-empty message (first provider in order).
	for _, p := range proposals {
		if p.Error == "" && p.Agreed && strings.TrimSpace(p.FinalMessage) != "" {
			return strings.TrimSpace(p.FinalMessage), true
		}
	}
	// Otherwise prefer the richest non-empty refined message.
	best := ""
	for _, p := range proposals {
		if p.Error != "" {
			continue
		}
		if msg := strings.TrimSpace(p.FinalMessage); len([]rune(msg)) > len([]rune(best)) {
			best = msg
		}
	}
	if best != "" {
		return best, false
	}
	return strings.TrimSpace(fallbackText), false
}

// runCoachDebate runs iterative peer critique between two AI Coaches and converges on ONE unified Coach reply.
func runCoachDebate(
	ctx context.Context,
	aiRouter *ai.Router,
	assetsDir string,
	userCfg *settings.UserSettings,
	taskLabel, contextBlock string,
	initialDrafts []coachInitialDraft,
	maxIterations int,
) (finalText string, finalProvider string, summary CoachConsensusSummary) {
	if maxIterations < 2 {
		maxIterations = 2
	}
	summary = CoachConsensusSummary{
		MaxIterations: maxIterations,
		Providers:     []string{},
		Rounds:        []CoachConsensusRound{},
	}

	type activeCoach struct {
		provider string
		label    string
		model    string
		text     string
	}

	round1 := CoachConsensusRound{
		Iteration: 1,
		Proposals: make([]CoachProviderProposal, 0, len(initialDrafts)),
	}
	actives := make([]activeCoach, 0, len(initialDrafts))
	for _, d := range initialDrafts {
		pp := CoachProviderProposal{
			Provider:     d.Provider,
			Label:        ai.ProviderLabel(d.Provider),
			Model:        d.Model,
			FinalMessage: strings.TrimSpace(d.Text),
			Error:        d.Error,
		}
		round1.Proposals = append(round1.Proposals, pp)
		if d.Error == "" && strings.TrimSpace(d.Text) != "" {
			summary.Providers = append(summary.Providers, d.Provider)
			actives = append(actives, activeCoach{
				provider: d.Provider,
				label:    ai.ProviderLabel(d.Provider),
				model:    d.Model,
				text:     strings.TrimSpace(d.Text),
			})
		}
	}

	if len(actives) == 0 {
		round1.Summary = "Cap Coach ha generat un esborrany vàlid."
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		return "", "", summary
	}
	if len(actives) == 1 {
		round1.Agreed = true
		round1.Summary = fmt.Sprintf("Només %s ha respost; s'entrega la seva lectura.", actives[0].label)
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		summary.Agreed = true
		return actives[0].text, actives[0].provider, summary
	}

	round1.Summary = "Esborranys independents generats. S'inicia el debat entre Coaches."
	summary.Rounds = append(summary.Rounds, round1)
	summary.Iterations = 1

	fallbackText := actives[0].text

	promptRaw, pErr := os.ReadFile(filepath.Join(assetsDir, "prompts", "coach_consensus.txt"))
	schemaRaw, sErr := os.ReadFile(filepath.Join(assetsDir, "schemas", "coach_consensus_schema.json"))
	if aiRouter == nil || pErr != nil || sErr != nil {
		log.Printf("coach consensus: no s'han pogut carregar recursos de debat (promptErr=%v schemaErr=%v)", pErr, sErr)
		return fallbackText, actives[0].provider, summary
	}
	systemPrompt := strings.ReplaceAll(string(promptRaw), "{{USER_CONTEXT}}", BuildUserContext(userCfg))
	schemaBytes := json.RawMessage(schemaRaw)

	for iter := 2; iter <= maxIterations; iter++ {
		roundCtx, cancel := context.WithTimeout(ctx, coachDebateRoundTimeout)
		round := CoachConsensusRound{
			Iteration: iter,
			Proposals: make([]CoachProviderProposal, len(actives)),
		}
		parsedNext := make([]*CoachConsensusProposal, len(actives))

		var wg sync.WaitGroup
		for i := range actives {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				self := actives[idx]
				peer := actives[(idx+1)%len(actives)]
				prompt := buildCoachDebatePrompt(iter, maxIterations, taskLabel, contextBlock, self.label, self.text, peer.label, peer.text)
				out := aiRouter.RunStructuredProvider(roundCtx, self.provider, "coach", systemPrompt, []gemini.Part{{Text: prompt}}, schemaBytes)
				pp, parsed := parseCoachOutcome(out)
				round.Proposals[idx] = pp
				parsedNext[idx] = parsed
			}(i)
		}
		wg.Wait()
		cancel()

		nextActives := make([]activeCoach, 0, len(actives))
		agreedCount := 0
		for i, parsed := range parsedNext {
			if parsed == nil {
				continue
			}
			nextActives = append(nextActives, activeCoach{
				provider: actives[i].provider,
				label:    actives[i].label,
				model:    actives[i].model,
				text:     parsed.FinalMessage,
			})
			if parsed.Agreed {
				agreedCount++
			}
		}

		round.Agreed = len(nextActives) >= 2 && agreedCount == len(nextActives)
		if round.Agreed {
			round.Summary = "Tots dos Coaches han convergit en el diagnòstic, el to i el pla d'acció."
		} else if len(nextActives) == 1 {
			round.Summary = fmt.Sprintf("Només %s ha completat aquesta ronda; s'adopta la seva síntesi refinada.", nextActives[0].label)
		} else if len(nextActives) == 0 {
			round.Summary = "Error en les dues respostes de debat; es conserva el millor esborrany previ."
		} else {
			round.Summary = "Els Coaches han refinat les seves propostes."
		}
		summary.Rounds = append(summary.Rounds, round)
		summary.Iterations = iter

		if len(nextActives) == 0 {
			return fallbackText, ProviderConsensus, summary
		}

		if round.Agreed {
			msg, _ := selectBestCoachMessage(round.Proposals, nextActives[0].text)
			summary.Agreed = true
			return msg, ProviderConsensus, summary
		}

		if len(nextActives) == 1 {
			return nextActives[0].text, ProviderConsensus, summary
		}

		actives = nextActives
		fallbackText = actives[0].text
	}

	lastRound := summary.Rounds[len(summary.Rounds)-1]
	msg, agreed := selectBestCoachMessage(lastRound.Proposals, fallbackText)
	summary.Agreed = agreed
	return msg, ProviderConsensus, summary
}
