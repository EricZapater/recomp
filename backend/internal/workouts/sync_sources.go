package workouts

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// SyncSources configures which providers feed each training/activity domain.
type SyncSources struct {
	Strength      []string `json:"strength"`
	Cardio        []string `json:"cardio"`
	DailyActivity []string `json:"daily_activity"`
}

var (
	allowedStrengthSources = map[string]bool{
		"hevy":           true,
		"garmin":         true,
		"coros":          true,
		"health_connect": true,
		"manual":         true,
	}
	allowedCardioSources = map[string]bool{
		"garmin":         true,
		"coros":          true,
		"health_connect": true,
		"manual":         true,
	}
	allowedDailyActivitySources = map[string]bool{
		"garmin":         true,
		"coros":          true,
		"health_connect": true,
		"manual":         true,
	}
)

func sanitizeSourceSlice(items []string, allow map[string]bool) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		norm := strings.ToLower(strings.TrimSpace(raw))
		if norm == "" || !allow[norm] || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	return out
}

func containsSource(items []string, provider string) bool {
	norm := strings.ToLower(strings.TrimSpace(provider))
	for _, item := range items {
		if item == norm {
			return true
		}
	}
	return false
}

// ResolveSyncSources decodes stored sync_sources JSONB with fallback to legacy *_enabled booleans.
func ResolveSyncSources(raw json.RawMessage, hevyEnabled, garminEnabled, corosEnabled, hcEnabled bool) SyncSources {
	var parsed struct {
		Strength      *[]string `json:"strength"`
		Cardio        *[]string `json:"cardio"`
		DailyActivity *[]string `json:"daily_activity"`
	}
	hasRaw := len(raw) > 0 && strings.TrimSpace(string(raw)) != "" && strings.TrimSpace(string(raw)) != "null"
	if hasRaw {
		_ = json.Unmarshal(raw, &parsed)
	}

	buildDefaultStrength := func() []string {
		out := make([]string, 0, 5)
		if hevyEnabled {
			out = append(out, "hevy")
		}
		if garminEnabled {
			out = append(out, "garmin")
		}
		if corosEnabled {
			out = append(out, "coros")
		}
		if hcEnabled {
			out = append(out, "health_connect")
		}
		out = append(out, "manual")
		return out
	}

	buildDefaultWearable := func() []string {
		out := make([]string, 0, 4)
		if garminEnabled {
			out = append(out, "garmin")
		}
		if corosEnabled {
			out = append(out, "coros")
		}
		if hcEnabled {
			out = append(out, "health_connect")
		}
		out = append(out, "manual")
		return out
	}

	res := SyncSources{}
	if parsed.Strength != nil {
		res.Strength = sanitizeSourceSlice(*parsed.Strength, allowedStrengthSources)
	} else {
		res.Strength = buildDefaultStrength()
	}
	if parsed.Cardio != nil {
		res.Cardio = sanitizeSourceSlice(*parsed.Cardio, allowedCardioSources)
	} else {
		res.Cardio = buildDefaultWearable()
	}
	if parsed.DailyActivity != nil {
		res.DailyActivity = sanitizeSourceSlice(*parsed.DailyActivity, allowedDailyActivitySources)
	} else {
		res.DailyActivity = buildDefaultWearable()
	}
	return res
}

func (s SyncSources) HasStrengthSource(provider string) bool {
	return containsSource(s.Strength, provider)
}

func (s SyncSources) HasCardioSource(provider string) bool {
	return containsSource(s.Cardio, provider)
}

func (s SyncSources) HasDailyActivitySource(provider string) bool {
	return containsSource(s.DailyActivity, provider)
}

// ProviderEnabled reports whether provider is selected in at least one domain.
func (s SyncSources) ProviderEnabled(provider string) bool {
	return s.HasStrengthSource(provider) || s.HasCardioSource(provider) || s.HasDailyActivitySource(provider)
}

// LoadUserSyncSources reads the user's resolved SyncSources from user_integrations.
func LoadUserSyncSources(ctx context.Context, db *sql.DB, userID string) SyncSources {
	if db == nil {
		return ResolveSyncSources(nil, true, true, true, true)
	}
	var raw []byte
	var hevyEn, garminEn, corosEn, hcEn bool
	err := db.QueryRowContext(ctx, `
		SELECT sync_sources, hevy_enabled, garmin_enabled, coros_enabled, health_connect_enabled
		FROM user_integrations
		WHERE user_id = $1::uuid`,
		userID,
	).Scan(&raw, &hevyEn, &garminEn, &corosEn, &hcEn)
	if err != nil {
		return ResolveSyncSources(nil, true, true, true, true)
	}
	return ResolveSyncSources(raw, hevyEn, garminEn, corosEn, hcEn)
}

// BuildWorkoutSourceSQLFilter returns a safe SQL predicate matching workouts that originate from any allowed provider.
func BuildWorkoutSourceSQLFilter(sources []string) string {
	clauses := make([]string, 0, len(sources))
	seen := make(map[string]bool, len(sources))
	for _, raw := range sources {
		p := strings.ToLower(strings.TrimSpace(raw))
		if seen[p] {
			continue
		}
		seen[p] = true
		switch p {
		case "hevy":
			clauses = append(clauses, "(source = 'hevy' OR hevy_external_id IS NOT NULL)")
		case "garmin":
			clauses = append(clauses, "(source = 'garmin' OR wearable_source = 'garmin' OR garmin_external_id IS NOT NULL)")
		case "coros":
			clauses = append(clauses, "(source = 'coros' OR wearable_source = 'coros' OR coros_external_id IS NOT NULL)")
		case "health_connect":
			clauses = append(clauses, "(source = 'health_connect' OR wearable_source = 'health_connect' OR health_connect_external_id IS NOT NULL)")
		case "manual":
			clauses = append(clauses, "(source = 'manual')")
		}
	}
	if len(clauses) == 0 {
		return "FALSE"
	}
	return "(" + strings.Join(clauses, " OR ") + ")"
}
