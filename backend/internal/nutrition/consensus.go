package nutrition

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

const maxConsensusIterations = 3

func sanitizeCompositionProposal(p *MealCompositionProposal) {
	p.MealSummary = strings.TrimSpace(p.MealSummary)
	p.Notes = strings.TrimSpace(p.Notes)
	p.ConsensusComment = strings.TrimSpace(p.ConsensusComment)

	switch strings.ToLower(strings.TrimSpace(p.Confidence)) {
	case "low", "medium", "high":
		p.Confidence = strings.ToLower(strings.TrimSpace(p.Confidence))
	default:
		p.Confidence = "medium"
	}

	cleaned := make([]MealCompositionItem, 0, len(p.Items))
	for _, it := range p.Items {
		name := strings.TrimSpace(it.Name)
		if name == "" || it.EstimatedGrams <= 0 {
			continue
		}
		bedcaQ := strings.TrimSpace(it.BEDCAQuery)
		q := strings.TrimSpace(it.USDAQuery)
		if q == "" {
			q = name
		}
		if it.Kcal < 0 {
			it.Kcal = 0
		}
		if it.ProteinG < 0 {
			it.ProteinG = 0
		}
		if it.CarbsG < 0 {
			it.CarbsG = 0
		}
		if it.FatG < 0 {
			it.FatG = 0
		}
		cleaned = append(cleaned, MealCompositionItem{
			Name:           name,
			BEDCAQuery:     bedcaQ,
			USDAQuery:      q,
			EstimatedGrams: it.EstimatedGrams,
			Kcal:           it.Kcal,
			ProteinG:       round1(it.ProteinG),
			CarbsG:         round1(it.CarbsG),
			FatG:           round1(it.FatG),
		})
	}
	p.Items = cleaned
}

func itemSimilarity(a, b MealCompositionItem) float64 {
	sim := tokenJaccard(a.USDAQuery, b.USDAQuery)
	if nameSim := tokenJaccard(a.Name, b.Name); nameSim > sim {
		sim = nameSim
	}
	qa := strings.ToLower(strings.TrimSpace(a.USDAQuery))
	qb := strings.ToLower(strings.TrimSpace(b.USDAQuery))
	if qa != "" && qb != "" && (strings.Contains(qa, qb) || strings.Contains(qb, qa)) {
		if sim < 0.6 {
			sim = 0.6
		}
	}
	na := strings.ToLower(strings.TrimSpace(a.Name))
	nb := strings.ToLower(strings.TrimSpace(b.Name))
	if na != "" && nb != "" && (strings.Contains(na, nb) || strings.Contains(nb, na)) {
		if sim < 0.6 {
			sim = 0.6
		}
	}
	return sim
}

