package workouts

import (
	"encoding/json"
	"time"
)

// Workout represents a synced Hevy, Garmin, COROS, Health Connect, or merged workout session.
type Workout struct {
	ID                      int64           `json:"id"`
	UserID                  string          `json:"user_id"`
	Source                  string          `json:"source"`
	ExternalID              string          `json:"external_id"`
	HevyExternalID          *string         `json:"hevy_external_id,omitempty"`
	GarminExternalID        *string         `json:"garmin_external_id,omitempty"`
	CorosExternalID         *string         `json:"coros_external_id,omitempty"`
	HealthConnectExternalID *string         `json:"health_connect_external_id,omitempty"`
	WearableSource          *string         `json:"wearable_source,omitempty"`
	ActivityType            *string         `json:"activity_type"`
	Category                string          `json:"category"`
	CategoryManual          bool            `json:"category_manual"`
	StartedAt               time.Time       `json:"started_at"`
	EndedAt                 *time.Time      `json:"ended_at"`
	DurationMinutes         *int            `json:"duration_minutes"`
	Title                   *string         `json:"title"`
	TotalVolumeKG           *float64        `json:"total_volume_kg"`
	AvgHR                   *int            `json:"avg_hr"`
	CaloriesBurned          *int            `json:"calories_burned"`
	RawPayload              json.RawMessage `json:"raw_payload"`
	GarminPayload           json.RawMessage `json:"garmin_payload,omitempty"`
	CreatedAt               time.Time       `json:"created_at"`
	UpdatedAt               time.Time       `json:"updated_at"`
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
	HevyRoutineID   *string               `json:"hevy_routine_id,omitempty"`
	IsActive        bool                  `json:"is_active"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

const (
	PlanModeHevyRotation = "hevy_rotation"
	PlanModeHevyFixed    = "hevy_fixed"
	PlanModeHevyTrainer  = "hevy_trainer"
	PlanModeManual       = "manual"

	HevySourceFolder        = "folder"
	HevySourceMyRoutines    = "my_routines"
	HevySourceRecentHistory = "recent_history"
)

// LastHevyWorkoutSummary captures the most recent synced Hevy workout for display on the dashboard.
type LastHevyWorkoutSummary struct {
	Title           string    `json:"title"`
	StartedAt       time.Time `json:"started_at"`
	DurationMinutes *int      `json:"duration_minutes,omitempty"`
	TotalVolumeKG   *float64  `json:"total_volume_kg,omitempty"`
}

// WorkoutPlanConfig persists how the user schedules training (Hevy rotation, Hevy fixed days, or manual).
type WorkoutPlanConfig struct {
	Mode                  string               `json:"mode"`
	HevySourceType        string               `json:"hevy_source_type,omitempty"`
	HevyFolderID          *int                 `json:"hevy_folder_id,omitempty"`
	HevySourceLabel       string               `json:"hevy_source_label,omitempty"`
	RotationOrder         []string             `json:"rotation_order,omitempty"`
	RotationOverrideID    string               `json:"rotation_override_id,omitempty"`
	RotationOverrideSetAt *time.Time           `json:"rotation_override_set_at,omitempty"`
	AutoSyncExercises     bool                 `json:"auto_sync_exercises"`
	CachedRoutines        []HevyRoutineSummary `json:"cached_routines,omitempty"`
	LastSyncedAt          *time.Time           `json:"last_synced_at,omitempty"`
}

// HevyDetectedSource groups Hevy routines by origin: official/user folder, custom root routines, or recent workout history.
type HevyDetectedSource struct {
	Key               string               `json:"key"`
	SourceType        string               `json:"source_type"`
	FolderID          *int                 `json:"folder_id,omitempty"`
	Name              string               `json:"name"`
	BucketLabel       string               `json:"bucket_label"`
	RecentSessions14d int                  `json:"recent_sessions_14d"`
	Recommended       bool                 `json:"recommended"`
	Routines          []HevyRoutineSummary `json:"routines"`
}

// HevyDiscoveryResponse returns detected Hevy sources, active config, and resolved next session.
type HevyDiscoveryResponse struct {
	HevyConfigured     bool                 `json:"hevy_configured"`
	Sources            []HevyDetectedSource `json:"sources"`
	Config             WorkoutPlanConfig    `json:"config"`
	ActiveRoutine      *HevyRoutineSummary  `json:"active_routine,omitempty"`
	ActiveIndex        int                  `json:"active_index"`
	LastCompletedTitle *string              `json:"last_completed_title,omitempty"`
	LastCompletedAt    *time.Time           `json:"last_completed_at,omitempty"`
	HasLegacyPlan      bool                 `json:"has_legacy_plan"`
}

// ResolvedTodayPlan is returned to the dashboard describing what training session is planned for today.
type ResolvedTodayPlan struct {
	DayOfWeek       string          `json:"day_of_week"`
	Name            string          `json:"name"`
	SessionType     string          `json:"session_type"`
	DurationMinutes int             `json:"duration_minutes"`
	DefaultRIR      *string         `json:"default_rir"`
	ExercisesCount  int             `json:"exercises_count"`
	Exercises       json.RawMessage `json:"exercises"`
	SourceMode      string          `json:"source_mode"`
	SourceLabel     string          `json:"source_label,omitempty"`
	RoutineID       string          `json:"routine_id,omitempty"`
}

// SaveWorkoutPlanConfigInput updates the user's workout planning mode, active Hevy source, and optional fixed day links.
type SaveWorkoutPlanConfigInput struct {
	Mode              string                    `json:"mode"`
	HevySourceType    string                    `json:"hevy_source_type"`
	HevyFolderID      *int                      `json:"hevy_folder_id"`
	HevySourceLabel   string                    `json:"hevy_source_label"`
	RotationOrder     []string                  `json:"rotation_order"`
	AutoSyncExercises *bool                     `json:"auto_sync_exercises"`
	Routines          []HevyRoutineSummary      `json:"routines"`
	FixedAssignments  []ImportRoutineAssignment `json:"fixed_assignments"`
	ReplaceLegacyPlan bool                      `json:"replace_legacy_plan"`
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

// SyncCorosResult summarizes a COROS MCP sync execution.
type SyncCorosResult struct {
	DailySynced    int      `json:"daily_synced"`
	WorkoutsSynced int      `json:"workouts_synced"`
	Merged         int      `json:"merged"`
	Warnings       []string `json:"warnings,omitempty"`
}

// HealthIngestResult summarizes a Google Health Connect webhook ingest or file import.
type HealthIngestResult struct {
	DailySynced    int `json:"daily_synced"`
	WorkoutsSynced int `json:"workouts_synced"`
	Merged         int `json:"merged"`
}

// HealthConnectTokenResponse exposes the user's personal webhook token and ingest URL.
type HealthConnectTokenResponse struct {
	Configured bool    `json:"configured"`
	Token      *string `json:"token,omitempty"`
	WebhookURL string  `json:"webhook_url"`
}

// CreateManualWorkoutInput defines payload to log a cardio or gym workout manually.
type CreateManualWorkoutInput struct {
	ActivityType    string   `json:"activity_type"`
	Title           string   `json:"title"`
	StartedAt       string   `json:"started_at"`
	DurationMinutes int      `json:"duration_minutes"`
	DistanceKM      *float64 `json:"distance_km"`
	AvgHR           *int     `json:"avg_hr"`
	CaloriesBurned  *int     `json:"calories_burned"`
	Notes           string   `json:"notes"`
}

// UpsertManualDailyActivityInput updates one or more daily activity metrics manually for a specific date.
type UpsertManualDailyActivityInput struct {
	Steps        *int `json:"steps"`
	ActiveKcal   *int `json:"active_kcal"`
	SleepMinutes *int `json:"sleep_minutes"`
	RestingHR    *int `json:"resting_hr"`
}

// SyncProviderSummary summarizes one provider's result inside a unified sync run.
type SyncProviderSummary struct {
	Provider       string   `json:"provider"`
	Label          string   `json:"label"`
	Status         string   `json:"status"`
	DailySynced    int      `json:"daily_synced,omitempty"`
	WorkoutsSynced int      `json:"workouts_synced,omitempty"`
	Merged         int      `json:"merged,omitempty"`
	Error          string   `json:"error,omitempty"`
	Warnings       []string `json:"warnings,omitempty"`
}

// SyncAllResult summarizes a unified manual or scheduled sync across enabled providers.
type SyncAllResult struct {
	Providers   []SyncProviderSummary `json:"providers"`
	MFARequired bool                  `json:"mfa_required"`
	Notes       []string              `json:"notes,omitempty"`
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
