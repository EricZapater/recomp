package workouts

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var sqliteMagic = []byte("SQLite format 3\x00")

// IsSQLiteBytes reports whether b begins with the standard SQLite 3 file header.
func IsSQLiteBytes(b []byte) bool {
	return len(b) >= len(sqliteMagic) && bytes.Equal(b[:len(sqliteMagic)], sqliteMagic)
}

func resolveSQLiteTable(db *sql.DB, tableMap map[string]string, candidates ...string) (string, map[string]string, bool) {
	for _, cand := range candidates {
		realName, ok := tableMap[strings.ToLower(cand)]
		if !ok {
			continue
		}
		rows, err := db.Query(fmt.Sprintf(`PRAGMA table_info("%s")`, strings.ReplaceAll(realName, `"`, `""`)))
		if err != nil {
			continue
		}
		cols := map[string]string{}
		for rows.Next() {
			var cid, notNull, pk int
			var name, colType string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err == nil {
				cols[strings.ToLower(name)] = name
			}
		}
		rows.Close()
		if len(cols) > 0 {
			return realName, cols, true
		}
	}
	return "", nil, false
}

func findSQLiteCol(cols map[string]string, candidates ...string) (string, bool) {
	for _, c := range candidates {
		if realCol, ok := cols[strings.ToLower(c)]; ok {
			return realCol, true
		}
	}
	return "", false
}

func sqliteFloat(v any) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int64:
		return float64(val), true
	case int:
		return float64(val), true
	case []byte:
		if f, err := strconv.ParseFloat(strings.TrimSpace(string(val)), 64); err == nil {
			return f, true
		}
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

func sqliteString(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case []byte:
		return strings.TrimSpace(string(val))
	case int64:
		return strconv.FormatInt(val, 10)
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	}
	return ""
}

