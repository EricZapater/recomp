package workouts

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"recomp/backend/internal/crypto"
)

// UpsertPlanDayInput defines payload for creating or updating a weekday workout plan.
type UpsertPlanDayInput struct {
	Name            string                `json:"name"`
	SessionType     string                `json:"session_type"`
	DurationMinutes int                   `json:"duration_minutes"`
	DefaultRIR      *string               `json:"default_rir"`
	Exercises       []WorkoutPlanExercise `json:"exercises"`
	HevyRoutineID   *string               `json:"hevy_routine_id,omitempty"`
	IsActive        *bool                 `json:"is_active"`
}

// Service coordinates Hevy/Garmin/COROS/Health Connect syncing, workout fusion, and workout plan management.
type Service struct {
	repo         *Repository
	cipher       *crypto.Cipher
	hevyClient   *HevyClient
	garminClient *GarminClient
	corosClient  *CorosMCPClient
}

// NewService creates a workouts Service.
func NewService(repo *Repository, cipher *crypto.Cipher, hevy *HevyClient, garmin *GarminClient) *Service {
	return &Service{
		repo:         repo,
		cipher:       cipher,
		hevyClient:   hevy,
		garminClient: garmin,
		corosClient:  NewCorosMCPClient(""),
	}
}

// SetCorosClient overrides the COROS MCP client (used for custom endpoints or tests).
func (s *Service) SetCorosClient(c *CorosMCPClient) {
	if c != nil {
		s.corosClient = c
	}
}

func (s *Service) SyncHevyForUser(ctx context.Context, userID string, daysOverride int) (*SyncHevyResult, error) {
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		return nil, err
	}
	if secrets.HevyAPIKeyEnc == "" {
		return nil, fmt.Errorf("clau API d'Hevy no configurada")
	}
	apiKey, err := s.cipher.Decrypt(secrets.HevyAPIKeyEnc)
	if err != nil {
		return nil, fmt.Errorf("error desxifrant clau Hevy: %w", err)
	}

	days := daysOverride
	if days <= 0 {
		if secrets.HevyLastSyncAt == nil {
			days = 30 // Backfill inicial
		} else {
			days = 14
		}
	}
	cutoff := time.Now().AddDate(0, 0, -days)

	hevyWorkouts, err := s.hevyClient.FetchWorkoutsSince(ctx, apiKey, cutoff)
	if err != nil {
		s.repo.MarkHevySyncResult(ctx, userID, err)
		return nil, err
	}

	res := &SyncHevyResult{}
	for _, hw := range hevyWorkouts {
		durMin := 0
		var endedPtr *time.Time
		if !hw.EndTime.IsZero() && hw.EndTime.After(hw.StartTime) {
			t := hw.EndTime
			endedPtr = &t
			durMin = int(math.Round(hw.EndTime.Sub(hw.StartTime).Minutes()))
		}
		title := strings.TrimSpace(hw.Title)
		if title == "" {
			title = "Sessió Hevy"
		}
		volume := ComputeHevyVolume(hw.Exercises)

		merged, err := s.repo.UpsertHevyWorkoutWithFusion(
			ctx, userID, hw.ID, title, hw.StartTime, endedPtr, durMin, volume, hw.RawJSON,
		)
		if err != nil {
			s.repo.MarkHevySyncResult(ctx, userID, err)
			return nil, err
		}
		res.Synced++
		if merged {
			res.Merged++
		}
	}

	s.RefreshLinkedHevyRoutines(ctx, userID, apiKey)
	s.repo.MarkHevySyncResult(ctx, userID, nil)
	return res, nil
}

func (s *Service) persistGarminPayload(ctx context.Context, userID string, resp *GarminWorkerResponse, sources SyncSources) (*SyncGarminResult, error) {
	out := &SyncGarminResult{Status: resp.Status}

	if sources.HasDailyActivitySource("garmin") {
		for _, d := range resp.DailyActivity {
			if err := s.repo.UpsertDailyActivity(ctx, userID, d); err != nil {
				return nil, err
			}
			out.DailySynced++
		}
	}

	for _, act := range resp.Activities {
		isStr := IsWearableStrengthType(act.ActivityType)
		if (isStr && !sources.HasStrengthSource("garmin")) || (!isStr && !sources.HasCardioSource("garmin")) {
			continue
		}
		startedAt, err := time.Parse(time.RFC3339, act.StartedAt)
		if err != nil {
			continue
		}
		var endedPtr *time.Time
		if act.DurationMinutes > 0 {
			t := startedAt.Add(time.Duration(act.DurationMinutes) * time.Minute)
			endedPtr = &t
		}
		title := strings.TrimSpace(act.Title)
		if title == "" {
			title = act.ActivityType
		}
		merged, err := s.repo.UpsertGarminWorkoutWithFusion(
			ctx, userID, act.ExternalID, act.ActivityType, title,
			startedAt, endedPtr, act.DurationMinutes, act.AvgHR, act.CaloriesBurned, act.RawPayload,
		)
		if err != nil {
			return nil, err
		}
		out.WorkoutsSynced++
		if merged {
			out.Merged++
		}
	}

	return out, nil
}

