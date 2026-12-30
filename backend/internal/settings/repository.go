package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Milestone represents a user target weight/date checkpoint.
type Milestone struct {
	Label         string   `json:"label"`
	TargetDate    string   `json:"target_date,omitempty"`
	TargetWeight  *float64 `json:"target_weight_kg,omitempty"`
	TargetBodyFat *float64 `json:"target_body_fat_pct,omitempty"`
}

// AIProvidersAvailable tells the frontend which AI providers are configured on the server.
type AIProvidersAvailable struct {
	Gemini     bool `json:"gemini"`
	Cloudflare bool `json:"cloudflare"`
}

// NutritionDayTargets configures optional training-day vs rest-day macro deltas and preset label.
type NutritionDayTargets struct {
	Enabled              bool   `json:"enabled"`
	Preset               string `json:"preset,omitempty"`
	TrainingKcalDelta    int    `json:"training_kcal_delta"`
	TrainingCarbsDelta   int    `json:"training_carbs_delta"`
	TrainingProteinDelta int    `json:"training_protein_delta"`
	TrainingFatDelta     int    `json:"training_fat_delta"`
}

// UserSettings mirrors the user_settings table.
type UserSettings struct {
	UserID                 string                `json:"user_id"`
	Sex                    *string               `json:"sex"`
	Age                    *int                  `json:"age"`
	HeightCM               *int                  `json:"height_cm"`
	InitialWeightKG        *float64              `json:"initial_weight_kg"`
	InitialBodyFatPct      *float64              `json:"initial_body_fat_pct"`
	GoalSummary            *string               `json:"goal_summary"`
	Milestones             []Milestone           `json:"milestones"`
	KcalTarget             int                   `json:"kcal_target"`
	ProteinGTarget         int                   `json:"protein_g_target"`
	CarbsGTarget           int                   `json:"carbs_g_target"`
	FatGTarget             int                   `json:"fat_g_target"`
	NutritionDayTargets    NutritionDayTargets   `json:"nutrition_day_targets"`
	StepsTarget            int                   `json:"steps_target"`
	StrengthSessionsTarget int                   `json:"strength_sessions_target"`
	CardioSessionsTarget   int                   `json:"cardio_sessions_target"`
	Timezone               string                `json:"timezone"`
	RemindersEnabled       bool                  `json:"reminders_enabled"`
	RemindersPausedUntil   *string               `json:"reminders_paused_until"`
	ReminderConfig         json.RawMessage       `json:"reminder_config"`
	AIMode                 string                `json:"ai_mode"`
	AIProvidersAvailable   *AIProvidersAvailable `json:"ai_providers_available,omitempty"`
	LeaderboardOptIn       bool                  `json:"leaderboard_opt_in"`
	LeaderboardAlias       *string               `json:"leaderboard_alias"`
	NutritionistNotes      *string               `json:"nutritionist_notes"`
	UpdatedAt              time.Time             `json:"updated_at"`
}

// SyncSources configures which providers feed each training/activity domain.
type SyncSources struct {
	Strength      []string `json:"strength"`
	Cardio        []string `json:"cardio"`
	DailyActivity []string `json:"daily_activity"`
}

func resolveSettingsSyncSources(raw []byte, hevyEnabled, garminEnabled, corosEnabled, hcEnabled bool) SyncSources {
	var parsed struct {
		Strength      *[]string `json:"strength"`
		Cardio        *[]string `json:"cardio"`
		DailyActivity *[]string `json:"daily_activity"`
	}
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &parsed)
	}
	clean := func(items []string, allow map[string]bool) []string {
		seen := make(map[string]bool, len(items))
		out := make([]string, 0, len(items))
		for _, v := range items {
			if allow[v] && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
		return out
	}
	allowStr := map[string]bool{"hevy": true, "garmin": true, "coros": true, "health_connect": true, "manual": true}
	allowWear := map[string]bool{"garmin": true, "coros": true, "health_connect": true, "manual": true}

	defStr := []string{}
	if hevyEnabled {
		defStr = append(defStr, "hevy")
	}
	if garminEnabled {
		defStr = append(defStr, "garmin")
	}
	if corosEnabled {
		defStr = append(defStr, "coros")
	}
	if hcEnabled {
		defStr = append(defStr, "health_connect")
	}
	defStr = append(defStr, "manual")

	defWear := []string{}
	if garminEnabled {
		defWear = append(defWear, "garmin")
	}
	if corosEnabled {
		defWear = append(defWear, "coros")
	}
	if hcEnabled {
		defWear = append(defWear, "health_connect")
	}
	defWear = append(defWear, "manual")

	res := SyncSources{Strength: defStr, Cardio: defWear, DailyActivity: defWear}
	if parsed.Strength != nil {
		res.Strength = clean(*parsed.Strength, allowStr)
	}
	if parsed.Cardio != nil {
		res.Cardio = clean(*parsed.Cardio, allowWear)
	}
	if parsed.DailyActivity != nil {
		res.DailyActivity = clean(*parsed.DailyActivity, allowWear)
	}
	return res
}

