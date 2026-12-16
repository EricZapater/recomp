package nutrition

import (
	"testing"
	"time"
)

func TestDayBoundsAndWeekBounds(t *testing.T) {
	loc := LoadUserLocation("Europe/Madrid")

	norm, start, end, err := DayBounds("2026-12-16", loc)
	if err != nil {
		t.Fatalf("DayBounds failed: %v", err)
	}
	if norm != "2026-12-16" {
		t.Fatalf("got norm %s, want 2026-12-16", norm)
	}
	if end.Sub(start) != 24*time.Hour {
		t.Fatalf("expected 24h span, got %v", end.Sub(start))
	}

	if _, _, _, err := DayBounds("16-12-2026", loc); err == nil {
		t.Fatalf("expected error on invalid date format")
	}

	// 2026-12-16 is a Wednesday -> week is 2026-12-14 (Mon) to 2026-12-20 (Sun)
	ws, we, wStart, wEnd, err := WeekBounds("2026-12-16", loc)
	if err != nil {
		t.Fatalf("WeekBounds wednesday failed: %v", err)
	}
	if ws != "2026-12-14" || we != "2026-12-20" {
		t.Fatalf("got %s..%s, want 2026-12-14..2026-12-20", ws, we)
	}
	if wEnd.Sub(wStart) != 7*24*time.Hour {
		t.Fatalf("expected 7d span, got %v", wEnd.Sub(wStart))
	}

	// Sunday 2027-01-03 crosses month and year boundaries -> week is 2026-12-28..2027-01-03
	wsSun, weSun, _, _, err := WeekBounds("2027-01-03", loc)
	if err != nil {
		t.Fatalf("WeekBounds sunday failed: %v", err)
	}
	if wsSun != "2026-12-28" || weSun != "2027-01-03" {
		t.Fatalf("got %s..%s, want 2026-12-28..2027-01-03", wsSun, weSun)
	}

	// Monday 2026-12-14 starts on itself
	wsMon, weMon, _, _, err := WeekBounds("2026-12-14", loc)
	if err != nil {
		t.Fatalf("WeekBounds monday failed: %v", err)
	}
	if wsMon != "2026-12-14" || weMon != "2026-12-20" {
		t.Fatalf("got %s..%s, want 2026-12-14..2026-12-20", wsMon, weMon)
	}
}

func TestSuggestMealType(t *testing.T) {
	loc := LoadUserLocation("Europe/Madrid")
	cases := []struct {
		hour int
		want string
	}{
		{8, "breakfast"},
		{10, "breakfast"},
		{11, "lunch"},
		{14, "lunch"},
		{15, "lunch"},
		{16, "snack"},
		{19, "snack"},
		{20, "dinner"},
		{23, "dinner"},
	}
	for _, tc := range cases {
		ts := time.Date(2026, 12, 16, tc.hour, 30, 0, 0, loc)
		if got := SuggestMealType(ts); got != tc.want {
			t.Fatalf("hour %d: got %s, want %s", tc.hour, got, tc.want)
		}
	}
}
