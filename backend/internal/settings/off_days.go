package settings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// OffDay represents a calendar day where meal and/or workout reporting is optional.
// Any activity logged on an off day counts as bonus extra effort without penalties.
type OffDay struct {
	Date         string    `json:"date"`
	Label        string    `json:"label"`
	SkipMeals    bool      `json:"skip_meals"`
	SkipWorkouts bool      `json:"skip_workouts"`
	CreatedAt    time.Time `json:"created_at"`
}

// UpsertOffDayInput defines payload for PUT /api/off-days/:date and bulk items.
type UpsertOffDayInput struct {
	Date         string `json:"date"`
	Label        string `json:"label"`
	SkipMeals    *bool  `json:"skip_meals"`
	SkipWorkouts *bool  `json:"skip_workouts"`
}

// BulkUpsertOffDaysInput defines payload for POST /api/off-days/bulk.
type BulkUpsertOffDaysInput struct {
	Days []UpsertOffDayInput `json:"days"`
}

func validateOffDayDate(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 10 {
		return "", fmt.Errorf("data no vàlida (format YYYY-MM-DD)")
	}
	if _, err := time.Parse("2006-01-02", trimmed); err != nil {
		return "", fmt.Errorf("data no vàlida (format YYYY-MM-DD)")
	}
	return trimmed, nil
}

func normalizeOffDayInput(dateOverride string, in UpsertOffDayInput) (OffDay, error) {
	rawDate := strings.TrimSpace(dateOverride)
	if rawDate == "" {
		rawDate = in.Date
	}
	normDate, err := validateOffDayDate(rawDate)
	if err != nil {
		return OffDay{}, err
	}

	skipMeals := true
	if in.SkipMeals != nil {
		skipMeals = *in.SkipMeals
	}
	skipWorkouts := true
	if in.SkipWorkouts != nil {
		skipWorkouts = *in.SkipWorkouts
	}
	if !skipMeals && !skipWorkouts {
		return OffDay{}, fmt.Errorf("cal marcar almenys menjar o entrenament com a opcional")
	}

	label := strings.TrimSpace(in.Label)
	if runes := []rune(label); len(runes) > 80 {
		label = string(runes[:80])
	}

	return OffDay{
		Date:         normDate,
		Label:        label,
		SkipMeals:    skipMeals,
		SkipWorkouts: skipWorkouts,
	}, nil
}

