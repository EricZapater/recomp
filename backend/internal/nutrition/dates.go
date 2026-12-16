package nutrition

import (
	"fmt"
	"strings"
	"time"
)

// LoadUserLocation resolves the user's IANA timezone, falling back to Europe/Madrid and then UTC.
func LoadUserLocation(tz string) *time.Location {
	if clean := strings.TrimSpace(tz); clean != "" {
		if loc, err := time.LoadLocation(clean); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation("Europe/Madrid"); err == nil {
		return loc
	}
	return time.UTC
}

// DayBounds returns the normalized YYYY-MM-DD date and [start, end) instants in loc.
func DayBounds(dateStr string, loc *time.Location) (dateNormalized string, start, end time.Time, err error) {
	if loc == nil {
		loc = time.UTC
	}
	clean := strings.TrimSpace(dateStr)
	var d time.Time
	if clean == "" {
		now := time.Now().In(loc)
		d = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	} else {
		parsed, parseErr := time.ParseInLocation("2006-01-02", clean, loc)
		if parseErr != nil {
			return "", time.Time{}, time.Time{}, fmt.Errorf("format de data invàlid (esperat YYYY-MM-DD)")
		}
		d = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, loc)
	}
	return d.Format("2006-01-02"), d, d.AddDate(0, 0, 1), nil
}

// WeekBounds returns Monday..Sunday strings and [Monday 00:00, next Monday 00:00) instants in loc.
func WeekBounds(dateStr string, loc *time.Location) (weekStartStr, weekEndStr string, start, end time.Time, err error) {
	_, dayStart, _, err := DayBounds(dateStr, loc)
	if err != nil {
		return "", "", time.Time{}, time.Time{}, err
	}
	offset := (int(dayStart.Weekday()) + 6) % 7 // Monday = 0, Sunday = 6
	monday := dayStart.AddDate(0, 0, -offset)
	sunday := monday.AddDate(0, 0, 6)
	nextMonday := monday.AddDate(0, 0, 7)
	return monday.Format("2006-01-02"), sunday.Format("2006-01-02"), monday, nextMonday, nil
}

// SuggestMealType returns the default meal_type for the given local timestamp.
func SuggestMealType(t time.Time) string {
	h := t.Hour()
	switch {
	case h < 11:
		return "breakfast"
	case h <= 15:
		return "lunch"
	case h <= 19:
		return "snack"
	default:
		return "dinner"
	}
}
