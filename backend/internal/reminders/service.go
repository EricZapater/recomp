package reminders

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"recomp/backend/internal/chat"
	"recomp/backend/internal/gamification"
	"recomp/backend/internal/webpush"
	"recomp/backend/internal/workouts"
)

const (
	TypeWeighIn         = "weigh_in"
	TypeProgressPhotos  = "progress_photos"
	TypeWorkout         = "workout"
	TypeMealLunch       = "meal_lunch"
	TypeNEATSteps       = "neat_steps"
	TypeMealDinner      = "meal_dinner"
	TypeMorningBriefing = "morning_briefing"
)

// ReminderSchedule configures HH:MM trigger times per user (defaults match SPEC.md).
type ReminderSchedule struct {
	WeighInTime            string `json:"weigh_in_time"`
	PhotosTime             string `json:"photos_time"`
	WorkoutTime            string `json:"workout_time"`
	LunchTime              string `json:"lunch_time"`
	NEATTime               string `json:"neat_time"`
	DinnerTime             string `json:"dinner_time"`
	MorningBriefingEnabled *bool  `json:"morning_briefing_enabled,omitempty"`
	MorningBriefingTime    string `json:"morning_briefing_time"`
}

// IsMorningBriefingEnabled reports whether the daily morning briefing is active for the user.
func (cfg ReminderSchedule) IsMorningBriefingEnabled() bool {
	return cfg.MorningBriefingEnabled == nil || *cfg.MorningBriefingEnabled
}

// DefaultSchedule returns the default reminder schedule.
func DefaultSchedule() ReminderSchedule {
	enabledTrue := true
	return ReminderSchedule{
		WeighInTime:            "08:00",
		PhotosTime:             "08:30",
		WorkoutTime:            "11:30",
		LunchTime:              "15:30",
		NEATTime:               "19:30",
		DinnerTime:             "21:30",
		MorningBriefingEnabled: &enabledTrue,
		MorningBriefingTime:    "05:00",
	}
}

// ParseReminderSchedule merges user reminder_config JSONB with defaults.
func ParseReminderSchedule(raw []byte) ReminderSchedule {
	cfg := DefaultSchedule()
	if len(raw) == 0 {
		return cfg
	}
	var custom ReminderSchedule
	if err := json.Unmarshal(raw, &custom); err != nil {
		return cfg
	}
	if isValidHHMM(custom.WeighInTime) {
		cfg.WeighInTime = strings.TrimSpace(custom.WeighInTime)
	}
	if isValidHHMM(custom.PhotosTime) {
		cfg.PhotosTime = strings.TrimSpace(custom.PhotosTime)
	}
	if isValidHHMM(custom.WorkoutTime) {
		cfg.WorkoutTime = strings.TrimSpace(custom.WorkoutTime)
	}
	if isValidHHMM(custom.LunchTime) {
		cfg.LunchTime = strings.TrimSpace(custom.LunchTime)
	}
	if isValidHHMM(custom.NEATTime) {
		cfg.NEATTime = strings.TrimSpace(custom.NEATTime)
	}
	if isValidHHMM(custom.DinnerTime) {
		cfg.DinnerTime = strings.TrimSpace(custom.DinnerTime)
	}
	if custom.MorningBriefingEnabled != nil {
		v := *custom.MorningBriefingEnabled
		cfg.MorningBriefingEnabled = &v
	}
	if isValidHHMM(custom.MorningBriefingTime) {
		cfg.MorningBriefingTime = strings.TrimSpace(custom.MorningBriefingTime)
	}
	return cfg
}

func isValidHHMM(v string) bool {
	_, _, ok := parseHHMM(v)
	return ok
}

func parseHHMM(v string) (int, int, bool) {
	trimmed := strings.TrimSpace(v)
	if len(trimmed) != 5 || trimmed[2] != ':' {
		return 0, 0, false
	}
	t, err := time.Parse("15:04", trimmed)
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

func inWindow(localNow time.Time, hhmm string, windowMinutes int) bool {
	h, m, ok := parseHHMM(hhmm)
	if !ok {
		return false
	}
	start := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), h, m, 0, 0, localNow.Location())
	end := start.Add(time.Duration(windowMinutes) * time.Minute)
	return !localNow.Before(start) && localNow.Before(end)
}

