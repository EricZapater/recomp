package nutrition

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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

// ParseNutritionPlanResponse wraps the extracted plan with the AI provider used.
type ParseNutritionPlanResponse struct {
	Provider string              `json:"provider"`
	Plan     ParsedNutritionPlan `json:"plan"`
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

// ParseNutritionPlan uses AI (Gemini for PDFs, fallback mode for images/text) to structure a nutritionist's diet.
func (s *Service) ParseNutritionPlan(
	ctx context.Context,
	userID string,
	rawText string,
	files []UploadedPlanFile,
) (*ParseNutritionPlanResponse, error) {
	if s.aiRouter == nil {
		return nil, gemini.ErrNotConfigured
	}
	cleanText := strings.TrimSpace(rawText)
	if cleanText == "" && len(files) == 0 {
		return nil, fmt.Errorf("cal aportar un PDF, fotos o el text de la pauta nutricional")
	}
	if len(files) > maxPlanFiles {
		return nil, fmt.Errorf("màxim %d fitxers per importació", maxPlanFiles)
	}

	var parts []gemini.Part
	if cleanText != "" {
		parts = append(parts, gemini.NewTextPart("Text de la pauta del nutricionista:\n"+cleanText))
	} else {
		parts = append(parts, gemini.NewTextPart("Extreu tota la pauta nutricional dels documents/imatges adjunts."))
	}

	hasPDF := false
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
			parts = append(parts, gemini.NewFilePart("application/pdf", f.Data))
			continue
		}

		jpegBytes, err := storage.ProcessToJPEG1024(bytes.NewReader(f.Data))
		if err != nil {
			return nil, fmt.Errorf("imatge %s no vàlida: %w", f.Filename, err)
		}
		parts = append(parts, gemini.NewImagePart("image/jpeg", jpegBytes))
	}

	aiMode := ai.ModeFallback
	if hasPDF {
		aiMode = ai.ModeGemini
	}
	if _, err := s.aiRouter.ResolveProviders(aiMode); err != nil {
		if hasPDF {
			return nil, fmt.Errorf("cal configurar GEMINI_API_KEY al servidor per analitzar fitxers PDF")
		}
		return nil, err
	}

	promptBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "prompts", "nutrition_plan_importer.txt"))
	if err != nil {
		return nil, fmt.Errorf("error carregant prompt nutrition_plan_importer.txt: %w", err)
	}
	schemaBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "schemas", "nutrition_plan_import_schema.json"))
	if err != nil {
		return nil, fmt.Errorf("error carregant esquema nutrition_plan_import_schema.json: %w", err)
	}

	outcomes, err := s.aiRouter.RunStructured(ctx, aiMode, "meal", string(promptBytes), parts, json.RawMessage(schemaBytes))
	if err != nil {
		return nil, err
	}

	var parsed ParsedNutritionPlan
	var usedProvider string
	for _, out := range outcomes {
		if out.Error != "" || len(out.RawJSON) == 0 {
			continue
		}
		if uErr := json.Unmarshal(out.RawJSON, &parsed); uErr == nil {
			usedProvider = out.Provider
			break
		}
	}
	if usedProvider == "" {
		return nil, fmt.Errorf("no s'ha pogut interpretar la pauta nutricional")
	}

	normalizeParsedPlan(&parsed)
	return &ParseNutritionPlanResponse{
		Provider: usedProvider,
		Plan:     parsed,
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
