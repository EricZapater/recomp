package nutrition

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var (
	ErrTemplateNotFound = errors.New("plantilla d'àpat no trobada")
	ErrCarbNotFound     = errors.New("equivalència no trobada")
	ErrMealNotFound     = errors.New("àpat no trobat")
)

// Repository handles PostgreSQL operations for meal templates, carb equivalents, and meals.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a nutrition Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetUserTimezone(ctx context.Context, userID string) string {
	if r == nil || r.db == nil {
		return "Europe/Madrid"
	}
	var tz string
	err := r.db.QueryRowContext(ctx, `SELECT timezone FROM user_settings WHERE user_id = $1`, userID).Scan(&tz)
	if err != nil || strings.TrimSpace(tz) == "" {
		return "Europe/Madrid"
	}
	return tz
}

func (r *Repository) GetUserAIMode(ctx context.Context, userID string) string {
	if r == nil || r.db == nil {
		return "dual"
	}
	var mode string
	err := r.db.QueryRowContext(ctx, `SELECT ai_mode FROM user_settings WHERE user_id = $1`, userID).Scan(&mode)
	if err != nil || strings.TrimSpace(mode) == "" {
		return "dual"
	}
	return mode
}

// --- Meal Templates ---

func (r *Repository) ListTemplates(ctx context.Context, userID, mealType string, includeInactive bool) ([]MealTemplate, error) {
	query := `
		SELECT id, user_id::text, meal_type, code, name, description, components,
		       kcal, protein_g, carbs_g, fat_g, sort_order, is_active, created_at, updated_at
		FROM meal_templates
		WHERE user_id = $1`
	args := []any{userID}
	idx := 2

	if mealType != "" && mealType != "all" {
		query += ` AND meal_type = $2`
		args = append(args, mealType)
		idx++
	}
	if !includeInactive {
		query += ` AND is_active = TRUE`
	}
	_ = idx
	query += ` ORDER BY CASE meal_type WHEN 'breakfast' THEN 1 WHEN 'lunch' THEN 2 WHEN 'snack' THEN 3 WHEN 'dinner' THEN 4 ELSE 5 END, sort_order ASC, id ASC`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]MealTemplate, 0)
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (r *Repository) GetTemplate(ctx context.Context, userID string, id int64) (*MealTemplate, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, user_id::text, meal_type, code, name, description, components,
		       kcal, protein_g, carbs_g, fat_g, sort_order, is_active, created_at, updated_at
		FROM meal_templates
		WHERE user_id = $1 AND id = $2`,
		userID, id,
	)
	t, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTemplateNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *Repository) CreateTemplate(ctx context.Context, t MealTemplate) (*MealTemplate, error) {
	var compArg any
	if len(t.Components) > 0 && string(t.Components) != "null" {
		compArg = t.Components
	}

	row := r.db.QueryRowContext(ctx, `
		INSERT INTO meal_templates (user_id, meal_type, code, name, description, components, kcal, protein_g, carbs_g, fat_g, sort_order, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, user_id::text, meal_type, code, name, description, components,
		          kcal, protein_g, carbs_g, fat_g, sort_order, is_active, created_at, updated_at`,
		t.UserID, t.MealType, t.Code, t.Name, t.Description, compArg,
		t.Kcal, t.ProteinG, t.CarbsG, t.FatG, t.SortOrder, t.IsActive,
	)
	created, err := scanTemplate(row)
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func (r *Repository) UpdateTemplate(ctx context.Context, t MealTemplate) (*MealTemplate, error) {
	var compArg any
	if len(t.Components) > 0 && string(t.Components) != "null" {
		compArg = t.Components
	}

	row := r.db.QueryRowContext(ctx, `
		UPDATE meal_templates
		SET meal_type = $3, code = $4, name = $5, description = $6, components = $7,
		    kcal = $8, protein_g = $9, carbs_g = $10, fat_g = $11, sort_order = $12, is_active = $13,
		    updated_at = NOW()
		WHERE user_id = $1 AND id = $2
		RETURNING id, user_id::text, meal_type, code, name, description, components,
		          kcal, protein_g, carbs_g, fat_g, sort_order, is_active, created_at, updated_at`,
		t.UserID, t.ID, t.MealType, t.Code, t.Name, t.Description, compArg,
		t.Kcal, t.ProteinG, t.CarbsG, t.FatG, t.SortOrder, t.IsActive,
	)
	updated, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTemplateNotFound
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *Repository) DeleteTemplate(ctx context.Context, userID string, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM meal_templates WHERE user_id = $1 AND id = $2`, userID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTemplateNotFound
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanTemplate(s scanner) (MealTemplate, error) {
	var t MealTemplate
	var code sql.NullString
	var compRaw []byte
	err := s.Scan(
		&t.ID, &t.UserID, &t.MealType, &code, &t.Name, &t.Description, &compRaw,
		&t.Kcal, &t.ProteinG, &t.CarbsG, &t.FatG, &t.SortOrder, &t.IsActive, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return t, err
	}
	if code.Valid {
		t.Code = &code.String
	}
	if len(compRaw) > 0 {
		t.Components = json.RawMessage(compRaw)
	}
	return t, nil
}

// --- Carb Equivalents ---

func (r *Repository) ListCarbEquivalents(ctx context.Context, userID string) ([]CarbEquivalent, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id::text, food, raw_g, cooked_g, visual, sort_order, created_at
		FROM carb_equivalents
		WHERE user_id = $1
		ORDER BY sort_order ASC, id ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]CarbEquivalent, 0)
	for rows.Next() {
		c, err := scanCarb(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (r *Repository) CreateCarbEquivalent(ctx context.Context, c CarbEquivalent) (*CarbEquivalent, error) {
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO carb_equivalents (user_id, food, raw_g, cooked_g, visual, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id::text, food, raw_g, cooked_g, visual, sort_order, created_at`,
		c.UserID, c.Food, c.RawG, c.CookedG, c.Visual, c.SortOrder,
	)
	created, err := scanCarb(row)
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func (r *Repository) UpdateCarbEquivalent(ctx context.Context, c CarbEquivalent) (*CarbEquivalent, error) {
	row := r.db.QueryRowContext(ctx, `
		UPDATE carb_equivalents
		SET food = $3, raw_g = $4, cooked_g = $5, visual = $6, sort_order = $7
		WHERE user_id = $1 AND id = $2
		RETURNING id, user_id::text, food, raw_g, cooked_g, visual, sort_order, created_at`,
		c.UserID, c.ID, c.Food, c.RawG, c.CookedG, c.Visual, c.SortOrder,
	)
	updated, err := scanCarb(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCarbNotFound
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *Repository) DeleteCarbEquivalent(ctx context.Context, userID string, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM carb_equivalents WHERE user_id = $1 AND id = $2`, userID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrCarbNotFound
	}
	return nil
}

func (r *Repository) DeleteAllTemplatesForUser(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM meal_templates WHERE user_id = $1::uuid`, userID)
	return err
}

func (r *Repository) DeleteAllCarbEquivalentsForUser(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM carb_equivalents WHERE user_id = $1::uuid`, userID)
	return err
}

func (r *Repository) ApplyPlanSettings(
	ctx context.Context,
	userID string,
	updateTargets bool,
	kcal, prot, carbs, fat int,
	goalSummary string,
	updateNotes bool,
	nutritionistNotes string,
) (bool, error) {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO user_settings (user_id) VALUES ($1::uuid) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return false, err
	}

	updatedAny := false
	if updateTargets && kcal >= 800 && kcal <= 8000 && prot >= 20 && carbs >= 0 && fat >= 10 {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE user_settings
			SET kcal_target = $2,
			    protein_g_target = $3,
			    carbs_g_target = $4,
			    fat_g_target = $5,
			    updated_at = NOW()
			WHERE user_id = $1::uuid`,
			userID, kcal, prot, carbs, fat,
		); err != nil {
			return false, err
		}
		updatedAny = true
	}

	if cleanGoal := strings.TrimSpace(goalSummary); updateTargets && cleanGoal != "" {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE user_settings
			SET goal_summary = $2, updated_at = NOW()
			WHERE user_id = $1::uuid`,
			userID, cleanGoal,
		); err != nil {
			return false, err
		}
		updatedAny = true
	}

	if cleanNotes := strings.TrimSpace(nutritionistNotes); updateNotes && cleanNotes != "" {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE user_settings
			SET nutritionist_notes = $2, updated_at = NOW()
			WHERE user_id = $1::uuid`,
			userID, cleanNotes,
		); err != nil {
			return false, err
		}
		updatedAny = true
	}

	return updatedAny, nil
}

func scanCarb(s scanner) (CarbEquivalent, error) {
	var c CarbEquivalent
	var rawG sql.NullInt64
	var visual sql.NullString
	err := s.Scan(&c.ID, &c.UserID, &c.Food, &rawG, &c.CookedG, &visual, &c.SortOrder, &c.CreatedAt)
	if err != nil {
		return c, err
	}
	if rawG.Valid {
		v := int(rawG.Int64)
		c.RawG = &v
	}
	if visual.Valid {
		c.Visual = &visual.String
	}
	return c, nil
}

// --- Meals ---

func extractAnalysisItems(raw []byte) []MealAnalysisItem {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var trace struct {
		Analysis struct {
			Items []MealAnalysisItem `json:"items"`
		} `json:"analysis"`
	}
	if err := json.Unmarshal(raw, &trace); err != nil {
		return nil
	}
	if len(trace.Analysis.Items) == 0 {
		return nil
	}
	return trace.Analysis.Items
}

func (r *Repository) ListMealsByRange(ctx context.Context, userID string, start, end time.Time) ([]Meal, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id::text, eaten_at, meal_type, template_id, user_description, photo_key,
		       kcal, protein_g, carbs_g, fat_g, is_verified,
		       analysis_status, analysis_error, analysis_attempts, analysis_log_id,
		       ai_raw_json, created_at, updated_at
		FROM meals
		WHERE user_id = $1 AND eaten_at >= $2 AND eaten_at < $3
		ORDER BY eaten_at ASC, id ASC`,
		userID, start, end,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Meal, 0)
	for rows.Next() {
		var m Meal
		var tplID, logID sql.NullInt64
		var desc, photoKey, analysisErr sql.NullString
		var aiRaw []byte
		if err := rows.Scan(
			&m.ID, &m.UserID, &m.EatenAt, &m.MealType, &tplID, &desc, &photoKey,
			&m.Kcal, &m.ProteinG, &m.CarbsG, &m.FatG, &m.IsVerified,
			&m.AnalysisStatus, &analysisErr, &m.AnalysisAttempts, &logID,
			&aiRaw, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if tplID.Valid {
			m.TemplateID = &tplID.Int64
		}
		if desc.Valid {
			m.UserDescription = &desc.String
		}
		if photoKey.Valid && photoKey.String != "" {
			m.PhotoKey = &photoKey.String
		}
		if m.AnalysisStatus == "" {
			m.AnalysisStatus = MealAnalysisCompleted
		}
		if analysisErr.Valid && analysisErr.String != "" {
			m.AnalysisError = &analysisErr.String
		}
		if logID.Valid && logID.Int64 > 0 {
			m.AnalysisLogID = &logID.Int64
		}
		m.AnalysisItems = extractAnalysisItems(aiRaw)
		items = append(items, m)
	}
	return items, rows.Err()
}

func (r *Repository) ListRecentMeals(ctx context.Context, userID string, since time.Time, limit int) ([]RecentMeal, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT meal_type,
		       MAX(template_id) AS template_id,
		       (ARRAY_AGG(user_description ORDER BY eaten_at DESC))[1] AS user_description,
		       kcal, protein_g, carbs_g, fat_g,
		       MAX(eaten_at) AS last_eaten_at,
		       COUNT(*)::int AS times_logged
		FROM meals
		WHERE user_id = $1 AND eaten_at >= $2 AND analysis_status = 'completed'
		GROUP BY meal_type, LOWER(TRIM(COALESCE(user_description, ''))), kcal, protein_g, carbs_g, fat_g
		ORDER BY MAX(eaten_at) DESC
		LIMIT $3`,
		userID, since, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]RecentMeal, 0)
	for rows.Next() {
		var rm RecentMeal
		var tplID sql.NullInt64
		var desc sql.NullString
		if err := rows.Scan(
			&rm.MealType, &tplID, &desc, &rm.Kcal, &rm.ProteinG, &rm.CarbsG, &rm.FatG,
			&rm.LastEatenAt, &rm.TimesLogged,
		); err != nil {
			return nil, err
		}
		if tplID.Valid {
			rm.TemplateID = &tplID.Int64
		}
		if desc.Valid {
			rm.UserDescription = &desc.String
		}
		items = append(items, rm)
	}
	return items, rows.Err()
}

func (r *Repository) CreateMeal(ctx context.Context, m Meal) (*Meal, error) {
	var aiRawArg any
	if len(m.AIRawJSON) > 0 && string(m.AIRawJSON) != "null" {
		aiRawArg = m.AIRawJSON
	}
	status := m.AnalysisStatus
	if status == "" {
		status = MealAnalysisCompleted
	}
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO meals (user_id, eaten_at, meal_type, template_id, user_description, photo_key, kcal, protein_g, carbs_g, fat_g, ai_raw_json, is_verified, analysis_status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, user_id::text, eaten_at, meal_type, template_id, user_description, photo_key,
		          kcal, protein_g, carbs_g, fat_g, is_verified,
		          analysis_status, analysis_error, analysis_attempts, analysis_log_id,
		          created_at, updated_at`,
		m.UserID, m.EatenAt, m.MealType, m.TemplateID, m.UserDescription, m.PhotoKey,
		m.Kcal, m.ProteinG, m.CarbsG, m.FatG, aiRawArg, m.IsVerified, status,
	)
	created, err := scanMeal(row)
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func (r *Repository) UpdateMeal(ctx context.Context, m Meal) (*Meal, error) {
	status := m.AnalysisStatus
	if status == "" {
		status = MealAnalysisCompleted
	}
	row := r.db.QueryRowContext(ctx, `
		UPDATE meals
		SET eaten_at = $3, meal_type = $4, user_description = $5,
		    kcal = $6, protein_g = $7, carbs_g = $8, fat_g = $9, is_verified = $10,
		    analysis_status = $11, analysis_error = $12, analysis_next_retry_at = NULL,
		    updated_at = NOW()
		WHERE user_id = $1 AND id = $2
		RETURNING id, user_id::text, eaten_at, meal_type, template_id, user_description, photo_key,
		          kcal, protein_g, carbs_g, fat_g, is_verified,
		          analysis_status, analysis_error, analysis_attempts, analysis_log_id,
		          created_at, updated_at`,
		m.UserID, m.ID, m.EatenAt, m.MealType, m.UserDescription,
		m.Kcal, m.ProteinG, m.CarbsG, m.FatG, m.IsVerified,
		status, m.AnalysisError,
	)
	updated, err := scanMeal(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMealNotFound
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *Repository) GetMeal(ctx context.Context, userID string, id int64) (*Meal, error) {
	var m Meal
	var tplID, logID sql.NullInt64
	var desc, photoKey, analysisErr sql.NullString
	var aiRaw []byte
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id::text, eaten_at, meal_type, template_id, user_description, photo_key,
		       kcal, protein_g, carbs_g, fat_g, is_verified,
		       analysis_status, analysis_error, analysis_attempts, analysis_log_id,
		       ai_raw_json, created_at, updated_at
		FROM meals
		WHERE user_id = $1 AND id = $2`,
		userID, id,
	).Scan(
		&m.ID, &m.UserID, &m.EatenAt, &m.MealType, &tplID, &desc, &photoKey,
		&m.Kcal, &m.ProteinG, &m.CarbsG, &m.FatG, &m.IsVerified,
		&m.AnalysisStatus, &analysisErr, &m.AnalysisAttempts, &logID,
		&aiRaw, &m.CreatedAt, &m.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMealNotFound
	}
	if err != nil {
		return nil, err
	}
	if tplID.Valid {
		m.TemplateID = &tplID.Int64
	}
	if desc.Valid {
		m.UserDescription = &desc.String
	}
	if photoKey.Valid && photoKey.String != "" {
		m.PhotoKey = &photoKey.String
	}
	if m.AnalysisStatus == "" {
		m.AnalysisStatus = MealAnalysisCompleted
	}
	if analysisErr.Valid && analysisErr.String != "" {
		m.AnalysisError = &analysisErr.String
	}
	if logID.Valid && logID.Int64 > 0 {
		m.AnalysisLogID = &logID.Int64
	}
	if len(aiRaw) > 0 && string(aiRaw) != "null" {
		m.AIRawJSON = json.RawMessage(aiRaw)
		m.AnalysisItems = extractAnalysisItems(aiRaw)
	}
	return &m, nil
}

func (r *Repository) ResetStaleProcessingMeals(ctx context.Context, olderThan time.Duration) (int64, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE meals
		SET analysis_status = 'pending',
		    analysis_next_retry_at = NULL,
		    updated_at = NOW()
		WHERE analysis_status = 'processing'
		  AND updated_at < $1`,
		time.Now().Add(-olderThan),
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (r *Repository) ListPendingMealsForToday(ctx context.Context, maxAttempts int, limit int) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT m.id
		FROM meals m
		LEFT JOIN user_settings us ON us.user_id = m.user_id
		WHERE m.analysis_status IN ('pending', 'failed')
		  AND m.analysis_attempts < $1
		  AND (m.analysis_next_retry_at IS NULL OR m.analysis_next_retry_at <= NOW())
		  AND DATE(m.eaten_at AT TIME ZONE COALESCE(NULLIF(us.timezone, ''), 'Europe/Madrid')) =
		      DATE(NOW() AT TIME ZONE COALESCE(NULLIF(us.timezone, ''), 'Europe/Madrid'))
		ORDER BY m.eaten_at ASC, m.id ASC
		LIMIT $2`,
		maxAttempts, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *Repository) ClaimMealForAnalysis(ctx context.Context, mealID int64) (*Meal, error) {
	row := r.db.QueryRowContext(ctx, `
		UPDATE meals
		SET analysis_status = 'processing',
		    analysis_attempts = analysis_attempts + 1,
		    analysis_next_retry_at = NULL,
		    updated_at = NOW()
		WHERE id = $1
		  AND analysis_status IN ('pending', 'failed')
		RETURNING id, user_id::text, eaten_at, meal_type, template_id, user_description, photo_key,
		          kcal, protein_g, carbs_g, fat_g, is_verified,
		          analysis_status, analysis_error, analysis_attempts, analysis_log_id,
		          created_at, updated_at`,
		mealID,
	)
	m, err := scanMeal(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Repository) MarkMealPendingForRetry(ctx context.Context, userID string, mealID int64) (*Meal, error) {
	row := r.db.QueryRowContext(ctx, `
		UPDATE meals
		SET analysis_status = 'pending',
		    analysis_error = NULL,
		    analysis_attempts = 0,
		    analysis_next_retry_at = NULL,
		    updated_at = NOW()
		WHERE user_id = $1 AND id = $2
		  AND analysis_status <> 'processing'
		RETURNING id, user_id::text, eaten_at, meal_type, template_id, user_description, photo_key,
		          kcal, protein_g, carbs_g, fat_g, is_verified,
		          analysis_status, analysis_error, analysis_attempts, analysis_log_id,
		          created_at, updated_at`,
		userID, mealID,
	)
	m, err := scanMeal(row)
	if errors.Is(err, sql.ErrNoRows) {
		return r.GetMeal(ctx, userID, mealID)
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Repository) CompleteMealAnalysis(
	ctx context.Context,
	mealID int64,
	userID string,
	desc *string,
	kcal int,
	protein, carbs, fat float64,
	rawJSON json.RawMessage,
	logID *int64,
) (bool, error) {
	var aiRawArg any
	if len(rawJSON) > 0 && string(rawJSON) != "null" {
		aiRawArg = rawJSON
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE meals
		SET user_description = COALESCE($3, user_description),
		    kcal = $4,
		    protein_g = $5,
		    carbs_g = $6,
		    fat_g = $7,
		    ai_raw_json = $8,
		    analysis_status = 'completed',
		    analysis_error = NULL,
		    analysis_next_retry_at = NULL,
		    analysis_log_id = $9,
		    is_verified = TRUE,
		    updated_at = NOW()
		WHERE id = $1 AND user_id = $2 AND analysis_status = 'processing'`,
		mealID, userID, desc, kcal, protein, carbs, fat, aiRawArg, logID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *Repository) FailMealAnalysis(
	ctx context.Context,
	mealID int64,
	userID string,
	errMsg string,
	nextRetryAt *time.Time,
	logID *int64,
) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE meals
		SET analysis_status = 'failed',
		    analysis_error = $3,
		    analysis_next_retry_at = $4,
		    analysis_log_id = COALESCE($5, analysis_log_id),
		    updated_at = NOW()
		WHERE id = $1 AND user_id = $2 AND analysis_status = 'processing'`,
		mealID, userID, errMsg, nextRetryAt, logID,
	)
	return err
}

func (r *Repository) DeleteMeal(ctx context.Context, userID string, id int64) (photoKey string, err error) {
	var pk sql.NullString
	err = r.db.QueryRowContext(ctx, `
		DELETE FROM meals
		WHERE user_id = $1 AND id = $2
		RETURNING photo_key`,
		userID, id,
	).Scan(&pk)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrMealNotFound
	}
	if err != nil {
		return "", err
	}
	if pk.Valid {
		return pk.String, nil
	}
	return "", nil
}

func scanMeal(s scanner) (Meal, error) {
	var m Meal
	var tplID, logID sql.NullInt64
	var desc, photoKey, analysisErr sql.NullString
	err := s.Scan(
		&m.ID, &m.UserID, &m.EatenAt, &m.MealType, &tplID, &desc, &photoKey,
		&m.Kcal, &m.ProteinG, &m.CarbsG, &m.FatG, &m.IsVerified,
		&m.AnalysisStatus, &analysisErr, &m.AnalysisAttempts, &logID,
		&m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return m, err
	}
	if tplID.Valid {
		m.TemplateID = &tplID.Int64
	}
	if desc.Valid {
		m.UserDescription = &desc.String
	}
	if photoKey.Valid && photoKey.String != "" {
		m.PhotoKey = &photoKey.String
	}
	if m.AnalysisStatus == "" {
		m.AnalysisStatus = MealAnalysisCompleted
	}
	if analysisErr.Valid && analysisErr.String != "" {
		m.AnalysisError = &analysisErr.String
	}
	if logID.Valid && logID.Int64 > 0 {
		m.AnalysisLogID = &logID.Int64
	}
	return m, nil
}