func (s *Service) SyncGarminForUser(ctx context.Context, userID string, days int) (*SyncGarminResult, error) {
	if days <= 0 || days > 30 {
		days = 3
	}
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		return nil, err
	}
	if secrets.GarminEmail == "" || secrets.GarminPasswordEnc == "" {
		return nil, fmt.Errorf("credencials de Garmin no configurades")
	}
	password, err := s.cipher.Decrypt(secrets.GarminPasswordEnc)
	if err != nil {
		return nil, fmt.Errorf("error desxifrant contrasenya Garmin: %w", err)
	}

	workerResp, err := s.garminClient.Sync(ctx, userID, secrets.GarminEmail, password, days)
	if err != nil {
		s.repo.MarkGarminSyncResult(ctx, userID, secrets.GarminMFAPending, err)
		return nil, err
	}

	if workerResp.Status == "mfa_required" {
		s.repo.MarkGarminSyncResult(ctx, userID, true, nil)
		return &SyncGarminResult{Status: "mfa_required"}, nil
	}

	res, err := s.persistGarminPayload(ctx, userID, workerResp, secrets.SyncSources)
	if err != nil {
		s.repo.MarkGarminSyncResult(ctx, userID, false, err)
		return nil, err
	}

	s.repo.MarkGarminSyncResult(ctx, userID, false, nil)
	return res, nil
}

func (s *Service) SubmitGarminMFA(ctx context.Context, userID, mfaCode string) (*SyncGarminResult, error) {
	code := strings.TrimSpace(mfaCode)
	if len(code) < 4 {
		return nil, fmt.Errorf("codi MFA no vàlid")
	}
	workerResp, err := s.garminClient.SubmitMFA(ctx, userID, code)
	if err != nil {
		s.repo.MarkGarminSyncResult(ctx, userID, true, err)
		return nil, err
	}

	secrets, _ := s.repo.GetIntegrationSecrets(ctx, userID)
	sources := ResolveSyncSources(nil, true, true, true, true)
	if secrets != nil {
		sources = secrets.SyncSources
	}
	res, err := s.persistGarminPayload(ctx, userID, workerResp, sources)
	if err != nil {
		s.repo.MarkGarminSyncResult(ctx, userID, false, err)
		return nil, err
	}

	s.repo.MarkGarminSyncResult(ctx, userID, false, nil)
	return res, nil
}

func (s *Service) ListWorkouts(ctx context.Context, userID string, days int, source string) ([]Workout, error) {
	if days <= 0 || days > 365 {
		days = 30
	}
	if source != "" && source != "all" && source != "hevy" && source != "garmin" && source != "coros" && source != "health_connect" && source != "manual" && source != "merged" {
		return nil, fmt.Errorf("filtre de font no vàlid")
	}
	since := time.Now().AddDate(0, 0, -days)
	return s.repo.ListWorkouts(ctx, userID, since, source)
}

func normalizeManualActivityType(raw string) (actType, defaultTitle string) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	switch norm {
	case "running", "run":
		return "running", "Cursa"
	case "trail_running", "trail":
		return "trail_running", "Trail running"
	case "cycling", "bike", "biking":
		return "cycling", "Ciclisme"
	case "swimming", "swim", "pool":
		return "swimming", "Piscina / Natació"
	case "hiking", "hike":
		return "hiking", "Senderisme"
	case "walking", "walk":
		return "walking", "Caminada"
	case "rowing", "row":
		return "rowing", "Rem"
	case "elliptical":
		return "elliptical", "El·líptica"
	case "indoor_cardio", "cardio":
		return "cardio", "Cardio"
	case "strength", "strength_training":
		return "strength_training", "Entrenament de força"
	default:
		return "cardio", "Activitat física"
	}
}

