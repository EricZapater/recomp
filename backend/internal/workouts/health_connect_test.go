package workouts

import (
	"archive/zip"
	"bytes"
	"testing"
	"time"
)

func TestParseHealthConnectJSONFormats(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

	// 1. Native format
	native := []byte(`{
		"daily_activity": [
			{"activity_date": "2026-12-16", "steps": 9450, "active_kcal": 420, "sleep_minutes": 445, "resting_hr": 53}
		],
		"workouts": [
			{"external_id": "hc-w1", "activity_type": "strength_training", "title": "Gimnàs", "started_at": "2026-12-16T18:00:00Z", "duration_minutes": 55, "avg_hr": 132, "calories_burned": 360}
		]
	}`)
	b1, err := ParseHealthConnectJSON(native, now)
	if err != nil {
		t.Fatalf("native parse failed: %v", err)
	}
	if len(b1.Daily) != 1 || b1.Daily[0].Steps != 9450 || *b1.Daily[0].SleepMinutes != 445 {
		t.Fatalf("unexpected native daily: %+v", b1.Daily)
	}
	if len(b1.Workouts) != 1 || b1.Workouts[0].ExternalID != "hc-w1" || !IsWearableStrengthType(b1.Workouts[0].ActivityType) {
		t.Fatalf("unexpected native workout: %+v", b1.Workouts)
	}

	// 2. Flat Tasker / Shortcut format
	flat := []byte(`{"date": "2026-12-17", "steps": 3200, "active_kcal": 150, "sleep_minutes": 470, "resting_hr": 52}`)
	b2, err := ParseHealthConnectJSON(flat, now)
	if err != nil {
		t.Fatalf("flat parse failed: %v", err)
	}
	if len(b2.Daily) != 1 || b2.Daily[0].ActivityDate != "2026-12-17" || *b2.Daily[0].RestingHR != 52 {
		t.Fatalf("unexpected flat daily: %+v", b2.Daily)
	}

	// 3. Raw Health Connect bridge records
	rawHC := []byte(`{
		"steps": [
			{"count": 2500, "startTime": "2026-12-16T08:00:00Z"},
			{"count": 4100, "startTime": "2026-12-16T14:00:00Z"}
		],
		"activeCaloriesBurned": [
			{"energy": {"inKilocalories": 210.4}, "startTime": "2026-12-16T12:00:00Z"}
		],
		"sleep": [
			{"startTime": "2026-12-15T23:30:00Z", "endTime": "2026-12-16T07:00:00Z"}
		],
		"restingHeartRate": [
			{"beatsPerMinute": 54, "time": "2026-12-16T07:05:00Z"}
		],
		"exerciseSessions": [
			{"id": "sess-99", "exerciseType": 80, "title": "Peses tarda", "startTime": "2026-12-16T18:00:00Z", "endTime": "2026-12-16T18:50:00Z"}
		]
	}`)
	b3, err := ParseHealthConnectJSON(rawHC, now)
	if err != nil {
		t.Fatalf("raw HC parse failed: %v", err)
	}
	if len(b3.Daily) != 1 {
		t.Fatalf("expected 1 aggregated day, got %+v", b3.Daily)
	}
	d := b3.Daily[0]
	if d.Steps != 6600 || d.ActiveKcal != 210 || d.SleepMinutes == nil || *d.SleepMinutes != 450 || d.RestingHR == nil || *d.RestingHR != 54 {
		t.Fatalf("unexpected aggregated HC daily: %+v", d)
	}
	if len(b3.Workouts) != 1 || b3.Workouts[0].ActivityType != "strength_training" || b3.Workouts[0].DurationMinutes != 50 {
		t.Fatalf("unexpected raw HC workout: %+v", b3.Workouts)
	}
}

func TestParseHealthConnectCSVAndZip(t *testing.T) {
	csvBytes := []byte("Date,Steps,Calories (kcal),Sleep (min),Resting heart rate\n2026-12-15,8100,350,430,55\n2026-12-16,10200,480.2,465,53\n")
	bCSV, err := ParseHealthConnectCSV(csvBytes)
	if err != nil {
		t.Fatalf("CSV parse failed: %v", err)
	}
	if len(bCSV.Daily) != 2 || bCSV.Daily[1].Steps != 10200 || bCSV.Daily[1].ActiveKcal != 480 || *bCSV.Daily[1].SleepMinutes != 465 {
		t.Fatalf("unexpected CSV result: %+v", bCSV.Daily)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f1, _ := zw.Create("Daily activity metrics.csv")
	_, _ = f1.Write(csvBytes)
	f2, _ := zw.Create("extra.json")
	_, _ = f2.Write([]byte(`{"workouts":[{"external_id":"zip-w1","activity_type":"running","title":"Rodatge","started_at":"2026-12-16T07:00:00Z","duration_minutes":35}]}`))
	_ = zw.Close()

	bZip, err := parseHealthConnectZip(buf.Bytes(), time.Now())
	if err != nil {
		t.Fatalf("ZIP parse failed: %v", err)
	}
	if len(bZip.Daily) != 2 || len(bZip.Workouts) != 1 || bZip.Workouts[0].ExternalID != "zip-w1" {
		t.Fatalf("unexpected ZIP bundle: %+v", bZip)
	}
}
