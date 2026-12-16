package workouts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var (
	ErrWorkoutNotFound     = errors.New("entrenament no trobat")
	ErrWorkoutPlanNotFound = errors.New("dia de rutina no trobat")
)

// UserIntegrationSecrets stores encrypted credentials for a user.
type UserIntegrationSecrets struct {
	UserID            string
	HevyAPIKeyEnc     string
	HevyLastSyncAt    *time.Time
	GarminEmail       string
	GarminPasswordEnc string
	GarminLastSyncAt  *time.Time
	GarminMFAPending  bool
}

// Repository manages PostgreSQL persistence for workouts, daily activity, workout plans, and sync states.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a workouts Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetIntegrationSecrets(ctx context.Context, userID string) (*UserIntegrationSecrets, error) {
	var s UserIntegrationSecrets
	var hevyEnc, gEmail, gPassEnc sql.NullString
	var hevySync, gSync sql.NullTime

	err := r.db.QueryRowContext(ctx, `
		SELECT user_id::text, hevy_api_key_enc, hevy_last_sync_at,
		       garmin_email, garmin_password_enc, garmin_last_sync_at, garmin_mfa_pending
		FROM user_integrations
		WHERE user_id = $1`,
		userID,
	).Scan(&s.UserID, &hevyEnc, &hevySync, &gEmail, &gPassEnc, &gSync, &s.GarminMFAPending)
	if errors.Is(err, sql.ErrNoRows) {
		return &UserIntegrationSecrets{UserID: userID}, nil
	}
	if err != nil {
		return nil, err
	}
	if hevyEnc.Valid {
		s.HevyAPIKeyEnc = hevyEnc.String
	}
	if hevySync.Valid {
		t := hevySync.Time
		s.HevyLastSyncAt = &t
	}
	if gEmail.Valid {
		s.GarminEmail = gEmail.String
	}
	if gPassEnc.Valid {
		s.GarminPasswordEnc = gPassEnc.String
	}
	if gSync.Valid {
		t := gSync.Time
		s.GarminLastSyncAt = &t
	}
	return &s, nil
}

func (r *Repository) ListActiveUsersWithHevy(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT ui.user_id::text
		FROM user_integrations ui
		JOIN users u ON u.id = ui.user_id
		WHERE u.is_active = TRUE AND ui.hevy_api_key_enc IS NOT NULL AND ui.hevy_api_key_enc <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *Repository) ListActiveUsersWithGarmin(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT ui.user_id::text
		FROM user_integrations ui
		JOIN users u ON u.id = ui.user_id
		WHERE u.is_active = TRUE
		  AND ui.garmin_email IS NOT NULL AND ui.garmin_email <> ''
		  AND ui.garmin_password_enc IS NOT NULL AND ui.garmin_password_enc <> ''
		  AND ui.garmin_mfa_pending = FALSE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *Repository) MarkHevySyncResult(ctx context.Context, userID string, syncErr error) {
	if syncErr != nil {
		_, _ = r.db.ExecContext(ctx, `
			UPDATE user_integrations SET hevy_last_error = $2, updated_at = NOW()
			WHERE user_id = $1`, userID, syncErr.Error())
		return
	}
	_, _ = r.db.ExecContext(ctx, `
		UPDATE user_integrations SET hevy_last_sync_at = NOW(), hevy_last_error = NULL, updated_at = NOW()
		WHERE user_id = $1`, userID)
}

func (r *Repository) MarkGarminSyncResult(ctx context.Context, userID string, mfaPending bool, syncErr error) {
	if syncErr != nil {
		_, _ = r.db.ExecContext(ctx, `
			UPDATE user_integrations
			SET garmin_last_error = $2, garmin_mfa_pending = $3, updated_at = NOW()
			WHERE user_id = $1`, userID, syncErr.Error(), mfaPending)
		return
	}
	if mfaPending {
		_, _ = r.db.ExecContext(ctx, `
			UPDATE user_integrations
			SET garmin_mfa_pending = TRUE, garmin_last_error = NULL, updated_at = NOW()
			WHERE user_id = $1`, userID)
		return
	}
	_, _ = r.db.ExecContext(ctx, `
		UPDATE user_integrations
		SET garmin_last_sync_at = NOW(), garmin_last_error = NULL, garmin_mfa_pending = FALSE, updated_at = NOW()
		WHERE user_id = $1`, userID)
}

