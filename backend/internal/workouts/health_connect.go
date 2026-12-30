package workouts

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ErrHealthTokenInvalid = errors.New("token d'ingesta de Health Connect invàlid o revocat")

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func buildHealthWebhookURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return "/api/sync/health-ingest"
	}
	return trimmed + "/api/sync/health-ingest"
}

// GetHealthConnectToken returns the user's current Health Connect ingest token status (and decrypted token if configured).
func (s *Service) GetHealthConnectToken(ctx context.Context, userID, baseURL string) (*HealthConnectTokenResponse, error) {
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		return nil, err
	}
	resp := &HealthConnectTokenResponse{
		Configured: secrets.HealthIngestTokenHash != "",
		WebhookURL: buildHealthWebhookURL(baseURL),
	}
	if secrets.HealthIngestTokenEnc != "" {
		tok, decErr := s.cipher.Decrypt(secrets.HealthIngestTokenEnc)
		if decErr == nil && tok != "" {
			resp.Token = &tok
		}
	}
	return resp, nil
}

// RegenerateHealthConnectToken creates a new personal webhook token for Health Connect ingestion.
func (s *Service) RegenerateHealthConnectToken(ctx context.Context, userID, baseURL string) (*HealthConnectTokenResponse, error) {
	randPart, err := randomBase64URL(24)
	if err != nil {
		return nil, err
	}
	tok := "hc_" + randPart
	hash := sha256Hex(tok)
	enc, err := s.cipher.Encrypt(tok)
	if err != nil {
		return nil, err
	}
	if err := s.repo.SetHealthIngestToken(ctx, userID, hash, enc); err != nil {
		return nil, err
	}
	return &HealthConnectTokenResponse{
		Configured: true,
		Token:      &tok,
		WebhookURL: buildHealthWebhookURL(baseURL),
	}, nil
}

// RevokeHealthConnectToken clears the user's Health Connect webhook token.
func (s *Service) RevokeHealthConnectToken(ctx context.Context, userID string) error {
	return s.repo.ClearHealthIngestToken(ctx, userID)
}

// HealthIngestWorkout is a normalized workout parsed from a Health Connect webhook or export.
type HealthIngestWorkout struct {
	ExternalID      string
	ActivityType    string
	Title           string
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationMinutes int
	AvgHR           *int
	CaloriesBurned  *int
	RawPayload      json.RawMessage
}

// HealthIngestBundle holds normalized daily metrics and workouts from Health Connect / Google Fit exports.
type HealthIngestBundle struct {
	Daily    []GarminDailyPayload
	Workouts []HealthIngestWorkout
}