// ListOffDays returns scheduled off days for a user, optionally filtered by inclusive YYYY-MM-DD range.
func (r *Repository) ListOffDays(ctx context.Context, userID, fromDate, toDate string) ([]OffDay, error) {
	var (
		rows *sql.Rows
		err  error
	)
	switch {
	case fromDate != "" && toDate != "":
		rows, err = r.db.QueryContext(ctx, `
			SELECT TO_CHAR(off_date, 'YYYY-MM-DD'), COALESCE(label, ''), skip_meals, skip_workouts, created_at
			FROM user_off_days
			WHERE user_id = $1::uuid AND off_date >= $2::date AND off_date <= $3::date
			ORDER BY off_date ASC`,
			userID, fromDate, toDate,
		)
	case fromDate != "":
		rows, err = r.db.QueryContext(ctx, `
			SELECT TO_CHAR(off_date, 'YYYY-MM-DD'), COALESCE(label, ''), skip_meals, skip_workouts, created_at
			FROM user_off_days
			WHERE user_id = $1::uuid AND off_date >= $2::date
			ORDER BY off_date ASC`,
			userID, fromDate,
		)
	case toDate != "":
		rows, err = r.db.QueryContext(ctx, `
			SELECT TO_CHAR(off_date, 'YYYY-MM-DD'), COALESCE(label, ''), skip_meals, skip_workouts, created_at
			FROM user_off_days
			WHERE user_id = $1::uuid AND off_date <= $2::date
			ORDER BY off_date ASC`,
			userID, toDate,
		)
	default:
		rows, err = r.db.QueryContext(ctx, `
			SELECT TO_CHAR(off_date, 'YYYY-MM-DD'), COALESCE(label, ''), skip_meals, skip_workouts, created_at
			FROM user_off_days
			WHERE user_id = $1::uuid
			ORDER BY off_date ASC`,
			userID,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]OffDay, 0)
	for rows.Next() {
		var d OffDay
		if err := rows.Scan(&d.Date, &d.Label, &d.SkipMeals, &d.SkipWorkouts, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetOffDay returns the off day entry for dateStr or (nil, nil) if none exists.
func (r *Repository) GetOffDay(ctx context.Context, userID, dateStr string) (*OffDay, error) {
	var d OffDay
	err := r.db.QueryRowContext(ctx, `
		SELECT TO_CHAR(off_date, 'YYYY-MM-DD'), COALESCE(label, ''), skip_meals, skip_workouts, created_at
		FROM user_off_days
		WHERE user_id = $1::uuid AND off_date = $2::date`,
		userID, dateStr,
	).Scan(&d.Date, &d.Label, &d.SkipMeals, &d.SkipWorkouts, &d.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// UpsertOffDay creates or updates an off day record.
func (r *Repository) UpsertOffDay(ctx context.Context, userID string, d OffDay) (*OffDay, error) {
	var saved OffDay
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO user_off_days (user_id, off_date, label, skip_meals, skip_workouts)
		VALUES ($1::uuid, $2::date, NULLIF($3, ''), $4, $5)
		ON CONFLICT (user_id, off_date) DO UPDATE SET
			label = NULLIF(EXCLUDED.label, ''),
			skip_meals = EXCLUDED.skip_meals,
			skip_workouts = EXCLUDED.skip_workouts
		RETURNING TO_CHAR(off_date, 'YYYY-MM-DD'), COALESCE(label, ''), skip_meals, skip_workouts, created_at`,
		userID, d.Date, d.Label, d.SkipMeals, d.SkipWorkouts,
	).Scan(&saved.Date, &saved.Label, &saved.SkipMeals, &saved.SkipWorkouts, &saved.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// BulkUpsertOffDays inserts or updates multiple off days atomically.
func (r *Repository) BulkUpsertOffDays(ctx context.Context, userID string, days []OffDay) ([]OffDay, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO user_off_days (user_id, off_date, label, skip_meals, skip_workouts)
		VALUES ($1::uuid, $2::date, NULLIF($3, ''), $4, $5)
		ON CONFLICT (user_id, off_date) DO UPDATE SET
			label = NULLIF(EXCLUDED.label, ''),
			skip_meals = EXCLUDED.skip_meals,
			skip_workouts = EXCLUDED.skip_workouts
		RETURNING TO_CHAR(off_date, 'YYYY-MM-DD'), COALESCE(label, ''), skip_meals, skip_workouts, created_at`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	saved := make([]OffDay, 0, len(days))
	for _, d := range days {
		var row OffDay
		if err := stmt.QueryRowContext(ctx, userID, d.Date, d.Label, d.SkipMeals, d.SkipWorkouts).
			Scan(&row.Date, &row.Label, &row.SkipMeals, &row.SkipWorkouts, &row.CreatedAt); err != nil {
			return nil, err
		}
		saved = append(saved, row)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return saved, nil
}

// DeleteOffDay removes an off day entry for dateStr.
func (r *Repository) DeleteOffDay(ctx context.Context, userID, dateStr string) error {
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM user_off_days
		WHERE user_id = $1::uuid AND off_date = $2::date`,
		userID, dateStr,
	)
	return err
}

func (s *Service) ListOffDays(ctx context.Context, userID, fromDate, toDate string) ([]OffDay, error) {
	if fromDate != "" {
		var err error
		if fromDate, err = validateOffDayDate(fromDate); err != nil {
			return nil, err
		}
	}
	if toDate != "" {
		var err error
		if toDate, err = validateOffDayDate(toDate); err != nil {
			return nil, err
		}
	}
	return s.repo.ListOffDays(ctx, userID, fromDate, toDate)
}

func (s *Service) GetOffDay(ctx context.Context, userID, dateStr string) (*OffDay, error) {
	normDate, err := validateOffDayDate(dateStr)
	if err != nil {
		return nil, err
	}
	return s.repo.GetOffDay(ctx, userID, normDate)
}

func (s *Service) UpsertOffDay(ctx context.Context, userID, dateOverride string, in UpsertOffDayInput) (*OffDay, error) {
	d, err := normalizeOffDayInput(dateOverride, in)
	if err != nil {
		return nil, err
	}
	return s.repo.UpsertOffDay(ctx, userID, d)
}

func (s *Service) BulkUpsertOffDays(ctx context.Context, userID string, in BulkUpsertOffDaysInput) ([]OffDay, error) {
	if len(in.Days) == 0 {
		return nil, fmt.Errorf("cal indicar almenys un dia")
	}
	if len(in.Days) > 60 {
		return nil, fmt.Errorf("màxim 60 dies per lot")
	}
	normalized := make([]OffDay, 0, len(in.Days))
	seen := make(map[string]struct{}, len(in.Days))
	for _, raw := range in.Days {
		d, err := normalizeOffDayInput("", raw)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[d.Date]; dup {
			continue
		}
		seen[d.Date] = struct{}{}
		normalized = append(normalized, d)
	}
	return s.repo.BulkUpsertOffDays(ctx, userID, normalized)
}

func (s *Service) DeleteOffDay(ctx context.Context, userID, dateStr string) error {
	normDate, err := validateOffDayDate(dateStr)
	if err != nil {
		return err
	}
	return s.repo.DeleteOffDay(ctx, userID, normDate)
}

func (h *Handler) ListOffDays(c *gin.Context) {
	userID := c.GetString("user_id")
	from := strings.TrimSpace(c.Query("from"))
	to := strings.TrimSpace(c.Query("to"))
	items, err := h.service.ListOffDays(c.Request.Context(), userID, from, to)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *Handler) UpsertOffDay(c *gin.Context) {
	var in UpsertOffDayInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades del dia lliure no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	saved, err := h.service.UpsertOffDay(c.Request.Context(), userID, c.Param("date"), in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

func (h *Handler) BulkUpsertOffDays(c *gin.Context) {
	var in BulkUpsertOffDaysInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Llista de dies lliures no vàlida"})
		return
	}
	userID := c.GetString("user_id")
	saved, err := h.service.BulkUpsertOffDays(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

func (h *Handler) DeleteOffDay(c *gin.Context) {
	userID := c.GetString("user_id")
	if err := h.service.DeleteOffDay(c.Request.Context(), userID, c.Param("date")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
