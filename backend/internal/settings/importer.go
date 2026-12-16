package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ImportDefaultsOptions controls which default datasets are imported for a user.
type ImportDefaultsOptions struct {
	Meals    bool `json:"meals"`
	Carbs    bool `json:"carbs"`
	Workouts bool `json:"workouts"`
	Replace  bool `json:"replace"`
}

// ImportResult reports how many rows were inserted for each dataset.
type ImportResult struct {
	MealsInserted    int `json:"meals_inserted"`
	CarbsInserted    int `json:"carbs_inserted"`
	WorkoutsInserted int `json:"workouts_inserted"`
}

// AnySelected reports whether at least one dataset is selected for import.
func (o ImportDefaultsOptions) AnySelected() bool {
	return o.Meals || o.Carbs || o.Workouts
}

type macroBlock struct {
	Kcal     int     `json:"kcal"`
	ProteinG float64 `json:"protein_g"`
	CarbsG   float64 `json:"carbs_g"`
	FatG     float64 `json:"fat_g"`
}

type mealOptionJSON struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	ApproxMacros macroBlock `json:"approx_macros"`
}

type lunchJSON struct {
	Structure    string     `json:"structure"`
	ApproxMacros macroBlock `json:"approx_macros"`
	Proteins     []string   `json:"proteins"`
	CarbsCooked  []string   `json:"carbs_cooked"`
	Vegetables   []string   `json:"vegetables"`
}

type mealTemplatesFile struct {
	DailyTargets          macroBlock `json:"daily_targets"`
	CookedCarbEquivalents []struct {
		Food     string `json:"food"`
		RawG     *int   `json:"raw_g"`
		CookedG  string `json:"cooked_g"`
		Visual   string `json:"visual"`
	} `json:"cooked_carb_equivalents"`
	Meals struct {
		Breakfast []mealOptionJSON `json:"breakfast"`
		Lunch     lunchJSON        `json:"lunch"`
		Snack     []mealOptionJSON `json:"snack"`
		Dinner    []mealOptionJSON `json:"dinner"`
	} `json:"meals"`
}

type workoutExerciseJSON struct {
	Name    string `json:"name"`
	Sets    int    `json:"sets"`
	Reps    string `json:"reps"`
	RestSec int    `json:"rest_sec"`
}

type workoutPlanFile struct {
	SessionDurationMinutes int    `json:"session_duration_minutes"`
	DefaultRIR             string `json:"default_rir"`
	WeeklySchedule         map[string]struct {
		Name      string                `json:"name"`
		Exercises []workoutExerciseJSON `json:"exercises"`
	} `json:"weekly_schedule"`
}

func loadMealTemplatesFile(assetsDir string) (*mealTemplatesFile, error) {
	raw, err := os.ReadFile(filepath.Join(assetsDir, "data", "meal_templates.json"))
	if err != nil {
		return nil, fmt.Errorf("error llegint data/meal_templates.json: %w", err)
	}
	var parsed mealTemplatesFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("error parsejant data/meal_templates.json: %w", err)
	}
	return &parsed, nil
}

func loadWorkoutPlanFile(assetsDir string) (*workoutPlanFile, error) {
	raw, err := os.ReadFile(filepath.Join(assetsDir, "data", "workout_plan.json"))
	if err != nil {
		return nil, fmt.Errorf("error llegint data/workout_plan.json: %w", err)
	}
	var parsed workoutPlanFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("error parsejant data/workout_plan.json: %w", err)
	}
	return &parsed, nil
}

