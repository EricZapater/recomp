package workouts

import (
	"encoding/json"
	"testing"
	"time"
)

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func TestBuildHevyDetectedSources(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	fid := 42

	folders := []HevyRoutineFolder{
		{ID: fid, Index: 0, Title: "Recomp Upper/Lower"},
	}
	routines := []HevyRoutine{
		{ID: "r-ua", Title: "Upper A", FolderID: intPtr(fid), Exercises: []HevyRoutineExercise{{Title: "Press banca"}}},
		{ID: "r-la", Title: "Lower A", FolderID: intPtr(fid), Exercises: []HevyRoutineExercise{{Title: "Sentadilla"}}},
		{ID: "r-push", Title: "Push Custom", FolderID: nil, Exercises: []HevyRoutineExercise{{Title: "Press militar"}}},
	}

	rawUA, _ := json.Marshal(map[string]any{"routine_id": "r-ua"})
	rawLA, _ := json.Marshal(map[string]any{"routine_id": "r-la"})
	rawFree, _ := json.Marshal(map[string]any{
		"exercises": []map[string]any{
			{"title": "Dominades", "sets": []map[string]any{{"type": "normal", "reps": 8}, {"type": "normal", "reps": 8}}},
		},
	})

	dur50 := 50
	recent := []Workout{
		{Title: strPtr("Upper A"), StartedAt: now.AddDate(0, 0, -2), RawPayload: rawUA},
		{Title: strPtr("Lower A"), StartedAt: now.AddDate(0, 0, -5), RawPayload: rawLA},
		{Title: strPtr("Upper A"), StartedAt: now.AddDate(0, 0, -8), RawPayload: rawUA},
		{Title: strPtr("Full Body Improvisat"), StartedAt: now.AddDate(0, 0, -4), DurationMinutes: &dur50, RawPayload: rawFree},
	}

	sources := buildHevyDetectedSources(folders, routines, recent, now)
	if len(sources) != 3 {
		t.Fatalf("expected 3 detected sources (folder, my_routines, recent_history), got %d: %+v", len(sources), sources)
	}

	byKey := map[string]HevyDetectedSource{}
	for _, s := range sources {
		byKey[s.Key] = s
	}

	folderSrc, ok := byKey["folder:42"]
	if !ok {
		t.Fatalf("missing folder:42 source in %+v", sources)
	}
	if folderSrc.RecentSessions14d != 3 || !folderSrc.Recommended || len(folderSrc.Routines) != 2 {
		t.Fatalf("unexpected folder source: %+v", folderSrc)
	}

	mySrc, ok := byKey["my_routines"]
	if !ok || len(mySrc.Routines) != 1 || mySrc.RecentSessions14d != 0 || mySrc.Recommended {
		t.Fatalf("unexpected my_routines source: %+v", mySrc)
	}

	histSrc, ok := byKey["recent_history"]
	if !ok || len(histSrc.Routines) != 1 || histSrc.RecentSessions14d != 1 {
		t.Fatalf("unexpected recent_history source: %+v", histSrc)
	}
	if histSrc.Routines[0].Title != "Full Body Improvisat" || len(histSrc.Routines[0].Exercises) != 1 {
		t.Fatalf("unexpected extracted history routine: %+v", histSrc.Routines[0])
	}
}

func TestResolveNextRotationRoutine(t *testing.T) {
	base := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	r1 := HevyRoutineSummary{ID: "r1", Title: "Upper A", DurationMinutes: 50}
	r2 := HevyRoutineSummary{ID: "r2", Title: "Lower A", DurationMinutes: 45}
	r3 := HevyRoutineSummary{ID: "r3", Title: "Upper B", DurationMinutes: 50}

	cfg := WorkoutPlanConfig{
		Mode:           PlanModeHevyRotation,
		RotationOrder:  []string{"r1", "r2", "r3"},
		CachedRoutines: []HevyRoutineSummary{r3, r1, r2},
	}

	// 1. No previous workout -> picks first ordered routine (r1)
	act, idx := resolveNextRotationRoutine(cfg, nil)
	if act == nil || act.ID != "r1" || idx != 0 {
		t.Fatalf("expected r1 at idx 0, got %+v idx=%d", act, idx)
	}

	// 2. Last workout matched by routine_id (r1) -> advances to r2
	rawR1, _ := json.Marshal(map[string]any{"routine_id": "r1"})
	wR1 := &Workout{Title: strPtr("Anything"), StartedAt: base, RawPayload: rawR1}
	act, idx = resolveNextRotationRoutine(cfg, wR1)
	if act == nil || act.ID != "r2" || idx != 1 {
		t.Fatalf("expected r2 at idx 1, got %+v idx=%d", act, idx)
	}

	// 3. Wrap-around when last workout is r3 (matched by title fallback) -> r1
	wR3 := &Workout{Title: strPtr("upper b"), StartedAt: base}
	act, idx = resolveNextRotationRoutine(cfg, wR3)
	if act == nil || act.ID != "r1" || idx != 0 {
		t.Fatalf("expected wrap-around to r1 at idx 0, got %+v idx=%d", act, idx)
	}

	// 4. Manual override newer than last workout wins
	overrideTime := base.Add(2 * time.Hour)
	cfg.RotationOverrideID = "r3"
	cfg.RotationOverrideSetAt = &overrideTime
	act, idx = resolveNextRotationRoutine(cfg, wR1)
	if act == nil || act.ID != "r3" || idx != 2 {
		t.Fatalf("expected override r3 at idx 2, got %+v idx=%d", act, idx)
	}

	// 5. Newer workout completed after override clears override effect
	wAfter := &Workout{Title: strPtr("Upper A"), StartedAt: overrideTime.Add(1 * time.Hour), RawPayload: rawR1}
	act, idx = resolveNextRotationRoutine(cfg, wAfter)
	if act == nil || act.ID != "r2" || idx != 1 {
		t.Fatalf("expected override ignored after newer workout, got r2 want got %+v idx=%d", act, idx)
	}
}

func TestHevyTrainerModeConstantAndEmptyRotation(t *testing.T) {
	if PlanModeHevyTrainer != "hevy_trainer" {
		t.Fatalf("expected PlanModeHevyTrainer=hevy_trainer, got %q", PlanModeHevyTrainer)
	}
	emptyCfg := WorkoutPlanConfig{Mode: PlanModeHevyTrainer}
	if ord := orderRoutinesForRotation(emptyCfg); len(ord) != 0 {
		t.Fatalf("expected empty rotation list for hevy_trainer, got %d items", len(ord))
	}
	if act, idx := resolveNextRotationRoutine(emptyCfg, nil); act != nil || idx != 0 {
		t.Fatalf("expected nil active routine for empty config, got %+v idx=%d", act, idx)
	}
}