func tokenJaccard(a, b string) float64 {
	ta := significantTokens(a)
	tb := significantTokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	setA := make(map[string]bool, len(ta))
	for _, t := range ta {
		setA[t] = true
	}
	setB := make(map[string]bool, len(tb))
	for _, t := range tb {
		setB[t] = true
	}
	intersection := 0
	for t := range setA {
		if setB[t] {
			intersection++
		}
	}
	union := len(setA) + len(setB) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

func matchItemsGreedy(a, b []MealCompositionItem) map[int]int {
	type pair struct {
		i, j  int
		score float64
	}
	var pairs []pair
	for i := range a {
		for j := range b {
			sc := itemSimilarity(a[i], b[j])
			if sc >= 0.45 {
				pairs = append(pairs, pair{i: i, j: j, score: sc})
			}
		}
	}
	// Selection sort descending (slices are small, typically <15 items).
	for x := 0; x < len(pairs); x++ {
		best := x
		for y := x + 1; y < len(pairs); y++ {
			if pairs[y].score > pairs[best].score {
				best = y
			}
		}
		pairs[x], pairs[best] = pairs[best], pairs[x]
	}

	usedA := make(map[int]bool)
	usedB := make(map[int]bool)
	matches := make(map[int]int)
	for _, p := range pairs {
		if usedA[p.i] || usedB[p.j] {
			continue
		}
		usedA[p.i] = true
		usedB[p.j] = true
		matches[p.i] = p.j
	}
	return matches
}

func totalGrams(items []MealCompositionItem) int {
	sum := 0
	for _, it := range items {
		sum += it.EstimatedGrams
	}
	return sum
}

func proposalsConverged(a, b MealCompositionProposal, strict bool) bool {
	if len(a.Items) == 0 || len(b.Items) == 0 || len(a.Items) != len(b.Items) {
		return false
	}
	matches := matchItemsGreedy(a.Items, b.Items)
	if len(matches) != len(a.Items) {
		return false
	}

	itemAbsMin := 15.0
	itemRelTol := 0.15
	totalRelTol := 0.12
	if strict {
		itemAbsMin = 10.0
		itemRelTol = 0.10
		totalRelTol = 0.10
	}

	for ia, ib := range matches {
		ga := float64(a.Items[ia].EstimatedGrams)
		gb := float64(b.Items[ib].EstimatedGrams)
		maxG := math.Max(ga, gb)
		diff := math.Abs(ga - gb)
		allowed := math.Max(itemAbsMin, itemRelTol*maxG)
		if diff > allowed {
			return false
		}
	}

	totA := float64(totalGrams(a.Items))
	totB := float64(totalGrams(b.Items))
	maxTot := math.Max(totA, totB)
	if maxTot > 0 && math.Abs(totA-totB) > totalRelTol*maxTot {
		return false
	}
	return true
}

func appendNote(base, extra string) string {
	base = strings.TrimSpace(base)
	extra = strings.TrimSpace(extra)
	if extra == "" || strings.Contains(base, extra) {
		return base
	}
	if base == "" {
		return extra
	}
	return base + " " + extra
}

func pickConfidence(a, b string) string {
	rank := map[string]int{"low": 1, "medium": 2, "high": 3}
	ra := rank[a]
	rb := rank[b]
	if ra == 0 {
		ra = 2
	}
	if rb == 0 {
		rb = 2
	}
	minR := ra
	if rb < minR {
		minR = rb
	}
	switch minR {
	case 1:
		return "low"
	case 3:
		return "high"
	default:
		return "medium"
	}
}

func reconcileProposals(primary, secondary MealCompositionProposal) MealCompositionProposal {
	matches := matchItemsGreedy(primary.Items, secondary.Items)
	items := make([]MealCompositionItem, 0, len(primary.Items))
	for i, pa := range primary.Items {
		if j, ok := matches[i]; ok {
			pb := secondary.Items[j]
			bedcaQ := strings.TrimSpace(pa.BEDCAQuery)
			if bedcaQ == "" {
				bedcaQ = strings.TrimSpace(pb.BEDCAQuery)
			}
			query := strings.TrimSpace(pa.USDAQuery)
			if query == "" {
				query = strings.TrimSpace(pb.USDAQuery)
			}
			items = append(items, MealCompositionItem{
				Name:           pa.Name,
				BEDCAQuery:     bedcaQ,
				USDAQuery:      query,
				EstimatedGrams: int(math.Round(float64(pa.EstimatedGrams+pb.EstimatedGrams) / 2.0)),
				Kcal:           int(math.Round(float64(pa.Kcal+pb.Kcal) / 2.0)),
				ProteinG:       round1((pa.ProteinG + pb.ProteinG) / 2.0),
				CarbsG:         round1((pa.CarbsG + pb.CarbsG) / 2.0),
				FatG:           round1((pa.FatG + pb.FatG) / 2.0),
			})
		} else {
			items = append(items, pa)
		}
	}

	summary := primary.MealSummary
	if summary == "" {
		summary = secondary.MealSummary
	}
	notes := appendNote(primary.Notes, secondary.Notes)

	return MealCompositionProposal{
		MealSummary: summary,
		Items:       items,
		Confidence:  pickConfidence(primary.Confidence, secondary.Confidence),
		Notes:       notes,
		Agreed:      primary.Agreed && secondary.Agreed,
	}
}

func parseCompositionOutcome(out ai.StructuredOutcome) (MealProviderProposal, *MealCompositionProposal) {
	pp := MealProviderProposal{
		Provider: out.Provider,
		Label:    out.Label,
		Model:    out.Model,
		Error:    out.Error,
	}
	if out.Error != "" || len(out.RawJSON) == 0 {
		return pp, nil
	}
	var parsed MealCompositionProposal
	if err := json.Unmarshal(out.RawJSON, &parsed); err != nil {
		pp.Error = fmt.Sprintf("error parsejant composició de %s: %v", out.Label, err)
		return pp, nil
	}
	sanitizeCompositionProposal(&parsed)
	if len(parsed.Items) == 0 {
		pp.Error = fmt.Sprintf("%s no ha detectat cap ingredient vàlid", out.Label)
		return pp, nil
	}
	pp.MealSummary = parsed.MealSummary
	pp.Items = parsed.Items
	pp.Agreed = parsed.Agreed
	pp.ConsensusComment = parsed.ConsensusComment
	return pp, &parsed
}

func buildConsensusPromptPart(iter int, selfLabel string, selfProp MealCompositionProposal, peerLabel string, peerProp MealCompositionProposal) string {
	selfJSON, _ := json.Marshal(selfProp)
	peerJSON, _ := json.Marshal(peerProp)

	header := fmt.Sprintf("Ronda %d de %d de revisió de composició.", iter, maxConsensusIterations)
	if iter == maxConsensusIterations {
		header += " ÚLTIMA RONDA: arriba a un acord definitiu amb la proposta més precisa possible."
	}

	return fmt.Sprintf(
		"%s\n\nLa teva proposta anterior (%s):\n%s\n\nProposta de l'altra IA (%s):\n%s",
		header, selfLabel, string(selfJSON), peerLabel, string(peerJSON),
	)
}

func (s *Service) runMealConsensus(
	ctx context.Context,
	aiMode string,
	baseParts []gemini.Part,
	compositionPrompt string,
	consensusPrompt string,
	schemaBytes json.RawMessage,
) (MealCompositionProposal, MealConsensusSummary, error) {
	summary := MealConsensusSummary{
		MaxIterations: maxConsensusIterations,
		Providers:     []string{},
		Rounds:        []MealConsensusRound{},
	}

	// Iteration 1: initial composition breakdown by configured providers.
	outcomes, err := s.aiRouter.RunStructured(ctx, aiMode, "meal", compositionPrompt, baseParts, schemaBytes)

	round1 := MealConsensusRound{
		Iteration: 1,
		Proposals: make([]MealProviderProposal, 0, len(outcomes)),
	}
	type activeState struct {
		provider string
		label    string
		proposal MealCompositionProposal
	}
	actives := make([]activeState, 0, len(outcomes))
	for _, out := range outcomes {
		pp, parsed := parseCompositionOutcome(out)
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
		return MealCompositionProposal{}, summary, err
	}

	if len(actives) == 0 {
		round1.Summary = "Cap proveïdor d'IA ha retornat una composició vàlida."
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		return MealCompositionProposal{}, summary, fmt.Errorf("cap proveïdor d'IA ha retornat una composició vàlida")
	}

	// Single active provider (single/fallback mode or partial failure): skip debate.
	if len(actives) == 1 {
		round1.Agreed = true
		round1.Summary = fmt.Sprintf("Composició analitzada per %s.", actives[0].label)
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		summary.Agreed = true
		return actives[0].proposal, summary, nil
	}

	// Check if both AIs already converged strictly in round 1.
	if proposalsConverged(actives[0].proposal, actives[1].proposal, true) {
		round1.Agreed = true
		round1.Summary = "Les dues IAs han coincidit des de la primera ronda."
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		summary.Agreed = true
		return reconcileProposals(actives[0].proposal, actives[1].proposal), summary, nil
	}

	round1.Summary = "Discrepàncies inicials detectades; s'inicia el piloteig entre IAs."
	summary.Rounds = append(summary.Rounds, round1)

	// Iterations 2..maxConsensusIterations: cross-AI review and convergence.
	latest := [2]activeState{actives[0], actives[1]}

	for iter := 2; iter <= maxConsensusIterations; iter++ {
		roundOutcomes := make([]ai.StructuredOutcome, 2)
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			peer := 1 - i
			wg.Add(1)
			go func(idx, peerIdx int) {
				defer wg.Done()
				reviewParts := make([]gemini.Part, 0, len(baseParts)+1)
				reviewParts = append(reviewParts, baseParts...)
				reviewText := buildConsensusPromptPart(iter, latest[idx].label, latest[idx].proposal, latest[peerIdx].label, latest[peerIdx].proposal)
				reviewParts = append(reviewParts, gemini.NewTextPart(reviewText))
				roundOutcomes[idx] = s.aiRouter.RunStructuredProvider(ctx, latest[idx].provider, "meal", consensusPrompt, reviewParts, schemaBytes)
			}(i, peer)
		}
		wg.Wait()

		round := MealConsensusRound{
			Iteration: iter,
			Proposals: make([]MealProviderProposal, 0, 2),
		}
		var parsed [2]*MealCompositionProposal
		validCount := 0
		validIdx := -1
		for i := 0; i < 2; i++ {
			pp, p := parseCompositionOutcome(roundOutcomes[i])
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
			latest[validIdx].proposal = *parsed[validIdx]
			round.Agreed = parsed[validIdx].Agreed
			round.Summary = fmt.Sprintf("Només %s ha respost en aquesta ronda; s'adopta la seva proposta revisada.", latest[validIdx].label)
			summary.Rounds = append(summary.Rounds, round)
			summary.Iterations = len(summary.Rounds)
			summary.Agreed = parsed[validIdx].Agreed
			return *parsed[validIdx], summary, nil
		}

		// Both AIs returned valid revised proposals.
		latest[0].proposal = *parsed[0]
		latest[1].proposal = *parsed[1]
		agreed := (parsed[0].Agreed && parsed[1].Agreed) || proposalsConverged(*parsed[0], *parsed[1], false)
		round.Agreed = agreed
		if agreed {
			round.Summary = fmt.Sprintf("Acord assolit a la ronda %d.", iter)
			summary.Rounds = append(summary.Rounds, round)
			summary.Iterations = len(summary.Rounds)
			summary.Agreed = true
			return reconcileProposals(latest[0].proposal, latest[1].proposal), summary, nil
		}

		if iter < maxConsensusIterations {
			round.Summary = "Encara hi ha diferències; es continua a la següent ronda."
		} else {
			round.Summary = "Màxim de rondes assolit; s'aplica reconciliació final."
		}
		summary.Rounds = append(summary.Rounds, round)
	}

	reconciled := reconcileProposals(latest[0].proposal, latest[1].proposal)
	reconciled.Notes = appendNote(
		reconciled.Notes,
		fmt.Sprintf("S'ha arribat al màxim de %d rondes de piloteig; composició reconciliada entre les IAs.", maxConsensusIterations),
	)
	summary.Iterations = len(summary.Rounds)
	summary.Agreed = false
	return reconciled, summary, nil
}
