package body

import (
	"context"
	"database/sql"
	"errors"
)

var ErrMetricNotFound = errors.New("registre corporal no trobat")

// WeeklyVolumeSummary holds lifted gym volume for one week.
type WeeklyVolumeSummary struct {
	WeekStart     string  `json:"week_start"`
	Sessions      int     `json:"sessions"`
	TotalVolumeKG float64 `json:"total_volume_kg"`
}

// Repository manages PostgreSQL persistence for body_metrics and workout volume context.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a body Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

type scanner interface {
	Scan(dest ...any) error
}

func scanMetric(s scanner) (BodyMetric, error) {
	var m BodyMetric
	var w, waist, bf sql.NullFloat64
	var bfRange, front, side, ai, notes sql.NullString

	err := s.Scan(
		&m.ID, &m.UserID, &m.RecordedAt, &w, &waist, &bf, &bfRange,
		&front, &side, &ai, &notes, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return m, err
	}
	if w.Valid {
		m.WeightKG = &w.Float64
	}
	if waist.Valid {
		m.WaistCM = &waist.Float64
	}
	if bf.Valid {
		m.BodyFatEstPct = &bf.Float64
	}
	if bfRange.Valid && bfRange.String != "" {
		m.BodyFatRange = &bfRange.String
	}
	if front.Valid && front.String != "" {
		m.FrontPhotoKey = &front.String
	}
	if side.Valid && side.String != "" {
		m.SidePhotoKey = &side.String
	}
	if ai.Valid && ai.String != "" {
		m.AIVisualAnalysis = &ai.String
	}
	if notes.Valid && notes.String != "" {
		m.Notes = &notes.String
	}
	return m, nil
}

const selectMetricCols = `
	id, user_id::text, TO_CHAR(recorded_at, 'YYYY-MM-DD'),
	weight_kg, waist_cm, body_fat_est_pct, body_fat_range,
	front_photo_key, side_photo_key, ai_visual_analysis, notes,
	created_at, updated_at`

