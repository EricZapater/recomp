package nutrition

import (
	"bytes"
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
	"recomp/backend/internal/storage"
)

const (
	maxPlanFiles    = 5
	maxPlanPDFBytes = 15 * 1024 * 1024 // 15 MiB
)

// UploadedPlanFile represents one raw PDF or image file uploaded for nutritionist plan extraction.
type UploadedPlanFile struct {
	Filename string
	MimeType string
	Data     []byte
}

// ImportedMealTemplate is one meal option extracted by AI from a nutritionist's plan.
type ImportedMealTemplate struct {
	MealType    string  `json:"meal_type"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Kcal        int     `json:"kcal"`
	ProteinG    float64 `json:"protein_g"`
	CarbsG      float64 `json:"carbs_g"`
	FatG        float64 `json:"fat_g"`
}

// ImportedCarbEquivalent is one carb swap extracted by AI from a nutritionist's plan.
type ImportedCarbEquivalent struct {
	Food    string `json:"food"`
	RawG    int    `json:"raw_g"`
	CookedG string `json:"cooked_g"`
	Visual  string `json:"visual"`
}

// ParsedNutritionPlan is the structured output returned by ParseNutritionPlan.
type ParsedNutritionPlan struct {
	KcalTarget        int                      `json:"kcal_target"`
	ProteinGTarget    int                      `json:"protein_g_target"`
	CarbsGTarget      int                      `json:"carbs_g_target"`
	FatGTarget        int                      `json:"fat_g_target"`
	GoalSummary       string                   `json:"goal_summary"`
	NutritionistNotes string                   `json:"nutritionist_notes"`
	MealTemplates     []ImportedMealTemplate   `json:"meal_templates"`
	CarbEquivalents   []ImportedCarbEquivalent `json:"carb_equivalents"`
}

// ParseNutritionPlanResponse wraps the extracted plan with the AI provider and consensus trace.
type ParseNutritionPlanResponse struct {
	Provider       string                `json:"provider"`
	Plan           ParsedNutritionPlan   `json:"plan"`
	Consensus      *PlanConsensusSummary `json:"consensus,omitempty"`
	ConsensusLogID *int64                `json:"consensus_log_id,omitempty"`
}

// ApplyNutritionPlanInput persists a user-reviewed nutritionist plan into templates, carbs, and settings.
type ApplyNutritionPlanInput struct {
	Plan             ParsedNutritionPlan `json:"plan"`
	ReplaceTemplates bool                `json:"replace_templates"`
	ReplaceCarbs     bool                `json:"replace_carbs"`
	UpdateTargets    bool                `json:"update_targets"`
	UpdateNotes      bool                `json:"update_notes"`
}

// ApplyNutritionPlanResult reports what was saved into the user's account.
type ApplyNutritionPlanResult struct {
	TemplatesInserted int  `json:"templates_inserted"`
	CarbsInserted     int  `json:"carbs_inserted"`
	SettingsUpdated   bool `json:"settings_updated"`
}

// ParseNutritionPlan uses multi-AI consensus (Gemini PDF extraction audited by Cloudflare in dual mode,
// or symmetric 1–3 round consensus for images/text) to structure a nutritionist's diet.
func (s *Service) ParseNutritionPlan(
	ctx context.Context,
	userID string,
	rawText string,
	files []UploadedPlanFile,
) (*ParseNutritionPlanResponse, error) {
	if s.aiRouter == nil {
		return nil, gemini.ErrNotConfigured
	}
	startedAt := time.Now()
	cleanText := strings.TrimSpace(rawText)
	if cleanText == "" && len(files) == 0 {
		return nil, fmt.Errorf("cal aportar un PDF, fotos o el text de la pauta nutricional")
	}
	if len(files) > maxPlanFiles {
		return nil, fmt.Errorf("màxim %d fitxers per importació", maxPlanFiles)
	}

	var geminiParts []gemini.Part
	var nonPDFParts []gemini.Part
	if cleanText != "" {
		textPart := gemini.NewTextPart("Text de la pauta del nutricionista:\n" + cleanText)
		geminiParts = append(geminiParts, textPart)
		nonPDFParts = append(nonPDFParts, textPart)
	} else {
		textPart := gemini.NewTextPart("Extreu tota la pauta nutricional dels documents/imatges adjunts.")
		geminiParts = append(geminiParts, textPart)
		nonPDFParts = append(nonPDFParts, textPart)
	}

	hasPDF := false
	var pdfFilenames []string
	var imgCount int
	for _, f := range files {
		if len(f.Data) == 0 {
			continue
		}
		isPDF := strings.EqualFold(strings.TrimSpace(f.MimeType), "application/pdf") ||
			strings.HasSuffix(strings.ToLower(strings.TrimSpace(f.Filename)), ".pdf")
		if isPDF {
			if len(f.Data) > maxPlanPDFBytes {
				return nil, fmt.Errorf("el PDF %s supera el màxim de 15 MB", f.Filename)
			}
			hasPDF = true
			if strings.TrimSpace(f.Filename) != "" {
				pdfFilenames = append(pdfFilenames, strings.TrimSpace(f.Filename))
			}
			geminiParts = append(geminiParts, gemini.NewFilePart("application/pdf", f.Data))
			continue
		}

		jpegBytes, err := storage.ProcessToJPEG1024(bytes.NewReader(f.Data))
		if err != nil {
			return nil, fmt.Errorf("imatge %s no vàlida: %w", f.Filename, err)
		}
		imgCount++
		imgPart := gemini.NewImagePart("image/jpeg", jpegBytes)
		geminiParts = append(geminiParts, imgPart)
		nonPDFParts = append(nonPDFParts, imgPart)
	}

	aiMode := ai.ModeDual
	if s.repo != nil {
		aiMode = ai.NormalizeMode(s.repo.GetUserAIMode(ctx, userID))
	}
	if !hasPDF {
		if _, err := s.aiRouter.ResolveProviders(aiMode); err != nil {
			return nil, err
		}
	}

	promptBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "prompts", "nutrition_plan_importer.txt"))
	if err != nil {
		return nil, fmt.Errorf("error carregant prompt nutrition_plan_importer.txt: %w", err)
	}
	consensusPromptBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "prompts", "nutrition_plan_consensus.txt"))
	if err != nil {
		return nil, fmt.Errorf("error carregant prompt nutrition_plan_consensus.txt: %w", err)
	}
	schemaBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "schemas", "nutrition_plan_consensus_schema.json"))
	if err != nil {
		return nil, fmt.Errorf("error carregant esquema nutrition_plan_consensus_schema.json: %w", err)
	}

	var inputParts []string
	if len(pdfFilenames) > 0 {
		inputParts = append(inputParts, "PDF: "+strings.Join(pdfFilenames, ", "))
	} else if hasPDF {
		inputParts = append(inputParts, "PDF")
	}
	if imgCount > 0 {
		inputParts = append(inputParts, fmt.Sprintf("%d imatge(s)", imgCount))
	}
	if cleanText != "" {
		inputParts = append(inputParts, truncateSummary(cleanText, 100))
	}
	inputSummary := strings.Join(inputParts, " · ")

	plan, consensusSummary, err := s.runPlanConsensus(
		ctx,
		aiMode,
		hasPDF,
		pdfFilenames,
		geminiParts,
		nonPDFParts,
		string(promptBytes),
		string(consensusPromptBytes),
		json.RawMessage(schemaBytes),
	)
	if err != nil {
		log.Printf("nutrition plan consensus failed user_id=%s ai_mode=%s iterations=%d duration_ms=%d err=%v",
			userID, aiMode, consensusSummary.Iterations, time.Since(startedAt).Milliseconds(), err)
		if s.consensusLogs != nil {
			if _, logErr := s.consensusLogs.Record(ctx, ai.ConsensusLogEntry{
				UserID:        userID,
				TaskType:      ai.ConsensusTaskNutritionPlan,
				AIMode:        aiMode,
				Providers:     consensusSummary.Providers,
				Iterations:    consensusSummary.Iterations,
				MaxIterations: consensusSummary.MaxIterations,
				Agreed:        false,
				InputSummary:  inputSummary,
				ResultSummary: truncateSummary("Error: "+err.Error(), 220),
				Rounds:        consensusSummary.Rounds,
				FinalResult:   map[string]any{"error": err.Error()},
				Metadata: map[string]any{
					"has_pdf":       hasPDF,
					"pdf_filenames": pdfFilenames,
					"images_count":  imgCount,
				},
				DurationMS: int(time.Since(startedAt).Milliseconds()),
			}); logErr != nil {
				log.Printf("error registrant log de consens de pauta fallit: %v", logErr)
			}
		}
		return nil, err
	}

	usedProvider := "consensus"
	if len(consensusSummary.Providers) == 1 {
		usedProvider = consensusSummary.Providers[0]
	}

	var consensusLogID *int64
	if s.consensusLogs != nil {
		resultSummary := fmt.Sprintf(
			"%d kcal · %d plantilles · %d equiv.",
			plan.KcalTarget, len(plan.MealTemplates), len(plan.CarbEquivalents),
		)
		logID, logErr := s.consensusLogs.Record(ctx, ai.ConsensusLogEntry{
			UserID:        userID,
			TaskType:      ai.ConsensusTaskNutritionPlan,
			AIMode:        aiMode,
			Providers:     consensusSummary.Providers,
			Iterations:    consensusSummary.Iterations,
			MaxIterations: consensusSummary.MaxIterations,
			Agreed:        consensusSummary.Agreed,
			InputSummary:  inputSummary,
			ResultSummary: resultSummary,
			Rounds:        consensusSummary.Rounds,
			FinalResult:   plan,
			Metadata: map[string]any{
				"has_pdf":       hasPDF,
				"pdf_filenames": pdfFilenames,
				"images_count":  imgCount,
			},
			DurationMS: int(time.Since(startedAt).Milliseconds()),
		})
		if logErr != nil {
			log.Printf("error registrant log de consens de pauta nutricional: %v", logErr)
		} else if logID > 0 {
			consensusLogID = &logID
		}
	}

	return &ParseNutritionPlanResponse{
		Provider:       usedProvider,
		Plan:           plan,
		Consensus:      &consensusSummary,
		ConsensusLogID: consensusLogID,
	}, nil
}

func normalizeParsedPlan(p *ParsedNutritionPlan) {
	if p.KcalTarget < 0 {
		p.KcalTarget = 0
	}
	if p.ProteinGTarget < 0 {
		p.ProteinGTarget = 0
	}
	if p.CarbsGTarget < 0 {
		p.CarbsGTarget = 0
	}
	if p.FatGTarget < 0 {
		p.FatGTarget = 0
	}
	p.GoalSummary = strings.TrimSpace(p.GoalSummary)
	p.NutritionistNotes = strings.TrimSpace(p.NutritionistNotes)

	if p.MealTemplates == nil {
		p.MealTemplates = []ImportedMealTemplate{}
	}
	for i := range p.MealTemplates {
		mt := &p.MealTemplates[i]
		mt.MealType = strings.ToLower(strings.TrimSpace(mt.MealType))
		if !IsValidMealType(mt.MealType) {
			mt.MealType = "other"
		}
		mt.Name = strings.TrimSpace(mt.Name)
		mt.Description = strings.TrimSpace(mt.Description)
		if mt.Kcal < 0 {
			mt.Kcal = 0
		}
		if mt.ProteinG < 0 {
			mt.ProteinG = 0
		}
		if mt.CarbsG < 0 {
			mt.CarbsG = 0
		}
		if mt.FatG < 0 {
			mt.FatG = 0
		}
	}

	if p.CarbEquivalents == nil {
		p.CarbEquivalents = []ImportedCarbEquivalent{}
	}
	for i := range p.CarbEquivalents {
		ce := &p.CarbEquivalents[i]
		ce.Food = strings.TrimSpace(ce.Food)
		ce.CookedG = strings.TrimSpace(ce.CookedG)
		ce.Visual = strings.TrimSpace(ce.Visual)
		if ce.RawG < 0 {
			ce.RawG = 0
		}
	}
}

// ApplyNutritionPlan writes a reviewed ParsedNutritionPlan into the user's templates, carb equivalents, and settings.
func (s *Service) ApplyNutritionPlan(ctx context.Context, userID string, in ApplyNutritionPlanInput) (*ApplyNutritionPlanResult, error) {
	normalizeParsedPlan(&in.Plan)
	res := &ApplyNutritionPlanResult{}

	if in.ReplaceTemplates {
		if err := s.repo.DeleteAllTemplatesForUser(ctx, userID); err != nil {
			return nil, err
		}
	}
	for idx, tpl := range in.Plan.MealTemplates {
		if tpl.Name == "" || tpl.Description == "" {
			continue
		}
		_, err := s.repo.CreateTemplate(ctx, MealTemplate{
			UserID:      userID,
			MealType:    tpl.MealType,
			Name:        tpl.Name,
			Description: tpl.Description,
			Kcal:        tpl.Kcal,
			ProteinG:    tpl.ProteinG,
			CarbsG:      tpl.CarbsG,
			FatG:        tpl.FatG,
			SortOrder:   idx + 1,
			IsActive:    true,
		})
		if err != nil {
			return nil, err
		}
		res.TemplatesInserted++
	}

	if in.ReplaceCarbs {
		if err := s.repo.DeleteAllCarbEquivalentsForUser(ctx, userID); err != nil {
			return nil, err
		}
	}
	for idx, ce := range in.Plan.CarbEquivalents {
		if ce.Food == "" || ce.CookedG == "" {
			continue
		}
		var rawPtr *int
		if ce.RawG > 0 {
			v := ce.RawG
			rawPtr = &v
		}
		var visPtr *string
		if ce.Visual != "" {
			v := ce.Visual
			visPtr = &v
		}
		_, err := s.repo.CreateCarbEquivalent(ctx, CarbEquivalent{
			UserID:    userID,
			Food:      ce.Food,
			RawG:      rawPtr,
			CookedG:   ce.CookedG,
			Visual:    visPtr,
			SortOrder: idx + 1,
		})
		if err != nil {
			return nil, err
		}
		res.CarbsInserted++
	}

	if in.UpdateTargets || in.UpdateNotes {
		updated, err := s.repo.ApplyPlanSettings(
			ctx,
			userID,
			in.UpdateTargets,
			in.Plan.KcalTarget,
			in.Plan.ProteinGTarget,
			in.Plan.CarbsGTarget,
			in.Plan.FatGTarget,
			in.Plan.GoalSummary,
			in.UpdateNotes,
			in.Plan.NutritionistNotes,
		)
		if err != nil {
			return nil, err
		}
		res.SettingsUpdated = updated
	}

	return res, nil
}