// ImportDefaultsTx imports selected default templates and workout plans for userID inside an existing transaction.
func ImportDefaultsTx(ctx context.Context, tx *sql.Tx, assetsDir, userID string, opts ImportDefaultsOptions) (ImportResult, error) {
	var res ImportResult
	if !opts.AnySelected() {
		return res, nil
	}

	var mealData *mealTemplatesFile
	if opts.Meals || opts.Carbs {
		var err error
		mealData, err = loadMealTemplatesFile(assetsDir)
		if err != nil {
			return res, err
		}
	}

	if opts.Meals && mealData != nil {
		if opts.Replace {
			if _, err := tx.ExecContext(ctx, `DELETE FROM meal_templates WHERE user_id = $1`, userID); err != nil {
				return res, err
			}
		}

		insertOption := func(mealType string, sortOrder int, opt mealOptionJSON) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO meal_templates (user_id, meal_type, code, name, description, kcal, protein_g, carbs_g, fat_g, sort_order)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
				userID, mealType, opt.ID, opt.Name, opt.Description,
				opt.ApproxMacros.Kcal, opt.ApproxMacros.ProteinG, opt.ApproxMacros.CarbsG, opt.ApproxMacros.FatG, sortOrder,
			)
			if err == nil {
				res.MealsInserted++
			}
			return err
		}

		for i, opt := range mealData.Meals.Breakfast {
			if err := insertOption("breakfast", i+1, opt); err != nil {
				return res, err
			}
		}

		if mealData.Meals.Lunch.Structure != "" {
			componentsJSON, err := json.Marshal(map[string]any{
				"proteins":     mealData.Meals.Lunch.Proteins,
				"carbs_cooked": mealData.Meals.Lunch.CarbsCooked,
				"vegetables":   mealData.Meals.Lunch.Vegetables,
			})
			if err != nil {
				return res, err
			}
			_, err = tx.ExecContext(ctx, `
				INSERT INTO meal_templates (user_id, meal_type, code, name, description, components, kcal, protein_g, carbs_g, fat_g, sort_order)
				VALUES ($1, 'lunch', 'ln_modular', 'Dinar modular', $2, $3, $4, $5, $6, $7, 1)`,
				userID, mealData.Meals.Lunch.Structure, componentsJSON,
				mealData.Meals.Lunch.ApproxMacros.Kcal, mealData.Meals.Lunch.ApproxMacros.ProteinG,
				mealData.Meals.Lunch.ApproxMacros.CarbsG, mealData.Meals.Lunch.ApproxMacros.FatG,
			)
			if err != nil {
				return res, err
			}
			res.MealsInserted++
		}

		for i, opt := range mealData.Meals.Snack {
			if err := insertOption("snack", i+1, opt); err != nil {
				return res, err
			}
		}
		for i, opt := range mealData.Meals.Dinner {
			if err := insertOption("dinner", i+1, opt); err != nil {
				return res, err
			}
		}
	}

	if opts.Carbs && mealData != nil {
		if opts.Replace {
			if _, err := tx.ExecContext(ctx, `DELETE FROM carb_equivalents WHERE user_id = $1`, userID); err != nil {
				return res, err
			}
		}
		for i, eq := range mealData.CookedCarbEquivalents {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO carb_equivalents (user_id, food, raw_g, cooked_g, visual, sort_order)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				userID, eq.Food, eq.RawG, eq.CookedG, eq.Visual, i+1,
			); err != nil {
				return res, err
			}
			res.CarbsInserted++
		}
	}

	if opts.Workouts {
		planData, err := loadWorkoutPlanFile(assetsDir)
		if err != nil {
			return res, err
		}
		if opts.Replace {
			if _, err := tx.ExecContext(ctx, `DELETE FROM workout_plans WHERE user_id = $1`, userID); err != nil {
				return res, err
			}
		}
		duration := planData.SessionDurationMinutes
		if duration <= 0 {
			duration = 45
		}
		for day, sched := range planData.WeeklySchedule {
			dayNorm := strings.ToLower(strings.TrimSpace(day))
			sessionType := "strength"
			if dayNorm == "wednesday" || strings.Contains(strings.ToLower(sched.Name), "cardio") {
				sessionType = "cardio"
			}
			exJSON, err := json.Marshal(sched.Exercises)
			if err != nil {
				return res, err
			}
			_, err = tx.ExecContext(ctx, `
				INSERT INTO workout_plans (user_id, day_of_week, name, session_type, duration_minutes, default_rir, exercises)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (user_id, day_of_week) DO UPDATE
				SET name = EXCLUDED.name,
				    session_type = EXCLUDED.session_type,
				    duration_minutes = EXCLUDED.duration_minutes,
				    default_rir = EXCLUDED.default_rir,
				    exercises = EXCLUDED.exercises,
				    updated_at = NOW()`,
				userID, dayNorm, sched.Name, sessionType, duration, planData.DefaultRIR, exJSON,
			)
			if err != nil {
				return res, err
			}
			res.WorkoutsInserted++
		}
	}

	return res, nil
}