// DueReminderTypes evaluates which reminder types are currently within their 30-minute firing window.
func DueReminderTypes(localNow time.Time, pausedUntil *string, cfg ReminderSchedule) []string {
	localDate := localNow.Format("2006-01-02")
	if pausedUntil != nil && strings.TrimSpace(*pausedUntil) != "" && localDate <= strings.TrimSpace(*pausedUntil) {
		return nil
	}

	wd := localNow.Weekday()
	day := localNow.Day()
	var due []string

	// 08:00 (Dll, Dc, Dv, Dg): weigh-in
	if (wd == time.Monday || wd == time.Wednesday || wd == time.Friday || wd == time.Sunday) &&
		inWindow(localNow, cfg.WeighInTime, 30) {
		due = append(due, TypeWeighIn)
	}

	// Dia 1 i 15 a les 08:30: fotos i perímetre abdominal
	if (day == 1 || day == 15) && inWindow(localNow, cfg.PhotosTime, 30) {
		due = append(due, TypeProgressPhotos)
	}

	// 11:30 (Dll-Dv, inclòs dimecres Cardio Z2): sessió d'entrenament del dia
	if wd >= time.Monday && wd <= time.Friday && inWindow(localNow, cfg.WorkoutTime, 30) {
		due = append(due, TypeWorkout)
	}

	// 15:30: recordatori suau dinar
	if inWindow(localNow, cfg.LunchTime, 30) {
		due = append(due, TypeMealLunch)
	}

	// 19:30: alerta NEAT (< 70% steps_target)
	if inWindow(localNow, cfg.NEATTime, 30) {
		due = append(due, TypeNEATSteps)
	}

	// 21:30: recordatori suau sopar
	if inWindow(localNow, cfg.DinnerTime, 30) {
		due = append(due, TypeMealDinner)
	}

	return due
}

// IsMorningBriefingDue reports whether the daily morning Coach briefing should run at localNow.
func IsMorningBriefingDue(localNow time.Time, pausedUntil *string, cfg ReminderSchedule) bool {
	if !cfg.IsMorningBriefingEnabled() {
		return false
	}
	localDate := localNow.Format("2006-01-02")
	if pausedUntil != nil && strings.TrimSpace(*pausedUntil) != "" && localDate <= strings.TrimSpace(*pausedUntil) {
		return false
	}
	return inWindow(localNow, cfg.MorningBriefingTime, 30)
}

type candidateUser struct {
	UserID         string
	Name           string
	Timezone       string
	StepsTarget    int
	PausedUntil    *string
	ReminderConfig []byte
}

// Service evaluates multi-user notification schedules and dispatches Web Push reminders.
type Service struct {
	db              *sql.DB
	pushSvc         *webpush.Service
	pushRepo        *webpush.Repository
	workoutsSvc     *workouts.Service
	chatSvc         *chat.Service
	gamificationSvc *gamification.Service
}

// NewService creates a reminders Service.
func NewService(db *sql.DB, pushSvc *webpush.Service, pushRepo *webpush.Repository) *Service {
	return &Service{
		db:       db,
		pushSvc:  pushSvc,
		pushRepo: pushRepo,
	}
}

// ConfigureMorningBriefing wires workouts, chat, and gamification services needed for daily automated Coach briefings.
func (s *Service) ConfigureMorningBriefing(
	workoutsSvc *workouts.Service,
	chatSvc *chat.Service,
	gamificationSvc *gamification.Service,
) {
	s.workoutsSvc = workoutsSvc
	s.chatSvc = chatSvc
	s.gamificationSvc = gamificationSvc
}

func loadUserLoc(tz string) *time.Location {
	loc, err := time.LoadLocation(strings.TrimSpace(tz))
	if err != nil || loc == nil {
		loc, _ = time.LoadLocation("Europe/Madrid")
		if loc == nil {
			loc = time.UTC
		}
	}
	return loc
}