// --- Upsert & Fusion ---

type fusionCandidate struct {
	ID           int64
	StartedAt    time.Time
	EndedAt      time.Time
	ActivityType string
}

func (r *Repository) UpsertHevyWorkoutWithFusion(
	ctx context.Context,
	userID string,
	hevyID string,
	title string,
	startedAt time.Time,
	endedAt *time.Time,
	durationMin int,
	totalVolumeKG float64,
	rawPayload json.RawMessage,
) (merged bool, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	// 1. Update if this Hevy workout was already imported
	var existingID int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM workouts WHERE user_id = $1 AND hevy_external_id = $2`,
		userID, hevyID,
	).Scan(&existingID)
	if err == nil {
		if _, err := tx.ExecContext(ctx, `
			UPDATE workouts
			SET title = $2, started_at = $3, ended_at = $4, duration_minutes = $5,
			    total_volume_kg = $6, raw_payload = $7, updated_at = NOW()
			WHERE id = $1`,
			existingID, title, startedAt, endedAt, durationMin, totalVolumeKG, rawPayload,
		); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	// 2. Search Garmin-only candidates within +-45 minutes for fusion
	rows, err := tx.QueryContext(ctx, `
		SELECT id, started_at, ended_at, COALESCE(activity_type, '')
		FROM workouts
		WHERE user_id = $1
		  AND source = 'garmin'
		  AND hevy_external_id IS NULL
		  AND started_at BETWEEN $2::timestamptz - INTERVAL '45 minutes' AND $2::timestamptz + INTERVAL '45 minutes'
		ORDER BY ABS(EXTRACT(EPOCH FROM (started_at - $2::timestamptz))) ASC`,
		userID, startedAt,
	)
	if err != nil {
		return false, err
	}
	var candidates []fusionCandidate
	for rows.Next() {
		var cand fusionCandidate
		var endNull sql.NullTime
		if err := rows.Scan(&cand.ID, &cand.StartedAt, &endNull, &cand.ActivityType); err != nil {
			rows.Close()
			return false, err
		}
		if endNull.Valid {
			cand.EndedAt = endNull.Time
		}
		candidates = append(candidates, cand)
	}
	rows.Close()

	var hevyEnd time.Time
	if endedAt != nil {
		hevyEnd = *endedAt
	}
	for _, cand := range candidates {
		if ShouldFuseWorkouts(startedAt, hevyEnd, cand.StartedAt, cand.EndedAt, cand.ActivityType) {
			if _, err := tx.ExecContext(ctx, `
				UPDATE workouts
				SET source = 'merged',
				    hevy_external_id = $2,
				    activity_type = COALESCE(NULLIF(activity_type, ''), 'strength'),
				    started_at = $3,
				    ended_at = $4,
				    duration_minutes = $5,
				    title = $6,
				    total_volume_kg = $7,
				    raw_payload = $8,
				    updated_at = NOW()
				WHERE id = $1`,
				cand.ID, hevyID, startedAt, endedAt, durationMin, title, totalVolumeKG, rawPayload,
			); err != nil {
				return false, err
			}
			return true, tx.Commit()
		}
	}

	// 3. Insert standalone Hevy workout
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO workouts (
			user_id, source, external_id, hevy_external_id, activity_type,
			started_at, ended_at, duration_minutes, title, total_volume_kg, raw_payload
		) VALUES (
			$1, 'hevy', $2, $3, 'strength',
			$4, $5, $6, $7, $8, $9
		)`,
		userID, "hevy:"+hevyID, hevyID, startedAt, endedAt, durationMin, title, totalVolumeKG, rawPayload,
	); err != nil {
		return false, err
	}

	return false, tx.Commit()
}

