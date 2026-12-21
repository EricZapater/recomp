package body

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/gemini"
)

const maxBodyConsensusIterations = 3

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func formatBodyFatRange(pct float64) string {
	low := math.Max(3.0, pct-2.0)
	high := math.Min(70.0, pct+2.0)
	return fmt.Sprintf("%.1f%% - %.1f%%", low, high)
}

func sanitizeBodyProposal(p *BodyConsensusProposal) {
	if p.EstimatedBodyFatPct < 2 {
		p.EstimatedBodyFatPct = 2
	}
	if p.EstimatedBodyFatPct > 70 {
		p.EstimatedBodyFatPct = 70
	}
	p.EstimatedBodyFatPct = round1(p.EstimatedBodyFatPct)
	p.BodyFatRange = strings.TrimSpace(p.BodyFatRange)
	if p.BodyFatRange == "" {
		p.BodyFatRange = formatBodyFatRange(p.EstimatedBodyFatPct)
	}
	p.ReportMarkdown = strings.TrimSpace(p.ReportMarkdown)
	p.ConsensusComment = strings.TrimSpace(p.ConsensusComment)
}

func bodyProposalsConverged(a, b BodyConsensusProposal, strict bool) bool {
	diff := math.Abs(a.EstimatedBodyFatPct - b.EstimatedBodyFatPct)
	if strict {
		return diff <= 1.0
	}
	return diff <= 1.5 || (a.Agreed && b.Agreed && diff <= 2.0)
}

func reconcileBodyProposals(primary, secondary BodyConsensusProposal) BodyProgressAIResult {
	avgPct := round1((primary.EstimatedBodyFatPct + secondary.EstimatedBodyFatPct) / 2.0)
	bfRange := primary.BodyFatRange
	if math.Abs(primary.EstimatedBodyFatPct-secondary.EstimatedBodyFatPct) > 0.5 || bfRange == "" {
		bfRange = formatBodyFatRange(avgPct)
	}
	report := primary.ReportMarkdown
	if report == "" {
		report = secondary.ReportMarkdown
	}
	return BodyProgressAIResult{
		EstimatedBodyFatPct: avgPct,
		BodyFatRange:        bfRange,
		ReportMarkdown:      report,
	}
}

func parseBodyOutcome(out ai.StructuredOutcome) (BodyProviderProposal, *BodyConsensusProposal) {
	pp := BodyProviderProposal{
		Provider: out.Provider,
		Label:    out.Label,
		Model:    out.Model,
		Error:    out.Error,
	}
	if out.Error != "" || len(out.RawJSON) == 0 {
		return pp, nil
	}
	var parsed BodyConsensusProposal
	if err := json.Unmarshal(out.RawJSON, &parsed); err != nil {
		pp.Error = fmt.Sprintf("error parsejant resposta visual de %s: %v", out.Label, err)
		return pp, nil
	}
	if parsed.EstimatedBodyFatPct <= 0 && strings.TrimSpace(parsed.ReportMarkdown) == "" {
		pp.Error = fmt.Sprintf("%s no ha retornat una estimació corporal vàlida", out.Label)
		return pp, nil
	}
	sanitizeBodyProposal(&parsed)
	pp.EstimatedBodyFatPct = parsed.EstimatedBodyFatPct
	pp.BodyFatRange = parsed.BodyFatRange
	pp.ReportMarkdown = parsed.ReportMarkdown
	pp.Agreed = parsed.Agreed
	pp.ConsensusComment = parsed.ConsensusComment
	return pp, &parsed
}

func buildBodyConsensusPromptPart(iter int, selfLabel string, selfProp BodyConsensusProposal, peerLabel string, peerProp BodyConsensusProposal) string {
	selfJSON, _ := json.Marshal(selfProp)
	peerJSON, _ := json.Marshal(peerProp)

	header := fmt.Sprintf("Ronda %d de %d de revisió de composició corporal.", iter, maxBodyConsensusIterations)
	if iter == maxBodyConsensusIterations {
		header += " ÚLTIMA RONDA: arriba a un acord definitiu amb la valoració més precisa possible."
	}

	return fmt.Sprintf(
		"%s\n\nLa teva valoració anterior (%s):\n%s\n\nValoració de l'altra IA (%s):\n%s",
		header, selfLabel, string(selfJSON), peerLabel, string(peerJSON),
	)
}