func (s SyncSources) sanitize() SyncSources {
	clean := func(items []string, allow map[string]bool) []string {
		seen := make(map[string]bool, len(items))
		out := make([]string, 0, len(items))
		for _, v := range items {
			if allow[v] && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
		return out
	}
	allowStr := map[string]bool{"hevy": true, "garmin": true, "coros": true, "health_connect": true, "manual": true}
	allowWear := map[string]bool{"garmin": true, "coros": true, "health_connect": true, "manual": true}
	return SyncSources{
		Strength:      clean(s.Strength, allowStr),
		Cardio:        clean(s.Cardio, allowWear),
		DailyActivity: clean(s.DailyActivity, allowWear),
	}
}

func (s SyncSources) hasProvider(provider string) bool {
	for _, list := range [][]string{s.Strength, s.Cardio, s.DailyActivity} {
		for _, v := range list {
			if v == provider {
				return true
			}
		}
	}
	return false
}

// IntegrationsStatus exposes non-secret integration configuration and sync health.
type IntegrationsStatus struct {
	HevyConfigured          bool        `json:"hevy_configured"`
	HevyEnabled             bool        `json:"hevy_enabled"`
	HevyLastSyncAt          *time.Time  `json:"hevy_last_sync_at"`
	HevyLastError           *string     `json:"hevy_last_error"`
	GarminConfigured        bool        `json:"garmin_configured"`
	GarminEnabled           bool        `json:"garmin_enabled"`
	GarminEmail             *string     `json:"garmin_email"`
	GarminLastSyncAt        *time.Time  `json:"garmin_last_sync_at"`
	GarminLastError         *string     `json:"garmin_last_error"`
	GarminMFAPending        bool        `json:"garmin_mfa_pending"`
	CorosConfigured         bool        `json:"coros_configured"`
	CorosEnabled            bool        `json:"coros_enabled"`
	CorosLastSyncAt         *time.Time  `json:"coros_last_sync_at"`
	CorosLastError          *string     `json:"coros_last_error"`
	HealthConnectConfigured bool        `json:"health_connect_configured"`
	HealthConnectEnabled    bool        `json:"health_connect_enabled"`
	HealthConnectLastSyncAt *time.Time  `json:"health_connect_last_sync_at"`
	HealthConnectLastError  *string     `json:"health_connect_last_error"`
	SyncSources             SyncSources `json:"sync_sources"`
	UpdatedAt               time.Time   `json:"updated_at"`
}

// UpdateIntegrationsParams captures credential and toggle changes for user_integrations.
type UpdateIntegrationsParams struct {
	HevyKeyEnc           *string
	ClearHevy            bool
	GarminEmail          *string
	GarminPassEnc        *string
	ClearGarmin          bool
	HevyEnabled          *bool
	GarminEnabled        *bool
	CorosEnabled         *bool
	HealthConnectEnabled *bool
	SyncSources          *SyncSources
}

// Repository manages persistence for user_settings, user_integrations, and default imports.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a settings Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetSettings(ctx context.Context, userID string) (*UserSettings, error) {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO user_settings (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return nil, err
	}

	var s UserSettings
	var sex, goalSummary, pausedUntil, lbAlias, nutriNotes sql.NullString
	var age, height sql.NullInt64
	var initWeight, initFat sql.NullFloat64
	var milestonesRaw, reminderConfigRaw, dayTargetsRaw []byte

	err := r.db.QueryRowContext(ctx, `
		SELECT user_id::text, sex, age, height_cm, initial_weight_kg, initial_body_fat_pct,
		       goal_summary, milestones, kcal_target, protein_g_target, carbs_g_target,
		       fat_g_target, nutrition_day_targets, steps_target, strength_sessions_target, cardio_sessions_target, timezone,
		       reminders_enabled, TO_CHAR(reminders_paused_until, 'YYYY-MM-DD'),
		       reminder_config, ai_mode, leaderboard_opt_in, leaderboard_alias, nutritionist_notes, updated_at
		FROM user_settings
		WHERE user_id = $1`,
		userID,
	).Scan(
		&s.UserID, &sex, &age, &height, &initWeight, &initFat,
		&goalSummary, &milestonesRaw, &s.KcalTarget, &s.ProteinGTarget, &s.CarbsGTarget,
		&s.FatGTarget, &dayTargetsRaw, &s.StepsTarget, &s.StrengthSessionsTarget, &s.CardioSessionsTarget, &s.Timezone,
		&s.RemindersEnabled, &pausedUntil, &reminderConfigRaw, &s.AIMode,
		&s.LeaderboardOptIn, &lbAlias, &nutriNotes, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if sex.Valid {
		s.Sex = &sex.String
	}
	if age.Valid {
		v := int(age.Int64)
		s.Age = &v
	}
	if height.Valid {
		v := int(height.Int64)
		s.HeightCM = &v
	}
	if initWeight.Valid {
		s.InitialWeightKG = &initWeight.Float64
	}
	if initFat.Valid {
		s.InitialBodyFatPct = &initFat.Float64
	}
	if goalSummary.Valid {
		s.GoalSummary = &goalSummary.String
	}
	if pausedUntil.Valid {
		s.RemindersPausedUntil = &pausedUntil.String
	}
	if lbAlias.Valid {
		s.LeaderboardAlias = &lbAlias.String
	}
	if nutriNotes.Valid {
		s.NutritionistNotes = &nutriNotes.String
	}
	s.Milestones = []Milestone{}
	if len(milestonesRaw) > 0 {
		_ = json.Unmarshal(milestonesRaw, &s.Milestones)
	}
	if len(reminderConfigRaw) > 0 {
		s.ReminderConfig = reminderConfigRaw
	} else {
		s.ReminderConfig = json.RawMessage(`{}`)
	}
	if len(dayTargetsRaw) > 0 && string(dayTargetsRaw) != "{}" && string(dayTargetsRaw) != "null" {
		_ = json.Unmarshal(dayTargetsRaw, &s.NutritionDayTargets)
	}

	return &s, nil
}

