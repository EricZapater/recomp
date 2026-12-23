package workouts

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
)

func extractRoutineIDFromWorkout(w Workout) string {
	if len(w.RawPayload) == 0 {
		return ""
	}
	var payload struct {
		RoutineID *string `json:"routine_id"`
	}
	if json.Unmarshal(w.RawPayload, &payload) == nil && payload.RoutineID != nil {
		return strings.TrimSpace(*payload.RoutineID)
	}
	return ""
}

func extractExercisesFromWorkout(w Workout) []WorkoutPlanExercise {
	if len(w.RawPayload) == 0 {
		return []WorkoutPlanExercise{}
	}
	var payload struct {
		Exercises []HevyExercise `json:"exercises"`
	}
	if json.Unmarshal(w.RawPayload, &payload) != nil {
		return []WorkoutPlanExercise{}
	}
	out := make([]WorkoutPlanExercise, 0, len(payload.Exercises))
	for _, ex := range payload.Exercises {
		title := strings.TrimSpace(ex.Title)
		if title == "" {
			continue
		}
		sets := 0
		reps := "8-12"
		for _, s := range ex.Sets {
			if s.Type == "" || s.Type == "normal" {
				sets++
				if s.Reps != nil && *s.Reps > 0 && reps == "8-12" {
					reps = fmt.Sprintf("%d", *s.Reps)
				}
			}
		}
		if sets == 0 {
			sets = len(ex.Sets)
		}
		if sets <= 0 {
			sets = 3
		}
		out = append(out, WorkoutPlanExercise{
			Name:    title,
			Sets:    sets,
			Reps:    reps,
			RestSec: 90,
		})
	}
	return out
}

func normalizeRoutineTitle(title string) string {
	return strings.ToLower(strings.TrimSpace(title))
}

