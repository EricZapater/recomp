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

const maxPlanConsensusIterations = 3

// PlanConsensusProposal mirrors schemas/nutrition_plan_consensus_schema.json.
type PlanConsensusProposal struct {
	KcalTarget        int                      `json:"kcal_target"`
	ProteinGTarget    int                      `json:"protein_g_target"`
	CarbsGTarget      int                      `json:"carbs_g_target"`
	FatGTarget        int                      `json:"fat_g_target"`
	GoalSummary       string                   `json:"goal_summary"`
	NutritionistNotes string                   `json:"nutritionist_notes"`
	MealTemplates     []ImportedMealTemplate   `json:"meal_templates"`
	CarbEquivalents   []ImportedCarbEquivalent `json:"carb_equivalents"`
	SourceTranscript  string                   `json:"source_transcript"`
	Agreed            bool                     `json:"agreed"`
	ConsensusComment  string                   `json:"consensus_comment"`
}

func (p PlanConsensusProposal) toParsedPlan() ParsedNutritionPlan {
	plan := ParsedNutritionPlan{
		KcalTarget:        p.KcalTarget,
		ProteinGTarget:    p.ProteinGTarget,
		CarbsGTarget:      p.CarbsGTarget,
		FatGTarget:        p.FatGTarget,
		GoalSummary:       p.GoalSummary,
		NutritionistNotes: p.NutritionistNotes,
		MealTemplates:     p.MealTemplates,
		CarbEquivalents:   p.CarbEquivalents,
	}
	normalizeParsedPlan(&plan)
	return plan
}

// PlanProviderProposal captures one AI provider's output within a plan consensus round.
type PlanProviderProposal struct {
	Provider         string `json:"provider"`
	Label            string `json:"label"`
	Model            string `json:"model,omitempty"`
	KcalTarget       int    `json:"kcal_target,omitempty"`
	ProteinGTarget   int    `json:"protein_g_target,omitempty"`
	CarbsGTarget     int    `json:"carbs_g_target,omitempty"`
	FatGTarget       int    `json:"fat_g_target,omitempty"`
	TemplatesCount   int    `json:"templates_count"`
	CarbsCount       int    `json:"carbs_count"`
	Agreed           bool   `json:"agreed"`
	ConsensusComment string `json:"consensus_comment,omitempty"`
	Error            string `json:"error,omitempty"`
}

// PlanConsensusRound captures all provider proposals for one round.
type PlanConsensusRound struct {
	Iteration int                    `json:"iteration"`
	Proposals []PlanProviderProposal `json:"proposals"`
	Agreed    bool                   `json:"agreed"`
	Summary   string                 `json:"summary,omitempty"`
}

// PlanConsensusSummary summarizes the multi-AI negotiation process for nutrition plan import.
type PlanConsensusSummary struct {
	Iterations    int                  `json:"iterations"`
	MaxIterations int                  `json:"max_iterations"`
	Agreed        bool                 `json:"agreed"`
	Providers     []string             `json:"providers"`
	HasPDF        bool                 `json:"has_pdf"`
	Rounds        []PlanConsensusRound `json:"rounds"`
}

func withinTol(a, b int, relTol float64, absMin int) bool {
	if a == 0 && b == 0 {
		return true
	}
	diff := int(math.Abs(float64(a - b)))
	maxV := math.Max(float64(a), float64(b))
	allowed := math.Max(float64(absMin), relTol*maxV)
	return float64(diff) <= allowed
}

func sumTemplateKcal(tpls []ImportedMealTemplate) int {
	total := 0
	for _, t := range tpls {
		total += t.Kcal
	}
	return total
}

