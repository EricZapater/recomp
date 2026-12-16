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

// Meal mirrors a logged meal record with optional presigned photo URL.
type Meal struct {
	ID              int64     `json:"id"`
	UserID          string    `json:"user_id"`
	EatenAt         time.Time `json:"eaten_at"`
	MealType        string    `json:"meal_type"`
	TemplateID      *int64    `json:"template_id"`
	UserDescription *string   `json:"user_description"`
	PhotoKey        *string         `json:"photo_key,omitempty"`
	PhotoURL        *string         `json:"photo_url,omitempty"`
	Kcal            int             `json:"kcal"`
	ProteinG        float64         `json:"protein_g"`
	CarbsG          float64         `json:"carbs_g"`
	FatG            float64         `json:"fat_g"`
	AIRawJSON       json.RawMessage `json:"ai_raw_json,omitempty"`
	IsVerified      bool            `json:"is_verified"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// MealAnalysisItem describes one food item detected by Gemini.
type MealAnalysisItem struct {
	Name           string  `json:"name"`
	EstimatedGrams int     `json:"estimated_grams"`
	Kcal           int     `json:"kcal"`
	ProteinG       float64 `json:"protein_g"`
	CarbsG         float64 `json:"carbs_g"`
	FatG           float64 `json:"fat_g"`
}

// MealAnalysisResult mirrors schemas/meal_analysis_schema.json.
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