func buildHevyDetectedSources(
	folders []HevyRoutineFolder,
	routines []HevyRoutine,
	recentWorkouts []Workout,
	now time.Time,
) []HevyDetectedSource {
	folderByID := make(map[int]HevyRoutineFolder, len(folders))
	for _, f := range folders {
		folderByID[f.ID] = f
	}

	// Group saved routines into folder buckets vs "my_routines" (folder_id == nil)
	folderBuckets := make(map[int][]HevyRoutineSummary)
	var myRoutines []HevyRoutineSummary
	routineBucketByID := make(map[string]string, len(routines))
	routineBucketByTitle := make(map[string]string, len(routines))

	for _, r := range routines {
		summary := ConvertHevyRoutineToPlan(r)
		if r.FolderID != nil {
			fid := *r.FolderID
			key := fmt.Sprintf("folder:%d", fid)
			folderBuckets[fid] = append(folderBuckets[fid], summary)
			if r.ID != "" {
				routineBucketByID[r.ID] = key
			}
			if norm := normalizeRoutineTitle(r.Title); norm != "" {
				if _, exists := routineBucketByTitle[norm]; !exists {
					routineBucketByTitle[norm] = key
				}
			}
		} else {
			myRoutines = append(myRoutines, summary)
			if r.ID != "" {
				routineBucketByID[r.ID] = "my_routines"
			}
			if norm := normalizeRoutineTitle(r.Title); norm != "" {
				if _, exists := routineBucketByTitle[norm]; !exists {
					routineBucketByTitle[norm] = "my_routines"
				}
			}
		}
	}

	cutoff14d := now.AddDate(0, 0, -14)
	cutoff30d := now.AddDate(0, 0, -30)
	sessions14dByBucket := make(map[string]int)
	historyByTitle := make(map[string]HevyRoutineSummary)
	historyOrder := make([]string, 0)

	for _, w := range recentWorkouts {
		if w.StartedAt.Before(cutoff30d) {
			continue
		}
		rid := extractRoutineIDFromWorkout(w)
		title := ""
		if w.Title != nil {
			title = strings.TrimSpace(*w.Title)
		}
		normTitle := normalizeRoutineTitle(title)

		matchedKey := ""
		if rid != "" {
			matchedKey = routineBucketByID[rid]
		}
		if matchedKey == "" && normTitle != "" {
			matchedKey = routineBucketByTitle[normTitle]
		}

		if matchedKey != "" {
			if !w.StartedAt.Before(cutoff14d) {
				sessions14dByBucket[matchedKey]++
			}
			continue
		}

		// Unmatched workout (e.g. generated freely in Hevy without a saved routine folder)
		if normTitle == "" {
			continue
		}
		if !w.StartedAt.Before(cutoff14d) {
			sessions14dByBucket["recent_history"]++
		}
		if _, exists := historyByTitle[normTitle]; !exists && len(historyOrder) < 6 {
			exs := extractExercisesFromWorkout(w)
			dur := 45
			if w.DurationMinutes != nil && *w.DurationMinutes > 0 {
				dur = *w.DurationMinutes
			}
			historyByTitle[normTitle] = HevyRoutineSummary{
				ID:              "hist:" + normTitle,
				Title:           title,
				DurationMinutes: dur,
				Exercises:       exs,
			}
			historyOrder = append(historyOrder, normTitle)
		}
	}

	sources := make([]HevyDetectedSource, 0, len(folderBuckets)+2)

	folderIDs := make([]int, 0, len(folderBuckets))
	for fid := range folderBuckets {
		folderIDs = append(folderIDs, fid)
	}
	sort.Slice(folderIDs, func(i, j int) bool {
		fi, oki := folderByID[folderIDs[i]]
		fj, okj := folderByID[folderIDs[j]]
		if oki && okj && fi.Index != fj.Index {
			return fi.Index < fj.Index
		}
		return folderIDs[i] < folderIDs[j]
	})
	for _, fid := range folderIDs {
		name := fmt.Sprintf("Carpeta #%d", fid)
		if f, ok := folderByID[fid]; ok && strings.TrimSpace(f.Title) != "" {
			name = strings.TrimSpace(f.Title)
		}
		fidCopy := fid
		key := fmt.Sprintf("folder:%d", fid)
		sources = append(sources, HevyDetectedSource{
			Key:               key,
			SourceType:        HevySourceFolder,
			FolderID:          &fidCopy,
			Name:              name,
			BucketLabel:       "Programa / Carpeta d'Hevy",
			RecentSessions14d: sessions14dByBucket[key],
			Routines:          folderBuckets[fid],
		})
	}

	if len(myRoutines) > 0 {
		sources = append(sources, HevyDetectedSource{
			Key:               "my_routines",
			SourceType:        HevySourceMyRoutines,
			Name:              "Les meves rutines (fetes a mà)",
			BucketLabel:       "Les meves rutines (fetes a mà)",
			RecentSessions14d: sessions14dByBucket["my_routines"],
			Routines:          myRoutines,
		})
	}

	if len(historyOrder) > 0 {
		histRoutines := make([]HevyRoutineSummary, 0, len(historyOrder))
		for _, k := range historyOrder {
			histRoutines = append(histRoutines, historyByTitle[k])
		}
		sources = append(sources, HevyDetectedSource{
			Key:               "recent_history",
			SourceType:        HevySourceRecentHistory,
			Name:              "Historial recent d'Hevy (sense rutina desada)",
			BucketLabel:       "Historial recent d'Hevy",
			RecentSessions14d: sessions14dByBucket["recent_history"],
			Routines:          histRoutines,
		})
	}

	// Pick single Recommended source: highest recent sessions in 14d, then folder > my_routines > recent_history, then routine count.
	sourceRank := func(st string) int {
		switch st {
		case HevySourceFolder:
			return 3
		case HevySourceMyRoutines:
			return 2
		default:
			return 1
		}
	}
	bestIdx := -1
	for i := range sources {
		if bestIdx == -1 {
			bestIdx = i
			continue
		}
		cur := sources[i]
		best := sources[bestIdx]
		if cur.RecentSessions14d != best.RecentSessions14d {
			if cur.RecentSessions14d > best.RecentSessions14d {
				bestIdx = i
			}
			continue
		}
		if sourceRank(cur.SourceType) != sourceRank(best.SourceType) {
			if sourceRank(cur.SourceType) > sourceRank(best.SourceType) {
				bestIdx = i
			}
			continue
		}
		if len(cur.Routines) > len(best.Routines) {
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		sources[bestIdx].Recommended = true
	}

	return sources
}

func orderRoutinesForRotation(cfg WorkoutPlanConfig) []HevyRoutineSummary {
	if len(cfg.CachedRoutines) == 0 {
		return nil
	}
	byID := make(map[string]HevyRoutineSummary, len(cfg.CachedRoutines))
	for _, r := range cfg.CachedRoutines {
		byID[r.ID] = r
	}
	ordered := make([]HevyRoutineSummary, 0, len(cfg.CachedRoutines))
	seen := make(map[string]bool, len(cfg.CachedRoutines))
	for _, id := range cfg.RotationOrder {
		if r, ok := byID[id]; ok && !seen[id] {
			ordered = append(ordered, r)
			seen[id] = true
		}
	}
	for _, r := range cfg.CachedRoutines {
		if !seen[r.ID] {
			ordered = append(ordered, r)
			seen[r.ID] = true
		}
	}
	return ordered
}

func resolveNextRotationRoutine(cfg WorkoutPlanConfig, lastWorkout *Workout) (*HevyRoutineSummary, int) {
	ordered := orderRoutinesForRotation(cfg)
	if len(ordered) == 0 {
		return nil, 0
	}

	// Respect manual override until a newer workout is logged after override timestamp.
	if cfg.RotationOverrideID != "" {
		overrideValid := lastWorkout == nil || cfg.RotationOverrideSetAt == nil || !lastWorkout.StartedAt.After(*cfg.RotationOverrideSetAt)
		if overrideValid {
			for i := range ordered {
				if ordered[i].ID == cfg.RotationOverrideID {
					cp := ordered[i]
					return &cp, i
				}
			}
		}
	}

	if lastWorkout != nil {
		lastRID := extractRoutineIDFromWorkout(*lastWorkout)
		lastTitle := ""
		if lastWorkout.Title != nil {
			lastTitle = normalizeRoutineTitle(*lastWorkout.Title)
		}
		if lastRID != "" {
			for i := range ordered {
				if ordered[i].ID == lastRID {
					next := (i + 1) % len(ordered)
					cp := ordered[next]
					return &cp, next
				}
			}
		}
		if lastTitle != "" {
			for i := range ordered {
				if normalizeRoutineTitle(ordered[i].Title) == lastTitle {
					next := (i + 1) % len(ordered)
					cp := ordered[next]
					return &cp, next
				}
			}
		}
	}

	cp := ordered[0]
	return &cp, 0
}

func (s *Service) buildDiscoveryState(
	ctx context.Context,
	userID string,
	hevyConfigured bool,
	sources []HevyDetectedSource,
	cfg WorkoutPlanConfig,
	recent []Workout,
) (*HevyDiscoveryResponse, error) {
	existingPlans, err := s.repo.ListWorkoutPlans(ctx, userID)
	if err != nil {
		return nil, err
	}
	hasLegacy := false
	for _, p := range existingPlans {
		if p.HevyRoutineID == nil || strings.TrimSpace(*p.HevyRoutineID) == "" {
			hasLegacy = true
			break
		}
	}

	var lastWorkout *Workout
	var lastTitle *string
	var lastAt *time.Time
	if len(recent) > 0 {
		lastWorkout = &recent[0]
		lastTitle = recent[0].Title
		t := recent[0].StartedAt
		lastAt = &t
	}

	active, activeIdx := resolveNextRotationRoutine(cfg, lastWorkout)
	if sources == nil {
		sources = []HevyDetectedSource{}
	}

	return &HevyDiscoveryResponse{
		HevyConfigured:     hevyConfigured,
		Sources:            sources,
		Config:             cfg,
		ActiveRoutine:      active,
		ActiveIndex:        activeIdx,
		LastCompletedTitle: lastTitle,
		LastCompletedAt:    lastAt,
		HasLegacyPlan:      hasLegacy,
	}, nil
}

// DiscoverHevySources queries Hevy /v1/routine_folders and /v1/routines live and crosses them with recent workouts.
func (s *Service) DiscoverHevySources(ctx context.Context, userID string) (*HevyDiscoveryResponse, error) {
	cfg, err := s.repo.GetWorkoutPlanConfig(ctx, userID)
	if err != nil {
		return nil, err
	}
	recent, err := s.repo.ListRecentHevyWorkouts(ctx, userID, time.Now().AddDate(0, 0, -45), 40)
	if err != nil {
		return nil, err
	}

	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		return nil, err
	}
	if secrets.HevyAPIKeyEnc == "" {
		return s.buildDiscoveryState(ctx, userID, false, nil, cfg, recent)
	}
	apiKey, err := s.cipher.Decrypt(secrets.HevyAPIKeyEnc)
	if err != nil {
		return nil, fmt.Errorf("error desxifrant clau Hevy: %w", err)
	}

	folders, folderErr := s.hevyClient.FetchRoutineFolders(ctx, apiKey)
	if folderErr != nil {
		log.Printf("hevy discover folders warning user_id=%s err=%v", userID, folderErr)
		folders = nil
	}
	routines, err := s.hevyClient.FetchRoutines(ctx, apiKey)
	if err != nil {
		return nil, err
	}

	sources := buildHevyDetectedSources(folders, routines, recent, time.Now())
	return s.buildDiscoveryState(ctx, userID, true, sources, cfg, recent)
}