func planProposalsConverged(a, b ParsedNutritionPlan, strict bool) bool {
	kcalRel := 0.08
	macroRel := 0.10
	tplKcalRel := 0.12
	countTol := 1
	if strict {
		kcalRel = 0.05
		tplKcalRel = 0.10
		countTol = 0
	}

	if !withinTol(a.KcalTarget, b.KcalTarget, kcalRel, 100) {
		return false
	}
	if !withinTol(a.ProteinGTarget, b.ProteinGTarget, macroRel, 10) ||
		!withinTol(a.CarbsGTarget, b.CarbsGTarget, macroRel, 10) ||
		!withinTol(a.FatGTarget, b.FatGTarget, macroRel, 10) {
		return false
	}
	if int(math.Abs(float64(len(a.MealTemplates)-len(b.MealTemplates)))) > countTol {
		return false
	}
	if int(math.Abs(float64(len(a.CarbEquivalents)-len(b.CarbEquivalents)))) > countTol {
		return false
	}
	if len(a.MealTemplates) > 0 && len(b.MealTemplates) > 0 {
		if !withinTol(sumTemplateKcal(a.MealTemplates), sumTemplateKcal(b.MealTemplates), tplKcalRel, 100) {
			return false
		}
	}
	return true
}

func avgNonZeroInt(a, b int) int {
	switch {
	case a > 0 && b > 0:
		return int(math.Round(float64(a+b) / 2.0))
	case a > 0:
		return a
	default:
		return b
	}
}

func reconcilePlanProposals(primary, secondary ParsedNutritionPlan) ParsedNutritionPlan {
	normalizeParsedPlan(&primary)
	normalizeParsedPlan(&secondary)

	usedSec := make(map[int]bool)
	templates := make([]ImportedMealTemplate, 0, len(primary.MealTemplates))
	for _, pt := range primary.MealTemplates {
		bestIdx := -1
		bestScore := 0.0
		pKey := pt.Name + " " + pt.Description
		for j, st := range secondary.MealTemplates {
			if usedSec[j] || st.MealType != pt.MealType {
				continue
			}
			sc := tokenJaccard(pKey, st.Name+" "+st.Description)
			if sc >= 0.45 && sc > bestScore {
				bestScore = sc
				bestIdx = j
			}
		}
		if bestIdx >= 0 {
			usedSec[bestIdx] = true
			st := secondary.MealTemplates[bestIdx]
			templates = append(templates, ImportedMealTemplate{
				MealType:    pt.MealType,
				Name:        pt.Name,
				Description: pt.Description,
				Kcal:        int(math.Round(float64(pt.Kcal+st.Kcal) / 2.0)),
				ProteinG:    round1((pt.ProteinG + st.ProteinG) / 2.0),
				CarbsG:      round1((pt.CarbsG + st.CarbsG) / 2.0),
				FatG:        round1((pt.FatG + st.FatG) / 2.0),
			})
		} else {
			templates = append(templates, pt)
		}
	}

	carbs := primary.CarbEquivalents
	if len(carbs) == 0 && len(secondary.CarbEquivalents) > 0 {
		carbs = secondary.CarbEquivalents
	}
	goal := primary.GoalSummary
	if goal == "" {
		goal = secondary.GoalSummary
	}
	notes := primary.NutritionistNotes
	if notes == "" {
		notes = secondary.NutritionistNotes
	}

	out := ParsedNutritionPlan{
		KcalTarget:        avgNonZeroInt(primary.KcalTarget, secondary.KcalTarget),
		ProteinGTarget:    avgNonZeroInt(primary.ProteinGTarget, secondary.ProteinGTarget),
		CarbsGTarget:      avgNonZeroInt(primary.CarbsGTarget, secondary.CarbsGTarget),
		FatGTarget:        avgNonZeroInt(primary.FatGTarget, secondary.FatGTarget),
		GoalSummary:       goal,
		NutritionistNotes: notes,
		MealTemplates:     templates,
		CarbEquivalents:   carbs,
	}
	normalizeParsedPlan(&out)
	return out
}