func (s *Service) CreateManualWorkout(ctx context.Context, userID string, in CreateManualWorkoutInput) (*Workout, error) {
	if in.DurationMinutes <= 0 || in.DurationMinutes > 720 {
		return nil, fmt.Errorf("la durada ha d'estar entre 1 i 720 minuts")
	}
	if in.DistanceKM != nil && *in.DistanceKM < 0 {
		return nil, fmt.Errorf("la distància no pot ser negativa")
	}
	if in.AvgHR != nil && (*in.AvgHR < 30 || *in.AvgHR > 240) {
		return nil, fmt.Errorf("la freqüència cardíaca mitjana no és vàlida")
	}
	if in.CaloriesBurned != nil && *in.CaloriesBurned < 0 {
		return nil, fmt.Errorf("les calories no poden ser negatives")
	}

	startedAt := time.Now()
	if strings.TrimSpace(in.StartedAt) != "" {
		parsed, ok := parseFlexibleTimestamp(in.StartedAt, time.Local)
		if !ok {
			return nil, fmt.Errorf("format de data/hora no vàlid")
		}
		startedAt = parsed
	}
	endedAt := startedAt.Add(time.Duration(in.DurationMinutes) * time.Minute)

	actType, defTitle := normalizeManualActivityType(in.ActivityType)
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = defTitle
	}

	extID, err := randomBase64URL(12)
	if err != nil {
		extID = fmt.Sprintf("%d", time.Now().UnixNano())
	}

	payloadMap := map[string]any{"manual": true}
	if in.DistanceKM != nil && *in.DistanceKM > 0 {
		payloadMap["distance_km"] = math.Round(*in.DistanceKM*100) / 100
	}
	if notes := strings.TrimSpace(in.Notes); notes != "" {
		payloadMap["notes"] = notes
	}
	rawJSON, _ := json.Marshal(payloadMap)

	return s.repo.CreateManualWorkout(
		ctx, userID, extID, actType, title,
		startedAt, &endedAt, in.DurationMinutes, in.AvgHR, in.CaloriesBurned, rawJSON,
	)
}

func (s *Service) DeleteManualWorkout(ctx context.Context, userID string, id int64) error {
	return s.repo.DeleteManualWorkout(ctx, userID, id)
}

func (s *Service) GetWorkout(ctx context.Context, userID string, id int64) (*Workout, error) {
	return s.repo.GetWorkout(ctx, userID, id)
}

func (s *Service) ListDailyActivity(ctx context.Context, userID string, days int) ([]DailyActivity, error) {
	if days <= 0 || days > 90 {
		days = 14
	}
	return s.repo.ListDailyActivity(ctx, userID, days)
}

func (s *Service) UpsertManualDailyActivity(ctx context.Context, userID, dateStr string, in UpsertManualDailyActivityInput) (*DailyActivity, error) {
	cleanDate := strings.TrimSpace(dateStr)
	if _, err := time.Parse("2006-01-02", cleanDate); err != nil {
		return nil, fmt.Errorf("data no vàlida (format esperat YYYY-MM-DD)")
	}
	if in.Steps == nil && in.ActiveKcal == nil && in.SleepMinutes == nil && in.RestingHR == nil {
		return nil, fmt.Errorf("cal indicar com a mínim passos, son, calories o FC")
	}
	if in.Steps != nil && (*in.Steps < 0 || *in.Steps > 200000) {
		return nil, fmt.Errorf("nombre de passos fora de rang (0–200.000)")
	}
	if in.ActiveKcal != nil && (*in.ActiveKcal < 0 || *in.ActiveKcal > 20000) {
		return nil, fmt.Errorf("calories actives fora de rang (0–20.000)")
	}
	if in.SleepMinutes != nil && (*in.SleepMinutes < 0 || *in.SleepMinutes > 1440) {
		return nil, fmt.Errorf("minuts de son fora de rang (0–1440)")
	}
	if in.RestingHR != nil && (*in.RestingHR < 25 || *in.RestingHR > 220) {
		return nil, fmt.Errorf("freqüència cardíaca en repòs fora de rang (25–220)")
	}
	return s.repo.UpsertManualDailyActivity(ctx, userID, cleanDate, in)
}

func (s *Service) ListWorkoutPlans(ctx context.Context, userID string) ([]WorkoutPlanDay, error) {
	return s.repo.ListWorkoutPlans(ctx, userID)
}