var (
	reLeadingNum   = regexp.MustCompile(`^[+-]?[\d\s\x{00a0}.,]+`)
	reSlashDateDMY = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})/(20\d{2})\b`)
)

func parseLocalizedNumber(v any) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	case string:
		raw := strings.TrimSpace(val)
		if raw == "" {
			return 0, false
		}
		tok := reLeadingNum.FindString(raw)
		if tok == "" {
			return 0, false
		}
		s := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(tok), " ", ""), "\u00a0", "")
		hasDot := strings.Contains(s, ".")
		hasComma := strings.Contains(s, ",")
		switch {
		case hasDot && hasComma:
			if strings.LastIndex(s, ",") > strings.LastIndex(s, ".") {
				s = strings.ReplaceAll(s, ".", "")
				s = strings.ReplaceAll(s, ",", ".")
			} else {
				s = strings.ReplaceAll(s, ",", "")
			}
		case hasComma:
			if strings.Count(s, ",") > 1 {
				s = strings.ReplaceAll(s, ",", "")
			} else {
				parts := strings.SplitN(s, ",", 2)
				if len(parts[1]) == 3 && len(parts[0]) >= 1 && parts[0] != "0" {
					s = parts[0] + parts[1]
				} else {
					s = parts[0] + "." + parts[1]
				}
			}
		case hasDot:
			if strings.Count(s, ".") > 1 {
				s = strings.ReplaceAll(s, ".", "")
			} else {
				parts := strings.SplitN(s, ".", 2)
				if len(parts[1]) == 3 && len(parts[0]) >= 1 && parts[0] != "0" {
					s = parts[0] + parts[1]
				}
			}
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

func parseLocalizedInt(v any) (int, bool) {
	f, ok := parseLocalizedNumber(v)
	if !ok {
		return 0, false
	}
	return int(math.Round(f)), true
}

func parseFlexibleDate(raw string, loc *time.Location) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if loc == nil {
		loc = time.Local
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.In(loc).Format("2006-01-02")
		}
	}
	if m := reSlashDateDMY.FindStringSubmatch(s); len(m) == 4 {
		d, errD := strconv.Atoi(m[1])
		mo, errM := strconv.Atoi(m[2])
		y, errY := strconv.Atoi(m[3])
		if errD == nil && errM == nil && errY == nil && d >= 1 && d <= 31 && mo >= 1 && mo <= 12 {
			return fmt.Sprintf("%04d-%02d-%02d", y, mo, d)
		}
	}
	return normalizeCorosDate(s)
}

func parseFlexibleTimestamp(raw string, loc *time.Location) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
		if loc != nil && !strings.ContainsAny(s, "Z+-") {
			if t, err := time.ParseInLocation(layout, s, loc); err == nil {
				return t, true
			}
		}
	}
	if d := parseFlexibleDate(s, loc); d != "" {
		if loc == nil {
			loc = time.UTC
		}
		if t, err := time.ParseInLocation("2006-01-02", d, loc); err == nil {
			return t.Add(12 * time.Hour), true
		}
	}
	return time.Time{}, false
}

func normalizeHealthConnectExerciseType(raw any) (actType, defaultTitle string) {
	if code, ok := jsonNumberInt(raw); ok && code > 0 {
		switch code {
		case 70, 80, 81: // Strength Training, Weightlifting
			return "strength_training", "Entrenament de força (Health Connect)"
		case 56, 57: // Running, Treadmill running
			return "running", "Cursa (Health Connect)"
		case 8, 9: // Biking, stationary biking
			return "cycling", "Ciclisme (Health Connect)"
		case 73, 74: // Swimming open water / pool
			return "swimming", "Natació (Health Connect)"
		case 37: // Hiking
			return "hiking", "Senderisme (Health Connect)"
		case 79: // Walking
			return "walking", "Caminada (Health Connect)"
		}
	}
	s := strings.ToLower(strings.TrimSpace(jsonString(raw)))
	switch {
	case strings.Contains(s, "strength") || strings.Contains(s, "weight") || strings.Contains(s, "gym") || strings.Contains(s, "força"):
		return "strength_training", "Entrenament de força (Health Connect)"
	case strings.Contains(s, "run"):
		return "running", "Cursa (Health Connect)"
	case strings.Contains(s, "bik") || strings.Contains(s, "cycl"):
		return "cycling", "Ciclisme (Health Connect)"
	case strings.Contains(s, "swim"):
		return "swimming", "Natació (Health Connect)"
	case strings.Contains(s, "hik"):
		return "hiking", "Senderisme (Health Connect)"
	case strings.Contains(s, "walk"):
		return "walking", "Caminada (Health Connect)"
	case strings.Contains(s, "cardio") || strings.Contains(s, "elliptical") || strings.Contains(s, "row"):
		return "indoor_cardio", "Cardio (Health Connect)"
	default:
		if s != "" {
			return strings.ReplaceAll(s, " ", "_"), "Activitat Health Connect"
		}
		return "other", "Activitat Health Connect"
	}
}

// ParseHealthConnectJSON parses native, single-day flat, or raw Health Connect bridge JSON payloads.
func ParseHealthConnectJSON(raw []byte, now time.Time) (*HealthIngestBundle, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("cos JSON buit")
	}

	var doc map[string]any
	if err := json.Unmarshal(trimmed, &doc); err != nil {
		return nil, fmt.Errorf("JSON no vàlid: %w", err)
	}

	dailyByDate := map[string]*GarminDailyPayload{}
	var workouts []HealthIngestWorkout
	loc := now.Location()
	if loc == nil {
		loc = time.UTC
	}

	// 1. Native daily_activity array
	if arr, ok := doc["daily_activity"].([]any); ok {
		for _, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			dStr := normalizeCorosDate(jsonString(m["activity_date"]))
			if dStr == "" {
				dStr = normalizeCorosDate(jsonString(m["date"]))
			}
			if dStr == "" {
				continue
			}
			entry := GarminDailyPayload{ActivityDate: dStr}
			if v, ok := jsonNumberInt(m["steps"]); ok && v > 0 {
				entry.Steps = v
			}
			for _, ck := range []string{"active_kcal", "activeKcal", "kcal", "calories"} {
				if v, ok := jsonNumberInt(m[ck]); ok && v > 0 {
					entry.ActiveKcal = v
					break
				}
			}
			for _, sk := range []string{"sleep_minutes", "sleepMinutes"} {
				if v, ok := jsonNumberInt(m[sk]); ok && v > 0 {
					entry.SleepMinutes = &v
					break
				}
			}
			for _, rk := range []string{"resting_hr", "restingHr", "resting_heart_rate"} {
				if v, ok := jsonNumberInt(m[rk]); ok && v >= 25 && v <= 200 {
					entry.RestingHR = &v
					break
				}
			}
			mergeDailyEntry(dailyByDate, entry)
		}
	}

	// 2. Native workouts array
	if arr, ok := doc["workouts"].([]any); ok {
		for idx, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if w, ok := parseNativeOrSessionWorkout(m, idx, loc); ok {
				workouts = append(workouts, w)
			}
		}
	}

	// 3. Raw Health Connect records: steps, activeCaloriesBurned, sleep, restingHeartRate, exerciseSessions
	if arr, ok := doc["steps"].([]any); ok {
		for _, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			cnt, ok := jsonNumberInt(m["count"])
			if !ok || cnt <= 0 {
				continue
			}
			dStr := ""
			for _, tk := range []string{"startTime", "start_time", "endTime", "date"} {
				if t, ok := parseFlexibleTimestamp(jsonString(m[tk]), loc); ok {
					dStr = t.In(loc).Format("2006-01-02")
					break
				}
			}
			if dStr == "" {
				dStr = now.Format("2006-01-02")
			}
			cur := dailyByDate[dStr]
			if cur == nil {
				dailyByDate[dStr] = &GarminDailyPayload{ActivityDate: dStr, Steps: cnt}
			} else {
				cur.Steps += cnt
			}
		}
	}

	for _, key := range []string{"activeCaloriesBurned", "active_calories_burned", "totalCaloriesBurned"} {
		if arr, ok := doc[key].([]any); ok {
			for _, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				kcal := 0
				if energy, ok := m["energy"].(map[string]any); ok {
					if v, ok := jsonNumberInt(energy["inKilocalories"]); ok && v > 0 {
						kcal = v
					}
				}
				if kcal == 0 {
					for _, ck := range []string{"kcal", "inKilocalories", "calories"} {
						if v, ok := jsonNumberInt(m[ck]); ok && v > 0 {
							kcal = v
							break
						}
					}
				}
				if kcal <= 0 {
					continue
				}
				dStr := ""
				for _, tk := range []string{"startTime", "start_time", "endTime", "date"} {
					if t, ok := parseFlexibleTimestamp(jsonString(m[tk]), loc); ok {
						dStr = t.In(loc).Format("2006-01-02")
						break
					}
				}
				if dStr == "" {
					dStr = now.Format("2006-01-02")
				}
				cur := dailyByDate[dStr]
				if cur == nil {
					dailyByDate[dStr] = &GarminDailyPayload{ActivityDate: dStr, ActiveKcal: kcal}
				} else {
					cur.ActiveKcal += kcal
				}
			}
		}
	}

	for _, key := range []string{"sleep", "sleepSessions", "sleep_sessions"} {
		if arr, ok := doc[key].([]any); ok {
			for _, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				mins, ok := jsonNumberInt(m["durationMinutes"])
				if !ok || mins <= 0 {
					mins, _ = jsonNumberInt(m["minutes"])
				}
				st, hasSt := parseFlexibleTimestamp(jsonString(m["startTime"]), loc)
				et, hasEt := parseFlexibleTimestamp(jsonString(m["endTime"]), loc)
				if mins <= 0 && hasSt && hasEt && et.After(st) {
					mins = int(math.Round(et.Sub(st).Minutes()))
				}
				if mins <= 0 {
					continue
				}
				dStr := normalizeCorosDate(jsonString(m["date"]))
				if dStr == "" && hasEt {
					dStr = et.In(loc).Format("2006-01-02")
				} else if dStr == "" && hasSt {
					dStr = st.In(loc).Format("2006-01-02")
				}
				if dStr == "" {
					dStr = now.Format("2006-01-02")
				}
				cur := dailyByDate[dStr]
				if cur == nil {
					v := mins
					dailyByDate[dStr] = &GarminDailyPayload{ActivityDate: dStr, SleepMinutes: &v}
				} else if cur.SleepMinutes == nil {
					v := mins
					cur.SleepMinutes = &v
				} else {
					v := *cur.SleepMinutes + mins
					cur.SleepMinutes = &v
				}
			}
		}
	}

	for _, key := range []string{"restingHeartRate", "resting_heart_rate"} {
		if arr, ok := doc[key].([]any); ok {
			for _, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				bpm := 0
				for _, bk := range []string{"beatsPerMinute", "bpm", "resting_hr"} {
					if v, ok := jsonNumberInt(m[bk]); ok && v >= 25 && v <= 200 {
						bpm = v
						break
					}
				}
				if bpm == 0 {
					continue
				}
				dStr := normalizeCorosDate(jsonString(m["date"]))
				if dStr == "" {
					for _, tk := range []string{"time", "startTime", "endTime"} {
						if t, ok := parseFlexibleTimestamp(jsonString(m[tk]), loc); ok {
							dStr = t.In(loc).Format("2006-01-02")
							break
						}
					}
				}
				if dStr == "" {
					dStr = now.Format("2006-01-02")
				}
				mergeDailyEntry(dailyByDate, GarminDailyPayload{ActivityDate: dStr, RestingHR: &bpm})
			}
		}
	}

	for _, key := range []string{"exerciseSessions", "exercise_sessions"} {
		if arr, ok := doc[key].([]any); ok {
			for idx, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if w, ok := parseNativeOrSessionWorkout(m, idx, loc); ok {
					workouts = append(workouts, w)
				}
			}
		}
	}

	// 4. Flat single-day payload fallback (Tasker / MacroDroid / Apple Shortcuts iOS)
	flatSteps, _ := parseLocalizedInt(doc["steps"])
	flatKcal := 0
	for _, ck := range []string{"active_kcal", "activeKcal", "active_energy", "activeEnergy", "kcal", "calories"} {
		if v, ok := parseLocalizedInt(doc[ck]); ok && v > 0 {
			flatKcal = v
			break
		}
	}
	var flatSleep *int
	for _, sk := range []string{"sleep_minutes", "sleepMinutes"} {
		if v, ok := parseLocalizedInt(doc[sk]); ok && v > 0 {
			flatSleep = &v
			break
		}
	}
	if flatSleep == nil {
		for _, hk := range []string{"sleep_hours", "sleepHours"} {
			if hrs, ok := parseLocalizedNumber(doc[hk]); ok && hrs > 0 {
				mins := int(math.Round(hrs * 60))
				if mins > 0 {
					flatSleep = &mins
					break
				}
			}
		}
	}
	var flatRHR *int
	for _, rk := range []string{"resting_hr", "restingHr", "resting_heart_rate", "restingHeartRate", "rhr"} {
		if v, ok := parseLocalizedInt(doc[rk]); ok && v >= 25 && v <= 220 {
			flatRHR = &v
			break
		}
	}
	if flatSteps > 0 || flatKcal > 0 || flatSleep != nil || flatRHR != nil {
		dStr := parseFlexibleDate(jsonString(doc["date"]), loc)
		if dStr == "" {
			dStr = parseFlexibleDate(jsonString(doc["activity_date"]), loc)
		}
		if dStr == "" {
			dStr = now.Format("2006-01-02")
		}
		mergeDailyEntry(dailyByDate, GarminDailyPayload{
			ActivityDate: dStr,
			Steps:        flatSteps,
			ActiveKcal:   flatKcal,
			SleepMinutes: flatSleep,
			RestingHR:    flatRHR,
		})
	}

	if wMap, ok := doc["workout"].(map[string]any); ok {
		if w, ok := parseNativeOrSessionWorkout(wMap, 0, loc); ok {
			workouts = append(workouts, w)
		}
	}

	bundle := &HealthIngestBundle{
		Daily:    sortedDailySlice(dailyByDate),
		Workouts: workouts,
	}
	if len(bundle.Daily) == 0 && len(bundle.Workouts) == 0 {
		return nil, fmt.Errorf("no s'han trobat mètriques ni entrenaments vàlids al JSON")
	}
	return bundle, nil
}

func parseNativeOrSessionWorkout(m map[string]any, idx int, loc *time.Location) (HealthIngestWorkout, bool) {
	var startedAt time.Time
	for _, sk := range []string{"started_at", "startTime", "start_time"} {
		if t, ok := parseFlexibleTimestamp(jsonString(m[sk]), loc); ok {
			startedAt = t
			break
		}
	}
	if startedAt.IsZero() {
		return HealthIngestWorkout{}, false
	}

	var endedPtr *time.Time
	for _, ek := range []string{"ended_at", "endTime", "end_time"} {
		if t, ok := parseFlexibleTimestamp(jsonString(m[ek]), loc); ok && t.After(startedAt) {
			endedPtr = &t
			break
		}
	}

	durMin := 0
	for _, dk := range []string{"duration_minutes", "durationMinutes"} {
		if v, ok := jsonNumberInt(m[dk]); ok && v > 0 {
			durMin = v
			break
		}
	}
	if durMin == 0 && endedPtr != nil {
		durMin = int(math.Round(endedPtr.Sub(startedAt).Minutes()))
	} else if durMin > 0 && endedPtr == nil {
		t := startedAt.Add(time.Duration(durMin) * time.Minute)
		endedPtr = &t
	}

	var actSource any = m["activity_type"]
	if actSource == nil {
		actSource = m["exerciseType"]
	}
	if actSource == nil {
		actSource = m["type"]
	}
	actType, defTitle := normalizeHealthConnectExerciseType(actSource)

	title := jsonString(m["title"])
	if title == "" {
		title = defTitle
	}

	extID := jsonString(m["external_id"])
	if extID == "" {
		extID = jsonString(m["id"])
	}
	if extID == "" {
		if meta, ok := m["metadata"].(map[string]any); ok {
			extID = jsonString(meta["id"])
		}
	}
	if extID == "" {
		extID = fmt.Sprintf("hc-%d-%s-%d", startedAt.Unix(), actType, idx)
	}

	var avgHRPtr, calPtr *int
	for _, hk := range []string{"avg_hr", "avgHeartRate", "averageHeartRate"} {
		if v, ok := jsonNumberInt(m[hk]); ok && v > 0 {
			avgHRPtr = &v
			break
		}
	}
	for _, ck := range []string{"calories_burned", "calories", "kcal"} {
		if v, ok := jsonNumberInt(m[ck]); ok && v > 0 {
			calPtr = &v
			break
		}
	}

	rawJSON, _ := json.Marshal(m)
	return HealthIngestWorkout{
		ExternalID:      extID,
		ActivityType:    actType,
		Title:           title,
		StartedAt:       startedAt,
		EndedAt:         endedPtr,
		DurationMinutes: durMin,
		AvgHR:           avgHRPtr,
		CaloriesBurned:  calPtr,
		RawPayload:      rawJSON,
	}, true
}

// ParseHealthConnectCSV parses Google Takeout Fit "Daily activity metrics.csv" or generic daily CSV exports.
func ParseHealthConnectCSV(raw []byte) (*HealthIngestBundle, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV no vàlid: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("el CSV no conté files de dades")
	}

	colDate, colSteps, colKcal, colSleepMin, colSleepMs, colRHR := -1, -1, -1, -1, -1, -1
	for i, h := range rows[0] {
		norm := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		switch {
		case norm == "date" || norm == "activity_date" || norm == "day":
			colDate = i
		case strings.Contains(norm, "step"):
			colSteps = i
		case strings.Contains(norm, "kcal") || strings.Contains(norm, "calorie"):
			colKcal = i
		case strings.Contains(norm, "sleep") && strings.Contains(norm, "ms"):
			colSleepMs = i
		case strings.Contains(norm, "sleep"):
			colSleepMin = i
		case norm == "resting_hr" || strings.Contains(norm, "resting heart") || norm == "average heart rate (bpm)":
			colRHR = i
		}
	}
	if colDate < 0 {
		return nil, fmt.Errorf("no s'ha trobat columna de data al CSV")
	}

	byDate := map[string]*GarminDailyPayload{}
	parseFloatInt := func(s string) (int, bool) {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		return int(math.Round(f)), true
	}

	for _, row := range rows[1:] {
		if colDate >= len(row) {
			continue
		}
		dStr := normalizeCorosDate(row[colDate])
		if dStr == "" {
			continue
		}
		entry := GarminDailyPayload{ActivityDate: dStr}
		if colSteps >= 0 && colSteps < len(row) {
			if v, ok := parseFloatInt(row[colSteps]); ok && v > 0 {
				entry.Steps = v
			}
		}
		if colKcal >= 0 && colKcal < len(row) {
			if v, ok := parseFloatInt(row[colKcal]); ok && v > 0 {
				entry.ActiveKcal = v
			}
		}
		if colSleepMin >= 0 && colSleepMin < len(row) {
			if v, ok := parseFloatInt(row[colSleepMin]); ok && v > 0 {
				entry.SleepMinutes = &v
			}
		} else if colSleepMs >= 0 && colSleepMs < len(row) {
			if v, ok := parseFloatInt(row[colSleepMs]); ok && v > 0 {
				mins := v / 60000
				if mins > 0 {
					entry.SleepMinutes = &mins
				}
			}
		}
		if colRHR >= 0 && colRHR < len(row) {
			if v, ok := parseFloatInt(row[colRHR]); ok && v >= 25 && v <= 200 {
				entry.RestingHR = &v
			}
		}
		if entry.Steps > 0 || entry.ActiveKcal > 0 || entry.SleepMinutes != nil || entry.RestingHR != nil {
			mergeDailyEntry(byDate, entry)
		}
	}

	daily := sortedDailySlice(byDate)
	if len(daily) == 0 {
		return nil, fmt.Errorf("cap fila vàlida trobada al CSV")
	}
	return &HealthIngestBundle{Daily: daily}, nil
}

func (s *Service) persistHealthBundle(ctx context.Context, userID string, bundle *HealthIngestBundle) (*HealthIngestResult, error) {
	res := &HealthIngestResult{}
	secrets, _ := s.repo.GetIntegrationSecrets(ctx, userID)
	sources := ResolveSyncSources(nil, true, true, true, true)
	if secrets != nil {
		sources = secrets.SyncSources
	}
	if sources.HasDailyActivitySource("health_connect") {
		for _, d := range bundle.Daily {
			if err := s.repo.UpsertDailyActivity(ctx, userID, d); err != nil {
				s.repo.MarkHealthIngestSyncResult(ctx, userID, err)
				return nil, err
			}
			res.DailySynced++
		}
	}
	for _, w := range bundle.Workouts {
		isStr := IsWearableStrengthType(w.ActivityType)
		if (isStr && !sources.HasStrengthSource("health_connect")) || (!isStr && !sources.HasCardioSource("health_connect")) {
			continue
		}
		merged, err := s.repo.UpsertWearableWorkoutWithFusion(
			ctx, userID, "health_connect", w.ExternalID, w.ActivityType, w.Title,
			w.StartedAt, w.EndedAt, w.DurationMinutes, w.AvgHR, w.CaloriesBurned, w.RawPayload,
		)
		if err != nil {
			s.repo.MarkHealthIngestSyncResult(ctx, userID, err)
			return nil, err
		}
		res.WorkoutsSynced++
		if merged {
			res.Merged++
		}
	}
	s.repo.MarkHealthIngestSyncResult(ctx, userID, nil)
	return res, nil
}

// IngestHealthPayloadByToken validates a personal webhook token and persists the Health Connect JSON payload.
func (s *Service) IngestHealthPayloadByToken(ctx context.Context, token string, rawJSON []byte) (*HealthIngestResult, error) {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return nil, ErrHealthTokenInvalid
	}
	userID, enabled, err := s.repo.FindUserByHealthIngestTokenHash(ctx, sha256Hex(tok))
	if errors.Is(err, sql.ErrNoRows) || userID == "" {
		return nil, ErrHealthTokenInvalid
	}
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, fmt.Errorf("la sincronització de Health Connect està desactivada a Ajustos")
	}

	bundle, err := ParseHealthConnectJSON(rawJSON, time.Now())
	if err != nil {
		s.repo.MarkHealthIngestSyncResult(ctx, userID, err)
		return nil, err
	}
	return s.persistHealthBundle(ctx, userID, bundle)
}

// ImportHealthConnectFile parses an uploaded .json, .csv, .db/.sqlite, or .zip export and stores daily metrics & workouts.
func (s *Service) ImportHealthConnectFile(ctx context.Context, userID, filename string, data []byte) (*HealthIngestResult, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	var bundle *HealthIngestBundle
	var err error

	switch {
	case ext == ".db" || ext == ".sqlite" || IsSQLiteBytes(data):
		bundle, err = ParseHealthConnectSQLite(data, time.Local)
	case ext == ".zip":
		bundle, err = parseHealthConnectZip(data, time.Now())
	case ext == ".csv":
		bundle, err = ParseHealthConnectCSV(data)
	case ext == ".json" || ext == "":
		bundle, err = ParseHealthConnectJSON(data, time.Now())
	default:
		return nil, fmt.Errorf("format no suportat (%s). Usa .json, .csv, .zip o .db/.sqlite", ext)
	}
	if err != nil {
		return nil, err
	}
	return s.persistHealthBundle(ctx, userID, bundle)
}

func parseHealthConnectZip(zipBytes []byte, now time.Time) (*HealthIngestBundle, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("fitxer ZIP no vàlid: %w", err)
	}

	const maxFiles = 50
	const maxTotalBytes = 40 << 20 // 40 MiB

	byDate := map[string]*GarminDailyPayload{}
	var allWorkouts []HealthIngestWorkout
	var totalRead int64
	processed := 0
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext != ".json" && ext != ".csv" && ext != ".db" && ext != ".sqlite" {
			continue
		}
		if processed >= maxFiles {
			break
		}
		processed++

		rc, err := f.Open()
		if err != nil {
			continue
		}
		remain := maxTotalBytes - totalRead
		if remain <= 0 {
			rc.Close()
			break
		}
		entryBytes, readErr := io.ReadAll(io.LimitReader(rc, remain+1))
		rc.Close()
		if readErr != nil {
			continue
		}
		totalRead += int64(len(entryBytes))
		if totalRead > maxTotalBytes {
			return nil, fmt.Errorf("el fitxer ZIP supera el límit de seguretat de 40 MB descomprimits")
		}

		var part *HealthIngestBundle
		switch {
		case ext == ".db" || ext == ".sqlite" || IsSQLiteBytes(entryBytes):
			part, err = ParseHealthConnectSQLite(entryBytes, loc)
		case ext == ".json":
			part, err = ParseHealthConnectJSON(entryBytes, now)
		default:
			part, err = ParseHealthConnectCSV(entryBytes)
		}
		if err != nil || part == nil {
			continue
		}
		for _, d := range part.Daily {
			mergeDailyEntry(byDate, d)
		}
		allWorkouts = append(allWorkouts, part.Workouts...)
	}

	daily := sortedDailySlice(byDate)
	if len(daily) == 0 && len(allWorkouts) == 0 {
		return nil, fmt.Errorf("no s'han trobat dades de Health Connect o Google Fit dins del ZIP")
	}
	return &HealthIngestBundle{
		Daily:    daily,
		Workouts: allWorkouts,
	}, nil
}
