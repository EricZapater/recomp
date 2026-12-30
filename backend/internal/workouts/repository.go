package workouts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrWorkoutNotFound     = errors.New("entrenament no trobat")
	ErrWorkoutPlanNotFound = errors.New("dia de rutina no trobat")
	ErrOAuthStateNotFound  = errors.New("estat OAuth invàlid o caducat")
)

// UserIntegrationSecrets stores encrypted credentials and enabled toggles for a user.
type UserIntegrationSecrets struct {
	UserID                 string
	HevyAPIKeyEnc          string
	HevyEnabled            bool
	HevyLastSyncAt         *time.Time
	GarminEmail            string
	GarminPasswordEnc      string
	GarminEnabled          bool
	GarminLastSyncAt       *time.Time
	GarminMFAPending       bool
	CorosServerURL         string
	CorosTokenEndpoint     string
	CorosClientID          string
	CorosClientSecretEnc   string
	CorosAccessTokenEnc    string
	CorosRefreshTokenEnc   string
	CorosEnabled           bool
	CorosTokenExpiresAt    *time.Time
	CorosLastSyncAt        *time.Time
	HealthIngestTokenHash  string
	HealthIngestTokenEnc   string
	HealthConnectEnabled   bool
	HealthIngestLastSyncAt *time.Time
	SyncSources            SyncSources
}

// OAuthState holds temporary PKCE/DCR state while a user completes OAuth authorization.
type OAuthState struct {
	State           string
	UserID          string
	Provider        string
	CodeVerifier    string
	RedirectURI     string
	ClientID        string
	ClientSecretEnc string
	TokenEndpoint   string
	MCPURL          string
	ExpiresAt       time.Time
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
	var cServerURL, cTokenEndpoint, cClientID, cClientSecretEnc, cAccessEnc, cRefreshEnc sql.NullString
	var hHash, hEnc sql.NullString
	var hevySync, gSync, cExp, cSync, hSync sql.NullTime
	var syncSourcesRaw []byte

	err := r.db.QueryRowContext(ctx, `
		SELECT user_id::text, hevy_api_key_enc, hevy_enabled, hevy_last_sync_at,
		       garmin_email, garmin_password_enc, garmin_enabled, garmin_last_sync_at, garmin_mfa_pending,
		       coros_server_url, coros_token_endpoint, coros_client_id, coros_client_secret_enc,
		       coros_access_token_enc, coros_refresh_token_enc, coros_enabled, coros_token_expires_at, coros_last_sync_at,
		       health_ingest_token_hash, health_ingest_token_enc, health_connect_enabled, health_ingest_last_sync_at,
		       sync_sources
		FROM user_integrations
		WHERE user_id = $1`,
		userID,
	).Scan(
		&s.UserID, &hevyEnc, &s.HevyEnabled, &hevySync,
		&gEmail, &gPassEnc, &s.GarminEnabled, &gSync, &s.GarminMFAPending,
		&cServerURL, &cTokenEndpoint, &cClientID, &cClientSecretEnc,
		&cAccessEnc, &cRefreshEnc, &s.CorosEnabled, &cExp, &cSync,
		&hHash, &hEnc, &s.HealthConnectEnabled, &hSync,
		&syncSourcesRaw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return &UserIntegrationSecrets{
			UserID:               userID,
			HevyEnabled:          true,
			GarminEnabled:        true,
			CorosEnabled:         true,
			HealthConnectEnabled: true,
			SyncSources:          ResolveSyncSources(nil, true, true, true, true),
		}, nil
	}
	if err != nil {
		return nil, err
	}
	s.SyncSources = ResolveSyncSources(syncSourcesRaw, s.HevyEnabled, s.GarminEnabled, s.CorosEnabled, s.HealthConnectEnabled)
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
	if cServerURL.Valid {
		s.CorosServerURL = cServerURL.String
	}
	if cTokenEndpoint.Valid {
		s.CorosTokenEndpoint = cTokenEndpoint.String
	}
	if cClientID.Valid {
		s.CorosClientID = cClientID.String
	}
	if cClientSecretEnc.Valid {
		s.CorosClientSecretEnc = cClientSecretEnc.String
	}
	if cAccessEnc.Valid {
		s.CorosAccessTokenEnc = cAccessEnc.String
	}
	if cRefreshEnc.Valid {
		s.CorosRefreshTokenEnc = cRefreshEnc.String
	}
	if cExp.Valid {
		t := cExp.Time
		s.CorosTokenExpiresAt = &t
	}
	if cSync.Valid {
		t := cSync.Time
		s.CorosLastSyncAt = &t
	}
	if hHash.Valid {
		s.HealthIngestTokenHash = hHash.String
	}
	if hEnc.Valid {
		s.HealthIngestTokenEnc = hEnc.String
	}
	if hSync.Valid {
		t := hSync.Time
		s.HealthIngestLastSyncAt = &t
	}
	return &s, nil
}