func (r *Repository) UpsertSettings(ctx context.Context, s *UserSettings) (*UserSettings, error) {
	milestonesJSON, err := json.Marshal(s.Milestones)
	if err != nil {
		return nil, err
	}
	dayTargetsJSON, err := json.Marshal(s.NutritionDayTargets)
	if err != nil {
		return nil, err
	}
	reminderConfig := s.ReminderConfig
	if len(reminderConfig) == 0 {
		reminderConfig = json.RawMessage(`{}`)
	}

	aiMode := s.AIMode
	if aiMode == "" {
		aiMode = "dual"
	}

	_, err = r.db.ExecContext(ctx, `
		INSERT INTO user_settings (
			user_id, sex, age, height_cm, initial_weight_kg, initial_body_fat_pct,
			goal_summary, milestones, kcal_target, protein_g_target, carbs_g_target,
			fat_g_target, nutrition_day_targets, steps_target, strength_sessions_target, cardio_sessions_target, timezone,
			reminders_enabled, reminders_paused_until, reminder_config, ai_mode,
			leaderboard_opt_in, leaderboard_alias, nutritionist_notes, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14, $15, $16, $17,
			$18, NULLIF($19, '')::date, $20, $21,
			$22, NULLIF(LEFT(TRIM(COALESCE($23, '')), 60), ''), NULLIF(TRIM(COALESCE($24, '')), ''), NOW()
		)
		ON CONFLICT (user_id) DO UPDATE SET
			sex = EXCLUDED.sex,
			age = EXCLUDED.age,
			height_cm = EXCLUDED.height_cm,
			initial_weight_kg = EXCLUDED.initial_weight_kg,
			initial_body_fat_pct = EXCLUDED.initial_body_fat_pct,
			goal_summary = EXCLUDED.goal_summary,
			milestones = EXCLUDED.milestones,
			kcal_target = EXCLUDED.kcal_target,
			protein_g_target = EXCLUDED.protein_g_target,
			carbs_g_target = EXCLUDED.carbs_g_target,
			fat_g_target = EXCLUDED.fat_g_target,
			nutrition_day_targets = EXCLUDED.nutrition_day_targets,
			steps_target = EXCLUDED.steps_target,
			strength_sessions_target = EXCLUDED.strength_sessions_target,
			cardio_sessions_target = EXCLUDED.cardio_sessions_target,
			timezone = EXCLUDED.timezone,
			reminders_enabled = EXCLUDED.reminders_enabled,
			reminders_paused_until = EXCLUDED.reminders_paused_until,
			reminder_config = EXCLUDED.reminder_config,
			ai_mode = EXCLUDED.ai_mode,
			leaderboard_opt_in = EXCLUDED.leaderboard_opt_in,
			leaderboard_alias = EXCLUDED.leaderboard_alias,
			nutritionist_notes = EXCLUDED.nutritionist_notes,
			updated_at = NOW()`,
		s.UserID, s.Sex, s.Age, s.HeightCM, s.InitialWeightKG, s.InitialBodyFatPct,
		s.GoalSummary, milestonesJSON, s.KcalTarget, s.ProteinGTarget, s.CarbsGTarget,
		s.FatGTarget, dayTargetsJSON, s.StepsTarget, s.StrengthSessionsTarget, s.CardioSessionsTarget, s.Timezone,
		s.RemindersEnabled, nullableDateString(s.RemindersPausedUntil), reminderConfig, aiMode,
		s.LeaderboardOptIn, s.LeaderboardAlias, s.NutritionistNotes,
	)
	if err != nil {
		return nil, err
	}
	return r.GetSettings(ctx, s.UserID)
}

