package workouts

import (
	"encoding/json"
	"time"
)

// Workout represents a synced Hevy, Garmin, or merged workout session.
type Workout struct {
	ID               int64           `json:"id"`
	UserID           string          `json:"user_id"`
	Source           string          `json:"source"`
	ExternalID       string          `json:"external_id"`
	HevyExternalID   *string         `json:"hevy_external_id,omitempty"`
	GarminExternalID *string         `json:"garmin_external_id,omitempty"`
	ActivityType     *string         `json:"activity_type"`
	StartedAt        time.Time       `json:"started_at"`
	EndedAt          *time.Time      `json:"ended_at"`
	DurationMinutes  *int            `json:"duration_minutes"`
	Title            *string         `json:"title"`
	TotalVolumeKG    *float64        `json:"total_volume_kg"`
	AvgHR            *int            `json:"avg_hr"`
	CaloriesBurned   *int            `json:"calories_burned"`
	RawPayload       json.RawMessage `json:"raw_payload"`
	GarminPayload    json.RawMessage `json:"garmin_payload,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// DailyActivity mirrors the daily_activity table synced from Garmin.
type DailyActivity struct {
	ActivityDate string    `json:"activity_date"`
	Steps        int       `json:"steps"`
	ActiveKcal   int       `json:"active_kcal"`
	SleepMinutes *int      `json:"sleep_minutes"`
	RestingHR    *int      `json:"resting_hr"`
	SyncedAt     time.Time `json:"synced_at"`
}

// WorkoutPlanExercise describes one planned exercise inside a workout plan day.
type WorkoutPlanExercise struct {
	Name    string `json:"name"`
	Sets    int    `json:"sets"`
	Reps    string `json:"reps"`
	RestSec int    `json:"rest_sec"`
}

// WorkoutPlanDay mirrors a row in workout_plans.
type WorkoutPlanDay struct {
	ID              int64                 `json:"id"`
	UserID          string                `json:"user_id"`
	DayOfWeek       string                `json:"day_of_week"`
	Name            string                `json:"name"`
	SessionType     string                `json:"session_type"`
	DurationMinutes int                   `json:"duration_minutes"`
	DefaultRIR      *string               `json:"default_rir"`
	Exercises       []WorkoutPlanExercise `json:"exercises"`
	IsActive        bool                  `json:"is_active"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

// SyncHevyResult summarizes a Hevy sync execution.
type SyncHevyResult struct {
	Synced int `json:"synced"`
	Merged int `json:"merged"`
}

// SyncGarminResult summarizes a Garmin sync or MFA submission execution.
type SyncGarminResult struct {
	Status         string `json:"status"`
	DailySynced    int    `json:"daily_synced"`
	WorkoutsSynced int    `json:"workouts_synced"`
	Merged         int    `json:"merged"`
}

// HevySet represents one set in a Hevy exercise payload.
type HevySet struct {
	Index    int      `json:"index"`
	Type     string   `json:"type"`
	WeightKG *float64 `json:"weight_kg"`
	Reps     *int     `json:"reps"`
	RPE      *float64 `json:"rpe"`
}

// HevyExercise represents one exercise inside a Hevy workout payload.
type HevyExercise struct {
	Index      int       `json:"index"`
	Title      string    `json:"title"`
	Notes      string    `json:"notes"`
	ExerciseID string    `json:"exercise_template_id"`
	Sets       []HevySet `json:"sets"`
}

func IsValidDayOfWeek(day string) bool {
	switch day {
	case "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday":
		return true
	default:
		return false
	}
}

func IsValidSessionType(st string) bool {
	switch st {
	case "strength", "cardio", "rest", "other":
		return true
	default:
		return false
	}
}