func (r *Repository) ListActiveUsersWithHevy(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT ui.user_id::text
		FROM user_integrations ui
		JOIN users u ON u.id = ui.user_id
		WHERE u.is_active = TRUE
		  AND ui.hevy_enabled = TRUE
		  AND ui.hevy_api_key_enc IS NOT NULL AND ui.hevy_api_key_enc <> ''`)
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
		  AND ui.garmin_enabled = TRUE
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

func (r *Repository) ListActiveUsersWithCoros(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT ui.user_id::text
		FROM user_integrations ui
		JOIN users u ON u.id = ui.user_id
		WHERE u.is_active = TRUE
		  AND ui.coros_enabled = TRUE
		  AND ui.coros_access_token_enc IS NOT NULL AND ui.coros_access_token_enc <> ''`)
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

func (r *Repository) SaveCorosTokens(
	ctx context.Context,
	userID, serverURL, tokenEndpoint, clientID, clientSecretEnc, accessTokenEnc, refreshTokenEnc string,
	expiresAt *time.Time,
) error {
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO user_integrations (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE user_integrations
		SET coros_server_url = $2,
		    coros_token_endpoint = $3,
		    coros_client_id = $4,
		    coros_client_secret_enc = NULLIF($5, ''),
		    coros_access_token_enc = $6,
		    coros_refresh_token_enc = COALESCE(NULLIF($7, ''), coros_refresh_token_enc),
		    coros_token_expires_at = $8,
		    coros_last_error = NULL,
		    updated_at = NOW()
		WHERE user_id = $1`,
		userID, serverURL, tokenEndpoint, clientID, clientSecretEnc, accessTokenEnc, refreshTokenEnc, expiresAt,
	)
	return err
}

func (r *Repository) MarkCorosSyncResult(ctx context.Context, userID string, syncErr error) {
	if syncErr != nil {
		_, _ = r.db.ExecContext(ctx, `
			UPDATE user_integrations
			SET coros_last_error = $2, updated_at = NOW()
			WHERE user_id = $1`, userID, syncErr.Error())
		return
	}
	_, _ = r.db.ExecContext(ctx, `
		UPDATE user_integrations
		SET coros_last_sync_at = NOW(), coros_last_error = NULL, updated_at = NOW()
		WHERE user_id = $1`, userID)
}

func (r *Repository) ClearCorosIntegration(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE user_integrations
		SET coros_server_url = NULL,
		    coros_token_endpoint = NULL,
		    coros_client_id = NULL,
		    coros_client_secret_enc = NULL,
		    coros_access_token_enc = NULL,
		    coros_refresh_token_enc = NULL,
		    coros_token_expires_at = NULL,
		    coros_last_error = NULL,
		    updated_at = NOW()
		WHERE user_id = $1`, userID)
	return err
}

func (r *Repository) SaveOAuthState(ctx context.Context, st OAuthState) error {
	_, _ = r.db.ExecContext(ctx, `DELETE FROM oauth_states WHERE expires_at < NOW()`)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO oauth_states (
			state, user_id, provider, code_verifier, redirect_uri,
			client_id, client_secret_enc, token_endpoint, mcp_url, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10)`,
		st.State, st.UserID, st.Provider, st.CodeVerifier, st.RedirectURI,
		st.ClientID, st.ClientSecretEnc, st.TokenEndpoint, st.MCPURL, st.ExpiresAt,
	)
	return err
}

func (r *Repository) ConsumeOAuthState(ctx context.Context, state string) (*OAuthState, error) {
	var st OAuthState
	var sec sql.NullString
	err := r.db.QueryRowContext(ctx, `
		DELETE FROM oauth_states
		WHERE state = $1 AND expires_at > NOW()
		RETURNING state, user_id::text, provider, code_verifier, redirect_uri,
		          client_id, client_secret_enc, token_endpoint, mcp_url, expires_at`,
		state,
	).Scan(
		&st.State, &st.UserID, &st.Provider, &st.CodeVerifier, &st.RedirectURI,
		&st.ClientID, &sec, &st.TokenEndpoint, &st.MCPURL, &st.ExpiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOAuthStateNotFound
	}
	if err != nil {
		return nil, err
	}
	if sec.Valid {
		st.ClientSecretEnc = sec.String
	}
	return &st, nil
}

func (r *Repository) SetHealthIngestToken(ctx context.Context, userID, tokenHash, tokenEnc string) error {
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO user_integrations (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE user_integrations
		SET health_ingest_token_hash = $2,
		    health_ingest_token_enc = $3,
		    health_ingest_last_error = NULL,
		    updated_at = NOW()
		WHERE user_id = $1`, userID, tokenHash, tokenEnc)
	return err
}

