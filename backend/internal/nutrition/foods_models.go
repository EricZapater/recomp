package nutrition

import "time"

const (
	FoodSourceBEDCA      = "bedca"
	FoodSourceUSDA       = "usda"
	FoodSourceAIInferred = "ai_inferred"
	FoodSourceManual     = "manual"
)

// Food mirrors a row in the local foods table (global BEDCA seed + per-user saved foods).
type Food struct {
	ID            int64     `json:"id"`
	UserID        *string   `json:"user_id,omitempty"`
	Source        string    `json:"source"` // "bedca" | "usda" | "ai_inferred" | "manual"
	BEDCAID       *int      `json:"bedca_id,omitempty"`
	USDAFdcID     *int      `json:"usda_fdc_id,omitempty"`
	NameES        string    `json:"name_es"`
	NameEN        string    `json:"name_en"`
	SearchText    string    `json:"-"`
	EdiblePortion float64   `json:"edible_portion"`
	KcalPer100g   float64   `json:"kcal_per_100g"`
	ProteinPer100 float64   `json:"protein_per_100g"`
	CarbsPer100   float64   `json:"carbs_per_100g"`
	FatPer100     float64   `json:"fat_per_100g"`
	FiberPer100   *float64  `json:"fiber_per_100g,omitempty"`
	SugarPer100   *float64  `json:"sugar_per_100g,omitempty"`
	SatFatPer100  *float64  `json:"sat_fat_per_100g,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CreateFoodInput adds a custom/USDA/AI-inferred food into the user's local food DB.
// When MealID and ItemIndex are provided, that meal item is updated to point to the saved food and totals are recalculated.
type CreateFoodInput struct {
	NameES        string   `json:"name_es"`
	NameEN        string   `json:"name_en"`
	Source        string   `json:"source"`
	USDAFdcID     *int     `json:"usda_fdc_id"`
	KcalPer100g   float64  `json:"kcal_per_100g"`
	ProteinPer100 float64  `json:"protein_per_100g"`
	CarbsPer100   float64  `json:"carbs_per_100g"`
	FatPer100     float64  `json:"fat_per_100g"`
	FiberPer100   *float64 `json:"fiber_per_100g"`
	SugarPer100   *float64 `json:"sugar_per_100g"`
	SatFatPer100  *float64 `json:"sat_fat_per_100g"`
	MealID        *int64   `json:"meal_id"`
	ItemIndex     *int     `json:"item_index"`
}

// IsValidUserFoodSource validates origin values permitted for user-saved foods.
func IsValidUserFoodSource(src string) bool {
	switch src {
	case FoodSourceUSDA, FoodSourceAIInferred, FoodSourceManual:
		return true
	default:
		return false
	}
}
