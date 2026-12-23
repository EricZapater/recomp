package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"recomp/backend/internal/body"
	"recomp/backend/internal/dashboard"
	"recomp/backend/internal/nutrition"
	"recomp/backend/internal/settings"
	"recomp/backend/internal/workouts"
)

// BuildUserContext formats dynamic profile and targets from user_settings for {{USER_CONTEXT}}.
func BuildUserContext(cfg *settings.UserSettings) string {
	if cfg == nil {
		return "Sense configuració d'usuari."
	}
	var lines []string
	var profileParts []string
	if cfg.Sex != nil && *cfg.Sex != "" {
		profileParts = append(profileParts, *cfg.Sex)
	}
	if cfg.Age != nil {
		profileParts = append(profileParts, fmt.Sprintf("%d anys", *cfg.Age))
	}
	if cfg.HeightCM != nil {
		profileParts = append(profileParts, fmt.Sprintf("%d cm", *cfg.HeightCM))
	}
	if cfg.InitialWeightKG != nil {
		profileParts = append(profileParts, fmt.Sprintf("pes inicial %.1f kg", *cfg.InitialWeightKG))
	}
	if cfg.InitialBodyFatPct != nil {
		profileParts = append(profileParts, fmt.Sprintf("~%.1f%% greix inicial", *cfg.InitialBodyFatPct))
	}
	if len(profileParts) > 0 {
		lines = append(lines, "- Perfil físic: "+strings.Join(profileParts, ", "))
	}
	if cfg.GoalSummary != nil && strings.TrimSpace(*cfg.GoalSummary) != "" {
		lines = append(lines, "- Objectiu principal: "+strings.TrimSpace(*cfg.GoalSummary))
	}
	if cfg.NutritionistNotes != nil && strings.TrimSpace(*cfg.NutritionistNotes) != "" {
		lines = append(lines, "- Pautes i restriccions del nutricionista (respecta-les sempre): "+strings.TrimSpace(*cfg.NutritionistNotes))
	}
	lines = append(lines, fmt.Sprintf(
		"- Objectius nutricionals diaris: %d kcal | Proteïna: %d g | Hidrats: %d g | Greixos: %d g",
		cfg.KcalTarget, cfg.ProteinGTarget, cfg.CarbsGTarget, cfg.FatGTarget,
	))
	var activityParts []string
	if cfg.StrengthSessionsTarget > 0 {
		activityParts = append(activityParts, fmt.Sprintf("%d sessions de força/setmana", cfg.StrengthSessionsTarget))
	}
	if cfg.CardioSessionsTarget > 0 {
		activityParts = append(activityParts, fmt.Sprintf("%d sessions de cardio/setmana", cfg.CardioSessionsTarget))
	}
	if len(activityParts) == 0 {
		lines = append(lines, fmt.Sprintf(
			"- Objectius d'activitat: només passos diaris (mínim %d passos/dia, sense objectiu de força ni cardio) | Zona horària: %s",
			cfg.StepsTarget, cfg.Timezone,
		))
	} else {
		activityParts = append(activityParts, fmt.Sprintf("mínim %d passos/dia", cfg.StepsTarget), fmt.Sprintf("Zona horària: %s", cfg.Timezone))
		lines = append(lines, "- Objectius d'activitat: "+strings.Join(activityParts, " | "))
	}
	if len(cfg.Milestones) > 0 {
		b, _ := json.Marshal(cfg.Milestones)
		lines = append(lines, "- Fites: "+string(b))
	}
	return strings.Join(lines, "\n")
}

// ToolDisplayLabel returns a Catalan UI progress label for a Coach tool call.
func ToolDisplayLabel(name string) string {
	switch name {
	case "get_today_summary":
		return "Consultant resum d'avui..."
	case "get_weekly_progress":
		return "Revisant evolució setmanal..."
	case "get_recent_workouts":
		return "Llegint entrenaments recents..."
	case "get_meal_templates":
		return "Consultant plantilles d'àpats..."
	case "get_workout_plan":
		return "Consultant rutina planificada..."
	case "get_latest_body_analysis":
		return "Revisant última anàlisi corporal..."
	default:
		return fmt.Sprintf("Consultant %s...", name)
	}
}

