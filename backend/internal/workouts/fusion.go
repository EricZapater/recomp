package workouts

import (
	"math"
	"strings"
	"time"
)

// SQLIsStrengthCondition is the canonical PostgreSQL predicate matching strength sessions in workouts.
const SQLIsStrengthCondition = "((category = 'strength') OR (category IS NULL AND (source IN ('hevy', 'merged') OR LOWER(COALESCE(activity_type, '')) IN ('strength', 'strength_training', 'weightlifting', 'gym', 'fitness_equipment', 'training', 'cross_training', 'calisthenics', 'functional_strength', 'functional_fitness', 'hiit'))))"

// ResolveWorkoutCategory returns the effective category ("strength" or "cardio") and whether it is a manual user override.
func ResolveWorkoutCategory(source string, activityType, categoryOverride *string) (string, bool) {
	if categoryOverride != nil {
		ov := strings.ToLower(strings.TrimSpace(*categoryOverride))
		if ov == "strength" || ov == "cardio" {
			return ov, true
		}
	}
	src := strings.ToLower(strings.TrimSpace(source))
	if src == "hevy" || src == "merged" {
		return "strength", false
	}
	norm := ""
	if activityType != nil {
		norm = strings.ToLower(strings.TrimSpace(*activityType))
	}
	switch norm {
	case "strength", "strength_training", "weightlifting", "gym",
		"fitness_equipment", "training", "cross_training",
		"calisthenics", "functional_strength", "functional_fitness", "hiit":
		return "strength", false
	}
	if strings.Contains(norm, "strength") || strings.Contains(norm, "weight") || strings.Contains(norm, "gym") {
		return "strength", false
	}
	return "cardio", false
}

// IsGarminStrengthType reports whether an activity type represents strength or gym training.
func IsGarminStrengthType(activityType string) bool {
	return IsWearableStrengthType(activityType)
}

// IsWearableStrengthType reports whether a Garmin, COROS, or Health Connect activity type represents strength or gym training.
func IsWearableStrengthType(activityType string) bool {
	norm := strings.ToLower(strings.TrimSpace(activityType))
	switch norm {
	case "", "strength", "strength_training", "weightlifting", "gym", "gym_cardio",
		"fitness_equipment", "training", "indoor_cardio", "cross_training",
		"calisthenics", "functional_strength", "other":
		return true
	}
	return strings.Contains(norm, "strength") || strings.Contains(norm, "weight") || strings.Contains(norm, "gym")
}

func overlapDuration(aStart, aEnd, bStart, bEnd time.Time) time.Duration {
	if aEnd.IsZero() || !aEnd.After(aStart) {
		aEnd = aStart.Add(45 * time.Minute)
	}
	if bEnd.IsZero() || !bEnd.After(bStart) {
		bEnd = bStart.Add(45 * time.Minute)
	}
	start := aStart
	if bStart.After(start) {
		start = bStart
	}
	end := aEnd
	if bEnd.Before(end) {
		end = bEnd
	}
	if !end.After(start) {
		return 0
	}
	return end.Sub(start)
}

// ShouldFuseWorkouts decides whether a Hevy session and a wearable activity represent the same workout.
func ShouldFuseWorkouts(hevyStart, hevyEnd, wearableStart, wearableEnd time.Time, wearableType string) bool {
	if IsWearableStrengthType(wearableType) {
		diff := hevyStart.Sub(wearableStart)
		if diff < 0 {
			diff = -diff
		}
		if diff <= 30*time.Minute {
			return true
		}
		return overlapDuration(hevyStart, hevyEnd, wearableStart, wearableEnd) > 0
	}
	return overlapDuration(hevyStart, hevyEnd, wearableStart, wearableEnd) >= 15*time.Minute
}

// ComputeHevyVolume calculates total lifted volume (sum of reps * weight_kg) rounded to 2 decimal places.
func ComputeHevyVolume(exercises []HevyExercise) float64 {
	var total float64
	for _, ex := range exercises {
		for _, s := range ex.Sets {
			if s.WeightKG != nil && s.Reps != nil && *s.WeightKG > 0 && *s.Reps > 0 {
				total += (*s.WeightKG) * float64(*s.Reps)
			}
		}
	}
	return math.Round(total*100) / 100
}