func (s *Service) UpsertWorkoutPlanDay(ctx context.Context, userID, day string, in UpsertPlanDayInput) (*WorkoutPlanDay, error) {
	dayNorm := strings.ToLower(strings.TrimSpace(day))
	if !IsValidDayOfWeek(dayNorm) {
		return nil, fmt.Errorf("dia de la setmana no vàlid")
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, fmt.Errorf("el nom de la sessió és obligatori")
	}
	st := strings.TrimSpace(in.SessionType)
	if st == "" {
		st = "strength"
	}
	if !IsValidSessionType(st) {
		return nil, fmt.Errorf("tipus de sessió no vàlid")
	}
	dur := in.DurationMinutes
	if dur <= 0 {
		dur = 45
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	exs := in.Exercises
	if exs == nil {
		exs = []WorkoutPlanExercise{}
	}

	return s.repo.UpsertWorkoutPlanDay(ctx, WorkoutPlanDay{
		UserID:          userID,
		DayOfWeek:       dayNorm,
		Name:            strings.TrimSpace(in.Name),
		SessionType:     st,
		DurationMinutes: dur,
		DefaultRIR:      in.DefaultRIR,
		Exercises:       exs,
		HevyRoutineID:   in.HevyRoutineID,
		IsActive:        isActive,
	})
}

func (s *Service) DeleteWorkoutPlanDay(ctx context.Context, userID, day string) error {
	dayNorm := strings.ToLower(strings.TrimSpace(day))
	if !IsValidDayOfWeek(dayNorm) {
		return fmt.Errorf("dia de la setmana no vàlid")
	}
	return s.repo.DeleteWorkoutPlanDay(ctx, userID, dayNorm)
}

func (s *Service) syncEnabledProviders(ctx context.Context, userID string, days int) (*SyncAllResult, error) {
	if days <= 0 {
		days = 3
	}
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		return nil, err
	}

	out := &SyncAllResult{
		Providers: make([]SyncProviderSummary, 0, 3),
	}

	if secrets.SyncSources.HasStrengthSource("hevy") && secrets.HevyAPIKeyEnc != "" {
		res, syncErr := s.SyncHevyForUser(ctx, userID, days)
		if syncErr != nil {
			log.Printf("syncEnabledProviders Hevy error per usuari %s: %v", userID, syncErr)
			out.Providers = append(out.Providers, SyncProviderSummary{
				Provider: "hevy",
				Label:    "Hevy",
				Status:   "error",
				Error:    syncErr.Error(),
			})
			out.Notes = append(out.Notes, "Hevy: error en la sincronització")
		} else {
			out.Providers = append(out.Providers, SyncProviderSummary{
				Provider:       "hevy",
				Label:          "Hevy",
				Status:         "ok",
				WorkoutsSynced: res.Synced,
				Merged:         res.Merged,
			})
			out.Notes = append(out.Notes, fmt.Sprintf("Hevy: %d entrenaments revisats", res.Synced))
		}
	}

	if secrets.SyncSources.ProviderEnabled("garmin") && secrets.GarminEmail != "" && secrets.GarminPasswordEnc != "" {
		res, syncErr := s.SyncGarminForUser(ctx, userID, days)
		if syncErr != nil {
			log.Printf("syncEnabledProviders Garmin error per usuari %s: %v", userID, syncErr)
			out.Providers = append(out.Providers, SyncProviderSummary{
				Provider: "garmin",
				Label:    "Garmin",
				Status:   "error",
				Error:    syncErr.Error(),
			})
			out.Notes = append(out.Notes, "Garmin: error en la sincronització")
		} else if res.Status == "mfa_required" {
			out.MFARequired = true
			out.Providers = append(out.Providers, SyncProviderSummary{
				Provider: "garmin",
				Label:    "Garmin",
				Status:   "mfa_required",
			})
			out.Notes = append(out.Notes, "Garmin: requereix verificació MFA")
		} else {
			out.Providers = append(out.Providers, SyncProviderSummary{
				Provider:       "garmin",
				Label:          "Garmin",
				Status:         "ok",
				DailySynced:    res.DailySynced,
				WorkoutsSynced: res.WorkoutsSynced,
				Merged:         res.Merged,
			})
			out.Notes = append(out.Notes, fmt.Sprintf("Garmin: %d dies, %d activitats", res.DailySynced, res.WorkoutsSynced))
		}
	}

	if secrets.SyncSources.ProviderEnabled("coros") && secrets.CorosAccessTokenEnc != "" {
		corosDays := days
		if corosDays < 7 {
			corosDays = 7
		}
		res, syncErr := s.SyncCorosForUser(ctx, userID, corosDays)
		if syncErr != nil {
			log.Printf("syncEnabledProviders COROS error per usuari %s: %v", userID, syncErr)
			out.Providers = append(out.Providers, SyncProviderSummary{
				Provider: "coros",
				Label:    "COROS",
				Status:   "error",
				Error:    syncErr.Error(),
			})
			out.Notes = append(out.Notes, "COROS: error en la sincronització")
		} else {
			out.Providers = append(out.Providers, SyncProviderSummary{
				Provider:       "coros",
				Label:          "COROS",
				Status:         "ok",
				DailySynced:    res.DailySynced,
				WorkoutsSynced: res.WorkoutsSynced,
				Merged:         res.Merged,
				Warnings:       res.Warnings,
			})
			out.Notes = append(out.Notes, fmt.Sprintf("COROS: %d dies, %d activitats", res.DailySynced, res.WorkoutsSynced))
		}
	}

	if secrets.SyncSources.ProviderEnabled("health_connect") && secrets.HealthIngestTokenHash != "" {
		if secrets.HealthIngestLastSyncAt != nil {
			out.Notes = append(out.Notes, fmt.Sprintf("Health Connect / Apple actiu (última ingesta: %s)", secrets.HealthIngestLastSyncAt.Format("02/01 15:04")))
		} else {
			out.Notes = append(out.Notes, "Health Connect / Apple actiu via webhook o importació.")
		}
	}

	return out, nil
}