func (r *Repository) ClearHealthIngestToken(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE user_integrations
		SET health_ingest_token_hash = NULL,
		    health_ingest_token_enc = NULL,
		    health_ingest_last_error = NULL,
		    updated_at = NOW()
		WHERE user_id = $1`, userID)
	return err
}

func (r *Repository) FindUserByHealthIngestTokenHash(ctx context.Context, tokenHash string) (string, bool, error) {
	var userID string
	var enabled bool
	err := r.db.QueryRowContext(ctx, `
		SELECT ui.user_id::text, ui.health_connect_enabled
		FROM user_integrations ui
		JOIN users u ON u.id = ui.user_id
		WHERE u.is_active = TRUE AND ui.health_ingest_token_hash = $1`,
		tokenHash,
	).Scan(&userID, &enabled)
	if err != nil {
		return "", false, err
	}
	return userID, enabled, nil
}

func (r *Repository) MarkHealthIngestSyncResult(ctx context.Context, userID string, syncErr error) {
	if syncErr != nil {
		_, _ = r.db.ExecContext(ctx, `
			UPDATE user_integrations
			SET health_ingest_last_error = $2, updated_at = NOW()
			WHERE user_id = $1`, userID, syncErr.Error())
		return
	}
	_, _ = r.db.ExecContext(ctx, `
		UPDATE user_integrations
		SET health_ingest_last_sync_at = NOW(), health_ingest_last_error = NULL, updated_at = NOW()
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

	// 2. Search wearable-only candidates within +-45 minutes for fusion
	rows, err := tx.QueryContext(ctx, `
		SELECT id, started_at, ended_at, COALESCE(activity_type, '')
		FROM workouts
		WHERE user_id = $1
		  AND source IN ('garmin', 'coros', 'health_connect')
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
				SET wearable_source = COALESCE(wearable_source, source),
				    source = 'merged',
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

func wearableExtColumn(provider string) (string, error) {
	switch provider {
	case "garmin":
		return "garmin_external_id", nil
	case "coros":
		return "coros_external_id", nil
	case "health_connect":
		return "health_connect_external_id", nil
	default:
		return "", fmt.Errorf("proveïdor wearable no vàlid: %s", provider)
	}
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
	return r.UpsertWearableWorkoutWithFusion(
		ctx, userID, "garmin", garminID, activityType, title,
		startedAt, endedAt, durationMin, avgHR, calories, garminPayload,
	)
}

func (r *Repository) UpsertWearableWorkoutWithFusion(
	ctx context.Context,
	userID string,
	provider string,
	extID string,
	activityType string,
	title string,
	startedAt time.Time,
	endedAt *time.Time,
	durationMin int,
	avgHR *int,
	calories *int,
	wearablePayload json.RawMessage,
) (merged bool, err error) {
	extCol, err := wearableExtColumn(provider)
	if err != nil {
		return false, err
	}
	if len(wearablePayload) == 0 {
		wearablePayload = json.RawMessage(`{}`)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	// 1. Update if this wearable activity already exists
	var existingID int64
	var existingSource string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT id, source FROM workouts WHERE user_id = $1 AND %s = $2`, extCol),
		userID, extID,
	).Scan(&existingID, &existingSource)
	if err == nil {
		if existingSource == "merged" {
			_, err = tx.ExecContext(ctx, `
				UPDATE workouts
				SET wearable_source = COALESCE(wearable_source, $2),
				    avg_hr = COALESCE($3, avg_hr),
				    calories_burned = COALESCE($4, calories_burned),
				    garmin_payload = $5,
				    updated_at = NOW()
				WHERE id = $1`,
				existingID, provider, avgHR, calories, wearablePayload,
			)
		} else {
			_, err = tx.ExecContext(ctx, `
				UPDATE workouts
				SET wearable_source = $2,
				    activity_type = $3, title = $4, started_at = $5, ended_at = $6,
				    duration_minutes = $7, avg_hr = $8, calories_burned = $9,
				    raw_payload = $10, garmin_payload = $10, updated_at = NOW()
				WHERE id = $1`,
				existingID, provider, activityType, title, startedAt, endedAt, durationMin, avgHR, calories, wearablePayload,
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

	// 2. Search Hevy and other wearable candidates within +-45 minutes for fusion/deduplication
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT id, source, started_at, ended_at, COALESCE(activity_type, '')
		FROM workouts
		WHERE user_id = $1
		  AND source IN ('hevy', 'garmin', 'coros', 'health_connect', 'merged')
		  AND %s IS NULL
		  AND started_at BETWEEN $2::timestamptz - INTERVAL '45 minutes' AND $2::timestamptz + INTERVAL '45 minutes'
		ORDER BY (CASE WHEN source = 'hevy' THEN 0 ELSE 1 END) ASC,
		         ABS(EXTRACT(EPOCH FROM (started_at - $2::timestamptz))) ASC`, extCol),
		userID, startedAt,
	)
	if err != nil {
		return false, err
	}
	type wearableCandidate struct {
		fusionCandidate
		Source string
	}
	var candidates []wearableCandidate
	for rows.Next() {
		var cand wearableCandidate
		var endNull sql.NullTime
		if err := rows.Scan(&cand.ID, &cand.Source, &cand.StartedAt, &endNull, &cand.ActivityType); err != nil {
			rows.Close()
			return false, err
		}
		if endNull.Valid {
			cand.EndedAt = endNull.Time
		}
		candidates = append(candidates, cand)
	}
	rows.Close()

	var wearableEnd time.Time
	if endedAt != nil {
		wearableEnd = *endedAt
	}
	for _, cand := range candidates {
		shouldFuse := false
		if cand.Source == "hevy" {
			shouldFuse = ShouldFuseWorkouts(cand.StartedAt, cand.EndedAt, startedAt, wearableEnd, activityType)
		} else {
			sameCategory := IsWearableStrengthType(cand.ActivityType) == IsWearableStrengthType(activityType)
			diff := cand.StartedAt.Sub(startedAt)
			if diff < 0 {
				diff = -diff
			}
			if sameCategory && (diff <= 15*time.Minute || overlapDuration(cand.StartedAt, cand.EndedAt, startedAt, wearableEnd) >= 15*time.Minute) {
				shouldFuse = true
			}
		}
		if shouldFuse {
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
				UPDATE workouts
				SET source = 'merged',
				    wearable_source = COALESCE(wearable_source, $2),
				    %s = $3,
				    avg_hr = COALESCE($4, avg_hr),
				    calories_burned = COALESCE($5, calories_burned),
				    garmin_payload = COALESCE(garmin_payload, $6),
				    updated_at = NOW()
				WHERE id = $1`, extCol),
				cand.ID, provider, extID, avgHR, calories, wearablePayload,
			); err != nil {
				return false, err
			}
			return true, tx.Commit()
		}
	}

	// 3. Insert standalone wearable workout
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO workouts (
			user_id, source, wearable_source, external_id, %s, activity_type,
			started_at, ended_at, duration_minutes, title, avg_hr, calories_burned,
			raw_payload, garmin_payload
		) VALUES (
			$1, $2, $2, $3, $4, $5,
			$6, $7, $8, $9, $10, $11,
			$12, $12
		)`, extCol),
		userID, provider, provider+":"+extID, extID, activityType,
		startedAt, endedAt, durationMin, title, avgHR, calories, wearablePayload,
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
			steps = CASE WHEN EXCLUDED.steps > 0 THEN EXCLUDED.steps ELSE daily_activity.steps END,
			active_kcal = CASE WHEN EXCLUDED.active_kcal > 0 THEN EXCLUDED.active_kcal ELSE daily_activity.active_kcal END,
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
	var hevyID, garminID, corosID, hcID, wearableSrc, actType, title sql.NullString
	var endedAt sql.NullTime
	var durMin, avgHR, cal sql.NullInt64
	var vol sql.NullFloat64
	var rawPayload, garminPayload []byte

	err := s.Scan(
		&w.ID, &w.UserID, &w.Source, &w.ExternalID, &hevyID, &garminID, &corosID, &hcID, &wearableSrc, &actType,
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
	if corosID.Valid {
		w.CorosExternalID = &corosID.String
	}
	if hcID.Valid {
		w.HealthConnectExternalID = &hcID.String
	}
	if wearableSrc.Valid {
		w.WearableSource = &wearableSrc.String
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
		SELECT id, user_id::text, source, external_id, hevy_external_id, garmin_external_id,
		       coros_external_id, health_connect_external_id, wearable_source, activity_type,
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
		SELECT id, user_id::text, source, external_id, hevy_external_id, garmin_external_id,
		       coros_external_id, health_connect_external_id, wearable_source, activity_type,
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

func (r *Repository) CreateManualWorkout(
	ctx context.Context,
	userID, extID, activityType, title string,
	startedAt time.Time,
	endedAt *time.Time,
	durationMin int,
	avgHR, calories *int,
	rawPayload json.RawMessage,
) (*Workout, error) {
	if len(rawPayload) == 0 {
		rawPayload = json.RawMessage(`{}`)
	}
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO workouts (
			user_id, source, external_id, activity_type,
			started_at, ended_at, duration_minutes, title, avg_hr, calories_burned, raw_payload
		) VALUES (
			$1, 'manual', $2, $3,
			$4, $5, $6, $7, $8, $9, $10
		)
		RETURNING id, user_id::text, source, external_id, hevy_external_id, garmin_external_id,
		          coros_external_id, health_connect_external_id, wearable_source, activity_type,
		          started_at, ended_at, duration_minutes, title, total_volume_kg, avg_hr, calories_burned,
		          raw_payload, garmin_payload, created_at, updated_at`,
		userID, "manual:"+extID, activityType, startedAt, endedAt, durationMin, title, avgHR, calories, rawPayload,
	)
	w, err := scanWorkout(row)
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *Repository) DeleteManualWorkout(ctx context.Context, userID string, id int64) error {
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM workouts WHERE user_id = $1 AND id = $2 AND source = 'manual'`,
		userID, id,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrWorkoutNotFound
	}
	return nil
}

func (r *Repository) UpsertManualDailyActivity(ctx context.Context, userID, dateStr string, in UpsertManualDailyActivityInput) (*DailyActivity, error) {
	hasSteps := in.Steps != nil
	stepsVal := 0
	if in.Steps != nil {
		stepsVal = *in.Steps
	}
	hasKcal := in.ActiveKcal != nil
	kcalVal := 0
	if in.ActiveKcal != nil {
		kcalVal = *in.ActiveKcal
	}

	var d DailyActivity
	var sleep, rhr sql.NullInt64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO daily_activity (user_id, activity_date, steps, active_kcal, sleep_minutes, resting_hr, synced_at)
		VALUES ($1, $2::date, $4, $6, $7, $8, NOW())
		ON CONFLICT (user_id, activity_date) DO UPDATE SET
			steps = CASE WHEN $3 THEN EXCLUDED.steps ELSE daily_activity.steps END,
			active_kcal = CASE WHEN $5 THEN EXCLUDED.active_kcal ELSE daily_activity.active_kcal END,
			sleep_minutes = COALESCE(EXCLUDED.sleep_minutes, daily_activity.sleep_minutes),
			resting_hr = COALESCE(EXCLUDED.resting_hr, daily_activity.resting_hr),
			synced_at = NOW()
		RETURNING TO_CHAR(activity_date, 'YYYY-MM-DD'), steps, active_kcal, sleep_minutes, resting_hr, synced_at`,
		userID, dateStr, hasSteps, stepsVal, hasKcal, kcalVal, in.SleepMinutes, in.RestingHR,
	).Scan(&d.ActivityDate, &d.Steps, &d.ActiveKcal, &sleep, &rhr, &d.SyncedAt)
	if err != nil {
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
	return &d, nil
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
		SELECT id, user_id::text, day_of_week, name, session_type, duration_minutes, default_rir, exercises, hevy_routine_id, is_active, updated_at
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

func (r *Repository) GetDayWorkoutPlanByWeekday(ctx context.Context, userID, dayOfWeek string) (*WorkoutPlanDay, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, user_id::text, day_of_week, name, session_type, duration_minutes, default_rir, exercises, hevy_routine_id, is_active, updated_at
		FROM workout_plans
		WHERE user_id = $1 AND day_of_week = $2 AND is_active = TRUE`,
		userID, strings.ToLower(strings.TrimSpace(dayOfWeek)),
	)
	d, err := scanPlanDay(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *Repository) UpsertWorkoutPlanDay(ctx context.Context, d WorkoutPlanDay) (*WorkoutPlanDay, error) {
	exJSON, err := json.Marshal(d.Exercises)
	if err != nil {
		return nil, err
	}
	var hevyID any
	if d.HevyRoutineID != nil && strings.TrimSpace(*d.HevyRoutineID) != "" {
		hevyID = strings.TrimSpace(*d.HevyRoutineID)
	}
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO workout_plans (user_id, day_of_week, name, session_type, duration_minutes, default_rir, exercises, hevy_routine_id, is_active, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		ON CONFLICT (user_id, day_of_week) DO UPDATE SET
			name = EXCLUDED.name,
			session_type = EXCLUDED.session_type,
			duration_minutes = EXCLUDED.duration_minutes,
			default_rir = EXCLUDED.default_rir,
			exercises = EXCLUDED.exercises,
			hevy_routine_id = EXCLUDED.hevy_routine_id,
			is_active = EXCLUDED.is_active,
			updated_at = NOW()
		RETURNING id, user_id::text, day_of_week, name, session_type, duration_minutes, default_rir, exercises, hevy_routine_id, is_active, updated_at`,
		d.UserID, strings.ToLower(d.DayOfWeek), d.Name, d.SessionType, d.DurationMinutes, d.DefaultRIR, exJSON, hevyID, d.IsActive,
	)
	saved, err := scanPlanDay(row)
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func (r *Repository) DeleteAllWorkoutPlans(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM workout_plans WHERE user_id = $1`, userID)
	return err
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

func (r *Repository) GetWorkoutPlanConfig(ctx context.Context, userID string) (WorkoutPlanConfig, error) {
	cfg := WorkoutPlanConfig{
		Mode:              PlanModeManual,
		AutoSyncExercises: true,
	}
	var raw []byte
	err := r.db.QueryRowContext(ctx, `
		SELECT workout_plan_config
		FROM user_settings
		WHERE user_id = $1`,
		userID,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if len(raw) > 0 && string(raw) != "{}" && string(raw) != "null" {
		if unErr := json.Unmarshal(raw, &cfg); unErr != nil {
			return WorkoutPlanConfig{Mode: PlanModeManual, AutoSyncExercises: true}, nil
		}
	}
	switch cfg.Mode {
	case PlanModeHevyRotation, PlanModeHevyFixed, PlanModeHevyTrainer, PlanModeManual:
	default:
		cfg.Mode = PlanModeManual
	}
	return cfg, nil
}

func (r *Repository) SaveWorkoutPlanConfig(ctx context.Context, userID string, cfg WorkoutPlanConfig) error {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO user_settings (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return err
	}
	payload, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		UPDATE user_settings
		SET workout_plan_config = $2,
		    updated_at = NOW()
		WHERE user_id = $1`,
		userID, payload,
	)
	return err
}

