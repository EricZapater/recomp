package dashboard

import (
	"context"
	"math"
	"strings"

	"recomp/backend/internal/nutrition"
	"recomp/backend/internal/settings"
	"recomp/backend/internal/storage"
	"recomp/backend/internal/workouts"
)

// DashboardTargets holds daily goals from user_settings.
type DashboardTargets struct {
	Kcal             int    `json:"kcal"`
	ProteinG         int    `json:"protein_g"`
	CarbsG           int    `json:"carbs_g"`
	FatG             int    `json:"fat_g"`
	Steps            int    `json:"steps"`
	StrengthSessions int    `json:"strength_sessions"`
	CardioSessions   int    `json:"cardio_sessions"`
	DayMode          string `json:"day_mode,omitempty"`
	Preset           string `json:"preset,omitempty"`
	BaseKcal         int    `json:"base_kcal,omitempty"`
}

// DailyProgress aggregates consumed, remaining, and activity for one day.
type DailyProgress struct {
	Consumed  nutrition.MacroTotals `json:"consumed"`
	Remaining nutrition.MacroTotals `json:"remaining"`
	Activity  DailyActivitySummary  `json:"activity"`
}

// DashboardResponse is the full payload for GET /api/dashboard.
type DashboardResponse struct {
	Date            string                           `json:"date"`
	Timezone        string                           `json:"timezone"`
	Targets         DashboardTargets                 `json:"targets"`
	Daily           DailyProgress                    `json:"daily"`
	TodayPlan       *PlannedWorkoutSummary           `json:"today_plan"`
	WorkoutPlanMode string                           `json:"workout_plan_mode,omitempty"`
	LastHevyWorkout *workouts.LastHevyWorkoutSummary `json:"last_hevy_workout,omitempty"`
	OffDay          *settings.OffDay                 `json:"off_day,omitempty"`
	Weekly          WeeklyAdherence                  `json:"weekly"`
	Meals           []nutrition.Meal                 `json:"meals"`
	Storage         string                           `json:"storage"`
}

type workoutPlanResolver interface {
	ResolveTodayPlan(ctx context.Context, userID, dayOfWeek string) (*workouts.ResolvedTodayPlan, error)
	GetDashboardTrainingContext(ctx context.Context, userID string) (string, *workouts.LastHevyWorkoutSummary)
}

// Service coordinates dashboard aggregation across settings, nutrition, workouts, and activity.
type Service struct {
	repo           *Repository
	settingsRepo   *settings.Repository
	nutritionRepo  *nutrition.Repository
	nutritionSvc   *nutrition.Service
	storage        *storage.Storage
	workoutPlanner workoutPlanResolver
}

// ConfigureWorkoutPlanner attaches a Hevy-aware workout plan resolver for today's session.
func (s *Service) ConfigureWorkoutPlanner(planner workoutPlanResolver) {
	s.workoutPlanner = planner
}

// NewService creates a dashboard Service.
func NewService(
	repo *Repository,
	settingsRepo *settings.Repository,
	nutritionRepo *nutrition.Repository,
	nutritionSvc *nutrition.Service,
	st *storage.Storage,
) *Service {
	return &Service{
		repo:          repo,
		settingsRepo:  settingsRepo,
		nutritionRepo: nutritionRepo,
		nutritionSvc:  nutritionSvc,
		storage:       st,
	}
}