func (r *Repository) UpdateNutritionPlanSettings(
	ctx context.Context,
	userID string,
	kcal, prot, carbs, fat int,
	goalSummary, nutritionistNotes *string,
	dayTargets NutritionDayTargets,
) (*UserSettings, error) {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO user_settings (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return nil, err
	}
	dayTargetsJSON, err := json.Marshal(dayTargets)
	if err != nil {
		return nil, err
	}
	_, err = r.db.ExecContext(ctx, `
		UPDATE user_settings
		SET kcal_target = $2,
		    protein_g_target = $3,
		    carbs_g_target = $4,
		    fat_g_target = $5,
		    goal_summary = CASE WHEN $6::boolean THEN NULLIF(TRIM(COALESCE($7, '')), '') ELSE goal_summary END,
		    nutritionist_notes = CASE WHEN $8::boolean THEN NULLIF(TRIM(COALESCE($9, '')), '') ELSE nutritionist_notes END,
		    nutrition_day_targets = $10,
		    updated_at = NOW()
		WHERE user_id = $1`,
		userID, kcal, prot, carbs, fat,
		goalSummary != nil, goalSummary,
		nutritionistNotes != nil, nutritionistNotes,
		dayTargetsJSON,
	)
	if err != nil {
		return nil, err
	}
	return r.GetSettings(ctx, userID)
}

func nullableDateString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (r *Repository) ImportDefaults(ctx context.Context, assetsDir, userID string, opts ImportDefaultsOptions) (ImportResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ImportResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := ImportDefaultsTx(ctx, tx, assetsDir, userID, opts)
	if err != nil {
		return ImportResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ImportResult{}, err
	}
	return res, nil
}