func (r *Repository) ListRecentHevyWorkouts(ctx context.Context, userID string, since time.Time, limit int) ([]Workout, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id::text, source, external_id, hevy_external_id, garmin_external_id,
		       coros_external_id, health_connect_external_id, wearable_source,
		       activity_type, started_at, ended_at, duration_minutes, title,
		       total_volume_kg, avg_hr, calories_burned, raw_payload, garmin_payload,
		       created_at, updated_at
		FROM workouts
		WHERE user_id = $1
		  AND source IN ('hevy', 'merged')
		  AND hevy_external_id IS NOT NULL
		  AND started_at >= $2
		ORDER BY started_at DESC
		LIMIT $3`,
		userID, since, limit,
	)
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

func scanPlanDay(s rowScanner) (WorkoutPlanDay, error) {
	var d WorkoutPlanDay
	var rir, hevyID sql.NullString
	var exRaw []byte
	err := s.Scan(
		&d.ID, &d.UserID, &d.DayOfWeek, &d.Name, &d.SessionType,
		&d.DurationMinutes, &rir, &exRaw, &hevyID, &d.IsActive, &d.UpdatedAt,
	)
	if err != nil {
		return d, err
	}
	if rir.Valid {
		d.DefaultRIR = &rir.String
	}
	if hevyID.Valid && strings.TrimSpace(hevyID.String) != "" {
		d.HevyRoutineID = &hevyID.String
	}
	d.Exercises = []WorkoutPlanExercise{}
	if len(exRaw) > 0 {
		_ = json.Unmarshal(exRaw, &d.Exercises)
	}
	return d, nil
}