// SyncAllEnabledForUser manually syncs all providers enabled and configured by userID.
func (s *Service) SyncAllEnabledForUser(ctx context.Context, userID string, days int) (*SyncAllResult, error) {
	out, err := s.syncEnabledProviders(ctx, userID, days)
	if err != nil {
		return nil, err
	}
	if len(out.Providers) == 0 && len(out.Notes) == 0 {
		return nil, fmt.Errorf("no tens cap integració activa per sincronitzar; activa-les a Ajustos")
	}
	return out, nil
}

// SyncConfiguredIntegrations syncs enabled integrations for morning briefings and returns status notes.
func (s *Service) SyncConfiguredIntegrations(ctx context.Context, userID string, days int) []string {
	out, err := s.syncEnabledProviders(ctx, userID, days)
	if err != nil {
		log.Printf("SyncConfiguredIntegrations error per usuari %s: %v", userID, err)
		return []string{"No s'han pogut consultar les integracions."}
	}
	return out.Notes
}

// ImportRoutineAssignment maps one Hevy routine onto a target weekday of the user's workout plan.
type ImportRoutineAssignment struct {
	DayOfWeek       string                `json:"day_of_week"`
	Title           string                `json:"title"`
	SessionType     string                `json:"session_type,omitempty"`
	DurationMinutes int                   `json:"duration_minutes"`
	Exercises       []WorkoutPlanExercise `json:"exercises"`
	HevyRoutineID   *string               `json:"hevy_routine_id,omitempty"`
}

func (s *Service) ListHevyRoutinesForUser(ctx context.Context, userID string) ([]HevyRoutineSummary, error) {
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		return nil, err
	}
	if secrets.HevyAPIKeyEnc == "" {
		return nil, fmt.Errorf("clau API d'Hevy no configurada")
	}
	apiKey, err := s.cipher.Decrypt(secrets.HevyAPIKeyEnc)
	if err != nil {
		return nil, fmt.Errorf("error desxifrant clau Hevy: %w", err)
	}

	routines, err := s.hevyClient.FetchRoutines(ctx, apiKey)
	if err != nil {
		return nil, err
	}

	out := make([]HevyRoutineSummary, 0, len(routines))
	for _, r := range routines {
		out = append(out, ConvertHevyRoutineToPlan(r))
	}
	return out, nil
}

func (s *Service) ImportHevyRoutinesToPlan(ctx context.Context, userID string, items []ImportRoutineAssignment) ([]WorkoutPlanDay, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("cal seleccionar almenys una rutina per importar")
	}
	defaultRIR := "2-3"
	isActive := true
	for _, item := range items {
		if _, err := s.UpsertWorkoutPlanDay(ctx, userID, item.DayOfWeek, UpsertPlanDayInput{
			Name:            item.Title,
			SessionType:     "strength",
			DurationMinutes: item.DurationMinutes,
			DefaultRIR:      &defaultRIR,
			Exercises:       item.Exercises,
			IsActive:        &isActive,
		}); err != nil {
			return nil, err
		}
	}
	return s.ListWorkoutPlans(ctx, userID)
}

// UpdateWorkoutCategory saves an explicit strength/cardio override on a workout so re-syncs preserve it.
func (s *Service) UpdateWorkoutCategory(ctx context.Context, userID string, id int64, category string) (*Workout, error) {
	norm := strings.ToLower(strings.TrimSpace(category))
	if norm != "strength" && norm != "cardio" {
		return nil, fmt.Errorf("categoria no vàlida: ha de ser 'strength' o 'cardio'")
	}
	return s.repo.UpdateWorkoutCategory(ctx, userID, id, norm)
}