func parseSQLiteTimestamp(val any, zoneOffsetSec int64, hasOffset bool, fallbackLoc *time.Location) (time.Time, bool) {
	if fallbackLoc == nil {
		fallbackLoc = time.UTC
	}
	targetLoc := fallbackLoc
	if hasOffset {
		targetLoc = time.FixedZone("hc", int(zoneOffsetSec))
	}

	if num, ok := sqliteFloat(val); ok && num > 0 {
		var t time.Time
		if num > 1e12 {
			t = time.UnixMilli(int64(num)).UTC()
		} else if num > 1e9 {
			t = time.Unix(int64(num), 0).UTC()
		} else {
			return time.Time{}, false
		}
		return t.In(targetLoc), true
	}

	s := sqliteString(val)
	if s == "" {
		return time.Time{}, false
	}
	if t, ok := parseFlexibleTimestamp(s, targetLoc); ok {
		return t.In(targetLoc), true
	}
	return time.Time{}, false
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// ParseHealthConnectSQLite reads Android's native Health Connect exported SQLite database.
func ParseHealthConnectSQLite(dbBytes []byte, loc *time.Location) (*HealthIngestBundle, error) {
	if !IsSQLiteBytes(dbBytes) {
		return nil, fmt.Errorf("el fitxer no té format SQLite 3 vàlid")
	}
	if loc == nil {
		loc = time.Local
	}

	tmpFile, err := os.CreateTemp("", "recomp-hc-*.db")
	if err != nil {
		return nil, fmt.Errorf("error creant fitxer temporal SQLite: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(dbBytes); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("error escrivint SQLite temporal: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", tmpPath)
	if err != nil {
		return nil, fmt.Errorf("error obrint base SQLite de Health Connect: %w", err)
	}
	defer db.Close()

	tRows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		return nil, fmt.Errorf("error llegint taules SQLite: %w", err)
	}
	tableMap := map[string]string{}
	for tRows.Next() {
		var name string
		if err := tRows.Scan(&name); err == nil {
			tableMap[strings.ToLower(name)] = name
		}
	}
	tRows.Close()

	cutoff := time.Now().AddDate(-1, 0, 0)
	dailyByDate := map[string]*GarminDailyPayload{}
	var workouts []HealthIngestWorkout

	// 1. Steps
	if tbl, cols, ok := resolveSQLiteTable(db, tableMap, "steps_record_table", "stepsrecord"); ok {
		colCount, okC := findSQLiteCol(cols, "count")
		colStart, okS := findSQLiteCol(cols, "start_time", "starttime")
		colOff, hasOff := findSQLiteCol(cols, "start_zone_offset", "startzoneoffset")
		if okC && okS {
			sel := quoteIdent(colCount) + ", " + quoteIdent(colStart)
			if hasOff {
				sel += ", " + quoteIdent(colOff)
			}
			rows, qErr := db.Query("SELECT " + sel + " FROM " + quoteIdent(tbl))
			if qErr == nil {
				for rows.Next() {
					var rawCnt, rawStart, rawOff any
					var scanErr error
					if hasOff {
						scanErr = rows.Scan(&rawCnt, &rawStart, &rawOff)
					} else {
						scanErr = rows.Scan(&rawCnt, &rawStart)
					}
					if scanErr != nil {
						continue
					}
					cntF, okNum := sqliteFloat(rawCnt)
					if !okNum || cntF <= 0 {
						continue
					}
					offSec, okOff := sqliteFloat(rawOff)
					st, okTS := parseSQLiteTimestamp(rawStart, int64(offSec), hasOff && okOff, loc)
					if !okTS || st.Before(cutoff) {
						continue
					}
					dStr := st.Format("2006-01-02")
					cur := dailyByDate[dStr]
					if cur == nil {
						dailyByDate[dStr] = &GarminDailyPayload{ActivityDate: dStr, Steps: int(math.Round(cntF))}
					} else {
						cur.Steps += int(math.Round(cntF))
					}
				}
				rows.Close()
			}
		}
	}

	// 2. Active Calories Burned
	if tbl, cols, ok := resolveSQLiteTable(db, tableMap, "active_calories_burned_record_table", "activecaloriesburnedrecord"); ok {
		colEnergy, okE := findSQLiteCol(cols, "energy", "kcal", "calories")
		colStart, okS := findSQLiteCol(cols, "start_time", "starttime")
		colOff, hasOff := findSQLiteCol(cols, "start_zone_offset", "startzoneoffset")
		if okE && okS {
			sel := quoteIdent(colEnergy) + ", " + quoteIdent(colStart)
			if hasOff {
				sel += ", " + quoteIdent(colOff)
			}
			rows, qErr := db.Query("SELECT " + sel + " FROM " + quoteIdent(tbl))
			if qErr == nil {
				for rows.Next() {
					var rawEnergy, rawStart, rawOff any
					var scanErr error
					if hasOff {
						scanErr = rows.Scan(&rawEnergy, &rawStart, &rawOff)
					} else {
						scanErr = rows.Scan(&rawEnergy, &rawStart)
					}
					if scanErr != nil {
						continue
					}
					valF, okNum := sqliteFloat(rawEnergy)
					if !okNum || valF <= 0 {
						continue
					}
					if valF > 10000 {
						valF = valF / 1000.0
					}
					kcal := int(math.Round(valF))
					if kcal <= 0 {
						continue
					}
					offSec, okOff := sqliteFloat(rawOff)
					st, okTS := parseSQLiteTimestamp(rawStart, int64(offSec), hasOff && okOff, loc)
					if !okTS || st.Before(cutoff) {
						continue
					}
					dStr := st.Format("2006-01-02")
					cur := dailyByDate[dStr]
					if cur == nil {
						dailyByDate[dStr] = &GarminDailyPayload{ActivityDate: dStr, ActiveKcal: kcal}
					} else {
						cur.ActiveKcal += kcal
					}
				}
				rows.Close()
			}
		}
	}

	// 3. Sleep Sessions
	if tbl, cols, ok := resolveSQLiteTable(db, tableMap, "sleep_session_record_table", "sleepsessionrecord"); ok {
		colStart, okS := findSQLiteCol(cols, "start_time", "starttime")
		colEnd, okE := findSQLiteCol(cols, "end_time", "endtime")
		colOff, hasOff := findSQLiteCol(cols, "end_zone_offset", "endzoneoffset", "start_zone_offset", "startzoneoffset")
		if okS && okE {
			sel := quoteIdent(colStart) + ", " + quoteIdent(colEnd)
			if hasOff {
				sel += ", " + quoteIdent(colOff)
			}
			rows, qErr := db.Query("SELECT " + sel + " FROM " + quoteIdent(tbl))
			if qErr == nil {
				for rows.Next() {
					var rawStart, rawEnd, rawOff any
					var scanErr error
					if hasOff {
						scanErr = rows.Scan(&rawStart, &rawEnd, &rawOff)
					} else {
						scanErr = rows.Scan(&rawStart, &rawEnd)
					}
					if scanErr != nil {
						continue
					}
					offSec, okOff := sqliteFloat(rawOff)
					st, okST := parseSQLiteTimestamp(rawStart, int64(offSec), hasOff && okOff, loc)
					et, okET := parseSQLiteTimestamp(rawEnd, int64(offSec), hasOff && okOff, loc)
					if !okST || !okET || !et.After(st) || et.Before(cutoff) {
						continue
					}
					mins := int(math.Round(et.Sub(st).Minutes()))
					if mins < 10 || mins > 1200 {
						continue
					}
					dStr := et.Format("2006-01-02")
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
				rows.Close()
			}
		}
	}

	// 4. Resting Heart Rate
	if tbl, cols, ok := resolveSQLiteTable(db, tableMap, "resting_heart_rate_record_table", "restingheartraterecord"); ok {
		colBPM, okB := findSQLiteCol(cols, "beats_per_minute", "beatsperminute", "bpm")
		colTime, okT := findSQLiteCol(cols, "time", "start_time", "starttime")
		colOff, hasOff := findSQLiteCol(cols, "zone_offset", "zoneoffset", "start_zone_offset", "startzoneoffset")
		if okB && okT {
			sel := quoteIdent(colBPM) + ", " + quoteIdent(colTime)
			if hasOff {
				sel += ", " + quoteIdent(colOff)
			}
			rows, qErr := db.Query("SELECT " + sel + " FROM " + quoteIdent(tbl))
			if qErr == nil {
				for rows.Next() {
					var rawBPM, rawTime, rawOff any
					var scanErr error
					if hasOff {
						scanErr = rows.Scan(&rawBPM, &rawTime, &rawOff)
					} else {
						scanErr = rows.Scan(&rawBPM, &rawTime)
					}
					if scanErr != nil {
						continue
					}
					bpmF, okNum := sqliteFloat(rawBPM)
					bpm := int(math.Round(bpmF))
					if !okNum || bpm < 25 || bpm > 220 {
						continue
					}
					offSec, okOff := sqliteFloat(rawOff)
					ts, okTS := parseSQLiteTimestamp(rawTime, int64(offSec), hasOff && okOff, loc)
					if !okTS || ts.Before(cutoff) {
						continue
					}
					mergeDailyEntry(dailyByDate, GarminDailyPayload{
						ActivityDate: ts.Format("2006-01-02"),
						RestingHR:    &bpm,
					})
				}
				rows.Close()
			}
		}
	}

	// 5. Exercise Sessions
	if tbl, cols, ok := resolveSQLiteTable(db, tableMap, "exercise_session_record_table", "exercisesessionrecord"); ok {
		colType, okType := findSQLiteCol(cols, "exercise_type", "exercisetype", "type")
		colStart, okS := findSQLiteCol(cols, "start_time", "starttime")
		colEnd, okE := findSQLiteCol(cols, "end_time", "endtime")
		colTitle, hasTitle := findSQLiteCol(cols, "title")
		colID, hasID := findSQLiteCol(cols, "uuid", "row_id", "id")
		colOff, hasOff := findSQLiteCol(cols, "start_zone_offset", "startzoneoffset")
		if okType && okS && okE {
			selectCols := []string{quoteIdent(colType), quoteIdent(colStart), quoteIdent(colEnd)}
			if hasTitle {
				selectCols = append(selectCols, quoteIdent(colTitle))
			}
			if hasID {
				selectCols = append(selectCols, quoteIdent(colID))
			}
			if hasOff {
				selectCols = append(selectCols, quoteIdent(colOff))
			}
			rows, qErr := db.Query("SELECT " + strings.Join(selectCols, ", ") + " FROM " + quoteIdent(tbl))
			if qErr == nil {
				idx := 0
				for rows.Next() {
					dest := make([]any, len(selectCols))
					ptrs := make([]any, len(selectCols))
					for i := range dest {
						ptrs[i] = &dest[i]
					}
					if err := rows.Scan(ptrs...); err != nil {
						continue
					}
					pos := 3
					var titleStr, idStr string
					if hasTitle {
						titleStr = sqliteString(dest[pos])
						pos++
					}
					if hasID {
						idStr = sqliteString(dest[pos])
						pos++
					}
					var offSec float64
					var okOff bool
					if hasOff {
						offSec, okOff = sqliteFloat(dest[pos])
					}

					st, okST := parseSQLiteTimestamp(dest[1], int64(offSec), hasOff && okOff, loc)
					et, okET := parseSQLiteTimestamp(dest[2], int64(offSec), hasOff && okOff, loc)
					if !okST || st.Before(cutoff) {
						continue
					}
					durMin := 0
					var endedPtr *time.Time
					if okET && et.After(st) {
						t := et
						endedPtr = &t
						durMin = int(math.Round(et.Sub(st).Minutes()))
					}
					actType, defTitle := normalizeHealthConnectExerciseType(dest[0])
					if titleStr == "" {
						titleStr = defTitle
					}
					if idStr == "" {
						idStr = fmt.Sprintf("hc-db-%d-%d", st.Unix(), idx)
					}
					idx++
					rawJSON, _ := json.Marshal(map[string]any{
						"source":        "health_connect_sqlite",
						"exercise_type": dest[0],
						"title":         titleStr,
					})
					workouts = append(workouts, HealthIngestWorkout{
						ExternalID:      idStr,
						ActivityType:    actType,
						Title:           titleStr,
						StartedAt:       st,
						EndedAt:         endedPtr,
						DurationMinutes: durMin,
						RawPayload:      rawJSON,
					})
				}
				rows.Close()
			}
		}
	}

	daily := sortedDailySlice(dailyByDate)
	if len(daily) == 0 && len(workouts) == 0 {
		return nil, fmt.Errorf("no s'han trobat registres recents dins la base SQLite de Health Connect")
	}
	return &HealthIngestBundle{
		Daily:    daily,
		Workouts: workouts,
	}, nil
}
