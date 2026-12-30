package nutrition

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/gemini"
	"recomp/backend/internal/storage"
)

// TemplateInput represents create/update payload for a meal template.
type TemplateInput struct {
	MealType    string          `json:"meal_type"`
	Code        *string         `json:"code"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Components  json.RawMessage `json:"components"`
	Kcal        int             `json:"kcal"`
	ProteinG    float64         `json:"protein_g"`
	CarbsG      float64         `json:"carbs_g"`
	FatG        float64         `json:"fat_g"`
	SortOrder   int             `json:"sort_order"`
	IsActive    *bool           `json:"is_active"`
}

// CarbInput represents create/update payload for a carb equivalent.
type CarbInput struct {
	Food      string  `json:"food"`
	RawG      *int    `json:"raw_g"`
	CookedG   string  `json:"cooked_g"`
	Visual    *string `json:"visual"`
	SortOrder int     `json:"sort_order"`
}

// CreateMealInput represents manual or 1-tap template meal logging.
type CreateMealInput struct {
	EatenAt         *string         `json:"eaten_at"`
	MealType        string          `json:"meal_type"`
	TemplateID      *int64          `json:"template_id"`
	UserDescription *string         `json:"user_description"`
	PhotoKey        *string         `json:"photo_key"`
	Kcal            int             `json:"kcal"`
	ProteinG        float64         `json:"protein_g"`
	CarbsG          float64         `json:"carbs_g"`
	FatG            float64         `json:"fat_g"`
	AIRawJSON       json.RawMessage `json:"ai_raw_json"`
	IsVerified      *bool           `json:"is_verified"`
}

// UpdateMealInput updates fields of an existing logged meal.
type UpdateMealInput struct {
	EatenAt         *string  `json:"eaten_at"`
	MealType        *string  `json:"meal_type"`
	UserDescription *string  `json:"user_description"`
	Kcal            *int     `json:"kcal"`
	ProteinG        *float64 `json:"protein_g"`
	CarbsG          *float64 `json:"carbs_g"`
	FatG            *float64 `json:"fat_g"`
	IsVerified      *bool    `json:"is_verified"`
}

// DailyMealsResponse bundles meals and aggregated totals for one day.
type DailyMealsResponse struct {
	Date     string      `json:"date"`
	Timezone string      `json:"timezone"`
	Meals    []Meal      `json:"meals"`
	Totals   MacroTotals `json:"totals"`
}

// Service implements business rules for nutrition tracking.
type Service struct {
	repo          *Repository
	storage       *storage.Storage
	aiRouter      *ai.Router
	usdaClient    *USDAClient
	foodResolver  *FoodResolver
	consensusLogs ai.ConsensusLogRecorder
	assetsDir     string

	analyzeQueue chan int64
	workerMu     sync.Mutex
	inFlight     map[int64]bool
	workerSem    chan struct{}
	workerCtx    context.Context
}

// NewService creates a nutrition Service.
func NewService(repo *Repository, st *storage.Storage) *Service {
	return &Service{repo: repo, storage: st}
}

// ConfigureAI attaches the unified AI Router configuration for meal analysis.
func (s *Service) ConfigureAI(router *ai.Router, assetsDir string) {
	s.aiRouter = router
	s.assetsDir = assetsDir
}

// ConfigureUSDA attaches the USDA FoodData Central API client for Tier-2 macro validation.
func (s *Service) ConfigureUSDA(client *USDAClient) {
	s.usdaClient = client
	s.foodResolver = NewFoodResolver(s.repo, client)
}

func (s *Service) resolver() *FoodResolver {
	if s.foodResolver == nil {
		usda := s.usdaClient
		if usda == nil {
			usda = NewUSDAClient("", "")
		}
		s.foodResolver = NewFoodResolver(s.repo, usda)
	}
	return s.foodResolver
}

// --- Local Foods DB (BEDCA + user-saved foods) ---

func (s *Service) SearchFoods(ctx context.Context, userID, query, sourceFilter string, limit int) ([]Food, error) {
	return s.repo.SearchFoods(ctx, userID, query, sourceFilter, limit)
}

func (s *Service) CreateFood(ctx context.Context, userID string, in CreateFoodInput) (*Food, error) {
	nameES := strings.TrimSpace(in.NameES)
	if nameES == "" {
		return nil, fmt.Errorf("el nom de l'aliment és obligatori")
	}
	if in.KcalPer100g < 0 || in.ProteinPer100 < 0 || in.CarbsPer100 < 0 || in.FatPer100 < 0 {
		return nil, fmt.Errorf("els macros per 100g no poden ser negatius")
	}
	src := strings.ToLower(strings.TrimSpace(in.Source))
	if src == "" {
		src = FoodSourceManual
	}
	if !IsValidUserFoodSource(src) {
		return nil, fmt.Errorf("origen d'aliment no vàlid (usa usda, ai_inferred o manual)")
	}

	created, err := s.repo.CreateUserFood(ctx, userID, Food{
		Source:        src,
		USDAFdcID:     in.USDAFdcID,
		NameES:        nameES,
		NameEN:        strings.TrimSpace(in.NameEN),
		EdiblePortion: 1.0,
		KcalPer100g:   in.KcalPer100g,
		ProteinPer100: in.ProteinPer100,
		CarbsPer100:   in.CarbsPer100,
		FatPer100:     in.FatPer100,
		FiberPer100:   in.FiberPer100,
		SugarPer100:   in.SugarPer100,
		SatFatPer100:  in.SatFatPer100,
	})
	if err != nil {
		return nil, err
	}

	// If saved from a meal suggestion prompt, link the meal item and recalculate totals deterministically.
	if in.MealID != nil && in.ItemIndex != nil && *in.ItemIndex >= 0 {
		if meal, mErr := s.repo.GetMeal(ctx, userID, *in.MealID); mErr == nil && meal != nil && len(meal.AIRawJSON) > 0 {
			var rawMap map[string]any
			if json.Unmarshal(meal.AIRawJSON, &rawMap) == nil {
				var trace struct {
					Analysis MealAnalysisResult `json:"analysis"`
				}
				if json.Unmarshal(meal.AIRawJSON, &trace) == nil && *in.ItemIndex < len(trace.Analysis.Items) {
					it := &trace.Analysis.Items[*in.ItemIndex]
					factor := float64(it.EstimatedGrams) / 100.0
					it.Kcal = int(math.Round(created.KcalPer100g * factor))
					it.ProteinG = round1(created.ProteinPer100 * factor)
					it.CarbsG = round1(created.CarbsPer100 * factor)
					it.FatG = round1(created.FatPer100 * factor)
					it.Source = created.Source
					it.FromLocalDB = true
					it.SuggestAddToDB = false
					idCopy := created.ID
					it.FoodID = &idCopy
					it.MatchedName = created.NameES
					it.Per100g = &MacroPer100g{
						Kcal:     round1(created.KcalPer100g),
						ProteinG: round1(created.ProteinPer100),
						CarbsG:   round1(created.CarbsPer100),
						FatG:     round1(created.FatPer100),
					}
					var totals MacroTotals
					for _, row := range trace.Analysis.Items {
						totals.Kcal += row.Kcal
						totals.ProteinG += row.ProteinG
						totals.CarbsG += row.CarbsG
						totals.FatG += row.FatG
					}
					totals.ProteinG = round1(totals.ProteinG)
					totals.CarbsG = round1(totals.CarbsG)
					totals.FatG = round1(totals.FatG)
					trace.Analysis.Totals = totals
					rawMap["analysis"] = trace.Analysis
					if updatedRaw, jErr := json.Marshal(rawMap); jErr == nil {
						_ = s.repo.UpdateMealRawAndMacros(ctx, userID, meal.ID, totals.Kcal, totals.ProteinG, totals.CarbsG, totals.FatG, updatedRaw)
					}
				}
			}
		}
	}

	return created, nil
}

func (s *Service) DeleteFood(ctx context.Context, userID string, id int64) error {
	return s.repo.DeleteUserFood(ctx, userID, id)
}

func (s *Service) DismissMealFoodSuggestion(ctx context.Context, userID string, mealID int64, itemIndex int) error {
	meal, err := s.repo.GetMeal(ctx, userID, mealID)
	if err != nil {
		return err
	}
	if len(meal.AIRawJSON) == 0 || itemIndex < 0 {
		return nil
	}
	var rawMap map[string]any
	if err := json.Unmarshal(meal.AIRawJSON, &rawMap); err != nil {
		return nil
	}
	var trace struct {
		Analysis MealAnalysisResult `json:"analysis"`
	}
	if err := json.Unmarshal(meal.AIRawJSON, &trace); err != nil || itemIndex >= len(trace.Analysis.Items) {
		return nil
	}
	trace.Analysis.Items[itemIndex].SuggestAddToDB = false
	rawMap["analysis"] = trace.Analysis
	updatedRaw, err := json.Marshal(rawMap)
	if err != nil {
		return err
	}
	return s.repo.UpdateMealRawAndMacros(ctx, userID, meal.ID, meal.Kcal, meal.ProteinG, meal.CarbsG, meal.FatG, updatedRaw)
}

// ConfigureConsensusLogs attaches persistent per-user AI consensus logging.
func (s *Service) ConfigureConsensusLogs(store ai.ConsensusLogRecorder) {
	s.consensusLogs = store
}

func truncateSummary(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "..."
}

func validateMacros(kcal int, p, c, f float64) error {
	if kcal < 0 || p < 0 || c < 0 || f < 0 {
		return fmt.Errorf("les calories i macros no poden ser negatius")
	}
	return nil
}

// --- Templates ---

func (s *Service) ListTemplates(ctx context.Context, userID, mealType string, includeInactive bool) ([]MealTemplate, error) {
	if mealType != "" && mealType != "all" && !IsValidMealType(mealType) {
		return nil, fmt.Errorf("tipus d'àpat no vàlid")
	}
	return s.repo.ListTemplates(ctx, userID, mealType, includeInactive)
}

func (s *Service) CreateTemplate(ctx context.Context, userID string, in TemplateInput) (*MealTemplate, error) {
	if !IsValidMealType(in.MealType) {
		return nil, fmt.Errorf("tipus d'àpat no vàlid")
	}
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Description) == "" {
		return nil, fmt.Errorf("el nom i la descripció són obligatoris")
	}
	if err := validateMacros(in.Kcal, in.ProteinG, in.CarbsG, in.FatG); err != nil {
		return nil, err
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	return s.repo.CreateTemplate(ctx, MealTemplate{
		UserID:      userID,
		MealType:    in.MealType,
		Code:        in.Code,
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		Components:  in.Components,
		Kcal:        in.Kcal,
		ProteinG:    in.ProteinG,
		CarbsG:      in.CarbsG,
		FatG:        in.FatG,
		SortOrder:   in.SortOrder,
		IsActive:    isActive,
	})
}

func (s *Service) UpdateTemplate(ctx context.Context, userID string, id int64, in TemplateInput) (*MealTemplate, error) {
	if !IsValidMealType(in.MealType) {
		return nil, fmt.Errorf("tipus d'àpat no vàlid")
	}
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Description) == "" {
		return nil, fmt.Errorf("el nom i la descripció són obligatoris")
	}
	if err := validateMacros(in.Kcal, in.ProteinG, in.CarbsG, in.FatG); err != nil {
		return nil, err
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	return s.repo.UpdateTemplate(ctx, MealTemplate{
		ID:          id,
		UserID:      userID,
		MealType:    in.MealType,
		Code:        in.Code,
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		Components:  in.Components,
		Kcal:        in.Kcal,
		ProteinG:    in.ProteinG,
		CarbsG:      in.CarbsG,
		FatG:        in.FatG,
		SortOrder:   in.SortOrder,
		IsActive:    isActive,
	})
}

func (s *Service) DeleteTemplate(ctx context.Context, userID string, id int64) error {
	return s.repo.DeleteTemplate(ctx, userID, id)
}

// --- Carb Equivalents ---

func (s *Service) ListCarbEquivalents(ctx context.Context, userID string) ([]CarbEquivalent, error) {
	return s.repo.ListCarbEquivalents(ctx, userID)
}

func (s *Service) CreateCarbEquivalent(ctx context.Context, userID string, in CarbInput) (*CarbEquivalent, error) {
	if strings.TrimSpace(in.Food) == "" || strings.TrimSpace(in.CookedG) == "" {
		return nil, fmt.Errorf("l'aliment i el pes cuit són obligatoris")
	}
	if in.RawG != nil && *in.RawG < 0 {
		return nil, fmt.Errorf("el pes en cru no pot ser negatiu")
	}
	return s.repo.CreateCarbEquivalent(ctx, CarbEquivalent{
		UserID:    userID,
		Food:      strings.TrimSpace(in.Food),
		RawG:      in.RawG,
		CookedG:   strings.TrimSpace(in.CookedG),
		Visual:    in.Visual,
		SortOrder: in.SortOrder,
	})
}

func (s *Service) UpdateCarbEquivalent(ctx context.Context, userID string, id int64, in CarbInput) (*CarbEquivalent, error) {
	if strings.TrimSpace(in.Food) == "" || strings.TrimSpace(in.CookedG) == "" {
		return nil, fmt.Errorf("l'aliment i el pes cuit són obligatoris")
	}
	if in.RawG != nil && *in.RawG < 0 {
		return nil, fmt.Errorf("el pes en cru no pot ser negatiu")
	}
	return s.repo.UpdateCarbEquivalent(ctx, CarbEquivalent{
		ID:        id,
		UserID:    userID,
		Food:      strings.TrimSpace(in.Food),
		RawG:      in.RawG,
		CookedG:   strings.TrimSpace(in.CookedG),
		Visual:    in.Visual,
		SortOrder: in.SortOrder,
	})
}

func (s *Service) DeleteCarbEquivalent(ctx context.Context, userID string, id int64) error {
	return s.repo.DeleteCarbEquivalent(ctx, userID, id)
}

// --- Meals ---

// ComputeTotals sums macros for a slice of meals rounded to 1 decimal place.
func ComputeTotals(meals []Meal) MacroTotals {
	var t MacroTotals
	for _, m := range meals {
		t.Kcal += m.Kcal
		t.ProteinG += m.ProteinG
		t.CarbsG += m.CarbsG
		t.FatG += m.FatG
	}
	t.ProteinG = math.Round(t.ProteinG*10) / 10
	t.CarbsG = math.Round(t.CarbsG*10) / 10
	t.FatG = math.Round(t.FatG*10) / 10
	return t
}

// AttachPresignedPhotoURLs populates photo_url for any meal that has a photo_key.
func (s *Service) AttachPresignedPhotoURLs(ctx context.Context, meals []Meal) {
	if s.storage == nil {
		return
	}
	for i := range meals {
		if meals[i].PhotoKey != nil && *meals[i].PhotoKey != "" {
			if u, err := s.storage.PresignGet(ctx, *meals[i].PhotoKey, 30*time.Minute); err == nil {
				meals[i].PhotoURL = &u
			}
		}
	}
}

func (s *Service) ListMealsByDate(ctx context.Context, userID, dateStr string) (*DailyMealsResponse, error) {
	tz := s.repo.GetUserTimezone(ctx, userID)
	loc := LoadUserLocation(tz)
	normDate, start, end, err := DayBounds(dateStr, loc)
	if err != nil {
		return nil, err
	}

	meals, err := s.repo.ListMealsByRange(ctx, userID, start, end)
	if err != nil {
		return nil, err
	}
	s.AttachPresignedPhotoURLs(ctx, meals)

	return &DailyMealsResponse{
		Date:     normDate,
		Timezone: tz,
		Meals:    meals,
		Totals:   ComputeTotals(meals),
	}, nil
}

func (s *Service) ListRecentMeals(ctx context.Context, userID string, days, limit int) ([]RecentMeal, error) {
	if days <= 0 || days > 90 {
		days = 15
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	since := time.Now().AddDate(0, 0, -days)
	return s.repo.ListRecentMeals(ctx, userID, since, limit)
}

func (s *Service) CreateMeal(ctx context.Context, userID string, in CreateMealInput) (*Meal, error) {
	tz := s.repo.GetUserTimezone(ctx, userID)
	loc := LoadUserLocation(tz)

	eatenAt := time.Now().In(loc)
	if in.EatenAt != nil && strings.TrimSpace(*in.EatenAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*in.EatenAt))
		if err != nil {
			return nil, fmt.Errorf("format d'eaten_at invàlid (esperat RFC3339)")
		}
		eatenAt = parsed
	}

	mealType := strings.TrimSpace(in.MealType)
	var descPtr *string
	if in.UserDescription != nil && strings.TrimSpace(*in.UserDescription) != "" {
		d := strings.TrimSpace(*in.UserDescription)
		descPtr = &d
	}

	kcal := in.Kcal
	protein := in.ProteinG
	carbs := in.CarbsG
	fat := in.FatG
	isVerified := true
	if in.IsVerified != nil {
		isVerified = *in.IsVerified
	}

	if in.TemplateID != nil {
		tpl, err := s.repo.GetTemplate(ctx, userID, *in.TemplateID)
		if err != nil {
			return nil, err
		}
		if mealType == "" {
			mealType = tpl.MealType
		}
		if kcal == 0 && descPtr == nil {
			desc := tpl.Name + " — " + tpl.Description
			descPtr = &desc
			kcal = tpl.Kcal
			protein = tpl.ProteinG
			carbs = tpl.CarbsG
			fat = tpl.FatG
			isVerified = true
		}
	}

	if mealType == "" {
		mealType = SuggestMealType(eatenAt.In(loc))
	}
	if !IsValidMealType(mealType) {
		return nil, fmt.Errorf("tipus d'àpat no vàlid")
	}
	if err := validateMacros(kcal, protein, carbs, fat); err != nil {
		return nil, err
	}

	var photoKeyPtr *string
	if in.PhotoKey != nil && strings.TrimSpace(*in.PhotoKey) != "" {
		pk := strings.TrimSpace(*in.PhotoKey)
		expectedPrefix := "users/" + userID + "/meals/"
		if strings.Contains(pk, "..") || !strings.HasPrefix(pk, expectedPrefix) {
			return nil, fmt.Errorf("clau de foto no vàlida")
		}
		photoKeyPtr = &pk
	}

	created, err := s.repo.CreateMeal(ctx, Meal{
		UserID:          userID,
		EatenAt:         eatenAt,
		MealType:        mealType,
		TemplateID:      in.TemplateID,
		UserDescription: descPtr,
		PhotoKey:        photoKeyPtr,
		Kcal:            kcal,
		ProteinG:        protein,
		CarbsG:          carbs,
		FatG:            fat,
		AIRawJSON:       in.AIRawJSON,
		IsVerified:      isVerified,
	})
	if err != nil {
		return nil, err
	}
	if created.PhotoKey != nil && *created.PhotoKey != "" && s.storage != nil {
		if u, err := s.storage.PresignGet(ctx, *created.PhotoKey, 30*time.Minute); err == nil {
			created.PhotoURL = &u
		}
	}
	return created, nil
}

// QuickLogMeal saves a meal immediately (with optional photo) in 'pending' analysis status
// so AI consensus and USDA validation can execute asynchronously in the background.
func (s *Service) QuickLogMeal(ctx context.Context, userID, description, mealType, eatenAtStr string, imageReader io.Reader) (*Meal, error) {
	cleanDesc := strings.TrimSpace(description)
	if imageReader == nil && cleanDesc == "" {
		return nil, fmt.Errorf("cal aportar una imatge o una descripció de l'àpat")
	}

	tz := s.repo.GetUserTimezone(ctx, userID)
	loc := LoadUserLocation(tz)

	eatenAt := time.Now().In(loc)
	if strings.TrimSpace(eatenAtStr) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(eatenAtStr))
		if err != nil {
			return nil, fmt.Errorf("format d'eaten_at invàlid (esperat RFC3339)")
		}
		eatenAt = parsed
	}

	mt := strings.TrimSpace(mealType)
	if mt == "" {
		mt = SuggestMealType(eatenAt.In(loc))
	}
	if !IsValidMealType(mt) {
		return nil, fmt.Errorf("tipus d'àpat no vàlid")
	}

	var photoKeyPtr *string
	if imageReader != nil {
		jpegBytes, err := storage.ProcessToJPEG1024(imageReader)
		if err != nil {
			return nil, err
		}
		if s.storage != nil {
			key := fmt.Sprintf("users/%s/meals/%s.jpg", userID, uuid.New().String())
			if err := s.storage.PutBytes(ctx, key, jpegBytes, "image/jpeg"); err != nil {
				return nil, err
			}
			photoKeyPtr = &key
		}
	}

	if cleanDesc == "" {
		cleanDesc = PendingPhotoPlaceholder
	}
	descPtr := &cleanDesc

	created, err := s.repo.CreateMeal(ctx, Meal{
		UserID:          userID,
		EatenAt:         eatenAt,
		MealType:        mt,
		UserDescription: descPtr,
		PhotoKey:        photoKeyPtr,
		Kcal:            0,
		ProteinG:        0,
		CarbsG:          0,
		FatG:            0,
		IsVerified:      false,
		AnalysisStatus:  MealAnalysisPending,
	})
	if err != nil {
		return nil, err
	}
	if created.PhotoKey != nil && *created.PhotoKey != "" && s.storage != nil {
		if u, err := s.storage.PresignGet(ctx, *created.PhotoKey, 30*time.Minute); err == nil {
			created.PhotoURL = &u
		}
	}
	return created, nil
}

// TriggerMealAnalysis marks an existing meal pending for retry and queues it for background analysis.
func (s *Service) TriggerMealAnalysis(ctx context.Context, userID string, mealID int64) (*Meal, error) {
	meal, err := s.repo.GetMeal(ctx, userID, mealID)
	if err != nil {
		return nil, err
	}
	hasPhoto := meal.PhotoKey != nil && strings.TrimSpace(*meal.PhotoKey) != ""
	hasDesc := meal.UserDescription != nil && strings.TrimSpace(*meal.UserDescription) != ""
	if !hasPhoto && !hasDesc {
		return nil, fmt.Errorf("aquest àpat no té foto ni descripció per analitzar")
	}

	updated, err := s.repo.MarkMealPendingForRetry(ctx, userID, mealID)
	if err != nil {
		return nil, err
	}
	s.enqueueMealAnalysis(updated.ID)

	if updated.PhotoKey != nil && *updated.PhotoKey != "" && s.storage != nil {
		if u, err := s.storage.PresignGet(ctx, *updated.PhotoKey, 30*time.Minute); err == nil {
			updated.PhotoURL = &u
		}
	}
	return updated, nil
}

// runMealAnalysisPipeline executes multi-AI composition consensus, USDA validation, and persistent consensus logging.
// It returns the response, the recorded consensus log ID (even on failure when recorded), and any error.
func (s *Service) runMealAnalysisPipeline(
	ctx context.Context,
	userID, description, mealType string,
	jpegBytes []byte,
	photoKeyPtr *string,
	photoURLPtr *string,
) (*AnalyzeMealResponse, *int64, error) {
	if s.aiRouter == nil {
		return nil, nil, gemini.ErrNotConfigured
	}
	startedAt := time.Now()
	aiMode := ai.NormalizeMode(s.repo.GetUserAIMode(ctx, userID))
	if _, err := s.aiRouter.ResolveProviders(aiMode); err != nil {
		return nil, nil, err
	}
	cleanDesc := strings.TrimSpace(description)
	if len(jpegBytes) == 0 && cleanDesc == "" {
		return nil, nil, fmt.Errorf("cal aportar una imatge o una descripció de l'àpat")
	}

	var parts []gemini.Part
	if cleanDesc != "" {
		parts = append(parts, gemini.NewTextPart("Descripció de l'usuari: "+cleanDesc))
	} else {
		parts = append(parts, gemini.NewTextPart("Analitza la imatge adjunta d'aquest àpat."))
	}
	if len(jpegBytes) > 0 {
		parts = append(parts, gemini.NewImagePart("image/jpeg", jpegBytes))
	}

	compositionPromptBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "prompts", "meal_composition.txt"))
	if err != nil {
		return nil, nil, fmt.Errorf("error carregant prompt meal_composition.txt: %w", err)
	}
	consensusPromptBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "prompts", "meal_consensus.txt"))
	if err != nil {
		return nil, nil, fmt.Errorf("error carregant prompt meal_consensus.txt: %w", err)
	}
	schemaBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "schemas", "meal_composition_schema.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("error carregant esquema meal_composition_schema.json: %w", err)
	}

	var inputSummary string
	switch {
	case len(jpegBytes) > 0 && cleanDesc != "":
		inputSummary = truncateSummary(fmt.Sprintf("Foto + \"%s\"", cleanDesc), 160)
	case len(jpegBytes) > 0:
		inputSummary = "Foto de l'àpat"
	default:
		inputSummary = truncateSummary(fmt.Sprintf("\"%s\"", cleanDesc), 160)
	}

	agreed, consensusSummary, err := s.runMealConsensus(
		ctx,
		aiMode,
		parts,
		string(compositionPromptBytes),
		string(consensusPromptBytes),
		json.RawMessage(schemaBytes),
	)
	if err != nil {
		log.Printf("meal consensus failed user_id=%s ai_mode=%s iterations=%d duration_ms=%d err=%v",
			userID, aiMode, consensusSummary.Iterations, time.Since(startedAt).Milliseconds(), err)
		var failedLogID *int64
		if s.consensusLogs != nil {
			logCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if logID, logErr := s.consensusLogs.Record(logCtx, ai.ConsensusLogEntry{
				UserID:        userID,
				TaskType:      ai.ConsensusTaskMeal,
				AIMode:        aiMode,
				Providers:     consensusSummary.Providers,
				Iterations:    consensusSummary.Iterations,
				MaxIterations: consensusSummary.MaxIterations,
				Agreed:        false,
				InputSummary:  inputSummary,
				ResultSummary: truncateSummary("Error: "+err.Error(), 220),
				Rounds:        consensusSummary.Rounds,
				FinalResult:   map[string]any{"error": err.Error()},
				DurationMS:    int(time.Since(startedAt).Milliseconds()),
			}); logErr != nil {
				log.Printf("error registrant log de consens fallit d'àpat: %v", logErr)
			} else if logID > 0 {
				failedLogID = &logID
			}
		}
		return nil, failedLogID, err
	}

	validatedItems, totals, usdaSummary := s.resolver().ResolveItems(ctx, userID, agreed.Items)

	finalAnalysis := MealAnalysisResult{
		MealSummary: agreed.MealSummary,
		Items:       validatedItems,
		Totals:      totals,
		Confidence:  agreed.Confidence,
		Notes:       agreed.Notes,
	}

	trace := struct {
		Analysis       MealAnalysisResult    `json:"analysis"`
		Consensus      MealConsensusSummary  `json:"consensus"`
		USDAValidation USDAValidationSummary `json:"usda_validation"`
	}{
		Analysis:       finalAnalysis,
		Consensus:      consensusSummary,
		USDAValidation: usdaSummary,
	}
	rawJSONBytes, err := json.Marshal(trace)
	if err != nil {
		return nil, nil, fmt.Errorf("error serialitzant traça d'anàlisi nutricional: %w", err)
	}

	providerLabel := "consensus"
	if len(consensusSummary.Providers) == 1 {
		providerLabel = consensusSummary.Providers[0]
	}
	if usdaSummary.BEDCAItems > 0 || usdaSummary.LocalCustomItems > 0 {
		providerLabel += "+bedca"
	} else if usdaSummary.USDAItems > 0 {
		providerLabel += "+usda"
	}

	suggestedType := strings.TrimSpace(mealType)
	if !IsValidMealType(suggestedType) {
		tz := s.repo.GetUserTimezone(ctx, userID)
		loc := LoadUserLocation(tz)
		suggestedType = SuggestMealType(time.Now().In(loc))
	}

	var consensusLogID *int64
	if s.consensusLogs != nil {
		resultSummary := fmt.Sprintf(
			"%d kcal · %.1fP · %.1fC · %.1fG (BEDCA %d · Propi %d · USDA %d · Inferit %d)",
			totals.Kcal, totals.ProteinG, totals.CarbsG, totals.FatG,
			usdaSummary.BEDCAItems, usdaSummary.LocalCustomItems, usdaSummary.USDAItems, usdaSummary.AIInferredItems,
		)
		logCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		logID, logErr := s.consensusLogs.Record(logCtx, ai.ConsensusLogEntry{
			UserID:        userID,
			TaskType:      ai.ConsensusTaskMeal,
			AIMode:        aiMode,
			Providers:     consensusSummary.Providers,
			Iterations:    consensusSummary.Iterations,
			MaxIterations: consensusSummary.MaxIterations,
			Agreed:        consensusSummary.Agreed,
			InputSummary:  inputSummary,
			ResultSummary: resultSummary,
			Rounds:        consensusSummary.Rounds,
			FinalResult:   finalAnalysis,
			Metadata: map[string]any{
				"usda_validation":     usdaSummary,
				"suggested_meal_type": suggestedType,
			},
			DurationMS: int(time.Since(startedAt).Milliseconds()),
		})
		if logErr != nil {
			log.Printf("error registrant log de consens d'àpat: %v", logErr)
		} else if logID > 0 {
			consensusLogID = &logID
		}
	}

	return &AnalyzeMealResponse{
		SuggestedMealType: suggestedType,
		PhotoKey:          photoKeyPtr,
		PhotoURL:          photoURLPtr,
		AIMode:            aiMode,
		Provider:          providerLabel,
		Analysis:          finalAnalysis,
		RawJSON:           json.RawMessage(rawJSONBytes),
		Consensus:         &consensusSummary,
		USDAValidation:    &usdaSummary,
		ConsensusLogID:    consensusLogID,
	}, consensusLogID, nil
}

// AnalyzeMeal processes an optional food photo and/or text description synchronously via configured AI providers.
func (s *Service) AnalyzeMeal(ctx context.Context, userID, description, mealType string, imageReader io.Reader) (*AnalyzeMealResponse, error) {
	if s.aiRouter == nil {
		return nil, gemini.ErrNotConfigured
	}
	cleanDesc := strings.TrimSpace(description)
	if imageReader == nil && cleanDesc == "" {
		return nil, fmt.Errorf("cal aportar una imatge o una descripció de l'àpat")
	}

	var jpegBytes []byte
	var photoKeyPtr *string
	var photoURLPtr *string

	if imageReader != nil {
		var err error
		jpegBytes, err = storage.ProcessToJPEG1024(imageReader)
		if err != nil {
			return nil, err
		}
		if s.storage != nil {
			key := fmt.Sprintf("users/%s/meals/%s.jpg", userID, uuid.New().String())
			if err := s.storage.PutBytes(ctx, key, jpegBytes, "image/jpeg"); err != nil {
				return nil, err
			}
			photoKeyPtr = &key
			if u, err := s.storage.PresignGet(ctx, key, 30*time.Minute); err == nil {
				photoURLPtr = &u
			}
		}
	}

	res, _, err := s.runMealAnalysisPipeline(ctx, userID, cleanDesc, mealType, jpegBytes, photoKeyPtr, photoURLPtr)
	return res, err
}

func (s *Service) UpdateMeal(ctx context.Context, userID string, id int64, in UpdateMealInput) (*Meal, error) {
	existing, err := s.repo.GetMeal(ctx, userID, id)
	if err != nil {
		return nil, err
	}

	if in.EatenAt != nil && strings.TrimSpace(*in.EatenAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*in.EatenAt))
		if err != nil {
			return nil, fmt.Errorf("format d'eaten_at invàlid (esperat RFC3339)")
		}
		existing.EatenAt = parsed
	}
	if in.MealType != nil {
		mt := strings.TrimSpace(*in.MealType)
		if !IsValidMealType(mt) {
			return nil, fmt.Errorf("tipus d'àpat no vàlid")
		}
		existing.MealType = mt
	}
	if in.UserDescription != nil {
		d := strings.TrimSpace(*in.UserDescription)
		if d == "" {
			existing.UserDescription = nil
		} else {
			existing.UserDescription = &d
		}
	}
	if in.Kcal != nil {
		existing.Kcal = *in.Kcal
	}
	if in.ProteinG != nil {
		existing.ProteinG = *in.ProteinG
	}
	if in.CarbsG != nil {
		existing.CarbsG = *in.CarbsG
	}
	if in.FatG != nil {
		existing.FatG = *in.FatG
	}
	if in.IsVerified != nil {
		existing.IsVerified = *in.IsVerified
	}

	if err := validateMacros(existing.Kcal, existing.ProteinG, existing.CarbsG, existing.FatG); err != nil {
		return nil, err
	}
	existing.AnalysisStatus = MealAnalysisCompleted
	existing.AnalysisError = nil

	updated, err := s.repo.UpdateMeal(ctx, *existing)
	if err != nil {
		return nil, err
	}
	if updated.PhotoKey != nil && *updated.PhotoKey != "" && s.storage != nil {
		if u, err := s.storage.PresignGet(ctx, *updated.PhotoKey, 30*time.Minute); err == nil {
			updated.PhotoURL = &u
		}
	}
	return updated, nil
}

func (s *Service) DeleteMeal(ctx context.Context, userID string, id int64) error {
	photoKey, err := s.repo.DeleteMeal(ctx, userID, id)
	if err != nil {
		return err
	}
	if photoKey != "" && s.storage != nil {
		_ = s.storage.Delete(ctx, photoKey)
	}
	return nil
}