// GetWorkoutPlanConfigState returns the persisted workout plan config and active rotation routine using DB only.
func (s *Service) GetWorkoutPlanConfigState(ctx context.Context, userID string) (*HevyDiscoveryResponse, error) {
	cfg, err := s.repo.GetWorkoutPlanConfig(ctx, userID)
	if err != nil {
		return nil, err
	}
	recent, err := s.repo.ListRecentHevyWorkouts(ctx, userID, time.Now().AddDate(0, 0, -45), 20)
	if err != nil {
		return nil, err
	}
	secrets, _ := s.repo.GetIntegrationSecrets(ctx, userID)
	hevyConfigured := secrets != nil && secrets.HevyAPIKeyEnc != ""
	return s.buildDiscoveryState(ctx, userID, hevyConfigured, nil, cfg, recent)
}

// SaveWorkoutPlanConfig persists the user's selected training mode (hevy_rotation, hevy_fixed, or manual).
func (s *Service) SaveWorkoutPlanConfig(ctx context.Context, userID string, in SaveWorkoutPlanConfigInput) (*HevyDiscoveryResponse, error) {
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	switch mode {
	case PlanModeHevyRotation, PlanModeHevyFixed, PlanModeHevyTrainer, PlanModeManual:
	default:
		return nil, fmt.Errorf("mode de planificació no vàlid (hevy_rotation, hevy_fixed, hevy_trainer o manual)")
	}

	existing, err := s.repo.GetWorkoutPlanConfig(ctx, userID)
	if err != nil {
		return nil, err
	}

	autoSync := existing.AutoSyncExercises
	if in.AutoSyncExercises != nil {
		autoSync = *in.AutoSyncExercises
	}

	now := time.Now()
	cfg := WorkoutPlanConfig{
		Mode:              mode,
		HevySourceType:    strings.TrimSpace(in.HevySourceType),
		HevyFolderID:      in.HevyFolderID,
		HevySourceLabel:   strings.TrimSpace(in.HevySourceLabel),
		RotationOrder:     in.RotationOrder,
		AutoSyncExercises: autoSync,
		CachedRoutines:    in.Routines,
		LastSyncedAt:      &now,
	}
	if mode == PlanModeManual {
		cfg.RotationOverrideID = ""
		cfg.RotationOverrideSetAt = nil
	} else if mode == PlanModeHevyTrainer {
		cfg.RotationOverrideID = ""
		cfg.RotationOverrideSetAt = nil
		cfg.CachedRoutines = nil
		cfg.RotationOrder = nil
		if cfg.HevySourceLabel == "" {
			cfg.HevySourceLabel = "Hevy Trainer"
		}
	} else if len(cfg.CachedRoutines) == 0 && len(existing.CachedRoutines) > 0 {
		cfg.CachedRoutines = existing.CachedRoutines
	}
	if mode == PlanModeHevyRotation && len(cfg.RotationOrder) == 0 && len(cfg.CachedRoutines) > 0 {
		order := make([]string, 0, len(cfg.CachedRoutines))
		for _, r := range cfg.CachedRoutines {
			order = append(order, r.ID)
		}
		cfg.RotationOrder = order
	}

	if in.ReplaceLegacyPlan {
		if err := s.repo.DeleteAllWorkoutPlans(ctx, userID); err != nil {
			return nil, err
		}
	}

	if mode == PlanModeHevyFixed && len(in.FixedAssignments) > 0 {
		defaultRIR := "2-3"
		isActive := true
		for _, item := range in.FixedAssignments {
			st := strings.TrimSpace(item.SessionType)
			if st == "" {
				st = "strength"
			}
			if !IsValidSessionType(st) {
				st = "strength"
			}
			if _, err := s.UpsertWorkoutPlanDay(ctx, userID, item.DayOfWeek, UpsertPlanDayInput{
				Name:            item.Title,
				SessionType:     st,
				DurationMinutes: item.DurationMinutes,
				DefaultRIR:      &defaultRIR,
				Exercises:       item.Exercises,
				HevyRoutineID:   item.HevyRoutineID,
				IsActive:        &isActive,
			}); err != nil {
				return nil, err
			}
		}
	}

	if err := s.repo.SaveWorkoutPlanConfig(ctx, userID, cfg); err != nil {
		return nil, err
	}
	return s.GetWorkoutPlanConfigState(ctx, userID)
}

