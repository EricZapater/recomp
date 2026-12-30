package dashboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	"recomp/backend/internal/workouts"
)

// DailyActivitySummary holds Garmin daily activity metrics for one date.
type DailyActivitySummary struct {
	Steps        int  `json:"steps"`
	ActiveKcal   int  `json:"active_kcal"`
	SleepMinutes *int `json:"sleep_minutes"`
	RestingHR    *int `json:"resting_hr"`
}

// PlannedWorkoutSummary summarizes the scheduled routine for a day.
type PlannedWorkoutSummary struct {
	DayOfWeek       string          `json:"day_of_week"`
	Name            string          `json:"name"`
	SessionType     string          `json:"session_type"`
	DurationMinutes int             `json:"duration_minutes"`
	DefaultRIR      *string         `json:"default_rir"`
	ExercisesCount  int             `json:"exercises_count"`
	Exercises       json.RawMessage `json:"exercises"`
	SourceMode      string          `json:"source_mode,omitempty"`
	SourceLabel     string          `json:"source_label,omitempty"`
	RoutineID       string          `json:"routine_id,omitempty"`
}

// WeeklyAdherence summarizes weekly nutrition, steps, strength, cardio, and weigh-in progress.
type WeeklyAdherence struct {
	WeekStart             string   `json:"week_start"`
	WeekEnd               string   `json:"week_end"`
	DaysLoggedMeals       int      `json:"days_logged_meals"`
	AvgKcal               int      `json:"avg_kcal"`
	AvgProteinG           float64  `json:"avg_protein_g"`
	DaysOnKcalTarget      int      `json:"days_on_kcal_target"`
	DaysOnProteinTarget   int      `json:"days_on_protein_target"`
	StrengthSessionsDone  int      `json:"strength_sessions_done"`
	StrengthSessionsGoal  int      `json:"strength_sessions_goal"`
	CardioSessionsDone    int      `json:"cardio_sessions_done"`
	CardioSessionsGoal    int      `json:"cardio_sessions_goal"`
	AvgSteps              int      `json:"avg_steps"`
	WeighInsCount         int      `json:"weigh_ins_count"`
	AvgWeightKG           *float64 `json:"avg_weight_kg"`
}

// Repository executes dashboard read queries against PostgreSQL.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a dashboard Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetDailyActivity(ctx context.Context, userID, dateStr string) (DailyActivitySummary, error) {
	var act DailyActivitySummary
	var sleep, rhr sql.NullInt64
	err := r.db.QueryRowContext(ctx, `
		SELECT steps, active_kcal, sleep_minutes, resting_hr
		FROM daily_activity
		WHERE user_id = $1 AND activity_date = $2::date`,
		userID, dateStr,
	).Scan(&act.Steps, &act.ActiveKcal, &sleep, &rhr)
	if errors.Is(err, sql.ErrNoRows) {
		return DailyActivitySummary{}, nil
	}
	if err != nil {
		return DailyActivitySummary{}, err
	}
	if sleep.Valid {
		v := int(sleep.Int64)
		act.SleepMinutes = &v
	}
	if rhr.Valid {
		v := int(rhr.Int64)
		act.RestingHR = &v
	}
	return act, nil
}