func (s *Service) runBodyConsensus(
	ctx context.Context,
	aiMode string,
	baseParts []gemini.Part,
	initialPrompt string,
	consensusPrompt string,
	schemaBytes json.RawMessage,
) (BodyProgressAIResult, BodyConsensusSummary, error) {
	summary := BodyConsensusSummary{
		MaxIterations: maxBodyConsensusIterations,
		Providers:     []string{},
		Rounds:        []BodyConsensusRound{},
	}

	outcomes, err := s.aiRouter.RunStructured(ctx, aiMode, "progress", initialPrompt, baseParts, schemaBytes)

	type activeState struct {
		provider string
		label    string
		proposal BodyConsensusProposal
	}

	round1 := BodyConsensusRound{
		Iteration: 1,
		Proposals: make([]BodyProviderProposal, 0, len(outcomes)),
	}
	actives := make([]activeState, 0, len(outcomes))
	for _, out := range outcomes {
		pp, parsed := parseBodyOutcome(out)
		round1.Proposals = append(round1.Proposals, pp)
		if parsed != nil {
			actives = append(actives, activeState{
				provider: out.Provider,
				label:    out.Label,
				proposal: *parsed,
			})
			summary.Providers = append(summary.Providers, out.Provider)
		}
	}

	if err != nil {
		round1.Summary = "Error a la ronda inicial: " + err.Error()
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		return BodyProgressAIResult{}, summary, err
	}

	if len(actives) == 0 {
		round1.Summary = "Cap proveïdor d'IA ha retornat un informe visual vàlid."
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		return BodyProgressAIResult{}, summary, fmt.Errorf("cap proveïdor d'IA ha retornat un informe visual vàlid")
	}

	if len(actives) == 1 {
		p := actives[0].proposal
		round1.Agreed = true
		round1.Summary = fmt.Sprintf("Valoració analitzada per %s.", actives[0].label)
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		summary.Agreed = true
		return BodyProgressAIResult{
			EstimatedBodyFatPct: p.EstimatedBodyFatPct,
			BodyFatRange:        p.BodyFatRange,
			ReportMarkdown:      p.ReportMarkdown,
		}, summary, nil
	}

	if bodyProposalsConverged(actives[0].proposal, actives[1].proposal, true) {
		round1.Agreed = true
		round1.Summary = "Les dues IAs han coincidit des de la primera ronda."
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		summary.Agreed = true
		return reconcileBodyProposals(actives[0].proposal, actives[1].proposal), summary, nil
	}

	round1.Summary = "Diferències inicials detectades; s'inicia el piloteig entre IAs."
	summary.Rounds = append(summary.Rounds, round1)

	latest := [2]activeState{actives[0], actives[1]}

	for iter := 2; iter <= maxBodyConsensusIterations; iter++ {
		roundOutcomes := make([]ai.StructuredOutcome, 2)
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			peer := 1 - i
			wg.Add(1)
			go func(idx, peerIdx int) {
				defer wg.Done()
				reviewParts := make([]gemini.Part, 0, len(baseParts)+1)
				reviewParts = append(reviewParts, baseParts...)
				reviewText := buildBodyConsensusPromptPart(iter, latest[idx].label, latest[idx].proposal, latest[peerIdx].label, latest[peerIdx].proposal)
				reviewParts = append(reviewParts, gemini.NewTextPart(reviewText))
				roundOutcomes[idx] = s.aiRouter.RunStructuredProvider(ctx, latest[idx].provider, "progress", consensusPrompt, reviewParts, schemaBytes)
			}(i, peer)
		}
		wg.Wait()

		round := BodyConsensusRound{
			Iteration: iter,
			Proposals: make([]BodyProviderProposal, 0, 2),
		}
		var parsed [2]*BodyConsensusProposal
		validCount := 0
		validIdx := -1
		for i := 0; i < 2; i++ {
			pp, p := parseBodyOutcome(roundOutcomes[i])
			round.Proposals = append(round.Proposals, pp)
			if p != nil {
				parsed[i] = p
				validCount++
				validIdx = i
			}
		}

		if validCount == 0 {
			round.Summary = "Cap IA ha respost correctament en aquesta ronda; s'usa la reconciliació de la ronda anterior."
			summary.Rounds = append(summary.Rounds, round)
			break
		}

		if validCount == 1 {
			p := *parsed[validIdx]
			latest[validIdx].proposal = p
			round.Agreed = p.Agreed
			round.Summary = fmt.Sprintf("Només %s ha respost en aquesta ronda; s'adopta la seva valoració revisada.", latest[validIdx].label)
			summary.Rounds = append(summary.Rounds, round)
			summary.Iterations = len(summary.Rounds)
			summary.Agreed = p.Agreed
			return BodyProgressAIResult{
				EstimatedBodyFatPct: p.EstimatedBodyFatPct,
				BodyFatRange:        p.BodyFatRange,
				ReportMarkdown:      p.ReportMarkdown,
			}, summary, nil
		}

		latest[0].proposal = *parsed[0]
		latest[1].proposal = *parsed[1]
		agreed := (parsed[0].Agreed && parsed[1].Agreed) || bodyProposalsConverged(*parsed[0], *parsed[1], false)
		round.Agreed = agreed
		if agreed {
			round.Summary = fmt.Sprintf("Acord assolit a la ronda %d.", iter)
			summary.Rounds = append(summary.Rounds, round)
			summary.Iterations = len(summary.Rounds)
			summary.Agreed = true
			return reconcileBodyProposals(latest[0].proposal, latest[1].proposal), summary, nil
		}

		if iter < maxBodyConsensusIterations {
			round.Summary = "Encara hi ha diferències; es continua a la següent ronda."
		} else {
			round.Summary = "Màxim de rondes assolit; s'aplica reconciliació final."
		}
		summary.Rounds = append(summary.Rounds, round)
	}

	reconciled := reconcileBodyProposals(latest[0].proposal, latest[1].proposal)
	reconciled.ReportMarkdown = strings.TrimSpace(reconciled.ReportMarkdown) +
		fmt.Sprintf("\n\n_Nota: s'ha arribat al màxim de %d rondes de piloteig; estimació reconciliada entre les IAs._", maxBodyConsensusIterations)
	summary.Iterations = len(summary.Rounds)
	summary.Agreed = false
	return reconciled, summary, nil
}