// ToolExecutor executes the 6 Coach function tools scoped strictly to userID.
type ToolExecutor struct {
	db           *sql.DB
	settingsRepo *settings.Repository
	dashboardSvc *dashboard.Service
	nutritionSvc *nutrition.Service
	workoutsSvc  *workouts.Service
	bodyRepo     *body.Repository
}

// NewToolExecutor creates a ToolExecutor.
func NewToolExecutor(
	dbConn *sql.DB,
	settingsRepo *settings.Repository,
	dashboardSvc *dashboard.Service,
	nutritionSvc *nutrition.Service,
	workoutsSvc *workouts.Service,
	bodyRepo *body.Repository,
) *ToolExecutor {
	return &ToolExecutor{
		db:           dbConn,
		settingsRepo: settingsRepo,
		dashboardSvc: dashboardSvc,
		nutritionSvc: nutritionSvc,
		workoutsSvc:  workoutsSvc,
		bodyRepo:     bodyRepo,
	}
}

// Execute runs one named tool with JSON arguments for userID and returns a JSON-serializable object.
func (e *ToolExecutor) Execute(ctx context.Context, userID, name string, rawArgs json.RawMessage) (any, error) {
	switch name {
	case "get_today_summary":
		return e.getTodaySummary(ctx, userID)
	case "get_weekly_progress":
		var args struct {
			Weeks int `json:"weeks"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		return e.getWeeklyProgress(ctx, userID, args.Weeks)
	case "get_recent_workouts":
		var args struct {
			Days int `json:"days"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		return e.getRecentWorkouts(ctx, userID, args.Days)
	case "get_meal_templates":
		var args struct {
			MealType string `json:"meal_type"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		return e.getMealTemplates(ctx, userID, args.MealType)
	case "get_workout_plan":
		var args struct {
			Day string `json:"day"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		return e.getWorkoutPlan(ctx, userID, args.Day)
	case "get_latest_body_analysis":
		return e.getLatestBodyAnalysis(ctx, userID)
	default:
		return nil, fmt.Errorf("eina desconeguda: %s", name)
	}
}

func (e *ToolExecutor) getTodaySummary(ctx context.Context, userID string) (any, error) {
	dash, err := e.dashboardSvc.GetDashboard(ctx, userID, "")
	if err != nil {
		return nil, err
	}
	recentWorkouts, _ := e.workoutsSvc.ListWorkouts(ctx, userID, 1, "all")
	var todayWorkouts []map[string]any
	for _, w := range recentWorkouts {
		if w.StartedAt.In(nutrition.LoadUserLocation(dash.Timezone)).Format("2006-01-02") == dash.Date {
			todayWorkouts = append(todayWorkouts, map[string]any{
				"source":           w.Source,
				"title":            w.Title,
				"duration_minutes": w.DurationMinutes,
				"total_volume_kg":  w.TotalVolumeKG,
				"avg_hr":           w.AvgHR,
			})
		}
	}

	mealsCompact := make([]map[string]any, 0, len(dash.Meals))
	for _, m := range dash.Meals {
		mealsCompact = append(mealsCompact, map[string]any{
			"meal_type":   m.MealType,
			"description": m.UserDescription,
			"kcal":        m.Kcal,
			"protein_g":   m.ProteinG,
			"carbs_g":     m.CarbsG,
			"fat_g":       m.FatG,
		})
	}

	return map[string]any{
		"date":              dash.Date,
		"targets":           dash.Targets,
		"consumed":          dash.Daily.Consumed,
		"remaining":         dash.Daily.Remaining,
		"activity":          dash.Daily.Activity,
		"meals_today":       mealsCompact,
		"today_plan":        dash.TodayPlan,
		"workouts_today":    todayWorkouts,
		"workout_completed": len(todayWorkouts) > 0,
	}, nil
}

func (e *ToolExecutor) getWeeklyProgress(ctx context.Context, userID string, weeks int) (any, error) {
	if weeks <= 0 || weeks > 24 {
		weeks = 4
	}
	cfg, err := e.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(cfg.Timezone)
	_, _, _, currentWeekEnd, err := nutrition.WeekBounds("", loc)
	if err != nil {
		return nil, err
	}
	startLimit := currentWeekEnd.AddDate(0, 0, -7*weeks)

	type weekRow struct {
		WeekStart        string   `json:"week_start"`
		AvgWeightKG      *float64 `json:"avg_weight_kg"`
		AvgWaistCM       *float64 `json:"avg_waist_cm"`
		AvgKcal          int      `json:"avg_kcal"`
		AvgProteinG      float64  `json:"avg_protein_g"`
		DaysMealsLogged  int      `json:"days_meals_logged"`
		AvgSteps         int      `json:"avg_steps"`
		StrengthSessions int      `json:"strength_sessions"`
		CardioSessions   int      `json:"cardio_sessions"`
	}

	weekMap := map[string]*weekRow{}
	getOrCreate := func(ws string) *weekRow {
		if row, ok := weekMap[ws]; ok {
			return row
		}
		row := &weekRow{WeekStart: ws}
		weekMap[ws] = row
		return row
	}

	// Body metrics per week
	bRows, err := e.db.QueryContext(ctx, `
		SELECT TO_CHAR(DATE_TRUNC('week', recorded_at::timestamp), 'YYYY-MM-DD') AS ws,
		       AVG(weight_kg)::float8,
		       AVG(waist_cm)::float8
		FROM body_metrics
		WHERE user_id = $1 AND recorded_at >= $2::date
		GROUP BY DATE_TRUNC('week', recorded_at::timestamp)`,
		userID, startLimit.Format("2006-01-02"),
	)
	if err == nil {
		defer bRows.Close()
		for bRows.Next() {
			var ws string
			var w, waist sql.NullFloat64
			if bRows.Scan(&ws, &w, &waist) == nil {
				row := getOrCreate(ws)
				if w.Valid {
					v := math.Round(w.Float64*100) / 100
					row.AvgWeightKG = &v
				}
				if waist.Valid {
					v := math.Round(waist.Float64*10) / 10
					row.AvgWaistCM = &v
				}
			}
		}
	}

	// Meals per local day aggregated per week
	mRows, err := e.db.QueryContext(ctx, `
		SELECT TO_CHAR(DATE_TRUNC('week', local_day::timestamp), 'YYYY-MM-DD') AS ws,
		       COUNT(*)::int,
		       AVG(day_kcal)::float8,
		       AVG(day_prot)::float8
		FROM (
			SELECT DATE(eaten_at AT TIME ZONE $2) AS local_day,
			       SUM(kcal) AS day_kcal,
			       SUM(protein_g) AS day_prot
			FROM meals
			WHERE user_id = $1 AND eaten_at >= $3
			GROUP BY local_day
		) d
		GROUP BY DATE_TRUNC('week', local_day::timestamp)`,
		userID, cfg.Timezone, startLimit,
	)
	if err == nil {
		defer mRows.Close()
		for mRows.Next() {
			var ws string
			var daysCnt int
			var avgKcal, avgProt sql.NullFloat64
			if mRows.Scan(&ws, &daysCnt, &avgKcal, &avgProt) == nil {
				row := getOrCreate(ws)
				row.DaysMealsLogged = daysCnt
				if avgKcal.Valid {
					row.AvgKcal = int(math.Round(avgKcal.Float64))
				}
				if avgProt.Valid {
					row.AvgProteinG = math.Round(avgProt.Float64*10) / 10
				}
			}
		}
	}

	// Steps per week
	sRows, err := e.db.QueryContext(ctx, `
		SELECT TO_CHAR(DATE_TRUNC('week', activity_date::timestamp), 'YYYY-MM-DD') AS ws,
		       AVG(steps)::float8
		FROM daily_activity
		WHERE user_id = $1 AND activity_date >= $2::date AND steps > 0
		GROUP BY DATE_TRUNC('week', activity_date::timestamp)`,
		userID, startLimit.Format("2006-01-02"),
	)
	if err == nil {
		defer sRows.Close()
		for sRows.Next() {
			var ws string
			var avgSteps sql.NullFloat64
			if sRows.Scan(&ws, &avgSteps) == nil && avgSteps.Valid {
				getOrCreate(ws).AvgSteps = int(math.Round(avgSteps.Float64))
			}
		}
	}

	// Strength & cardio workouts per week
	wRows, err := e.db.QueryContext(ctx, `
		SELECT TO_CHAR(DATE_TRUNC('week', (started_at AT TIME ZONE $2)::date::timestamp), 'YYYY-MM-DD') AS ws,
		       COALESCE(SUM(CASE WHEN `+workouts.SQLIsStrengthCondition+` THEN 1 ELSE 0 END), 0)::int,
		       COALESCE(SUM(CASE WHEN NOT `+workouts.SQLIsStrengthCondition+` THEN 1 ELSE 0 END), 0)::int
		FROM workouts
		WHERE user_id = $1 AND started_at >= $3
		GROUP BY DATE_TRUNC('week', (started_at AT TIME ZONE $2)::date::timestamp)`,
		userID, cfg.Timezone, startLimit,
	)
	if err == nil {
		defer wRows.Close()
		for wRows.Next() {
			var ws string
			var strCnt, cardioCnt int
			if wRows.Scan(&ws, &strCnt, &cardioCnt) == nil {
				row := getOrCreate(ws)
				row.StrengthSessions = strCnt
				row.CardioSessions = cardioCnt
			}
		}
	}

	ordered := make([]weekRow, 0, weeks)
	for i := weeks - 1; i >= 0; i-- {
		ws := currentWeekEnd.AddDate(0, 0, -7*(i+1)).Format("2006-01-02")
		if row, ok := weekMap[ws]; ok {
			ordered = append(ordered, *row)
		} else {
			ordered = append(ordered, weekRow{WeekStart: ws})
		}
	}

	return map[string]any{
		"weeks_requested": weeks,
		"weekly_series":   ordered,
	}, nil
}

func (e *ToolExecutor) getRecentWorkouts(ctx context.Context, userID string, days int) (any, error) {
	if days <= 0 || days > 90 {
		days = 10
	}
	list, err := e.workoutsSvc.ListWorkouts(ctx, userID, days, "all")
	if err != nil {
		return nil, err
	}

	type exSummary struct {
		Title      string   `json:"title"`
		SetsCount  int      `json:"sets_count"`
		MaxWeight  *float64 `json:"max_weight_kg,omitempty"`
	}

	out := make([]map[string]any, 0, len(list))
	for _, w := range list {
		var hevyPayload struct {
			Exercises []workouts.HevyExercise `json:"exercises"`
		}
		var exSummaries []exSummary
		if json.Unmarshal(w.RawPayload, &hevyPayload) == nil && len(hevyPayload.Exercises) > 0 {
			for _, ex := range hevyPayload.Exercises {
				var maxW *float64
				for _, s := range ex.Sets {
					if s.WeightKG != nil && (maxW == nil || *s.WeightKG > *maxW) {
						val := *s.WeightKG
						maxW = &val
					}
				}
				exSummaries = append(exSummaries, exSummary{
					Title:     ex.Title,
					SetsCount: len(ex.Sets),
					MaxWeight: maxW,
				})
			}
		}

		out = append(out, map[string]any{
			"started_at":       w.StartedAt.Format(time.RFC3339),
			"source":           w.Source,
			"activity_type":    w.ActivityType,
			"title":            w.Title,
			"duration_minutes": w.DurationMinutes,
			"total_volume_kg":  w.TotalVolumeKG,
			"avg_hr":           w.AvgHR,
			"calories_burned":  w.CaloriesBurned,
			"exercises":        exSummaries,
		})
	}
	return map[string]any{"days": days, "workouts": out}, nil
}

func (e *ToolExecutor) getMealTemplates(ctx context.Context, userID, mealType string) (any, error) {
	if strings.TrimSpace(mealType) == "" {
		mealType = "all"
	}
	templates, err := e.nutritionSvc.ListTemplates(ctx, userID, mealType, false)
	if err != nil {
		return nil, err
	}
	carbs, err := e.nutritionSvc.ListCarbEquivalents(ctx, userID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"meal_type":        mealType,
		"templates":        templates,
		"carb_equivalents": carbs,
	}, nil
}

func (e *ToolExecutor) getWorkoutPlan(ctx context.Context, userID, day string) (any, error) {
	if state, stateErr := e.workoutsSvc.GetWorkoutPlanConfigState(ctx, userID); stateErr == nil && state != nil {
		if state.Config.Mode == workouts.PlanModeHevyTrainer {
			return map[string]any{
				"mode":                 workouts.PlanModeHevyTrainer,
				"note":                 "L'usuari segueix el programa directament a Hevy Trainer (sense pla fix a Recomp). No proposis plantilles antigues; basa't en els entrenaments sincronitzats d'Hevy i els objectius setmanals.",
				"last_completed_title": state.LastCompletedTitle,
				"last_completed_at":    state.LastCompletedAt,
				"plan":                 []any{},
			}, nil
		}
		if state.Config.Mode == workouts.PlanModeHevyRotation {
			return map[string]any{
				"mode":                 workouts.PlanModeHevyRotation,
				"source_label":         state.Config.HevySourceLabel,
				"next_routine":         state.ActiveRoutine,
				"all_routines":         state.Config.CachedRoutines,
				"last_completed_title": state.LastCompletedTitle,
				"last_completed_at":    state.LastCompletedAt,
			}, nil
		}
	}

	plan, err := e.workoutsSvc.ListWorkoutPlans(ctx, userID)
	if err != nil {
		return nil, err
	}
	targetDay := strings.ToLower(strings.TrimSpace(day))
	if targetDay == "" || targetDay == "all" {
		return map[string]any{"day": "all", "plan": plan}, nil
	}
	if targetDay == "today" {
		cfg, err := e.settingsRepo.GetSettings(ctx, userID)
		tz := "Europe/Madrid"
		if err == nil && cfg.Timezone != "" {
			tz = cfg.Timezone
		}
		loc := nutrition.LoadUserLocation(tz)
		targetDay = strings.ToLower(time.Now().In(loc).Weekday().String())
	}

	var filtered []workouts.WorkoutPlanDay
	for _, p := range plan {
		if p.DayOfWeek == targetDay {
			filtered = append(filtered, p)
		}
	}
	return map[string]any{"day": targetDay, "plan": filtered}, nil
}

func (e *ToolExecutor) getLatestBodyAnalysis(ctx context.Context, userID string) (any, error) {
	asc, err := e.bodyRepo.ListAllMetricsAsc(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(asc) == 0 {
		return map[string]any{"has_data": false}, nil
	}

	compact := func(m body.BodyMetric) map[string]any {
		return map[string]any{
			"recorded_at":        m.RecordedAt,
			"weight_kg":          m.WeightKG,
			"waist_cm":           m.WaistCM,
			"body_fat_est_pct":   m.BodyFatEstPct,
			"body_fat_range":     m.BodyFatRange,
			"ai_visual_analysis": m.AIVisualAnalysis,
			"notes":              m.Notes,
		}
	}

	var latestAI *body.BodyMetric
	for i := len(asc) - 1; i >= 0; i-- {
		if asc[i].AIVisualAnalysis != nil && *asc[i].AIVisualAnalysis != "" {
			m := asc[i]
			latestAI = &m
			break
		}
	}

	res := map[string]any{
		"has_data":      true,
		"total_records": len(asc),
		"day0":          compact(asc[0]),
		"latest":        compact(asc[len(asc)-1]),
	}
	if latestAI != nil {
		res["latest_visual_analysis"] = compact(*latestAI)
	}
	return res, nil
}
