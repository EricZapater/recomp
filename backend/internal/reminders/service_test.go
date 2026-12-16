package reminders

import (
	"reflect"
	"testing"
	"time"
)

func hasType(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func TestDueReminderTypesScheduleAndPause(t *testing.T) {
	madrid, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatalf("LoadLocation failed: %v", err)
	}
	cfg := DefaultSchedule()

	// Wednesday 2026-12-16 08:05 -> weigh_in (Mon/Wed/Fri/Sun 08:00)
	wed0805 := time.Date(2026, 12, 16, 8, 5, 0, 0, madrid)
	due := DueReminderTypes(wed0805, nil, cfg)
	if !hasType(due, TypeWeighIn) || len(due) != 1 {
		t.Fatalf("wed 08:05 got %v, want [weigh_in]", due)
	}

	// Tuesday 2026-12-15 08:05 -> NOT weigh_in
	tue0805 := time.Date(2026, 12, 15, 8, 5, 0, 0, madrid)
	if dueTue := DueReminderTypes(tue0805, nil, cfg); len(dueTue) != 0 {
		t.Fatalf("tue 08:05 got %v, want empty", dueTue)
	}

	// Day 15 at 08:35 -> progress_photos
	tue0835 := time.Date(2026, 12, 15, 8, 35, 0, 0, madrid)
	duePhotos := DueReminderTypes(tue0835, nil, cfg)
	if !hasType(duePhotos, TypeProgressPhotos) || len(duePhotos) != 1 {
		t.Fatalf("day 15 08:35 got %v, want [progress_photos]", duePhotos)
	}

	// Wednesday 11:30 -> workout (Cardio Z2 included!)
	wed1130 := time.Date(2026, 12, 16, 11, 30, 0, 0, madrid)
	dueWedWorkout := DueReminderTypes(wed1130, nil, cfg)
	if !hasType(dueWedWorkout, TypeWorkout) {
		t.Fatalf("wed 11:30 expected workout reminder for Cardio Z2, got %v", dueWedWorkout)
	}

	// Saturday 11:30 -> NOT workout
	sat1130 := time.Date(2026, 12, 19, 11, 30, 0, 0, madrid)
	if dueSat := DueReminderTypes(sat1130, nil, cfg); len(dueSat) != 0 {
		t.Fatalf("sat 11:30 got %v, want empty", dueSat)
	}

	// 15:35 lunch, 19:45 NEAT, 21:40 dinner
	if got := DueReminderTypes(time.Date(2026, 12, 16, 15, 35, 0, 0, madrid), nil, cfg); !reflect.DeepEqual(got, []string{TypeMealLunch}) {
		t.Fatalf("15:35 got %v", got)
	}
	if got := DueReminderTypes(time.Date(2026, 12, 16, 19, 45, 0, 0, madrid), nil, cfg); !reflect.DeepEqual(got, []string{TypeNEATSteps}) {
		t.Fatalf("19:45 got %v", got)
	}
	if got := DueReminderTypes(time.Date(2026, 12, 16, 21, 40, 0, 0, madrid), nil, cfg); !reflect.DeepEqual(got, []string{TypeMealDinner}) {
		t.Fatalf("21:40 got %v", got)
	}

	// Vacation pause: paused_until >= localDate suppresses all reminders.
	paused := "2026-12-20"
	if got := DueReminderTypes(wed1130, &paused, cfg); len(got) != 0 {
		t.Fatalf("expected paused user to get no reminders, got %v", got)
	}
	pastPaused := "2026-12-15"
	if got := DueReminderTypes(wed1130, &pastPaused, cfg); !hasType(got, TypeWorkout) {
		t.Fatalf("expected expired pause to resume reminders, got %v", got)
	}
}

func TestParseReminderScheduleOverrides(t *testing.T) {
	raw := []byte(`{"workout_time":"12:15","dinner_time":"22:00","weigh_in_time":"bad"}`)
	cfg := ParseReminderSchedule(raw)
	if cfg.WorkoutTime != "12:15" || cfg.DinnerTime != "22:00" {
		t.Fatalf("expected custom overrides applied, got %+v", cfg)
	}
	if cfg.WeighInTime != "08:00" {
		t.Fatalf("expected invalid time to fallback to 08:00, got %s", cfg.WeighInTime)
	}
}