func (r *Repository) GetIntegrationsStatus(ctx context.Context, userID string) (*IntegrationsStatus, error) {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO user_integrations (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return nil, err
	}

	var st IntegrationsStatus
	var hevyEnc, hevyErr, garminEmail, garminPassEnc, garminErr sql.NullString
	var corosAccessEnc, corosErr, hcTokenHash, hcErr sql.NullString
	var hevySync, garminSync, corosSync, hcSync sql.NullTime
	var syncSourcesRaw []byte

	err := r.db.QueryRowContext(ctx, `
		SELECT hevy_api_key_enc, hevy_enabled, hevy_last_sync_at, hevy_last_error,
		       garmin_email, garmin_password_enc, garmin_enabled, garmin_last_sync_at, garmin_last_error,
		       garmin_mfa_pending,
		       coros_access_token_enc, coros_enabled, coros_last_sync_at, coros_last_error,
		       health_ingest_token_hash, health_connect_enabled, health_ingest_last_sync_at, health_ingest_last_error,
		       sync_sources, updated_at
		FROM user_integrations
		WHERE user_id = $1`,
		userID,
	).Scan(
		&hevyEnc, &st.HevyEnabled, &hevySync, &hevyErr,
		&garminEmail, &garminPassEnc, &st.GarminEnabled, &garminSync, &garminErr,
		&st.GarminMFAPending,
		&corosAccessEnc, &st.CorosEnabled, &corosSync, &corosErr,
		&hcTokenHash, &st.HealthConnectEnabled, &hcSync, &hcErr,
		&syncSourcesRaw, &st.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return &IntegrationsStatus{
			HevyEnabled:          true,
			GarminEnabled:        true,
			CorosEnabled:         true,
			HealthConnectEnabled: true,
			SyncSources:          resolveSettingsSyncSources(nil, true, true, true, true),
		}, nil
	}
	if err != nil {
		return nil, err
	}
	st.SyncSources = resolveSettingsSyncSources(syncSourcesRaw, st.HevyEnabled, st.GarminEnabled, st.CorosEnabled, st.HealthConnectEnabled)

	st.HevyConfigured = hevyEnc.Valid && hevyEnc.String != ""
	if hevySync.Valid {
		t := hevySync.Time
		st.HevyLastSyncAt = &t
	}
	if hevyErr.Valid {
		st.HevyLastError = &hevyErr.String
	}

	st.GarminConfigured = garminEmail.Valid && garminEmail.String != "" && garminPassEnc.Valid && garminPassEnc.String != ""
	if garminEmail.Valid && garminEmail.String != "" {
		st.GarminEmail = &garminEmail.String
	}
	if garminSync.Valid {
		t := garminSync.Time
		st.GarminLastSyncAt = &t
	}
	if garminErr.Valid {
		st.GarminLastError = &garminErr.String
	}

	st.CorosConfigured = corosAccessEnc.Valid && corosAccessEnc.String != ""
	if corosSync.Valid {
		t := corosSync.Time
		st.CorosLastSyncAt = &t
	}
	if corosErr.Valid {
		st.CorosLastError = &corosErr.String
	}

	st.HealthConnectConfigured = hcTokenHash.Valid && hcTokenHash.String != ""
	if hcSync.Valid {
		t := hcSync.Time
		st.HealthConnectLastSyncAt = &t
	}
	if hcErr.Valid {
		st.HealthConnectLastError = &hcErr.String
	}
	return &st, nil
}