func parsePlanOutcome(out ai.StructuredOutcome) (PlanProviderProposal, *PlanConsensusProposal) {
	pp := PlanProviderProposal{
		Provider: out.Provider,
		Label:    out.Label,
		Model:    out.Model,
		Error:    out.Error,
	}
	if out.Error != "" || len(out.RawJSON) == 0 {
		return pp, nil
	}
	var parsed PlanConsensusProposal
	if err := json.Unmarshal(out.RawJSON, &parsed); err != nil {
		pp.Error = fmt.Sprintf("error parsejant pauta de %s: %v", out.Label, err)
		return pp, nil
	}
	plan := parsed.toParsedPlan()
	parsed.KcalTarget = plan.KcalTarget
	parsed.ProteinGTarget = plan.ProteinGTarget
	parsed.CarbsGTarget = plan.CarbsGTarget
	parsed.FatGTarget = plan.FatGTarget
	parsed.GoalSummary = plan.GoalSummary
	parsed.NutritionistNotes = plan.NutritionistNotes
	parsed.MealTemplates = plan.MealTemplates
	parsed.CarbEquivalents = plan.CarbEquivalents
	parsed.SourceTranscript = strings.TrimSpace(parsed.SourceTranscript)
	parsed.ConsensusComment = strings.TrimSpace(parsed.ConsensusComment)

	pp.KcalTarget = parsed.KcalTarget
	pp.ProteinGTarget = parsed.ProteinGTarget
	pp.CarbsGTarget = parsed.CarbsGTarget
	pp.FatGTarget = parsed.FatGTarget
	pp.TemplatesCount = len(parsed.MealTemplates)
	pp.CarbsCount = len(parsed.CarbEquivalents)
	pp.Agreed = parsed.Agreed
	pp.ConsensusComment = parsed.ConsensusComment
	return pp, &parsed
}

func buildPlanReviewText(iter int, selfLabel string, selfProp *PlanConsensusProposal, peerLabel string, peerProp PlanConsensusProposal) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Ronda %d de %d de revisió de la pauta nutricional.", iter, maxPlanConsensusIterations)
	if iter == maxPlanConsensusIterations {
		sb.WriteString(" ÚLTIMA RONDA: arriba a un acord definitiu amb la pauta més fidel possible.")
	}
	if selfProp != nil {
		selfPlan := selfProp.toParsedPlan()
		selfJSON, _ := json.Marshal(selfPlan)
		fmt.Fprintf(&sb, "\n\nLa teva proposta anterior (%s):\n%s", selfLabel, string(selfJSON))
		if selfProp.ConsensusComment != "" {
			fmt.Fprintf(&sb, "\nComentari: %s", selfProp.ConsensusComment)
		}
	}
	peerPlan := peerProp.toParsedPlan()
	peerJSON, _ := json.Marshal(peerPlan)
	fmt.Fprintf(&sb, "\n\nProposta de l'altra IA (%s):\n%s", peerLabel, string(peerJSON))
	if peerProp.ConsensusComment != "" {
		fmt.Fprintf(&sb, "\nComentari: %s", peerProp.ConsensusComment)
	}
	return sb.String()
}

func (s *Service) runPlanConsensus(
	ctx context.Context,
	aiMode string,
	hasPDF bool,
	pdfFilenames []string,
	geminiParts []gemini.Part,
	nonPDFParts []gemini.Part,
	initialPrompt string,
	consensusPrompt string,
	schemaBytes json.RawMessage,
) (ParsedNutritionPlan, PlanConsensusSummary, error) {
	summary := PlanConsensusSummary{
		MaxIterations: maxPlanConsensusIterations,
		Providers:     []string{},
		HasPDF:        hasPDF,
		Rounds:        []PlanConsensusRound{},
	}

	if hasPDF {
		return s.runPDFPlanConsensus(ctx, aiMode, pdfFilenames, geminiParts, nonPDFParts, initialPrompt, consensusPrompt, schemaBytes, summary)
	}

	return s.runSymmetricPlanConsensus(ctx, aiMode, geminiParts, initialPrompt, consensusPrompt, schemaBytes, summary)
}

