package nutrition

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const kjPerKcal = 4.184

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func parseCSVFloat(raw string) (float64, bool) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if v < 0 {
		v = 0
	}
	return v, true
}

func parseCSVOptFloat(raw string) *float64 {
	v, ok := parseCSVFloat(raw)
	if !ok {
		return nil
	}
	r := round2(v)
	return &r
}

// ParseBEDCACSV reads data/bedca_foods.csv and returns normalized Food records (with source = "bedca").
func ParseBEDCACSV(r io.Reader) ([]Food, error) {
	cr := csv.NewReader(r)
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("error llegint capçalera BEDCA CSV: %w", err)
	}
	colIdx := make(map[string]int, len(header))
	for i, name := range header {
		colIdx[strings.TrimSpace(strings.TrimPrefix(name, "\ufeff"))] = i
	}

	required := []string{"f_id", "f_ori_name"}
	for _, col := range required {
		if _, ok := colIdx[col]; !ok {
			return nil, fmt.Errorf("falta columna obligatòria '%s' a bedca_foods.csv", col)
		}
	}

	get := func(row []string, col string) string {
		idx, ok := colIdx[col]
		if !ok || idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	foods := make([]Food, 0, 1000)
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		idRaw := get(row, "f_id")
		bedcaID, err := strconv.Atoi(idRaw)
		if err != nil || bedcaID <= 0 {
			continue
		}
		nameES := get(row, "f_ori_name")
		if nameES == "" {
			continue
		}
		nameEN := get(row, "f_eng_name")

		edible := 1.0
		if v, ok := parseCSVFloat(get(row, "edible_portion")); ok && v > 0 && v <= 1.5 {
			edible = round2(v)
		}

		prot, _ := parseCSVFloat(get(row, "PROT"))
		cho, _ := parseCSVFloat(get(row, "CHO"))
		fat, _ := parseCSVFloat(get(row, "FAT"))
		alc, _ := parseCSVFloat(get(row, "ALC"))

		var kcal float64
		if enerc, ok := parseCSVFloat(get(row, "ENERC")); ok && enerc > 0 {
			kcal = enerc / kjPerKcal
		} else if prot > 0 || cho > 0 || fat > 0 || alc > 0 {
			kcal = prot*4 + cho*4 + fat*9 + alc*7
		}

		idCopy := bedcaID
		foods = append(foods, Food{
			Source:        FoodSourceBEDCA,
			BEDCAID:       &idCopy,
			NameES:        nameES,
			NameEN:        nameEN,
			SearchText:    NormalizeFoodText(nameES + " " + nameEN),
			EdiblePortion: edible,
			KcalPer100g:   round2(kcal),
			ProteinPer100: round2(prot),
			CarbsPer100:   round2(cho),
			FatPer100:     round2(fat),
			FiberPer100:   parseCSVOptFloat(get(row, "FIBT")),
			SugarPer100:   parseCSVOptFloat(get(row, "SUGAR")),
			SatFatPer100:  parseCSVOptFloat(get(row, "FASAT")),
		})
	}

	return foods, nil
}

// SeedBEDCAFoods idempotently populates the global foods table from assetsDir/data/bedca_foods.csv.
func SeedBEDCAFoods(ctx context.Context, db *sql.DB, assetsDir string) (int, error) {
	if db == nil {
		return 0, fmt.Errorf("connexió de base de dades nil")
	}

	var existing int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM foods WHERE source = 'bedca'`).Scan(&existing); err != nil {
		return 0, fmt.Errorf("error comprovant taula foods: %w", err)
	}
	if existing >= 900 {
		return 0, nil
	}

	csvPath := filepath.Join(assetsDir, "data", "bedca_foods.csv")
	f, err := os.Open(csvPath)
	if err != nil {
		return 0, fmt.Errorf("error obrint %s: %w", csvPath, err)
	}
	defer f.Close()

	foods, err := ParseBEDCACSV(f)
	if err != nil {
		return 0, err
	}
	if len(foods) == 0 {
		return 0, fmt.Errorf("cap aliment trobat a %s", csvPath)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO foods (
			user_id, source, bedca_id, name_es, name_en, search_text,
			edible_portion, kcal_per_100g, protein_per_100g, carbs_per_100g, fat_per_100g,
			fiber_per_100g, sugar_per_100g, sat_fat_per_100g
		) VALUES (
			NULL, 'bedca', $1, $2, $3, $4,
			$5, $6, $7, $8, $9,
			$10, $11, $12
		)
		ON CONFLICT (bedca_id) DO NOTHING`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	inserted := 0
	for _, food := range foods {
		res, execErr := stmt.ExecContext(ctx,
			*food.BEDCAID, food.NameES, food.NameEN, food.SearchText,
			food.EdiblePortion, food.KcalPer100g, food.ProteinPer100, food.CarbsPer100, food.FatPer100,
			food.FiberPer100, food.SugarPer100, food.SatFatPer100,
		)
		if execErr != nil {
			return 0, fmt.Errorf("error inserint aliment BEDCA %d (%s): %w", *food.BEDCAID, food.NameES, execErr)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			inserted++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	log.Printf("Seed BEDCA completat: %d aliments inserits (%d totals al CSV).", inserted, len(foods))
	return inserted, nil
}