func (r *Repository) ListMetrics(ctx context.Context, userID string, limit int) ([]BodyMetric, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+selectMetricCols+`
		FROM body_metrics
		WHERE user_id = $1
		ORDER BY recorded_at DESC
		LIMIT $2`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]BodyMetric, 0)
	for rows.Next() {
		m, err := scanMetric(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (r *Repository) ListAllMetricsAsc(ctx context.Context, userID string) ([]BodyMetric, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+selectMetricCols+`
		FROM body_metrics
		WHERE user_id = $1
		ORDER BY recorded_at ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]BodyMetric, 0)
	for rows.Next() {
		m, err := scanMetric(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (r *Repository) ListMetricsWithPhotosAsc(ctx context.Context, userID string) ([]BodyMetric, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+selectMetricCols+`
		FROM body_metrics
		WHERE user_id = $1
		  AND ((front_photo_key IS NOT NULL AND front_photo_key <> '')
		    OR (side_photo_key IS NOT NULL AND side_photo_key <> ''))
		ORDER BY recorded_at ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]BodyMetric, 0)
	for rows.Next() {
		m, err := scanMetric(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (r *Repository) GetMetricByDate(ctx context.Context, userID, dateStr string) (*BodyMetric, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT `+selectMetricCols+`
		FROM body_metrics
		WHERE user_id = $1 AND recorded_at = $2::date`,
		userID, dateStr,
	)
	m, err := scanMetric(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMetricNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Repository) UpsertMetric(ctx context.Context, m BodyMetric) (*BodyMetric, error) {
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO body_metrics (
			user_id, recorded_at, weight_kg, waist_cm, body_fat_est_pct, body_fat_range,
			front_photo_key, side_photo_key, ai_visual_analysis, notes, updated_at
		) VALUES (
			$1, $2::date, $3, $4, $5, $6,
			$7, $8, $9, $10, NOW()
		)
		ON CONFLICT (user_id, recorded_at) DO UPDATE SET
			weight_kg = COALESCE(EXCLUDED.weight_kg, body_metrics.weight_kg),
			waist_cm = COALESCE(EXCLUDED.waist_cm, body_metrics.waist_cm),
			body_fat_est_pct = COALESCE(EXCLUDED.body_fat_est_pct, body_metrics.body_fat_est_pct),
			body_fat_range = COALESCE(EXCLUDED.body_fat_range, body_metrics.body_fat_range),
			front_photo_key = COALESCE(EXCLUDED.front_photo_key, body_metrics.front_photo_key),
			side_photo_key = COALESCE(EXCLUDED.side_photo_key, body_metrics.side_photo_key),
			ai_visual_analysis = COALESCE(EXCLUDED.ai_visual_analysis, body_metrics.ai_visual_analysis),
			notes = COALESCE(EXCLUDED.notes, body_metrics.notes),
			updated_at = NOW()
		RETURNING `+selectMetricCols,
		m.UserID, m.RecordedAt, m.WeightKG, m.WaistCM, m.BodyFatEstPct, m.BodyFatRange,
		m.FrontPhotoKey, m.SidePhotoKey, m.AIVisualAnalysis, m.Notes,
	)
	saved, err := scanMetric(row)
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func (r *Repository) ClearPhoto(ctx context.Context, userID, dateStr, side string) (oldKey string, err error) {
	existing, err := r.GetMetricByDate(ctx, userID, dateStr)
	if err != nil {
		return "", err
	}
	if side == "front" {
		if existing.FrontPhotoKey != nil {
			oldKey = *existing.FrontPhotoKey
		}
		_, err = r.db.ExecContext(ctx, `UPDATE body_metrics SET front_photo_key = NULL, updated_at = NOW() WHERE user_id = $1 AND recorded_at = $2::date`, userID, dateStr)
		return oldKey, err
	}
	if existing.SidePhotoKey != nil {
		oldKey = *existing.SidePhotoKey
	}
	_, err = r.db.ExecContext(ctx, `UPDATE body_metrics SET side_photo_key = NULL, updated_at = NOW() WHERE user_id = $1 AND recorded_at = $2::date`, userID, dateStr)
	return oldKey, err
}

func (r *Repository) DeleteMetric(ctx context.Context, userID, dateStr string) (frontKey, sideKey string, err error) {
	var fk, sk sql.NullString
	err = r.db.QueryRowContext(ctx, `
		DELETE FROM body_metrics
		WHERE user_id = $1 AND recorded_at = $2::date
		RETURNING front_photo_key, side_photo_key`,
		userID, dateStr,
	).Scan(&fk, &sk)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrMetricNotFound
	}
	if err != nil {
		return "", "", err
	}
	if fk.Valid {
		frontKey = fk.String
	}
	if sk.Valid {
		sideKey = sk.String
	}
	return frontKey, sideKey, nil
}

func (r *Repository) GetRecentWeeklyVolumes(ctx context.Context, userID string) ([]WeeklyVolumeSummary, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT TO_CHAR(DATE_TRUNC('week', started_at), 'YYYY-MM-DD') AS week_start,
		       COUNT(*)::int AS sessions,
		       COALESCE(SUM(total_volume_kg), 0)::float8 AS total_volume
		FROM workouts
		WHERE user_id = $1
		  AND started_at >= NOW() - INTERVAL '35 days'
		  AND (source IN ('hevy', 'merged') OR activity_type = 'strength')
		GROUP BY DATE_TRUNC('week', started_at)
		ORDER BY DATE_TRUNC('week', started_at) DESC
		LIMIT 5`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]WeeklyVolumeSummary, 0)
	for rows.Next() {
		var w WeeklyVolumeSummary
		if err := rows.Scan(&w.WeekStart, &w.Sessions, &w.TotalVolumeKG); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}