func (s *Service) runPDFPlanConsensus(
	ctx context.Context,
	aiMode string,
	pdfFilenames []string,
	geminiParts []gemini.Part,
	nonPDFParts []gemini.Part,
	initialPrompt string,
	consensusPrompt string,
	schemaBytes json.RawMessage,
	summary PlanConsensusSummary,
) (ParsedNutritionPlan, PlanConsensusSummary, error) {
	hasGemini, hasCF := s.aiRouter.Availability()
	if !hasGemini {
		return ParsedNutritionPlan{}, summary, fmt.Errorf("cal configurar GEMINI_API_KEY al servidor per analitzar fitxers PDF")
	}

	// Round 1: Gemini reads the PDF (+ any images/text) and emits source_transcript.
	g1Out := s.aiRouter.RunStructuredProvider(ctx, ai.ProviderGemini, "meal", initialPrompt, geminiParts, schemaBytes)
	g1PP, g1Prop := parsePlanOutcome(g1Out)
	round1 := PlanConsensusRound{
		Iteration: 1,
		Proposals: []PlanProviderProposal{g1PP},
	}
	if g1Prop == nil {
		round1.Summary = "Error extraient el PDF amb Gemini."
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		if g1PP.Error != "" {
			return ParsedNutritionPlan{}, summary, fmt.Errorf("%s", g1PP.Error)
		}
		return ParsedNutritionPlan{}, summary, fmt.Errorf("no s'ha pogut interpretar la pauta nutricional del PDF")
	}
	summary.Providers = append(summary.Providers, ai.ProviderGemini)

	// Skip cross-AI audit if not in dual mode or Cloudflare isn't configured.
	if ai.NormalizeMode(aiMode) != ai.ModeDual || !hasCF {
		round1.Agreed = true
		round1.Summary = "Pauta PDF analitzada per Gemini."
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		summary.Agreed = true
		return g1Prop.toParsedPlan(), summary, nil
	}

	round1.Summary = "Gemini ha extret el PDF; s'inicia auditoria amb Cloudflare AI."
	summary.Rounds = append(summary.Rounds, round1)
	summary.Providers = append(summary.Providers, ai.ProviderCloudflare)

	// Build Cloudflare-safe parts (NEVER include application/pdf inline data).
	cfParts := make([]gemini.Part, 0, len(nonPDFParts)+1)
	cfParts = append(cfParts, nonPDFParts...)
	transcript := g1Prop.SourceTranscript
	if transcript == "" {
		planJSON, _ := json.Marshal(g1Prop.toParsedPlan())
		names := strings.Join(pdfFilenames, ", ")
		if names == "" {
			names = "pauta.pdf"
		}
		transcript = fmt.Sprintf("Fitxers PDF adjunts: %s. Contingut estructurat extret inicialment:\n%s", names, string(planJSON))
	}
	cfParts = append(cfParts, gemini.NewTextPart("Transcripció del contingut del PDF (extreta per Gemini per a auditoria):\n"+transcript))

	// Round 2: Cloudflare audits Gemini's extraction.
	cfReviewParts := append(append([]gemini.Part{}, cfParts...), gemini.NewTextPart(
		buildPlanReviewText(2, "Cloudflare AI", nil, "Gemini", *g1Prop),
	))
	cf2Out := s.aiRouter.RunStructuredProvider(ctx, ai.ProviderCloudflare, "meal", consensusPrompt, cfReviewParts, schemaBytes)
	cf2PP, cf2Prop := parsePlanOutcome(cf2Out)

	round2 := PlanConsensusRound{
		Iteration: 2,
		Proposals: []PlanProviderProposal{cf2PP},
	}
	if cf2Prop == nil {
		round2.Summary = "Cloudflare AI no ha pogut completar l'auditoria; es manté l'extracció de Gemini."
		summary.Rounds = append(summary.Rounds, round2)
		summary.Iterations = 2
		summary.Agreed = false
		return g1Prop.toParsedPlan(), summary, nil
	}

	if cf2Prop.Agreed || planProposalsConverged(g1Prop.toParsedPlan(), cf2Prop.toParsedPlan(), false) {
		round2.Agreed = true
		round2.Summary = "Cloudflare AI ha validat l'extracció del PDF a la ronda 2."
		summary.Rounds = append(summary.Rounds, round2)
		summary.Iterations = 2
		summary.Agreed = true
		return reconcilePlanProposals(g1Prop.toParsedPlan(), cf2Prop.toParsedPlan()), summary, nil
	}

	round2.Summary = "Cloudflare AI ha detectat discrepàncies; s'obre ronda 3 de verificació final."
	summary.Rounds = append(summary.Rounds, round2)

	// Round 3: Gemini re-verifies against the original PDF while Cloudflare performs final review.
	round3Outcomes := make([]ai.StructuredOutcome, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		g3Parts := append(append([]gemini.Part{}, geminiParts...), gemini.NewTextPart(
			buildPlanReviewText(3, "Gemini", g1Prop, "Cloudflare AI", *cf2Prop),
		))
		round3Outcomes[0] = s.aiRouter.RunStructuredProvider(ctx, ai.ProviderGemini, "meal", consensusPrompt, g3Parts, schemaBytes)
	}()
	go func() {
		defer wg.Done()
		cf3Parts := append(append([]gemini.Part{}, cfParts...), gemini.NewTextPart(
			buildPlanReviewText(3, "Cloudflare AI", cf2Prop, "Gemini", *g1Prop),
		))
		round3Outcomes[1] = s.aiRouter.RunStructuredProvider(ctx, ai.ProviderCloudflare, "meal", consensusPrompt, cf3Parts, schemaBytes)
	}()
	wg.Wait()

	g3PP, g3Prop := parsePlanOutcome(round3Outcomes[0])
	cf3PP, cf3Prop := parsePlanOutcome(round3Outcomes[1])
	round3 := PlanConsensusRound{
		Iteration: 3,
		Proposals: []PlanProviderProposal{g3PP, cf3PP},
	}

	finalGemini := *g1Prop
	if g3Prop != nil {
		finalGemini = *g3Prop
	}
	finalCF := *cf2Prop
	if cf3Prop != nil {
		finalCF = *cf3Prop
	}

	if g3Prop != nil && cf3Prop != nil {
		agreed := (g3Prop.Agreed && cf3Prop.Agreed) || planProposalsConverged(finalGemini.toParsedPlan(), finalCF.toParsedPlan(), false)
		round3.Agreed = agreed
		if agreed {
			round3.Summary = "Acord assolit a la ronda 3."
		} else {
			round3.Summary = "Màxim de rondes assolit; s'aplica reconciliació prioritzant Gemini (lectura directa del PDF)."
		}
		summary.Rounds = append(summary.Rounds, round3)
		summary.Iterations = 3
		summary.Agreed = agreed
		return reconcilePlanProposals(finalGemini.toParsedPlan(), finalCF.toParsedPlan()), summary, nil
	}

	if g3Prop != nil {
		round3.Agreed = g3Prop.Agreed
		round3.Summary = "Gemini ha completat la verificació final contra el PDF."
		summary.Rounds = append(summary.Rounds, round3)
		summary.Iterations = 3
		summary.Agreed = g3Prop.Agreed
		return finalGemini.toParsedPlan(), summary, nil
	}

	round3.Summary = "Màxim de rondes assolit; s'aplica reconciliació final."
	summary.Rounds = append(summary.Rounds, round3)
	summary.Iterations = 3
	summary.Agreed = false
	return reconcilePlanProposals(finalGemini.toParsedPlan(), finalCF.toParsedPlan()), summary, nil
}

