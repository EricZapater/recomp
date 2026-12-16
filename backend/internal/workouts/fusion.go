package workouts

import (
	"math"
	"strings"
	"time"
)

// IsGarminStrengthType reports whether a Garmin activity type represents strength or gym training.
func IsGarminStrengthType(activityType string) bool {
	switch strings.ToLower(strings.TrimSpace(activityType)) {
	case "", "strength_training", "fitness_equipment", "training", "indoor_cardio", "other":
		return true
	default:
		return false
	}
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

// ShouldFuseWorkouts decides whether a Hevy session and a Garmin activity represent the same workout.
func ShouldFuseWorkouts(hevyStart, hevyEnd, garminStart, garminEnd time.Time, garminType string) bool {
	if IsGarminStrengthType(garminType) {
		diff := hevyStart.Sub(garminStart)
		if diff < 0 {
			diff = -diff
		}
		if diff <= 30*time.Minute {
			return true
		}
		return overlapDuration(hevyStart, hevyEnd, garminStart, garminEnd) > 0
	}
	return overlapDuration(hevyStart, hevyEnd, garminStart, garminEnd) >= 15*time.Minute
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
