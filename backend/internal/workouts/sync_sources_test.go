package workouts

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestResolveSyncSourcesDefaultsFromLegacyBooleans(t *testing.T) {
	got := ResolveSyncSources(nil, true, false, true, false)

	wantStrength := []string{"hevy", "coros", "manual"}
	wantCardio := []string{"coros", "manual"}
	wantDaily := []string{"coros", "manual"}

	if !reflect.DeepEqual(got.Strength, wantStrength) {
		t.Fatalf("Strength = %v, want %v", got.Strength, wantStrength)
	}
	if !reflect.DeepEqual(got.Cardio, wantCardio) {
		t.Fatalf("Cardio = %v, want %v", got.Cardio, wantCardio)
	}
	if !reflect.DeepEqual(got.DailyActivity, wantDaily) {
		t.Fatalf("DailyActivity = %v, want %v", got.DailyActivity, wantDaily)
	}
}

func TestResolveSyncSourcesExplicitEmptyAndSanitization(t *testing.T) {
	raw := json.RawMessage(`{
		"strength": ["HEVY", "hevy", "coros", "invalid_provider", " "],
		"cardio": [],
		"daily_activity": ["hevy", "garmin", "GARMIN"]
	}`)

	got := ResolveSyncSources(raw, true, true, true, true)

	wantStrength := []string{"hevy", "coros"}
	if !reflect.DeepEqual(got.Strength, wantStrength) {
		t.Fatalf("Strength = %v, want %v", got.Strength, wantStrength)
	}
	if len(got.Cardio) != 0 {
		t.Fatalf("Cardio = %v, want empty slice", got.Cardio)
	}
	// hevy is not allowed for daily_activity
	wantDaily := []string{"garmin"}
	if !reflect.DeepEqual(got.DailyActivity, wantDaily) {
		t.Fatalf("DailyActivity = %v, want %v", got.DailyActivity, wantDaily)
	}
}

func TestResolveSyncSourcesPartialFallback(t *testing.T) {
	raw := json.RawMessage(`{"strength": ["garmin"]}`)
	got := ResolveSyncSources(raw, true, true, false, false)

	wantStrength := []string{"garmin"}
	wantCardio := []string{"garmin", "manual"}
	wantDaily := []string{"garmin", "manual"}

	if !reflect.DeepEqual(got.Strength, wantStrength) {
		t.Fatalf("Strength = %v, want %v", got.Strength, wantStrength)
	}
	if !reflect.DeepEqual(got.Cardio, wantCardio) {
		t.Fatalf("Cardio = %v, want %v", got.Cardio, wantCardio)
	}
	if !reflect.DeepEqual(got.DailyActivity, wantDaily) {
		t.Fatalf("DailyActivity = %v, want %v", got.DailyActivity, wantDaily)
	}
}

func TestSyncSourcesMembershipHelpers(t *testing.T) {
	s := SyncSources{
		Strength:      []string{"hevy", "coros"},
		Cardio:        []string{"garmin"},
		DailyActivity: []string{"garmin", "health_connect"},
	}

	if !s.HasStrengthSource("hevy") || !s.HasStrengthSource("COROS") {
		t.Fatal("expected hevy and coros as strength sources")
	}
	if s.HasStrengthSource("garmin") {
		t.Fatal("did not expect garmin as strength source")
	}
	if !s.HasCardioSource("garmin") || s.HasCardioSource("coros") {
		t.Fatal("unexpected cardio source membership")
	}
	if !s.HasDailyActivitySource("health_connect") || s.HasDailyActivitySource("coros") {
		t.Fatal("unexpected daily_activity source membership")
	}

	if !s.ProviderEnabled("hevy") || !s.ProviderEnabled("garmin") || !s.ProviderEnabled("coros") || !s.ProviderEnabled("health_connect") {
		t.Fatal("expected all configured providers to report enabled")
	}
	if s.ProviderEnabled("manual") {
		t.Fatal("did not expect manual to be enabled")
	}
}

func TestBuildWorkoutSourceSQLFilter(t *testing.T) {
	if got := BuildWorkoutSourceSQLFilter(nil); got != "FALSE" {
		t.Fatalf("empty filter = %q, want FALSE", got)
	}
	if got := BuildWorkoutSourceSQLFilter([]string{"unknown"}); got != "FALSE" {
		t.Fatalf("unknown-only filter = %q, want FALSE", got)
	}

	got := BuildWorkoutSourceSQLFilter([]string{"hevy", "coros", "HEVY", "manual"})
	if !strings.Contains(got, "hevy_external_id IS NOT NULL") {
		t.Fatalf("expected hevy predicate in %q", got)
	}
	if !strings.Contains(got, "coros_external_id IS NOT NULL") {
		t.Fatalf("expected coros predicate in %q", got)
	}
	if !strings.Contains(got, "source = 'manual'") {
		t.Fatalf("expected manual predicate in %q", got)
	}
	if strings.Count(got, "hevy_external_id IS NOT NULL") != 1 {
		t.Fatalf("expected deduplicated hevy predicate in %q", got)
	}
}
