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

	s.repo.MarkHevySyncResult(ctx, userID, nil)
	return res, nil
}

func (s *Service) persistGarminPayload(ctx context.Context, userID string, resp *GarminWorkerResponse) (*SyncGarminResult, error) {
	out := &SyncGarminResult{Status: resp.Status}

	for _, d := range resp.DailyActivity {
		if err := s.repo.UpsertDailyActivity(ctx, userID, d); err != nil {
			return nil, err
		}
		out.DailySynced++
	}

	for _, act := range resp.Activities {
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

	res, err := s.persistGarminPayload(ctx, userID, workerResp)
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

	res, err := s.persistGarminPayload(ctx, userID, workerResp)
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

// SyncConfiguredIntegrations syncs whichever of Hevy, Garmin, and COROS are configured for userID and returns status notes.
func (s *Service) SyncConfiguredIntegrations(ctx context.Context, userID string, days int) []string {
	if days <= 0 {
		days = 3
	}
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		log.Printf("SyncConfiguredIntegrations error per usuari %s: %v", userID, err)
		return []string{"No s'han pogut consultar les integracions."}
	}

	var notes []string
	if secrets.HevyAPIKeyEnc != "" {
		res, syncErr := s.SyncHevyForUser(ctx, userID, days)
		if syncErr != nil {
			log.Printf("SyncConfiguredIntegrations Hevy error per usuari %s: %v", userID, syncErr)
			notes = append(notes, "Hevy: error en la sincronització prèvia")
		} else {
			notes = append(notes, fmt.Sprintf("Hevy sincronitzat (%d entrenaments revisats)", res.Synced))
		}
	}

	if secrets.GarminEmail != "" && secrets.GarminPasswordEnc != "" {
		res, syncErr := s.SyncGarminForUser(ctx, userID, days)
		if syncErr != nil {
			log.Printf("SyncConfiguredIntegrations Garmin error per usuari %s: %v", userID, syncErr)
			notes = append(notes, "Garmin: error en la sincronització prèvia")
		} else if res.Status == "mfa_required" {
			notes = append(notes, "Garmin: requereix verificació MFA (dades pendents d'actualitzar)")
		} else {
			notes = append(notes, fmt.Sprintf("Garmin sincronitzat (%d dies, %d activitats)", res.DailySynced, res.WorkoutsSynced))
		}
	}

	if secrets.CorosAccessTokenEnc != "" {
		res, syncErr := s.SyncCorosForUser(ctx, userID, days)
		if syncErr != nil {
			log.Printf("SyncConfiguredIntegrations COROS error per usuari %s: %v", userID, syncErr)
			notes = append(notes, "COROS: error en la sincronització prèvia")
		} else {
			notes = append(notes, fmt.Sprintf("COROS sincronitzat (%d dies, %d activitats)", res.DailySynced, res.WorkoutsSynced))
		}
	}

	if secrets.HealthIngestTokenHash != "" && secrets.HealthIngestLastSyncAt != nil {
		notes = append(notes, fmt.Sprintf("Health Connect actiu (últim webhook: %s)", secrets.HealthIngestLastSyncAt.Format("02/01 15:04")))
	}

	return notes
}

// ImportRoutineAssignment maps one Hevy routine onto a target weekday of the user's workout plan.
type ImportRoutineAssignment struct {
	DayOfWeek       string                `json:"day_of_week"`
	Title           string                `json:"title"`
	DurationMinutes int                   `json:"duration_minutes"`
	Exercises       []WorkoutPlanExercise `json:"exercises"`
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