func (r *Repository) UpdateIntegrations(ctx context.Context, userID string, p UpdateIntegrationsParams) (*IntegrationsStatus, error) {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO user_integrations (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return nil, err
	}

	if p.ClearHevy {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE user_integrations
			SET hevy_api_key_enc = NULL, hevy_last_error = NULL, updated_at = NOW()
			WHERE user_id = $1`, userID); err != nil {
			return nil, err
		}
	} else if p.HevyKeyEnc != nil {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE user_integrations
			SET hevy_api_key_enc = $2, hevy_last_error = NULL, updated_at = NOW()
			WHERE user_id = $1`, userID, *p.HevyKeyEnc); err != nil {
			return nil, err
		}
	}

	if p.ClearGarmin {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE user_integrations
			SET garmin_email = NULL, garmin_password_enc = NULL, garmin_last_error = NULL, garmin_mfa_pending = FALSE, updated_at = NOW()
			WHERE user_id = $1`, userID); err != nil {
			return nil, err
		}
	} else {
		if p.GarminEmail != nil {
			if _, err := r.db.ExecContext(ctx, `
				UPDATE user_integrations
				SET garmin_email = $2, updated_at = NOW()
				WHERE user_id = $1`, userID, *p.GarminEmail); err != nil {
				return nil, err
			}
		}
		if p.GarminPassEnc != nil {
			if _, err := r.db.ExecContext(ctx, `
				UPDATE user_integrations
				SET garmin_password_enc = $2, garmin_last_error = NULL, garmin_mfa_pending = FALSE, updated_at = NOW()
				WHERE user_id = $1`, userID, *p.GarminPassEnc); err != nil {
				return nil, err
			}
		}
	}

	if p.SyncSources != nil {
		clean := p.SyncSources.sanitize()
		ssJSON, err := json.Marshal(clean)
		if err != nil {
			return nil, err
		}
		hevyEn := clean.hasProvider("hevy")
		garminEn := clean.hasProvider("garmin")
		corosEn := clean.hasProvider("coros")
		hcEn := clean.hasProvider("health_connect")
		if _, err := r.db.ExecContext(ctx, `
			UPDATE user_integrations
			SET sync_sources = $2,
			    hevy_enabled = $3,
			    garmin_enabled = $4,
			    coros_enabled = $5,
			    health_connect_enabled = $6,
			    updated_at = NOW()
			WHERE user_id = $1`,
			userID, ssJSON, hevyEn, garminEn, corosEn, hcEn,
		); err != nil {
			return nil, err
		}
	} else if p.HevyEnabled != nil || p.GarminEnabled != nil || p.CorosEnabled != nil || p.HealthConnectEnabled != nil {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE user_integrations
			SET hevy_enabled = COALESCE($2, hevy_enabled),
			    garmin_enabled = COALESCE($3, garmin_enabled),
			    coros_enabled = COALESCE($4, coros_enabled),
			    health_connect_enabled = COALESCE($5, health_connect_enabled),
			    updated_at = NOW()
			WHERE user_id = $1`,
			userID, p.HevyEnabled, p.GarminEnabled, p.CorosEnabled, p.HealthConnectEnabled,
		); err != nil {
			return nil, err
		}
		// Keep sync_sources consistent if already customized
		var rawSS []byte
		var hEn, gEn, cEn, hcEn bool
		if err := r.db.QueryRowContext(ctx, `
			SELECT sync_sources, hevy_enabled, garmin_enabled, coros_enabled, health_connect_enabled
			FROM user_integrations WHERE user_id = $1`, userID,
		).Scan(&rawSS, &hEn, &gEn, &cEn, &hcEn); err == nil && len(rawSS) > 2 {
			updatedSS := resolveSettingsSyncSources(rawSS, hEn, gEn, cEn, hcEn)
			toggleProvider := func(prov string, enabled *bool, includeStr, includeWear bool) {
				if enabled == nil {
					return
				}
				removeFrom := func(slice []string) []string {
					out := make([]string, 0, len(slice))
					for _, v := range slice {
						if v != prov {
							out = append(out, v)
						}
					}
					return out
				}
				addTo := func(slice []string) []string {
					for _, v := range slice {
						if v == prov {
							return slice
						}
					}
					return append(slice, prov)
				}
				if *enabled {
					if includeStr {
						updatedSS.Strength = addTo(updatedSS.Strength)
					}
					if includeWear {
						updatedSS.Cardio = addTo(updatedSS.Cardio)
						updatedSS.DailyActivity = addTo(updatedSS.DailyActivity)
					}
				} else {
					updatedSS.Strength = removeFrom(updatedSS.Strength)
					updatedSS.Cardio = removeFrom(updatedSS.Cardio)
					updatedSS.DailyActivity = removeFrom(updatedSS.DailyActivity)
				}
			}
			toggleProvider("hevy", p.HevyEnabled, true, false)
			toggleProvider("garmin", p.GarminEnabled, true, true)
			toggleProvider("coros", p.CorosEnabled, true, true)
			toggleProvider("health_connect", p.HealthConnectEnabled, true, true)
			if b, mErr := json.Marshal(updatedSS.sanitize()); mErr == nil {
				_, _ = r.db.ExecContext(ctx, `UPDATE user_integrations SET sync_sources = $2 WHERE user_id = $1`, userID, b)
			}
		}
	}

	return r.GetIntegrationsStatus(ctx, userID)
}