func (r *Repository) UpsertGarminWorkoutWithFusion(
	ctx context.Context,
	userID string,
	garminID string,
	activityType string,
	title string,
	startedAt time.Time,
	endedAt *time.Time,
	durationMin int,
	avgHR *int,
	calories *int,
	garminPayload json.RawMessage,
) (merged bool, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	// 1. Update if this Garmin activity already exists
	var existingID int64
	var existingSource string
	err = tx.QueryRowContext(ctx, `
		SELECT id, source FROM workouts WHERE user_id = $1 AND garmin_external_id = $2`,
		userID, garminID,
	).Scan(&existingID, &existingSource)
	if err == nil {
		if existingSource == "merged" {
			_, err = tx.ExecContext(ctx, `
				UPDATE workouts
				SET avg_hr = COALESCE($2, avg_hr),
				    calories_burned = COALESCE($3, calories_burned),
				    garmin_payload = $4,
				    updated_at = NOW()
				WHERE id = $1`,
				existingID, avgHR, calories, garminPayload,
			)
		} else {
			_, err = tx.ExecContext(ctx, `
				UPDATE workouts
				SET activity_type = $2, title = $3, started_at = $4, ended_at = $5,
				    duration_minutes = $6, avg_hr = $7, calories_burned = $8,
				    raw_payload = $9, garmin_payload = $9, updated_at = NOW()
				WHERE id = $1`,
				existingID, activityType, title, startedAt, endedAt, durationMin, avgHR, calories, garminPayload,
			)
		}
		if err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	// 2. Search Hevy-only candidates within +-45 minutes
	rows, err := tx.QueryContext(ctx, `
		SELECT id, started_at, ended_at, COALESCE(activity_type, '')
		FROM workouts
		WHERE user_id = $1
		  AND source = 'hevy'
		  AND garmin_external_id IS NULL
		  AND started_at BETWEEN $2::timestamptz - INTERVAL '45 minutes' AND $2::timestamptz + INTERVAL '45 minutes'
		ORDER BY ABS(EXTRACT(EPOCH FROM (started_at - $2::timestamptz))) ASC`,
		userID, startedAt,
	)
	if err != nil {
		return false, err
	}
	var candidates []fusionCandidate
	for rows.Next() {
		var cand fusionCandidate
		var endNull sql.NullTime
		if err := rows.Scan(&cand.ID, &cand.StartedAt, &endNull, &cand.ActivityType); err != nil {
			rows.Close()
			return false, err
		}
		if endNull.Valid {
			cand.EndedAt = endNull.Time
		}
		candidates = append(candidates, cand)
	}
	rows.Close()

	var garminEnd time.Time
	if endedAt != nil {
		garminEnd = *endedAt
	}
	for _, cand := range candidates {
		if ShouldFuseWorkouts(cand.StartedAt, cand.EndedAt, startedAt, garminEnd, activityType) {
			if _, err := tx.ExecContext(ctx, `
				UPDATE workouts
				SET source = 'merged',
				    garmin_external_id = $2,
				    avg_hr = COALESCE($3, avg_hr),
				    calories_burned = COALESCE($4, calories_burned),
				    garmin_payload = $5,
				    updated_at = NOW()
				WHERE id = $1`,
				cand.ID, garminID, avgHR, calories, garminPayload,
			); err != nil {
				return false, err
			}
			return true, tx.Commit()
		}
	}

	// 3. Insert standalone Garmin workout
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO workouts (
			user_id, source, external_id, garmin_external_id, activity_type,
			started_at, ended_at, duration_minutes, title, avg_hr, calories_burned,
			raw_payload, garmin_payload
		) VALUES (
			$1, 'garmin', $2, $3, $4,
			$5, $6, $7, $8, $9, $10,
			$11, $11
		)`,
		userID, "garmin:"+garminID, garminID, activityType,
		startedAt, endedAt, durationMin, title, avgHR, calories, garminPayload,
	); err != nil {
		return false, err
	}

	return false, tx.Commit()
}

func (r *Repository) UpsertDailyActivity(ctx context.Context, userID string, d GarminDailyPayload) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO daily_activity (user_id, activity_date, steps, active_kcal, sleep_minutes, resting_hr, synced_at)
		VALUES ($1, $2::date, $3, $4, $5, $6, NOW())
		ON CONFLICT (user_id, activity_date) DO UPDATE SET
			steps = EXCLUDED.steps,
			active_kcal = EXCLUDED.active_kcal,
			sleep_minutes = COALESCE(EXCLUDED.sleep_minutes, daily_activity.sleep_minutes),
			resting_hr = COALESCE(EXCLUDED.resting_hr, daily_activity.resting_hr),
			synced_at = NOW()`,
		userID, d.ActivityDate, d.Steps, d.ActiveKcal, d.SleepMinutes, d.RestingHR,
	)
	return err
}