// SelectRotationRoutine manually picks today's rotation session or advances to the next one.
func (s *Service) SelectRotationRoutine(ctx context.Context, userID, routineID string, advance bool) (*HevyDiscoveryResponse, error) {
	cfg, err := s.repo.GetWorkoutPlanConfig(ctx, userID)
	if err != nil {
		return nil, err
	}
	ordered := orderRoutinesForRotation(cfg)
	if len(ordered) == 0 {
		return nil, fmt.Errorf("no hi ha rutines d'Hevy actives a la rotació")
	}

	now := time.Now()
	if advance {
		recent, _ := s.repo.ListRecentHevyWorkouts(ctx, userID, now.AddDate(0, 0, -45), 5)
		var last *Workout
		if len(recent) > 0 {
			last = &recent[0]
		}
		_, curIdx := resolveNextRotationRoutine(cfg, last)
		nextIdx := (curIdx + 1) % len(ordered)
		cfg.RotationOverrideID = ordered[nextIdx].ID
		cfg.RotationOverrideSetAt = &now
	} else {
		cleanID := strings.TrimSpace(routineID)
		found := false
		for _, r := range ordered {
			if r.ID == cleanID {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("rutina d'Hevy no trobada a la rotació activa")
		}
		cfg.RotationOverrideID = cleanID
		cfg.RotationOverrideSetAt = &now
	}

	if err := s.repo.SaveWorkoutPlanConfig(ctx, userID, cfg); err != nil {
		return nil, err
	}
	return s.GetWorkoutPlanConfigState(ctx, userID)
}

// RefreshLinkedHevyRoutines refreshes cached routines and linked weekday plans after a Hevy sync.
func (s *Service) RefreshLinkedHevyRoutines(ctx context.Context, userID, apiKey string) {
	cfg, err := s.repo.GetWorkoutPlanConfig(ctx, userID)
	if err != nil || cfg.Mode == PlanModeManual || cfg.Mode == PlanModeHevyTrainer || !cfg.AutoSyncExercises {
		return
	}
	routines, err := s.hevyClient.FetchRoutines(ctx, apiKey)
	if err != nil {
		log.Printf("hevy refresh linked routines warning user_id=%s err=%v", userID, err)
		return
	}
	byID := make(map[string]HevyRoutineSummary, len(routines))
	for _, r := range routines {
		sum := ConvertHevyRoutineToPlan(r)
		byID[sum.ID] = sum
	}

	if cfg.HevySourceType == HevySourceFolder && cfg.HevyFolderID != nil {
		var updated []HevyRoutineSummary
		for _, r := range routines {
			if r.FolderID != nil && *r.FolderID == *cfg.HevyFolderID {
				updated = append(updated, ConvertHevyRoutineToPlan(r))
			}
		}
		if len(updated) > 0 {
			cfg.CachedRoutines = updated
		}
	} else if cfg.HevySourceType == HevySourceMyRoutines {
		var updated []HevyRoutineSummary
		for _, r := range routines {
			if r.FolderID == nil {
				updated = append(updated, ConvertHevyRoutineToPlan(r))
			}
		}
		if len(updated) > 0 {
			cfg.CachedRoutines = updated
		}
	}
	now := time.Now()
	cfg.LastSyncedAt = &now
	_ = s.repo.SaveWorkoutPlanConfig(ctx, userID, cfg)

	if cfg.Mode == PlanModeHevyFixed {
		plans, err := s.repo.ListWorkoutPlans(ctx, userID)
		if err != nil {
			return
		}
		for _, p := range plans {
			if p.HevyRoutineID == nil || strings.TrimSpace(*p.HevyRoutineID) == "" {
				continue
			}
			sum, ok := byID[*p.HevyRoutineID]
			if !ok {
				continue
			}
			p.Name = sum.Title
			p.DurationMinutes = sum.DurationMinutes
			p.Exercises = sum.Exercises
			_, _ = s.repo.UpsertWorkoutPlanDay(ctx, p)
		}
	}
}

// GetDashboardTrainingContext returns the user's active workout plan mode and latest Hevy workout when in hevy_trainer mode.
func (s *Service) GetDashboardTrainingContext(ctx context.Context, userID string) (string, *LastHevyWorkoutSummary) {
	cfg, err := s.repo.GetWorkoutPlanConfig(ctx, userID)
	if err != nil {
		return PlanModeManual, nil
	}
	if cfg.Mode != PlanModeHevyTrainer {
		return cfg.Mode, nil
	}
	recent, err := s.repo.ListRecentHevyWorkouts(ctx, userID, time.Now().AddDate(0, 0, -60), 1)
	if err != nil || len(recent) == 0 {
		return cfg.Mode, nil
	}
	w := recent[0]
	title := "Sessió Hevy"
	if w.Title != nil && strings.TrimSpace(*w.Title) != "" {
		title = strings.TrimSpace(*w.Title)
	}
	return cfg.Mode, &LastHevyWorkoutSummary{
		Title:           title,
		StartedAt:       w.StartedAt,
		DurationMinutes: w.DurationMinutes,
		TotalVolumeKG:   w.TotalVolumeKG,
	}
}

// ResolveTodayPlan resolves what workout session applies today using DB only (never hits Hevy HTTP API).
func (s *Service) ResolveTodayPlan(ctx context.Context, userID, dayOfWeek string) (*ResolvedTodayPlan, error) {
	cfg, err := s.repo.GetWorkoutPlanConfig(ctx, userID)
	if err != nil {
		return nil, err
	}
	if cfg.Mode == PlanModeHevyTrainer {
		return nil, nil
	}

	if cfg.Mode == PlanModeHevyRotation && len(cfg.CachedRoutines) > 0 {
		recent, _ := s.repo.ListRecentHevyWorkouts(ctx, userID, time.Now().AddDate(0, 0, -45), 5)
		var last *Workout
		if len(recent) > 0 {
			last = &recent[0]
		}
		active, _ := resolveNextRotationRoutine(cfg, last)
		if active != nil {
			exRaw, _ := json.Marshal(active.Exercises)
			if len(exRaw) == 0 {
				exRaw = json.RawMessage(`[]`)
			}
			label := strings.TrimSpace(cfg.HevySourceLabel)
			if label == "" {
				label = "Hevy"
			}
			return &ResolvedTodayPlan{
				DayOfWeek:       dayOfWeek,
				Name:            active.Title,
				SessionType:     "strength",
				DurationMinutes: active.DurationMinutes,
				ExercisesCount:  len(active.Exercises),
				Exercises:       json.RawMessage(exRaw),
				SourceMode:      PlanModeHevyRotation,
				SourceLabel:     fmt.Sprintf("Hevy · %s (Rotació)", label),
				RoutineID:       active.ID,
			}, nil
		}
	}

	plan, err := s.repo.GetDayWorkoutPlanByWeekday(ctx, userID, dayOfWeek)
	if err != nil || plan == nil {
		return nil, err
	}
	exRaw, _ := json.Marshal(plan.Exercises)
	if len(exRaw) == 0 {
		exRaw = json.RawMessage(`[]`)
	}
	srcMode := PlanModeManual
	srcLabel := "Pla manual"
	routineID := ""
	if cfg.Mode == PlanModeHevyFixed && plan.HevyRoutineID != nil && *plan.HevyRoutineID != "" {
		srcMode = PlanModeHevyFixed
		label := strings.TrimSpace(cfg.HevySourceLabel)
		if label == "" {
			label = "Hevy"
		}
		srcLabel = fmt.Sprintf("Hevy · %s (Dies fixos)", label)
		routineID = *plan.HevyRoutineID
	}
	return &ResolvedTodayPlan{
		DayOfWeek:       plan.DayOfWeek,
		Name:            plan.Name,
		SessionType:     plan.SessionType,
		DurationMinutes: plan.DurationMinutes,
		DefaultRIR:      plan.DefaultRIR,
		ExercisesCount:  len(plan.Exercises),
		Exercises:       json.RawMessage(exRaw),
		SourceMode:      srcMode,
		SourceLabel:     srcLabel,
		RoutineID:       routineID,
	}, nil
}