func (r *Repository) HasWorkoutOnDate(ctx context.Context, userID string, dayStart, dayEnd time.Time) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM workouts
			WHERE user_id = $1 AND started_at >= $2 AND started_at < $3
		)`,
		userID, dayStart, dayEnd,
	).Scan(&exists)
	return exists, err
}

func (r *Repository) GetDayWorkoutPlan(ctx context.Context, userID, dayOfWeek string) (*PlannedWorkoutSummary, error) {
	var p PlannedWorkoutSummary
	var defaultRIR sql.NullString
	var exRaw []byte
	err := r.db.QueryRowContext(ctx, `
		SELECT day_of_week, name, session_type, duration_minutes, default_rir, exercises
		FROM workout_plans
		WHERE user_id = $1 AND day_of_week = $2 AND is_active = TRUE`,
		userID, dayOfWeek,
	).Scan(&p.DayOfWeek, &p.Name, &p.SessionType, &p.DurationMinutes, &defaultRIR, &exRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if defaultRIR.Valid {
		p.DefaultRIR = &defaultRIR.String
	}
	if len(exRaw) > 0 {
		p.Exercises = json.RawMessage(exRaw)
		var arr []json.RawMessage
		if json.Unmarshal(exRaw, &arr) == nil {
			p.ExercisesCount = len(arr)
		}
	} else {
		p.Exercises = json.RawMessage(`[]`)
	}
	return &p, nil
}

func (r *Repository) GetWeeklyAdherence(
	ctx context.Context,
	userID string,
	tz string,
	weekStartStr, weekEndStr string,
	weekStart, weekEnd time.Time,
	kcalTarget, proteinTarget, strengthGoal, cardioGoal int,
) (WeeklyAdherence, error) {
	w := WeeklyAdherence{
		WeekStart:            weekStartStr,
		WeekEnd:              weekEndStr,
		StrengthSessionsGoal: strengthGoal,
		CardioSessionsGoal:   cardioGoal,
	}

	// 1. Meal adherence aggregated per local date
	rows, err := r.db.QueryContext(ctx, `
		SELECT DATE(eaten_at AT TIME ZONE $2) AS local_day,
		       SUM(kcal)::int AS day_kcal,
		       SUM(protein_g)::float8 AS day_protein
		FROM meals
		WHERE user_id = $1 AND eaten_at >= $3 AND eaten_at < $4
		GROUP BY local_day`,
		userID, tz, weekStart, weekEnd,
	)
	if err != nil {
		return w, err
	}
	defer rows.Close()

	var totalKcal int
	var totalProtein float64
	kcalLow := int(math.Round(float64(kcalTarget) * 0.90))
	kcalHigh := int(math.Round(float64(kcalTarget) * 1.10))
	proteinMin := float64(proteinTarget - 10)

	for rows.Next() {
		var day time.Time
		var dayKcal int
		var dayProt float64
		if err := rows.Scan(&day, &dayKcal, &dayProt); err != nil {
			return w, err
		}
		w.DaysLoggedMeals++
		totalKcal += dayKcal
		totalProtein += dayProt
		if dayKcal >= kcalLow && dayKcal <= kcalHigh {
			w.DaysOnKcalTarget++
		}
		if dayProt >= proteinMin {
			w.DaysOnProteinTarget++
		}
	}
	if err := rows.Err(); err != nil {
		return w, err
	}
	if w.DaysLoggedMeals > 0 {
		w.AvgKcal = int(math.Round(float64(totalKcal) / float64(w.DaysLoggedMeals)))
		w.AvgProteinG = math.Round((totalProtein/float64(w.DaysLoggedMeals))*10) / 10
	}

	// 2. Strength & cardio sessions in the week (distinct sessions filtered by configured sync sources)
	sources := workouts.LoadUserSyncSources(ctx, r.db, userID)
	strengthFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Strength)
	cardioFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Cardio)
	if err := r.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN `+workouts.SQLIsStrengthCondition+` AND `+strengthFilter+` THEN 1 ELSE 0 END), 0)::int,
			COALESCE(SUM(CASE WHEN NOT `+workouts.SQLIsStrengthCondition+` AND `+cardioFilter+` THEN 1 ELSE 0 END), 0)::int
		FROM workouts
		WHERE user_id = $1
		  AND started_at >= $2 AND started_at < $3`,
		userID, weekStart, weekEnd,
	).Scan(&w.StrengthSessionsDone, &w.CardioSessionsDone); err != nil {
		return w, err
	}

	// 3. Average steps on days with steps > 0
	var avgSteps sql.NullFloat64
	if err := r.db.QueryRowContext(ctx, `
		SELECT AVG(steps)::float8
		FROM daily_activity
		WHERE user_id = $1 AND activity_date BETWEEN $2::date AND $3::date AND steps > 0`,
		userID, weekStartStr, weekEndStr,
	).Scan(&avgSteps); err != nil {
		return w, err
	}
	if avgSteps.Valid {
		w.AvgSteps = int(math.Round(avgSteps.Float64))
	}

	// 4. Weigh-ins count and average weight
	var avgWeight sql.NullFloat64
	if err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)::int, AVG(weight_kg)::float8
		FROM body_metrics
		WHERE user_id = $1 AND recorded_at BETWEEN $2::date AND $3::date AND weight_kg IS NOT NULL`,
		userID, weekStartStr, weekEndStr,
	).Scan(&w.WeighInsCount, &avgWeight); err != nil {
		return w, err
	}
	if avgWeight.Valid {
		rounded := math.Round(avgWeight.Float64*100) / 100
		w.AvgWeightKG = &rounded
	}

	return w, nil
}
