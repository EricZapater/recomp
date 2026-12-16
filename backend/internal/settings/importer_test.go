package settings

import "testing"

func TestLoadMasterDataFiles(t *testing.T) {
	meals, err := loadMealTemplatesFile("../../..")
	if err != nil {
		t.Fatalf("failed to load meal_templates.json: %v", err)
	}
	if len(meals.Meals.Breakfast) != 3 {
		t.Fatalf("expected 3 breakfast options, got %d", len(meals.Meals.Breakfast))
	}
	if meals.Meals.Lunch.Structure == "" || len(meals.Meals.Lunch.Proteins) == 0 {
		t.Fatalf("expected modular lunch structure and proteins")
	}
	if len(meals.Meals.Snack) != 3 {
		t.Fatalf("expected 3 snack options, got %d", len(meals.Meals.Snack))
	}
	if len(meals.Meals.Dinner) != 4 {
		t.Fatalf("expected 4 dinner options, got %d", len(meals.Meals.Dinner))
	}
	if len(meals.CookedCarbEquivalents) != 6 {
		t.Fatalf("expected 6 carb equivalents, got %d", len(meals.CookedCarbEquivalents))
	}

	plan, err := loadWorkoutPlanFile("../../..")
	if err != nil {
		t.Fatalf("failed to load workout_plan.json: %v", err)
	}
	if plan.SessionDurationMinutes != 45 {
		t.Fatalf("expected 45 min duration, got %d", plan.SessionDurationMinutes)
	}
	if len(plan.WeeklySchedule) != 5 {
		t.Fatalf("expected 5 scheduled days, got %d", len(plan.WeeklySchedule))
	}
	if wed, ok := plan.WeeklySchedule["wednesday"]; !ok || len(wed.Exercises) == 0 {
		t.Fatalf("expected wednesday cardio Z2 entry")
	}
}