func (s *Service) listBriefingCandidateUsers(ctx context.Context) ([]candidateUser, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id::text, u.name, us.timezone, us.steps_target,
			TO_CHAR(us.reminders_paused_until, 'YYYY-MM-DD'), us.reminder_config
		FROM users u
		JOIN user_settings us ON us.user_id = u.id
		WHERE u.is_active = TRUE
			AND us.reminders_enabled = TRUE`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []candidateUser
	for rows.Next() {
		var u candidateUser
		var paused sql.NullString
		if err := rows.Scan(&u.UserID, &u.Name, &u.Timezone, &u.StepsTarget, &paused, &u.ReminderConfig); err != nil {
			return nil, err
		}
		if paused.Valid {
			p := paused.String
			u.PausedUntil = &p
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// TriggerMorningBriefingNow runs integration sync + Coach briefing generation immediately for userID.
func (s *Service) TriggerMorningBriefingNow(ctx context.Context, userID string, sendPush bool) (*chat.MorningBriefingResult, error) {
	if s.chatSvc == nil {
		return nil, fmt.Errorf("servei de xat no configurat")
	}
	var tz string
	_ = s.db.QueryRowContext(ctx, `SELECT timezone FROM user_settings WHERE user_id = $1::uuid`, userID).Scan(&tz)
	localNow := time.Now().In(loadUserLoc(tz))
	return s.executeMorningBriefing(ctx, userID, localNow, sendPush)
}

func (s *Service) executeMorningBriefing(
	ctx context.Context,
	userID string,
	localNow time.Time,
	sendPush bool,
) (*chat.MorningBriefingResult, error) {
	var syncNotes []string
	if s.workoutsSvc != nil {
		syncNotes = s.workoutsSvc.SyncConfiguredIntegrations(ctx, userID, 3)
	}

	var gamSummary *gamification.DaySettlementSummary
	if s.gamificationSvc != nil {
		var gamErr error
		gamSummary, gamErr = s.gamificationSvc.SettleUpToYesterday(ctx, userID, localNow)
		if gamErr != nil {
			log.Printf("morning_briefing: error liquidant RPG per usuari %s: %v", userID, gamErr)
		}
	}

	res, err := s.chatSvc.GenerateMorningBriefing(ctx, userID, localNow, syncNotes, gamSummary)
	if err != nil {
		return nil, err
	}

	if sendPush && s.pushSvc != nil && res.Session != nil {
		title := fmt.Sprintf("Bon dia! Resum del %02d/%02d al Coach", localNow.Day(), int(localNow.Month()))
		body := "Ja tens la foto d'ahir, els teus objectius i el pla d'avui en un fil nou."
		if gamSummary != nil {
			if gamSummary.LeveledUpTo != nil {
				title = fmt.Sprintf("Nivell %d assolit! Resum del %02d/%02d", *gamSummary.LeveledUpTo, localNow.Day(), int(localNow.Month()))
				body = fmt.Sprintf("Enhorabona (%s)! Ahir +%d XP. Obre el Coach per veure el resum i el pla d'avui.", gamSummary.LevelProgress.Rank, gamSummary.YesterdayXP)
			} else if len(gamSummary.NewAchievements) > 0 {
				body = fmt.Sprintf("Trofeu nou: %s! Ahir %+d XP. Obre el resum i el pla d'avui.", gamSummary.NewAchievements[0], gamSummary.YesterdayXP)
			} else if gamSummary.YesterdayXP > 0 {
				body = fmt.Sprintf("Ahir +%d XP (Nivell %d). Ja tens la foto d'ahir i el pla d'avui al Coach.", gamSummary.YesterdayXP, gamSummary.LevelProgress.Level)
			}
		}
		payload := webpush.PushPayload{
			Title: title,
			Body:  body,
			URL:   fmt.Sprintf("/coach?session=%s", res.Session.ID),
			Tag:   "recomp-morning-briefing",
		}
		sent, failed, pushErr := s.pushSvc.SendToUser(ctx, userID, payload)
		res.PushSent = sent
		res.PushFailed = failed
		if pushErr != nil {
			res.PushError = pushErr.Error()
			log.Printf("morning_briefing: error enviant push a usuari %s (sent=%d failed=%d): %v", userID, sent, failed, pushErr)
		} else {
			log.Printf("morning_briefing: push enviada a usuari %s (sent=%d failed=%d)", userID, sent, failed)
		}
	}

	return res, nil
}

// FilterDueReminderTypesForOffDay removes reminder types that are silenced on a user off day.
func FilterDueReminderTypesForOffDay(due []string, skipMeals, skipWorkouts bool) []string {
	if !skipMeals && !skipWorkouts {
		return due
	}
	if skipMeals && skipWorkouts {
		return nil
	}
	out := make([]string, 0, len(due))
	for _, rType := range due {
		if skipMeals && (rType == TypeMealLunch || rType == TypeMealDinner) {
			continue
		}
		if skipWorkouts && (rType == TypeWorkout || rType == TypeNEATSteps) {
			continue
		}
		out = append(out, rType)
	}
	return out
}

func (s *Service) getUserOffDay(ctx context.Context, userID, localDate string) (skipMeals, skipWorkouts bool) {
	err := s.db.QueryRowContext(ctx, `
		SELECT skip_meals, skip_workouts
		FROM user_off_days
		WHERE user_id = $1::uuid AND off_date = $2::date`,
		userID, localDate,
	).Scan(&skipMeals, &skipWorkouts)
	if err != nil {
		return false, false
	}
	return skipMeals, skipWorkouts
}

func (s *Service) processMorningBriefings(ctx context.Context, now time.Time) {
	if s.chatSvc == nil || s.pushRepo == nil {
		return
	}
	users, err := s.listBriefingCandidateUsers(ctx)
	if err != nil {
		log.Printf("morning_briefing: error llistant usuaris actius: %v", err)
		return
	}

	for _, u := range users {
		loc := loadUserLoc(u.Timezone)
		localNow := now.In(loc)
		localDate := localNow.Format("2006-01-02")
		cfg := ParseReminderSchedule(u.ReminderConfig)

		if !IsMorningBriefingDue(localNow, u.PausedUntil, cfg) {
			continue
		}
		if skipMeals, skipWorkouts := s.getUserOffDay(ctx, u.UserID, localDate); skipMeals && skipWorkouts {
			continue
		}

		claimed, err := s.pushRepo.ClaimNotificationSlot(ctx, u.UserID, TypeMorningBriefing, localDate)
		if err != nil {
			log.Printf("morning_briefing: error reservant slot per usuari %s: %v", u.UserID, err)
			continue
		}
		if !claimed {
			continue
		}

		go func(uid string, lNow time.Time, lDate string) {
			runCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
			defer cancel()

			if _, execErr := s.executeMorningBriefing(runCtx, uid, lNow, true); execErr != nil {
				log.Printf("morning_briefing: error executant resum per usuari %s: %v", uid, execErr)
				_ = s.pushRepo.ReleaseNotificationSlot(context.Background(), uid, TypeMorningBriefing, lDate)
			}
		}(u.UserID, localNow, localDate)
	}
}

func (s *Service) listCandidateUsers(ctx context.Context) ([]candidateUser, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id::text, u.name, us.timezone, us.steps_target,
			TO_CHAR(us.reminders_paused_until, 'YYYY-MM-DD'), us.reminder_config
		FROM users u
		JOIN user_settings us ON us.user_id = u.id
		WHERE u.is_active = TRUE
			AND us.reminders_enabled = TRUE
			AND EXISTS (SELECT 1 FROM push_subscriptions ps WHERE ps.user_id = u.id)`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []candidateUser
	for rows.Next() {
		var u candidateUser
		var paused sql.NullString
		if err := rows.Scan(&u.UserID, &u.Name, &u.Timezone, &u.StepsTarget, &paused, &u.ReminderConfig); err != nil {
			return nil, err
		}
		if paused.Valid {
			p := paused.String
			u.PausedUntil = &p
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// ProcessTick checks every eligible user in their local timezone and sends pending due notifications.
func (s *Service) ProcessTick(ctx context.Context, now time.Time) {
	s.processMorningBriefings(ctx, now)

	if s.pushSvc == nil || s.pushRepo == nil {
		return
	}

	users, err := s.listCandidateUsers(ctx)
	if err != nil {
		log.Printf("reminders: error llistant usuaris actius: %v", err)
		return
	}

	for _, u := range users {
		loc, err := time.LoadLocation(strings.TrimSpace(u.Timezone))
		if err != nil || loc == nil {
			loc, _ = time.LoadLocation("Europe/Madrid")
			if loc == nil {
				loc = time.UTC
			}
		}

		localNow := now.In(loc)
		localDate := localNow.Format("2006-01-02")
		cfg := ParseReminderSchedule(u.ReminderConfig)

		dueTypes := DueReminderTypes(localNow, u.PausedUntil, cfg)
		if len(dueTypes) > 0 {
			skipMeals, skipWorkouts := s.getUserOffDay(ctx, u.UserID, localDate)
			dueTypes = FilterDueReminderTypesForOffDay(dueTypes, skipMeals, skipWorkouts)
		}
		for _, rType := range dueTypes {
			sentBefore, err := s.pushRepo.HasNotificationSent(ctx, u.UserID, rType, localDate)
			if err != nil || sentBefore {
				continue
			}

			payload, shouldSend, err := s.evaluateCondition(ctx, u, rType, localNow, localDate, loc)
			if err != nil {
				log.Printf("reminders: error avaluant %s per usuari %s: %v", rType, u.UserID, err)
				continue
			}
			if !shouldSend {
				continue
			}

			sent, _, err := s.pushSvc.SendToUser(ctx, u.UserID, payload)
			if err != nil {
				log.Printf("reminders: error enviant %s a usuari %s: %v", rType, u.UserID, err)
				continue
			}
			if sent > 0 {
				if err := s.pushRepo.LogNotificationSent(ctx, u.UserID, rType, localDate); err != nil {
					log.Printf("reminders: error registrant notification_logs: %v", err)
				}
			}
		}
	}
}

func (s *Service) evaluateCondition(
	ctx context.Context,
	u candidateUser,
	rType string,
	localNow time.Time,
	localDate string,
	loc *time.Location,
) (webpush.PushPayload, bool, error) {
	switch rType {
	case TypeWeighIn:
		var hasWeight bool
		err := s.db.QueryRowContext(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM body_metrics
				WHERE user_id = $1::uuid AND recorded_at = $2::date AND weight_kg IS NOT NULL
			)`, u.UserID, localDate).Scan(&hasWeight)
		if err != nil || hasWeight {
			return webpush.PushPayload{}, false, err
		}
		return webpush.PushPayload{
			Title: "Bon dia! Pesatge en dejú",
			Body:  "Registra el teu pes d'avui en dejú per mantenir la mitjana mòbil de 7 dies al dia.",
			URL:   "/progress",
			Tag:   "recomp-weigh-in",
		}, true, nil

	case TypeProgressPhotos:
		var done bool
		err := s.db.QueryRowContext(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM body_metrics
				WHERE user_id = $1::uuid AND recorded_at = $2::date
					AND front_photo_key IS NOT NULL AND waist_cm IS NOT NULL
			)`, u.UserID, localDate).Scan(&done)
		if err != nil || done {
			return webpush.PushPayload{}, false, err
		}
		return webpush.PushPayload{
			Title: "Control visual quinzenal",
			Body:  "Toca registrar cintura (cm) i fotos frontal/perfil per avaluar l'evolució corporal.",
			URL:   "/progress",
			Tag:   "recomp-photos",
		}, true, nil

	case TypeWorkout:
		var strengthGoal, cardioGoal int
		err := s.db.QueryRowContext(ctx, `
			SELECT strength_sessions_target, cardio_sessions_target
			FROM user_settings
			WHERE user_id = $1::uuid`,
			u.UserID,
		).Scan(&strengthGoal, &cardioGoal)
		if err != nil || (strengthGoal <= 0 && cardioGoal <= 0) {
			return webpush.PushPayload{}, false, err
		}

		// Skip if already worked out today
		dayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
		dayEnd := dayStart.AddDate(0, 0, 1)
		var trainedToday bool
		_ = s.db.QueryRowContext(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM workouts
				WHERE user_id = $1::uuid AND started_at >= $2 AND started_at < $3
			)`, u.UserID, dayStart.UTC(), dayEnd.UTC(),
		).Scan(&trainedToday)
		if trainedToday {
			return webpush.PushPayload{}, false, nil
		}

		// Weekly counts (Monday 00:00 local -> next Monday 00:00 local) filtered by configured sync sources
		offset := (int(localNow.Weekday()) + 6) % 7
		weekStart := dayStart.AddDate(0, 0, -offset)
		weekEnd := weekStart.AddDate(0, 0, 7)
		sources := workouts.LoadUserSyncSources(ctx, s.db, u.UserID)
		strengthFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Strength)
		cardioFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Cardio)
		var strDone, cardioDone int
		if qErr := s.db.QueryRowContext(ctx, `
			SELECT
				COALESCE(SUM(CASE WHEN `+workouts.SQLIsStrengthCondition+` AND `+strengthFilter+` THEN 1 ELSE 0 END), 0)::int,
				COALESCE(SUM(CASE WHEN NOT `+workouts.SQLIsStrengthCondition+` AND `+cardioFilter+` THEN 1 ELSE 0 END), 0)::int
			FROM workouts
			WHERE user_id = $1::uuid AND started_at >= $2 AND started_at < $3`,
			u.UserID, weekStart.UTC(), weekEnd.UTC(),
		).Scan(&strDone, &cardioDone); qErr != nil {
			return webpush.PushPayload{}, false, qErr
		}
		needStr := strengthGoal > 0 && strDone < strengthGoal
		needCardio := cardioGoal > 0 && cardioDone < cardioGoal
		if !needStr && !needCardio {
			return webpush.PushPayload{}, false, nil
		}

		var parts []string
		if strengthGoal > 0 {
			parts = append(parts, fmt.Sprintf("Força %d/%d", strDone, strengthGoal))
		}
		if cardioGoal > 0 {
			parts = append(parts, fmt.Sprintf("Cardio %d/%d", cardioDone, cardioGoal))
		}
		return webpush.PushPayload{
			Title: "Recordatori d'entrenament",
			Body:  fmt.Sprintf("Objectiu setmanal: %s. Encara no has registrat cap sessió avui!", strings.Join(parts, " · ")),
			URL:   "/workouts",
			Tag:   "recomp-workout",
		}, true, nil

	case TypeMealLunch:
		return s.checkMissingMeal(ctx, u.UserID, "lunch", localNow, loc, webpush.PushPayload{
			Title: "Recordatori de dinar",
			Body:  "Encara no has registrat el dinar d'avui. Fes-ho en 1 toc des de les teves plantilles!",
			URL:   "/meals",
			Tag:   "recomp-meal-lunch",
		})

	case TypeMealDinner:
		return s.checkMissingMeal(ctx, u.UserID, "dinner", localNow, loc, webpush.PushPayload{
			Title: "Recordatori de sopar",
			Body:  "Falta registrar el sopar per tancar els macros d'avui. Demana idees al Coach si cal!",
			URL:   "/meals",
			Tag:   "recomp-meal-dinner",
		})

	case TypeNEATSteps:
		var steps int
		err := s.db.QueryRowContext(ctx, `
			SELECT COALESCE((
				SELECT steps FROM daily_activity
				WHERE user_id = $1::uuid AND activity_date = $2::date
			), 0)`, u.UserID, localDate).Scan(&steps)
		if err != nil {
			return webpush.PushPayload{}, false, err
		}
		target := u.StepsTarget
		if target <= 0 {
			target = 7500
		}
		threshold := int(float64(target) * 0.7)
		if steps >= threshold {
			return webpush.PushPayload{}, false, nil
		}
		return webpush.PushPayload{
			Title: fmt.Sprintf("Alerta NEAT: %d / %d passos", steps, target),
			Body:  fmt.Sprintf("Portes menys del 70%% de l'objectiu (%d passos). Una passejada curta t'hi apropa!", threshold),
			URL:   "/",
			Tag:   "recomp-neat",
		}, true, nil
	}
	return webpush.PushPayload{}, false, nil
}

func (s *Service) checkMissingMeal(
	ctx context.Context,
	userID, mealType string,
	localNow time.Time,
	loc *time.Location,
	payload webpush.PushPayload,
) (webpush.PushPayload, bool, error) {
	dayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)

	var exists bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM meals
			WHERE user_id = $1::uuid AND meal_type = $2
				AND eaten_at >= $3 AND eaten_at < $4
		)`,
		userID, mealType, dayStart.UTC(), dayEnd.UTC(),
	).Scan(&exists)
	if err != nil || exists {
		return webpush.PushPayload{}, false, err
	}
	return payload, true, nil
}

// StartScheduler runs a 1-minute ticker evaluating reminders across all active users.
func StartScheduler(ctx context.Context, svc *Service) {
	if svc == nil {
		return
	}
	go func() {
		select {
		case <-time.After(10 * time.Second):
			svc.ProcessTick(ctx, time.Now())
		case <-ctx.Done():
			return
		}

		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				svc.ProcessTick(ctx, time.Now())
			case <-ctx.Done():
				return
			}
		}
	}()
}
