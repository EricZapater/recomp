package nutrition

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

var ErrFoodNotFound = errors.New("aliment no trobat")

func scanFood(s scanner) (Food, error) {
	var f Food
	var userID sql.NullString
	var bedcaID, usdaFdcID sql.NullInt64
	var fiber, sugar, satFat sql.NullFloat64
	err := s.Scan(
		&f.ID, &userID, &f.Source, &bedcaID, &usdaFdcID,
		&f.NameES, &f.NameEN, &f.SearchText, &f.EdiblePortion,
		&f.KcalPer100g, &f.ProteinPer100, &f.CarbsPer100, &f.FatPer100,
		&fiber, &sugar, &satFat, &f.CreatedAt, &f.UpdatedAt,
	)
	if err != nil {
		return f, err
	}
	if userID.Valid && userID.String != "" {
		f.UserID = &userID.String
	}
	if bedcaID.Valid {
		v := int(bedcaID.Int64)
		f.BEDCAID = &v
	}
	if usdaFdcID.Valid {
		v := int(usdaFdcID.Int64)
		f.USDAFdcID = &v
	}
	if fiber.Valid {
		v := fiber.Float64
		f.FiberPer100 = &v
	}
	if sugar.Valid {
		v := sugar.Float64
		f.SugarPer100 = &v
	}
	if satFat.Valid {
		v := satFat.Float64
		f.SatFatPer100 = &v
	}
	return f, nil
}

const foodSelectCols = `
	id, user_id::text, source, bedca_id, usda_fdc_id,
	name_es, name_en, search_text, edible_portion,
	kcal_per_100g, protein_per_100g, carbs_per_100g, fat_per_100g,
	fiber_per_100g, sugar_per_100g, sat_fat_per_100g, created_at, updated_at`

func (r *Repository) ListGlobalBEDCAFoods(ctx context.Context) ([]Food, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT`+foodSelectCols+`
		FROM foods
		WHERE source = 'bedca' AND user_id IS NULL
		ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Food, 0, 1000)
	for rows.Next() {
		f, err := scanFood(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	return list, rows.Err()
}

func (r *Repository) ListUserFoods(ctx context.Context, userID string) ([]Food, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT`+foodSelectCols+`
		FROM foods
		WHERE user_id = $1::uuid
		ORDER BY updated_at DESC, id DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Food, 0)
	for rows.Next() {
		f, err := scanFood(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	return list, rows.Err()
}

func (r *Repository) SearchFoods(ctx context.Context, userID, query, sourceFilter string, limit int) ([]Food, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	normQ := NormalizeFoodText(query)
	tokens := SignificantFoodTokens(normQ)
	src := strings.ToLower(strings.TrimSpace(sourceFilter))

	sqlQuery := `SELECT` + foodSelectCols + ` FROM foods WHERE (user_id IS NULL OR user_id = $1::uuid)`
	args := []any{userID}
	argIdx := 2

	if src != "" && src != "all" {
		sqlQuery += ` AND source = $` + itoa(argIdx)
		args = append(args, src)
		argIdx++
	}
	for _, tok := range tokens {
		sqlQuery += ` AND search_text LIKE $` + itoa(argIdx)
		args = append(args, "%"+tok+"%")
		argIdx++
	}
	sqlQuery += ` ORDER BY (CASE WHEN user_id IS NOT NULL THEN 0 ELSE 1 END) ASC, name_es ASC LIMIT $` + itoa(argIdx)
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Food, 0)
	for rows.Next() {
		f, err := scanFood(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func (r *Repository) CreateUserFood(ctx context.Context, userID string, f Food) (*Food, error) {
	searchText := NormalizeFoodText(f.NameES + " " + f.NameEN)
	edible := f.EdiblePortion
	if edible <= 0 {
		edible = 1.0
	}
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO foods (
			user_id, source, usda_fdc_id, name_es, name_en, search_text,
			edible_portion, kcal_per_100g, protein_per_100g, carbs_per_100g, fat_per_100g,
			fiber_per_100g, sugar_per_100g, sat_fat_per_100g
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14
		)
		RETURNING`+foodSelectCols,
		userID, f.Source, f.USDAFdcID, f.NameES, f.NameEN, searchText,
		edible, round2(f.KcalPer100g), round2(f.ProteinPer100), round2(f.CarbsPer100), round2(f.FatPer100),
		f.FiberPer100, f.SugarPer100, f.SatFatPer100,
	)
	created, err := scanFood(row)
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func (r *Repository) DeleteUserFood(ctx context.Context, userID string, id int64) error {
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM foods
		WHERE id = $1 AND user_id = $2::uuid AND source <> 'bedca'`,
		id, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrFoodNotFound
	}
	return nil
}

func (r *Repository) UpdateMealRawAndMacros(
	ctx context.Context,
	userID string,
	mealID int64,
	kcal int,
	protein, carbs, fat float64,
	rawJSON []byte,
) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE meals
		SET kcal = $3,
		    protein_g = $4,
		    carbs_g = $5,
		    fat_g = $6,
		    ai_raw_json = $7,
		    updated_at = NOW()
		WHERE user_id = $1::uuid AND id = $2`,
		userID, mealID, kcal, protein, carbs, fat, rawJSON,
	)
	return err
}