func (s *Service) runSymmetricPlanConsensus(
	ctx context.Context,
	aiMode string,
	baseParts []gemini.Part,
	initialPrompt string,
	consensusPrompt string,
	schemaBytes json.RawMessage,
	summary PlanConsensusSummary,
) (ParsedNutritionPlan, PlanConsensusSummary, error) {
	outcomes, err := s.aiRouter.RunStructured(ctx, aiMode, "meal", initialPrompt, baseParts, schemaBytes)

	type activeState struct {
		provider string
		label    string
		proposal PlanConsensusProposal
	}

	round1 := PlanConsensusRound{
		Iteration: 1,
		Proposals: make([]PlanProviderProposal, 0, len(outcomes)),
	}
	actives := make([]activeState, 0, len(outcomes))
	for _, out := range outcomes {
		pp, parsed := parsePlanOutcome(out)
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
		return ParsedNutritionPlan{}, summary, err
	}

	if len(actives) == 0 {
		round1.Summary = "No s'ha pogut interpretar la pauta nutricional."
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		return ParsedNutritionPlan{}, summary, fmt.Errorf("no s'ha pogut interpretar la pauta nutricional")
	}

	if len(actives) == 1 {
		round1.Agreed = true
		round1.Summary = fmt.Sprintf("Pauta analitzada per %s.", actives[0].label)
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		summary.Agreed = true
		return actives[0].proposal.toParsedPlan(), summary, nil
	}

	if planProposalsConverged(actives[0].proposal.toParsedPlan(), actives[1].proposal.toParsedPlan(), true) {
		round1.Agreed = true
		round1.Summary = "Les dues IAs han coincidit des de la primera ronda."
		summary.Rounds = append(summary.Rounds, round1)
		summary.Iterations = 1
		summary.Agreed = true
		return reconcilePlanProposals(actives[0].proposal.toParsedPlan(), actives[1].proposal.toParsedPlan()), summary, nil
	}

	round1.Summary = "Diferències inicials detectades; s'inicia el piloteig entre IAs."
	summary.Rounds = append(summary.Rounds, round1)

	latest := [2]activeState{actives[0], actives[1]}

	for iter := 2; iter <= maxPlanConsensusIterations; iter++ {
		roundOutcomes := make([]ai.StructuredOutcome, 2)
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			peer := 1 - i
			wg.Add(1)
			go func(idx, peerIdx int) {
				defer wg.Done()
				reviewParts := make([]gemini.Part, 0, len(baseParts)+1)
				reviewParts = append(reviewParts, baseParts...)
				reviewText := buildPlanReviewText(iter, latest[idx].label, &latest[idx].proposal, latest[peerIdx].label, latest[peerIdx].proposal)
				reviewParts = append(reviewParts, gemini.NewTextPart(reviewText))
				roundOutcomes[idx] = s.aiRouter.RunStructuredProvider(ctx, latest[idx].provider, "meal", consensusPrompt, reviewParts, schemaBytes)
			}(i, peer)
		}
		wg.Wait()

		round := PlanConsensusRound{
			Iteration: iter,
			Proposals: make([]PlanProviderProposal, 0, 2),
		}
		var parsed [2]*PlanConsensusProposal
		validCount := 0
		validIdx := -1
		for i := 0; i < 2; i++ {
			pp, p := parsePlanOutcome(roundOutcomes[i])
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
			return parsed[validIdx].toParsedPlan(), summary, nil
		}

		latest[0].proposal = *parsed[0]
		latest[1].proposal = *parsed[1]
		agreed := (parsed[0].Agreed && parsed[1].Agreed) || planProposalsConverged(parsed[0].toParsedPlan(), parsed[1].toParsedPlan(), false)
		round.Agreed = agreed
		if agreed {
			round.Summary = fmt.Sprintf("Acord assolit a la ronda %d.", iter)
			summary.Rounds = append(summary.Rounds, round)
			summary.Iterations = len(summary.Rounds)
			summary.Agreed = true
			return reconcilePlanProposals(latest[0].proposal.toParsedPlan(), latest[1].proposal.toParsedPlan()), summary, nil
		}

		if iter < maxPlanConsensusIterations {
			round.Summary = "Encara hi ha diferències; es continua a la següent ronda."
		} else {
			round.Summary = "Màxim de rondes assolit; s'aplica reconciliació final."
		}
		summary.Rounds = append(summary.Rounds, round)
	}

	reconciled := reconcilePlanProposals(latest[0].proposal.toParsedPlan(), latest[1].proposal.toParsedPlan())
	summary.Iterations = len(summary.Rounds)
	summary.Agreed = false
	return reconciled, summary, nil
}