// --- Read queries & Workout Plan CRUD ---

type rowScanner interface {
	Scan(dest ...any) error
}

func scanWorkout(s rowScanner) (Workout, error) {
	var w Workout
	var hevyID, garminID, actType, title sql.NullString
	var endedAt sql.NullTime
	var durMin, avgHR, cal sql.NullInt64
	var vol sql.NullFloat64
	var rawPayload, garminPayload []byte

	err := s.Scan(
		&w.ID, &w.UserID, &w.Source, &w.ExternalID, &hevyID, &garminID, &actType,
		&w.StartedAt, &endedAt, &durMin, &title, &vol, &avgHR, &cal,
		&rawPayload, &garminPayload, &w.CreatedAt, &w.UpdatedAt,
	)
	if err != nil {
		return w, err
	}
	if hevyID.Valid {
		w.HevyExternalID = &hevyID.String
	}
	if garminID.Valid {
		w.GarminExternalID = &garminID.String
	}
	if actType.Valid {
		w.ActivityType = &actType.String
	}
	if endedAt.Valid {
		t := endedAt.Time
		w.EndedAt = &t
	}
	if durMin.Valid {
		v := int(durMin.Int64)
		w.DurationMinutes = &v
	}
	if title.Valid {
		w.Title = &title.String
	}
	if vol.Valid {
		w.TotalVolumeKG = &vol.Float64
	}
	if avgHR.Valid {
		v := int(avgHR.Int64)
		w.AvgHR = &v
	}
	if cal.Valid {
		v := int(cal.Int64)
		w.CaloriesBurned = &v
	}
	if len(rawPayload) > 0 {
		w.RawPayload = json.RawMessage(rawPayload)
	} else {
		w.RawPayload = json.RawMessage(`{}`)
	}
	if len(garminPayload) > 0 {
		w.GarminPayload = json.RawMessage(garminPayload)
	}
	return w, nil
}

func (r *Repository) ListWorkouts(ctx context.Context, userID string, since time.Time, source string) ([]Workout, error) {
	query := `
		SELECT id, user_id::text, source, external_id, hevy_external_id, garmin_external_id, activity_type,
		       started_at, ended_at, duration_minutes, title, total_volume_kg, avg_hr, calories_burned,
		       raw_payload, garmin_payload, created_at, updated_at
		FROM workouts
		WHERE user_id = $1 AND started_at >= $2`
	args := []any{userID, since}
	if source != "" && source != "all" {
		query += ` AND source = $3`
		args = append(args, source)
	}
	query += ` ORDER BY started_at DESC, id DESC`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Workout, 0)
	for rows.Next() {
		w, err := scanWorkout(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, w)
	}
	return items, rows.Err()
}

