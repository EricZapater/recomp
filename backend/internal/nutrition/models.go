package nutrition

import (
	"encoding/json"
	"time"
)

// MealTemplate mirrors a user-editable meal template row.
type MealTemplate struct {
	ID          int64           `json:"id"`
	UserID      string          `json:"user_id"`
	MealType    string          `json:"meal_type"`
	Code        *string         `json:"code"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Components  json.RawMessage `json:"components,omitempty"`
	Kcal        int             `json:"kcal"`
	ProteinG    float64         `json:"protein_g"`
	CarbsG      float64         `json:"carbs_g"`
	FatG        float64         `json:"fat_g"`
	SortOrder   int             `json:"sort_order"`
	IsActive    bool            `json:"is_active"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// CarbEquivalent mirrors a cooked-weight carbohydrate reference entry.
type CarbEquivalent struct {
	ID        int64     `json:"id"`
	UserID    string    `json:"user_id"`
	Food      string    `json:"food"`
	RawG      *int      `json:"raw_g"`
	CookedG   string    `json:"cooked_g"`
	Visual    *string   `json:"visual"`
	SortOrder int       `json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
}

const (
	MealAnalysisPending     = "pending"
	MealAnalysisProcessing  = "processing"
	MealAnalysisCompleted   = "completed"
	MealAnalysisFailed      = "failed"
	PendingPhotoPlaceholder = "Foto pendent d'anàlisi"
)

// Meal mirrors a logged meal record with optional presigned photo URL.
type Meal struct {
	ID               int64           `json:"id"`
	UserID           string          `json:"user_id"`
	EatenAt          time.Time       `json:"eaten_at"`
	MealType         string          `json:"meal_type"`
	TemplateID       *int64          `json:"template_id"`
	UserDescription  *string         `json:"user_description"`
	PhotoKey         *string         `json:"photo_key,omitempty"`
	PhotoURL         *string         `json:"photo_url,omitempty"`
	Kcal             int             `json:"kcal"`
	ProteinG         float64         `json:"protein_g"`
	CarbsG           float64         `json:"carbs_g"`
	FatG             float64         `json:"fat_g"`
	AIRawJSON        json.RawMessage `json:"ai_raw_json,omitempty"`
	IsVerified       bool               `json:"is_verified"`
	AnalysisStatus   string             `json:"analysis_status"`
	AnalysisError    *string            `json:"analysis_error,omitempty"`
	AnalysisAttempts int                `json:"analysis_attempts"`
	AnalysisLogID    *int64             `json:"analysis_log_id,omitempty"`
	AnalysisItems    []MealAnalysisItem `json:"analysis_items,omitempty"`
	CreatedAt        time.Time          `json:"created_at"`
	UpdatedAt        time.Time          `json:"updated_at"`
}

// MealAnalysisItem describes one food item in the final analyzed meal.
type MealAnalysisItem struct {
	Name            string        `json:"name"`
	BEDCAQuery      string        `json:"bedca_query,omitempty"`
	USDAQuery       string        `json:"usda_query,omitempty"`
	EstimatedGrams  int           `json:"estimated_grams"`
	Kcal            int           `json:"kcal"`
	ProteinG        float64       `json:"protein_g"`
	CarbsG          float64       `json:"carbs_g"`
	FatG            float64       `json:"fat_g"`
	Source          string        `json:"source,omitempty"` // "bedca" | "usda" | "ai_inferred" | "manual"
	FromLocalDB     bool          `json:"from_local_db,omitempty"`
	SuggestAddToDB  bool          `json:"suggest_add_to_db,omitempty"`
	FoodID          *int64        `json:"food_id,omitempty"`
	BEDCAID         *int          `json:"bedca_id,omitempty"`
	MatchedName     string        `json:"matched_name,omitempty"`
	Per100g         *MacroPer100g `json:"per_100g,omitempty"`
	USDAFdcID       int           `json:"usda_fdc_id,omitempty"`
	USDADescription string        `json:"usda_description,omitempty"`
	USDADataType    string        `json:"usda_data_type,omitempty"`
}

// MealCompositionItem represents one ingredient proposed by an AI during composition/consensus rounds.
type MealCompositionItem struct {
	Name           string  `json:"name"`
	BEDCAQuery     string  `json:"bedca_query,omitempty"`
	USDAQuery      string  `json:"usda_query"`
	EstimatedGrams int     `json:"estimated_grams"`
	Kcal           int     `json:"kcal"`
	ProteinG       float64 `json:"protein_g"`
	CarbsG         float64 `json:"carbs_g"`
	FatG           float64 `json:"fat_g"`
}

// MealCompositionProposal mirrors schemas/meal_composition_schema.json.
type MealCompositionProposal struct {
	MealSummary      string                `json:"meal_summary"`
	Items            []MealCompositionItem `json:"items"`
	Confidence       string                `json:"confidence"`
	Notes            string                `json:"notes"`
	Agreed           bool                  `json:"agreed"`
	ConsensusComment string                `json:"consensus_comment"`
}

// MealProviderProposal captures one AI provider's output within a consensus round.
type MealProviderProposal struct {
	Provider         string                `json:"provider"`
	Label            string                `json:"label"`
	Model            string                `json:"model,omitempty"`
	MealSummary      string                `json:"meal_summary,omitempty"`
	Items            []MealCompositionItem `json:"items,omitempty"`
	Agreed           bool                  `json:"agreed"`
	ConsensusComment string                `json:"consensus_comment,omitempty"`
	Error            string                `json:"error,omitempty"`
}

// MealConsensusRound captures all provider proposals for one iteration of the debate loop.
type MealConsensusRound struct {
	Iteration int                    `json:"iteration"`
	Proposals []MealProviderProposal `json:"proposals"`
	Agreed    bool                   `json:"agreed"`
	Summary   string                 `json:"summary,omitempty"`
}

// MealConsensusSummary summarizes the multi-AI negotiation process.
type MealConsensusSummary struct {
	Iterations    int                  `json:"iterations"`
	MaxIterations int                  `json:"max_iterations"`
	Agreed        bool                 `json:"agreed"`
	Providers     []string             `json:"providers"`
	Rounds        []MealConsensusRound `json:"rounds"`
}

// USDAValidationSummary reports macro resolution breakdown across local DB (BEDCA + user foods), USDA API, and AI inferred.
type USDAValidationSummary struct {
	ValidatedItems   int    `json:"validated_items"`
	FallbackItems    int    `json:"fallback_items"`
	TotalItems       int    `json:"total_items"`
	BEDCAItems       int    `json:"bedca_items,omitempty"`
	LocalCustomItems int    `json:"local_custom_items,omitempty"`
	USDAItems        int    `json:"usda_items,omitempty"`
	AIInferredItems  int    `json:"ai_inferred_items,omitempty"`
	UsingDemoKey     bool   `json:"using_demo_key,omitempty"`
	Warning          string `json:"warning,omitempty"`
}

// MealAnalysisResult mirrors the final validated meal analysis.
type MealAnalysisResult struct {
	MealSummary string             `json:"meal_summary"`
	Items       []MealAnalysisItem `json:"items"`
	Totals      MacroTotals        `json:"totals"`
	Confidence  string             `json:"confidence"`
	Notes       string             `json:"notes"`
}

// MealProviderAnalysis represents one AI provider's result (or error) for a meal analysis request.
type MealProviderAnalysis struct {
	Provider string              `json:"provider"`
	Label    string              `json:"label"`
	Model    string              `json:"model,omitempty"`
	Analysis *MealAnalysisResult `json:"analysis,omitempty"`
	RawJSON  json.RawMessage     `json:"raw_json,omitempty"`
	Error    string              `json:"error,omitempty"`
}

// AnalyzeMealResponse is returned by POST /api/meals/analyze.
type AnalyzeMealResponse struct {
	SuggestedMealType string                 `json:"suggested_meal_type"`
	PhotoKey          *string                `json:"photo_key,omitempty"`
	PhotoURL          *string                `json:"photo_url,omitempty"`
	AIMode            string                 `json:"ai_mode"`
	Provider          string                 `json:"provider"`
	Analysis          MealAnalysisResult     `json:"analysis"`
	RawJSON           json.RawMessage        `json:"raw_json"`
	Results           []MealProviderAnalysis `json:"results,omitempty"`
	Consensus         *MealConsensusSummary  `json:"consensus,omitempty"`
	USDAValidation    *USDAValidationSummary `json:"usda_validation,omitempty"`
	ConsensusLogID    *int64                 `json:"consensus_log_id,omitempty"`
}

// RecentMeal summarizes a deduplicated meal logged in recent days for 1-tap cloning.
type RecentMeal struct {
	MealType        string    `json:"meal_type"`
	TemplateID      *int64    `json:"template_id"`
	UserDescription *string   `json:"user_description"`
	Kcal            int       `json:"kcal"`
	ProteinG        float64   `json:"protein_g"`
	CarbsG          float64   `json:"carbs_g"`
	FatG            float64   `json:"fat_g"`
	LastEatenAt     time.Time `json:"last_eaten_at"`
	TimesLogged     int       `json:"times_logged"`
}

// MacroTotals aggregates calories and macronutrients.
type MacroTotals struct {
	Kcal     int     `json:"kcal"`
	ProteinG float64 `json:"protein_g"`
	CarbsG   float64 `json:"carbs_g"`
	FatG     float64 `json:"fat_g"`
}

func IsValidMealType(mt string) bool {
	switch mt {
	case "breakfast", "lunch", "snack", "dinner", "other":
		return true
	default:
		return false
	}
}