func (s *Service) GetDashboard(ctx context.Context, userID, dateStr string) (*DashboardResponse, error) {
	userCfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}

	loc := nutrition.LoadUserLocation(userCfg.Timezone)
	normDate, dayStart, dayEnd, err := nutrition.DayBounds(dateStr, loc)
	if err != nil {
		return nil, err
	}
	weekStartStr, weekEndStr, weekStart, weekEnd, err := nutrition.WeekBounds(normDate, loc)
	if err != nil {
		return nil, err
	}

	meals, err := s.nutritionRepo.ListMealsByRange(ctx, userID, dayStart, dayEnd)
	if err != nil {
		return nil, err
	}
	s.nutritionSvc.AttachPresignedPhotoURLs(ctx, meals)

	activity, err := s.repo.GetDailyActivity(ctx, userID, normDate)
	if err != nil {
		return nil, err
	}

	dayOfWeek := strings.ToLower(dayStart.Weekday().String())
	var plan *PlannedWorkoutSummary
	var workoutPlanMode string
	var lastHevy *workouts.LastHevyWorkoutSummary
	if s.workoutPlanner != nil {
		workoutPlanMode, lastHevy = s.workoutPlanner.GetDashboardTrainingContext(ctx, userID)
		resolved, rErr := s.workoutPlanner.ResolveTodayPlan(ctx, userID, dayOfWeek)
		if rErr != nil {
			return nil, rErr
		}
		if resolved != nil {
			plan = &PlannedWorkoutSummary{
				DayOfWeek:       resolved.DayOfWeek,
				Name:            resolved.Name,
				SessionType:     resolved.SessionType,
				DurationMinutes: resolved.DurationMinutes,
				DefaultRIR:      resolved.DefaultRIR,
				ExercisesCount:  resolved.ExercisesCount,
				Exercises:       resolved.Exercises,
				SourceMode:      resolved.SourceMode,
				SourceLabel:     resolved.SourceLabel,
				RoutineID:       resolved.RoutineID,
			}
		}
	} else {
		plan, err = s.repo.GetDayWorkoutPlan(ctx, userID, dayOfWeek)
		if err != nil {
			return nil, err
		}
	}

	offDay, _ := s.settingsRepo.GetOffDay(ctx, userID, normDate)

	effKcal := userCfg.KcalTarget
	effProt := userCfg.ProteinGTarget
	effCarbs := userCfg.CarbsGTarget
	effFat := userCfg.FatGTarget
	dayMode := "standard"
	if userCfg.NutritionDayTargets.Enabled {
		hasWorkoutToday, _ := s.repo.HasWorkoutOnDate(ctx, userID, dayStart, dayEnd)
		isOffWorkouts := offDay != nil && offDay.SkipWorkouts && !hasWorkoutToday
		isTrainingDay := hasWorkoutToday || (!isOffWorkouts && plan != nil && plan.SessionType != "rest")
		if isTrainingDay {
			dayMode = "training"
			effKcal += userCfg.NutritionDayTargets.TrainingKcalDelta
			effProt += userCfg.NutritionDayTargets.TrainingProteinDelta
			effCarbs += userCfg.NutritionDayTargets.TrainingCarbsDelta
			effFat += userCfg.NutritionDayTargets.TrainingFatDelta
		} else {
			dayMode = "rest"
		}
	}

	consumed := nutrition.ComputeTotals(meals)
	remaining := nutrition.MacroTotals{
		Kcal:     effKcal - consumed.Kcal,
		ProteinG: math.Round((float64(effProt)-consumed.ProteinG)*10) / 10,
		CarbsG:   math.Round((float64(effCarbs)-consumed.CarbsG)*10) / 10,
		FatG:     math.Round((float64(effFat)-consumed.FatG)*10) / 10,
	}

	weekly, err := s.repo.GetWeeklyAdherence(
		ctx,
		userID,
		userCfg.Timezone,
		weekStartStr,
		weekEndStr,
		weekStart,
		weekEnd,
		userCfg.KcalTarget,
		userCfg.ProteinGTarget,
		userCfg.StrengthSessionsTarget,
		userCfg.CardioSessionsTarget,
	)
	if err != nil {
		return nil, err
	}

	storageMode := "local"
	if s.storage != nil && s.storage.UseR2() {
		storageMode = "r2"
	}

	return &DashboardResponse{
		Date:     normDate,
		Timezone: userCfg.Timezone,
		Targets: DashboardTargets{
			Kcal:             effKcal,
			ProteinG:         effProt,
			CarbsG:           effCarbs,
			FatG:             effFat,
			Steps:            userCfg.StepsTarget,
			StrengthSessions: userCfg.StrengthSessionsTarget,
			CardioSessions:   userCfg.CardioSessionsTarget,
			DayMode:          dayMode,
			Preset:           userCfg.NutritionDayTargets.Preset,
			BaseKcal:         userCfg.KcalTarget,
		},
		Daily: DailyProgress{
			Consumed:  consumed,
			Remaining: remaining,
			Activity:  activity,
		},
		TodayPlan:       plan,
		WorkoutPlanMode: workoutPlanMode,
		LastHevyWorkout: lastHevy,
		OffDay:          offDay,
		Weekly:          weekly,
		Meals:     meals,
		Storage:   storageMode,
	}, nil
}