func (r *Repository) GetWorkout(ctx context.Context, userID string, id int64) (*Workout, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, user_id::text, source, external_id, hevy_external_id, garmin_external_id, activity_type,
		       started_at, ended_at, duration_minutes, title, total_volume_kg, avg_hr, calories_burned,
		       raw_payload, garmin_payload, created_at, updated_at
		FROM workouts
		WHERE user_id = $1 AND id = $2`,
		userID, id,
	)
	w, err := scanWorkout(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkoutNotFound
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *Repository) ListDailyActivity(ctx context.Context, userID string, days int) ([]DailyActivity, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT TO_CHAR(activity_date, 'YYYY-MM-DD'), steps, active_kcal, sleep_minutes, resting_hr, synced_at
		FROM daily_activity
		WHERE user_id = $1 AND activity_date >= CURRENT_DATE - ($2::int - 1)
		ORDER BY activity_date DESC`,
		userID, days,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]DailyActivity, 0)
	for rows.Next() {
		var d DailyActivity
		var sleep, rhr sql.NullInt64
		if err := rows.Scan(&d.ActivityDate, &d.Steps, &d.ActiveKcal, &sleep, &rhr, &d.SyncedAt); err != nil {
			return nil, err
		}
		if sleep.Valid {
			v := int(sleep.Int64)
			d.SleepMinutes = &v
		}
		if rhr.Valid {
			v := int(rhr.Int64)
			d.RestingHR = &v
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

func (r *Repository) ListWorkoutPlans(ctx context.Context, userID string) ([]WorkoutPlanDay, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id::text, day_of_week, name, session_type, duration_minutes, default_rir, exercises, is_active, updated_at
		FROM workout_plans
		WHERE user_id = $1
		ORDER BY CASE day_of_week
			WHEN 'monday' THEN 1
			WHEN 'tuesday' THEN 2
			WHEN 'wednesday' THEN 3
			WHEN 'thursday' THEN 4
			WHEN 'friday' THEN 5
			WHEN 'saturday' THEN 6
			ELSE 7
		END`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]WorkoutPlanDay, 0)
	for rows.Next() {
		d, err := scanPlanDay(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

func (r *Repository) UpsertWorkoutPlanDay(ctx context.Context, d WorkoutPlanDay) (*WorkoutPlanDay, error) {
	exJSON, err := json.Marshal(d.Exercises)
	if err != nil {
		return nil, err
	}
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO workout_plans (user_id, day_of_week, name, session_type, duration_minutes, default_rir, exercises, is_active, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (user_id, day_of_week) DO UPDATE SET
			name = EXCLUDED.name,
			session_type = EXCLUDED.session_type,
			duration_minutes = EXCLUDED.duration_minutes,
			default_rir = EXCLUDED.default_rir,
			exercises = EXCLUDED.exercises,
			is_active = EXCLUDED.is_active,
			updated_at = NOW()
		RETURNING id, user_id::text, day_of_week, name, session_type, duration_minutes, default_rir, exercises, is_active, updated_at`,
		d.UserID, strings.ToLower(d.DayOfWeek), d.Name, d.SessionType, d.DurationMinutes, d.DefaultRIR, exJSON, d.IsActive,
	)
	saved, err := scanPlanDay(row)
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func (r *Repository) DeleteWorkoutPlanDay(ctx context.Context, userID, dayOfWeek string) error {
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM workout_plans WHERE user_id = $1 AND day_of_week = $2`,
		userID, strings.ToLower(strings.TrimSpace(dayOfWeek)),
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrWorkoutPlanNotFound
	}
	return nil
}

func scanPlanDay(s rowScanner) (WorkoutPlanDay, error) {
	var d WorkoutPlanDay
	var rir sql.NullString
	var exRaw []byte
	err := s.Scan(
		&d.ID, &d.UserID, &d.DayOfWeek, &d.Name, &d.SessionType,
		&d.DurationMinutes, &rir, &exRaw, &d.IsActive, &d.UpdatedAt,
	)
	if err != nil {
		return d, err
	}
	if rir.Valid {
		d.DefaultRIR = &rir.String
	}
	d.Exercises = []WorkoutPlanExercise{}
	if len(exRaw) > 0 {
		_ = json.Unmarshal(exRaw, &d.Exercises)
	}
	return d, nil
}
