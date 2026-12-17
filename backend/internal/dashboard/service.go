package dashboard

import (
	"context"
	"math"
	"strings"

	"recomp/backend/internal/nutrition"
	"recomp/backend/internal/settings"
	"recomp/backend/internal/storage"
)

// DashboardTargets holds daily goals from user_settings.
type DashboardTargets struct {
	Kcal             int `json:"kcal"`
	ProteinG         int `json:"protein_g"`
	CarbsG           int `json:"carbs_g"`
	FatG             int `json:"fat_g"`
	Steps            int `json:"steps"`
	StrengthSessions int `json:"strength_sessions"`
	CardioSessions   int `json:"cardio_sessions"`
}

// DailyProgress aggregates consumed, remaining, and activity for one day.
type DailyProgress struct {
	Consumed  nutrition.MacroTotals `json:"consumed"`
	Remaining nutrition.MacroTotals `json:"remaining"`
	Activity  DailyActivitySummary  `json:"activity"`
}

// DashboardResponse is the full payload for GET /api/dashboard.
type DashboardResponse struct {
	Date      string                 `json:"date"`
	Timezone  string                 `json:"timezone"`
	Targets   DashboardTargets       `json:"targets"`
	Daily     DailyProgress          `json:"daily"`
	TodayPlan *PlannedWorkoutSummary `json:"today_plan"`
	Weekly    WeeklyAdherence        `json:"weekly"`
	Meals     []nutrition.Meal       `json:"meals"`
	Storage   string                 `json:"storage"`
}

// Service coordinates dashboard aggregation across settings, nutrition, workouts, and activity.
type Service struct {
	repo          *Repository
	settingsRepo  *settings.Repository
	nutritionRepo *nutrition.Repository
	nutritionSvc  *nutrition.Service
	storage       *storage.Storage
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

	consumed := nutrition.ComputeTotals(meals)
	remaining := nutrition.MacroTotals{
		Kcal:     userCfg.KcalTarget - consumed.Kcal,
		ProteinG: math.Round((float64(userCfg.ProteinGTarget)-consumed.ProteinG)*10) / 10,
		CarbsG:   math.Round((float64(userCfg.CarbsGTarget)-consumed.CarbsG)*10) / 10,
		FatG:     math.Round((float64(userCfg.FatGTarget)-consumed.FatG)*10) / 10,
	}

	activity, err := s.repo.GetDailyActivity(ctx, userID, normDate)
	if err != nil {
		return nil, err
	}

	dayOfWeek := strings.ToLower(dayStart.Weekday().String())
	plan, err := s.repo.GetDayWorkoutPlan(ctx, userID, dayOfWeek)
	if err != nil {
		return nil, err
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
			Kcal:             userCfg.KcalTarget,
			ProteinG:         userCfg.ProteinGTarget,
			CarbsG:           userCfg.CarbsGTarget,
			FatG:             userCfg.FatGTarget,
			Steps:            userCfg.StepsTarget,
			StrengthSessions: userCfg.StrengthSessionsTarget,
			CardioSessions:   userCfg.CardioSessionsTarget,
		},
		Daily: DailyProgress{
			Consumed:  consumed,
			Remaining: remaining,
			Activity:  activity,
		},
		TodayPlan: plan,
		Weekly:    weekly,
		Meals:     meals,
		Storage:   storageMode,
	}, nil
}
