package gamification

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/nutrition"
	"recomp/backend/internal/settings"
)

// IntegrationSyncer syncs configured workout/wearable providers before generating RPG turns.
type IntegrationSyncer interface {
	SyncConfiguredIntegrations(ctx context.Context, userID string, days int) []string
}

// Service orchestrates daily RPG settlement, turn-based campaign, weekly missions, trophies, flex shields, and rewards shop.
type Service struct {
	repo         *Repository
	settingsRepo *settings.Repository
	aiRouter     *ai.Router
	syncer       IntegrationSyncer
	assetsDir    string
}

// NewService creates a gamification Service.
func NewService(db *sql.DB, settingsRepo *settings.Repository) *Service {
	return &Service{
		repo:         NewRepository(db),
		settingsRepo: settingsRepo,
	}
}

// ConfigureAI attaches the AI router and assets directory used for daily Dungeon Master narration.
func (s *Service) ConfigureAI(router *ai.Router, assetsDir string) {
	s.aiRouter = router
	s.assetsDir = assetsDir
}

// ConfigureSyncer attaches an integration syncer executed before creating a new daily RPG turn.
func (s *Service) ConfigureSyncer(syncer IntegrationSyncer) {
	s.syncer = syncer
}

func (s *Service) syncBeforeRPGTurn(ctx context.Context, userID string, timeout time.Duration) {
	if s.syncer == nil {
		return
	}
	syncCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	notes := s.syncer.SyncConfiguredIntegrations(syncCtx, userID, 3)
	if len(notes) > 0 {
		log.Printf("rpg_sync: user_id=%s notes=%s", userID, strings.Join(notes, " | "))
	}
}

func applyStatDeltas(p *Profile, xp, rc, strD, endD, vitD, recD, intD int) {
	if xp > 0 {
		p.TotalXP += xp
	}
	p.RCBalance += rc
	if p.RCBalance < 0 {
		p.RCBalance = 0
	}
	p.STR = ClampStat(p.STR + strD)
	p.END = ClampStat(p.END + endD)
	p.VIT = ClampStat(p.VIT + vitD)
	p.REC = ClampStat(p.REC + recD)
	p.INT = ClampStat(p.INT + intD)
}

func (s *Service) checkLevelUp(ctx context.Context, p *Profile, eventDate string) *int {
	lp := LevelFromTotalXP(p.TotalXP)
	if lp.Level <= p.Level {
		return nil
	}

	levelsGained := lp.Level - p.Level
	p.Level = lp.Level
	bonusRC := levelsGained * LevelUpRCBonus

	inserted, _, err := s.repo.InsertLedgerEvent(ctx, p.UserID, eventDate, fmt.Sprintf("level_up:%d", lp.Level), DayEvent{
		Category:    "system",
		Title:       fmt.Sprintf("Pujada a Nivell %d (%s)", lp.Level, lp.Rank),
		Description: fmt.Sprintf("Has assolit el rang %s.", lp.Rank),
		RCDelta:     bonusRC,
	})
	if err == nil && inserted {
		p.RCBalance += bonusRC
	}
	newLvl := lp.Level
	return &newLvl
}

func (s *Service) settleDay(
	ctx context.Context,
	userID, dateStr string,
	cfg *settings.UserSettings,
	loc *time.Location,
	p *Profile,
) (*int, error) {
	dayLocal, err := time.ParseInLocation("2006-01-02", dateStr, loc)
	if err != nil {
		return nil, err
	}
	dayStart := time.Date(dayLocal.Year(), dayLocal.Month(), dayLocal.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)

	dayData, err := s.repo.LoadDayData(ctx, userID, dateStr, cfg.Timezone, loc, dayStart, dayEnd, cfg.RemindersPausedUntil)
	if err != nil {
		return nil, err
	}

	targets := TargetsInput{
		KcalTarget:             cfg.KcalTarget,
		ProteinGTarget:         cfg.ProteinGTarget,
		StepsTarget:            cfg.StepsTarget,
		StrengthSessionsTarget: cfg.StrengthSessionsTarget,
		CardioSessionsTarget:   cfg.CardioSessionsTarget,
	}

	trackedSomething := dayData.MealsCount > 0 || dayData.StrengthWorkouts > 0 || dayData.CardioWorkouts > 0 || dayData.HasWeighIn

	// Handle tracking streak & auto-shield protection on missed day
	if !dayData.IsPaused {
		if trackedSomething {
			p.TrackingStreak++
			if p.TrackingStreak > p.BestTrackingStreak {
				p.BestTrackingStreak = p.TrackingStreak
			}
			if p.TrackingStreak%StreakPerShield == 0 && p.Shields < MaxShields {
				inserted, _, insErr := s.repo.InsertLedgerEvent(ctx, userID, dateStr, fmt.Sprintf("shield_earned:%s", dateStr), DayEvent{
					Category:    "system",
					Title:       "Escut de Ratxa guanyat",
					Description: fmt.Sprintf("%d dies seguits registrant dades!", p.TrackingStreak),
				})
				if insErr == nil && inserted {
					p.Shields++
				}
			}
		} else if !dayData.IsFlexDay && !dayData.IsOffDay() && p.TrackingStreak > 0 {
			if p.Shields > 0 {
				inserted, _, insErr := s.repo.InsertLedgerEvent(ctx, userID, dateStr, fmt.Sprintf("shield_auto:%s", dateStr), DayEvent{
					Category:    "system",
					Title:       "Escut activat automàticament",
					Description: "Ha protegit la teva ratxa i els atributs en un dia sense registre.",
				})
				if insErr == nil && inserted {
					p.Shields--
					dayData.IsFlexDay = true
				}
			} else {
				p.TrackingStreak = 0
			}
		}
	}

	events := EvaluateDay(dayData, targets, IsHybridBalancedForTargets(*p, cfg.StrengthSessionsTarget))
	for _, ev := range events {
		eventKey := fmt.Sprintf("day:%s:%s", dateStr, ev.KeySuffix)
		inserted, _, insErr := s.repo.InsertLedgerEvent(ctx, userID, dateStr, eventKey, ev)
		if insErr != nil {
			return nil, insErr
		}
		if inserted {
			applyStatDeltas(p, ev.XPDelta, ev.RCDelta, ev.STRDelta, ev.ENDDelta, ev.VITDelta, ev.RECDelta, ev.INTDelta)
		}
	}

	settled := dateStr
	p.LastSettledDate = &settled
	leveledUp := s.checkLevelUp(ctx, p, dateStr)
	return leveledUp, nil
}

func (s *Service) ensureAndEvaluateWeeklyMissions(
	ctx context.Context,
	userID string,
	cfg *settings.UserSettings,
	loc *time.Location,
	localNow time.Time,
	p *Profile,
) ([]WeeklyMission, []string, error) {
	weekStartStr, weekEndStr, weekStart, weekEnd, err := nutrition.WeekBounds(localNow.Format("2006-01-02"), loc)
	if err != nil {
		return nil, nil, err
	}

	existing, err := s.repo.ListWeeklyMissions(ctx, userID, weekStartStr)
	if err != nil {
		return nil, nil, err
	}
	if len(existing) == 0 {
		templates := SelectWeeklyMissionsForTargets(*p, cfg.StrengthSessionsTarget, cfg.CardioSessionsTarget)
		for _, tpl := range templates {
			if err := s.repo.InsertWeeklyMission(ctx, userID, weekStartStr, tpl); err != nil {
				return nil, nil, err
			}
		}
		existing, err = s.repo.ListWeeklyMissions(ctx, userID, weekStartStr)
		if err != nil {
			return nil, nil, err
		}
	}

	counts, err := s.repo.LoadWeeklyProgressCounts(
		ctx, userID, cfg.Timezone, weekStartStr, weekEndStr, weekStart, weekEnd, cfg.ProteinGTarget, cfg.StepsTarget,
	)
	if err != nil {
		return existing, nil, err
	}

	todayStr := localNow.Format("2006-01-02")
	var newlyCompleted []string

	for i := range existing {
		m := &existing[i]
		cur := 0
		switch m.Code {
		case "weekly_strength":
			cur = counts.StrengthSessions
		case "weekly_cardio":
			cur = counts.CardioSessions
		case "weekly_protein":
			cur = counts.ProteinDays
		case "weekly_steps":
			cur = counts.StepsDays
		case "weekly_sleep":
			cur = counts.SleepDays
		case "weekly_honest_log":
			cur = counts.LoggedMealDays
		}
		if cur > m.TargetValue {
			cur = m.TargetValue
		}

		alreadyCompleted := m.CompletedAt != nil
		shouldComplete := !alreadyCompleted && cur >= m.TargetValue

		if cur != m.CurrentValue || shouldComplete {
			if err := s.repo.UpdateWeeklyMissionProgress(ctx, m.ID, cur, shouldComplete); err != nil {
				return nil, nil, err
			}
			m.CurrentValue = cur
		}

		if shouldComplete {
			nowT := time.Now()
			m.CompletedAt = &nowT
			ev := DayEvent{
				Category:    m.Category,
				Title:       "Missió setmanal: " + m.Title,
				Description: m.Description,
				XPDelta:     m.RewardXP,
				RCDelta:     m.RewardRC,
			}
			switch m.Category {
			case "str":
				ev.STRDelta = m.StatBonus
			case "end":
				ev.ENDDelta = m.StatBonus
			case "vit":
				ev.VITDelta = m.StatBonus
			case "rec":
				ev.RECDelta = m.StatBonus
			case "int":
				ev.INTDelta = m.StatBonus
			}
			eventKey := fmt.Sprintf("mission:%s:%s", weekStartStr, m.Code)
			inserted, _, insErr := s.repo.InsertLedgerEvent(ctx, userID, todayStr, eventKey, ev)
			if insErr == nil && inserted {
				applyStatDeltas(p, ev.XPDelta, ev.RCDelta, ev.STRDelta, ev.ENDDelta, ev.VITDelta, ev.RECDelta, ev.INTDelta)
				s.checkLevelUp(ctx, p, todayStr)
				newlyCompleted = append(newlyCompleted, m.Title)
			}
		}
	}

	return existing, newlyCompleted, nil
}

func (s *Service) evaluateAchievements(
	ctx context.Context,
	userID string,
	cfg *settings.UserSettings,
	loc *time.Location,
	localNow time.Time,
	p *Profile,
) ([]AchievementView, []string, error) {
	_, _, weekStart, weekEnd, err := nutrition.WeekBounds(localNow.Format("2006-01-02"), loc)
	if err != nil {
		return nil, nil, err
	}

	stats, err := s.repo.LoadAchievementStats(
		ctx, userID, cfg.Timezone, weekStart, weekEnd, cfg.ProteinGTarget, cfg.StrengthSessionsTarget, cfg.CardioSessionsTarget, cfg.InitialWeightKG,
	)
	if err != nil {
		return nil, nil, err
	}

	unlockedMap, err := s.repo.ListUnlockedAchievements(ctx, userID)
	if err != nil {
		return nil, nil, err
	}

	todayStr := localNow.Format("2006-01-02")
	catalog := AchievementCatalog()
	views := make([]AchievementView, 0, len(catalog))
	var newlyUnlocked []string

	for _, def := range catalog {
		unlockedAt, isUnlocked := unlockedMap[def.Code]
		if !isUnlocked {
			met := false
			switch def.Code {
			case "first_meal_logged":
				met = stats.TotalMealsLogged >= 1
			case "honest_streak_7":
				met = p.BestTrackingStreak >= 7
			case "honest_streak_30":
				met = p.BestTrackingStreak >= 30
			case "first_strength_week":
				met = stats.StrengthGoal > 0 && stats.StrengthThisWeek >= stats.StrengthGoal
			case "first_cardio_week":
				met = stats.CardioGoal > 0 && stats.CardioThisWeek >= stats.CardioGoal
			case "steps_10k_day":
				met = stats.MaxStepsInADay >= 10000
			case "protein_master_5":
				met = stats.ProteinTargetDays >= 5
			case "sleep_elite_5":
				met = stats.GoodSleepStreak >= 5
			case "volume_10t":
				met = stats.MaxSessionVolumeKG >= 10000
			case "weight_minus_3":
				met = stats.WeightLostKG >= 3.0
			case "hybrid_balance":
				met = IsHybridBalancedForTargets(*p, cfg.StrengthSessionsTarget)
			}

			if met {
				if inserted, uErr := s.repo.UnlockAchievement(ctx, userID, def.Code); uErr == nil && inserted {
					isUnlocked = true
					unlockedAt = time.Now()
					ev := DayEvent{
						Category:    def.Category,
						Title:       "Trofeu desbloquejat: " + def.Title,
						Description: def.Description,
						XPDelta:     def.RewardXP,
						RCDelta:     def.RewardRC,
					}
					if okEv, _, _ := s.repo.InsertLedgerEvent(ctx, userID, todayStr, "achievement:"+def.Code, ev); okEv {
						applyStatDeltas(p, ev.XPDelta, ev.RCDelta, 0, 0, 0, 0, 0)
						s.checkLevelUp(ctx, p, todayStr)
					}
					newlyUnlocked = append(newlyUnlocked, def.Title)
				}
			}
		}

		v := AchievementView{
			Code:        def.Code,
			Category:    def.Category,
			Title:       def.Title,
			Description: def.Description,
			Icon:        def.Icon,
			RewardXP:    def.RewardXP,
			RewardRC:    def.RewardRC,
			Unlocked:    isUnlocked,
		}
		if isUnlocked {
			t := unlockedAt
			v.UnlockedAt = &t
		}
		views = append(views, v)
	}

	return views, newlyUnlocked, nil
}

// SettleUpToYesterday settles all unsettled calendar days up to yesterday (including historical backfill on first run).
func (s *Service) SettleUpToYesterday(ctx context.Context, userID string, localNow time.Time) (*DaySettlementSummary, error) {
	cfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(cfg.Timezone)
	if localNow.IsZero() {
		localNow = time.Now().In(loc)
	} else {
		localNow = localNow.In(loc)
	}

	profile, err := s.repo.EnsureProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.EnsureDefaultRewards(ctx, userID); err != nil {
		return nil, err
	}

	todayLocal := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	yesterdayLocal := todayLocal.AddDate(0, 0, -1)
	yesterdayStr := yesterdayLocal.Format("2006-01-02")

	var startDate time.Time
	hasRange := false
	if profile.LastSettledDate != nil && strings.TrimSpace(*profile.LastSettledDate) != "" {
		parsed, pErr := time.ParseInLocation("2006-01-02", strings.TrimSpace(*profile.LastSettledDate), loc)
		if pErr == nil {
			startDate = parsed.AddDate(0, 0, 1)
			hasRange = true
		}
	}
	if !hasRange {
		earliestStr, eErr := s.repo.EarliestActivityDate(ctx, userID, cfg.Timezone)
		if eErr != nil {
			return nil, eErr
		}
		if earliestStr != nil {
			parsed, pErr := time.ParseInLocation("2006-01-02", *earliestStr, loc)
			if pErr == nil {
				minAllowed := todayLocal.AddDate(0, 0, -MaxBackfillDays)
				if parsed.Before(minAllowed) {
					parsed = minAllowed
				}
				startDate = parsed
				hasRange = true
			}
		}
	}

	settledDays := 0
	var lastLevelUp *int
	if hasRange {
		for cur := startDate; !cur.After(yesterdayLocal); cur = cur.AddDate(0, 0, 1) {
			dStr := cur.Format("2006-01-02")
			lvlUp, sErr := s.settleDay(ctx, userID, dStr, cfg, loc, profile)
			if sErr != nil {
				return nil, sErr
			}
			settledDays++
			if lvlUp != nil {
				lastLevelUp = lvlUp
			}
		}
	}

	missions, newMissions, err := s.ensureAndEvaluateWeeklyMissions(ctx, userID, cfg, loc, localNow, profile)
	if err != nil {
		return nil, err
	}

	_, newAchievements, err := s.evaluateAchievements(ctx, userID, cfg, loc, localNow, profile)
	if err != nil {
		return nil, err
	}

	if err := s.repo.SaveProfile(ctx, profile); err != nil {
		return nil, err
	}

	yEvents, _ := s.repo.ListLedgerByDate(ctx, userID, yesterdayStr)
	var yXP, yRC, ySTR, yEND, yVIT, yREC, yINT int
	for _, e := range yEvents {
		yXP += e.XPDelta
		yRC += e.RCDelta
		ySTR += e.STRDelta
		yEND += e.ENDDelta
		yVIT += e.VITDelta
		yREC += e.RECDelta
		yINT += e.INTDelta
	}

	return &DaySettlementSummary{
		YesterdayDate:        yesterdayStr,
		SettledDays:          settledDays,
		YesterdayXP:          yXP,
		YesterdayRC:          yRC,
		YesterdaySTR:         ySTR,
		YesterdayEND:         yEND,
		YesterdayVIT:         yVIT,
		YesterdayREC:         yREC,
		YesterdayINT:         yINT,
		YesterdayEvents:      yEvents,
		LeveledUpTo:          lastLevelUp,
		NewAchievements:      newAchievements,
		NewCompletedMissions: newMissions,
		Profile:              *profile,
		LevelProgress:        LevelFromTotalXP(profile.TotalXP),
		Archetype:            ComputeArchetypeForTargets(*profile, cfg.StrengthSessionsTarget),
		Bottleneck:           ComputeBottleneckForTargets(*profile, cfg.StrengthSessionsTarget, cfg.CardioSessionsTarget),
		ActiveMissions:       missions,
	}, nil
}

// GetOverview settles pending days, computes today's live preview, and returns the full RPG dashboard payload.
func (s *Service) GetOverview(ctx context.Context, userID string) (*OverviewResponse, error) {
	cfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(cfg.Timezone)
	localNow := time.Now().In(loc)

	summary, err := s.SettleUpToYesterday(ctx, userID, localNow)
	if err != nil {
		return nil, err
	}

	todayDate := localNow.Format("2006-01-02")
	dayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)

	todayData, err := s.repo.LoadDayData(ctx, userID, todayDate, cfg.Timezone, loc, dayStart, dayEnd, cfg.RemindersPausedUntil)
	if err != nil {
		return nil, err
	}
	todayEvents := EvaluateDay(todayData, TargetsInput{
		KcalTarget:             cfg.KcalTarget,
		ProteinGTarget:         cfg.ProteinGTarget,
		StepsTarget:            cfg.StepsTarget,
		StrengthSessionsTarget: cfg.StrengthSessionsTarget,
		CardioSessionsTarget:   cfg.CardioSessionsTarget,
	}, IsHybridBalancedForTargets(summary.Profile, cfg.StrengthSessionsTarget))

	preview := TodayPreview{
		Date:      todayDate,
		IsFlexDay: todayData.IsFlexDay,
		IsPaused:  todayData.IsPaused,
		Events:    todayEvents,
	}
	if todayData.IsOffDay() {
		preview.OffDay = &OffDayInfo{
			Label:        todayData.OffDayLabel,
			SkipMeals:    todayData.OffDaySkipMeals,
			SkipWorkouts: todayData.OffDaySkipWorkouts,
		}
	}
	if preview.Events == nil {
		preview.Events = []DayEvent{}
	}
	for _, ev := range todayEvents {
		preview.XPDelta += ev.XPDelta
		preview.RCDelta += ev.RCDelta
		preview.STRDelta += ev.STRDelta
		preview.ENDDelta += ev.ENDDelta
		preview.VITDelta += ev.VITDelta
		preview.RECDelta += ev.RECDelta
		preview.INTDelta += ev.INTDelta
	}

	achievements, _, err := s.evaluateAchievements(ctx, userID, cfg, loc, localNow, &summary.Profile)
	if err != nil {
		return nil, err
	}
	rewards, err := s.repo.ListRewards(ctx, userID)
	if err != nil {
		return nil, err
	}
	ledger, err := s.repo.ListRecentLedger(ctx, userID, 40)
	if err != nil {
		return nil, err
	}

	return &OverviewResponse{
		Profile:       summary.Profile,
		LevelProgress: summary.LevelProgress,
		Archetype:     summary.Archetype,
		Bottleneck:    summary.Bottleneck,
		Missions:      summary.ActiveMissions,
		Achievements:  achievements,
		Rewards:       rewards,
		Ledger:        ledger,
		TodayPreview:  preview,
		FlexDayToday:  todayData.IsFlexDay,
	}, nil
}

// RecalculateHistory resets derived RPG state (preserving custom rewards and flex days) and replays all historical days.
func (s *Service) RecalculateHistory(ctx context.Context, userID string) (*OverviewResponse, error) {
	if _, err := s.repo.EnsureProfile(ctx, userID); err != nil {
		return nil, err
	}
	redeemedRC, err := s.repo.ResetDailyHistoryForRecalculate(ctx, userID)
	if err != nil {
		return nil, err
	}

	cfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(cfg.Timezone)
	localNow := time.Now().In(loc)

	if _, err := s.SettleUpToYesterday(ctx, userID, localNow); err != nil {
		return nil, err
	}

	if redeemedRC > 0 {
		profile, err := s.repo.EnsureProfile(ctx, userID)
		if err != nil {
			return nil, err
		}
		profile.RCBalance -= redeemedRC
		if profile.RCBalance < 0 {
			profile.RCBalance = 0
		}
		if err := s.repo.SaveProfile(ctx, profile); err != nil {
			return nil, err
		}
	}

	return s.GetOverview(ctx, userID)
}

// ActivateFlexDayWithShield spends 1 shield to protect today as a Flex Day.
func (s *Service) ActivateFlexDayWithShield(ctx context.Context, userID string) (*OverviewResponse, error) {
	cfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(cfg.Timezone)
	todayStr := time.Now().In(loc).Format("2006-01-02")

	alreadyFlex, err := s.repo.HasFlexDay(ctx, userID, todayStr)
	if err != nil {
		return nil, err
	}
	if alreadyFlex {
		return nil, fmt.Errorf("avui ja tens un Dia Flexible activat")
	}

	profile, err := s.repo.EnsureProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if profile.Shields < 1 {
		return nil, fmt.Errorf("no tens cap Escut disponible")
	}

	profile.Shields--
	if err := s.repo.UpsertFlexDay(ctx, userID, todayStr, "shield", "Dia Flexible activat amb Escut"); err != nil {
		return nil, err
	}
	_, _, _ = s.repo.InsertLedgerEvent(ctx, userID, todayStr, "flex_shield:"+todayStr, DayEvent{
		Category:    "system",
		Title:       "Escut utilitzat: Dia Flexible",
		Description: "Avui no rebràs penalitzacions a Forma/Disciplina.",
	})
	if err := s.repo.SaveProfile(ctx, profile); err != nil {
		return nil, err
	}

	return s.GetOverview(ctx, userID)
}

func (s *Service) CreateReward(ctx context.Context, userID string, in RewardInput) (*Reward, error) {
	if strings.TrimSpace(in.Title) == "" {
		return nil, fmt.Errorf("el títol de la recompensa és obligatori")
	}
	if in.CostRC <= 0 {
		return nil, fmt.Errorf("el cost en Monedes RC ha de ser superior a 0")
	}
	return s.repo.CreateReward(ctx, userID, in)
}

func (s *Service) UpdateReward(ctx context.Context, userID string, rewardID int64, in RewardInput) (*Reward, error) {
	if strings.TrimSpace(in.Title) == "" {
		return nil, fmt.Errorf("el títol de la recompensa és obligatori")
	}
	if in.CostRC <= 0 {
		return nil, fmt.Errorf("el cost en Monedes RC ha de ser superior a 0")
	}
	return s.repo.UpdateReward(ctx, userID, rewardID, in)
}

func (s *Service) DeleteReward(ctx context.Context, userID string, rewardID int64) error {
	return s.repo.DeleteReward(ctx, userID, rewardID)
}

// RedeemReward spends RC balance to redeem a custom reward, optionally activating a Flex Day today.
func (s *Service) RedeemReward(ctx context.Context, userID string, rewardID int64) (*OverviewResponse, error) {
	rw, err := s.repo.GetReward(ctx, userID, rewardID)
	if err != nil {
		return nil, err
	}
	profile, err := s.repo.EnsureProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if profile.RCBalance < rw.CostRC {
		return nil, fmt.Errorf("et falten %d RC per bescanviar aquesta recompensa", rw.CostRC-profile.RCBalance)
	}

	cfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(cfg.Timezone)
	todayStr := time.Now().In(loc).Format("2006-01-02")

	profile.RCBalance -= rw.CostRC
	if err := s.repo.SaveProfile(ctx, profile); err != nil {
		return nil, err
	}
	if err := s.repo.MarkRewardRedeemed(ctx, userID, rw.ID); err != nil {
		return nil, err
	}

	desc := "Recompensa real bescanviada a la botiga."
	if rw.GrantsFlexDay {
		_ = s.repo.UpsertFlexDay(ctx, userID, todayStr, "reward", rw.Title)
		desc = "Recompensa bescanviada + Dia Flexible activat per avui."
	}

	eventKey := fmt.Sprintf("reward:redeem:%d:%d", rw.ID, time.Now().UnixNano())
	_, _, _ = s.repo.InsertLedgerEvent(ctx, userID, todayStr, eventKey, DayEvent{
		Category:    "reward",
		Title:       "Bescanviat: " + rw.Title,
		Description: desc,
		RCDelta:     -rw.CostRC,
	})

	return s.GetOverview(ctx, userID)
}

// GetLeaderboard returns Weekly League and Global RPG rankings for opted-in users.
func (s *Service) GetLeaderboard(ctx context.Context, userID string) (*LeaderboardResponse, error) {
	cfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(cfg.Timezone)
	localNow := time.Now().In(loc)

	if _, err := s.SettleUpToYesterday(ctx, userID, localNow); err != nil {
		return nil, err
	}

	weekStartStr, _, _, _, err := nutrition.WeekBounds(localNow.Format("2006-01-02"), loc)
	if err != nil {
		return nil, err
	}

	optIn, alias, err := s.repo.GetUserLeaderboardPrefs(ctx, userID)
	if err != nil {
		return nil, err
	}

	rawEntries, err := s.repo.ListOptedInLeaderboardRows(ctx, weekStartStr)
	if err != nil {
		return nil, err
	}

	enriched := make([]LeaderboardEntry, 0, len(rawEntries))
	for _, entry := range rawEntries {
		lp := LevelFromTotalXP(entry.TotalXP)
		arch := ComputeArchetype(Profile{
			STR: entry.STR,
			END: entry.END,
			VIT: entry.VIT,
			REC: entry.REC,
			INT: entry.INT,
		})
		entry.IsCurrentUser = entry.UserID == userID
		entry.Level = lp.Level
		entry.RankTitle = lp.Rank
		entry.Archetype = arch.Name
		enriched = append(enriched, entry)
	}

	weekly := make([]LeaderboardEntry, len(enriched))
	copy(weekly, enriched)
	sort.SliceStable(weekly, func(i, j int) bool {
		if weekly[i].WeeklyXP != weekly[j].WeeklyXP {
			return weekly[i].WeeklyXP > weekly[j].WeeklyXP
		}
		if weekly[i].TotalXP != weekly[j].TotalXP {
			return weekly[i].TotalXP > weekly[j].TotalXP
		}
		if weekly[i].TrackingStreak != weekly[j].TrackingStreak {
			return weekly[i].TrackingStreak > weekly[j].TrackingStreak
		}
		return weekly[i].DisplayName < weekly[j].DisplayName
	})
	for i := range weekly {
		weekly[i].Rank = i + 1
	}

	global := make([]LeaderboardEntry, len(enriched))
	copy(global, enriched)
	sort.SliceStable(global, func(i, j int) bool {
		if global[i].TotalXP != global[j].TotalXP {
			return global[i].TotalXP > global[j].TotalXP
		}
		if global[i].TrackingStreak != global[j].TrackingStreak {
			return global[i].TrackingStreak > global[j].TrackingStreak
		}
		if global[i].WeeklyXP != global[j].WeeklyXP {
			return global[i].WeeklyXP > global[j].WeeklyXP
		}
		return global[i].DisplayName < global[j].DisplayName
	})
	for i := range global {
		global[i].Rank = i + 1
	}

	return &LeaderboardResponse{
		OptedIn:   optIn,
		Alias:     alias,
		WeekStart: weekStartStr,
		Weekly:    weekly,
		Global:    global,
	}, nil
}

// UpdateLeaderboardPrefs persists opt-in & alias settings and returns the updated leaderboard.
func (s *Service) UpdateLeaderboardPrefs(ctx context.Context, userID string, in LeaderboardPreferencesInput) (*LeaderboardResponse, error) {
	if err := s.repo.UpdateUserLeaderboardPrefs(ctx, userID, in.OptIn, in.Alias); err != nil {
		return nil, err
	}
	return s.GetLeaderboard(ctx, userID)
}

func (s *Service) loadRPGContextDates(ctx context.Context, userID string) (*settings.UserSettings, *time.Location, string, string, time.Time, time.Time, error) {
	cfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, nil, "", "", time.Time{}, time.Time{}, err
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		loc = time.UTC
		cfg.Timezone = "UTC"
	}
	localNow := time.Now().In(loc)
	todayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	yestStart := todayStart.AddDate(0, 0, -1)
	return cfg, loc, todayStart.Format("2006-01-02"), yestStart.Format("2006-01-02"), yestStart, todayStart, nil
}

func (s *Service) ensureTodayRPGTurn(
	ctx context.Context,
	userID string,
	overview *OverviewResponse,
	cfg *settings.UserSettings,
	loc *time.Location,
	todayStr, yestStr string,
	yestStart, yestEnd time.Time,
	aiTimeout time.Duration,
) (*RPGCampaign, *RPGTurn, bool, error) {
	defaultName := s.repo.GetUserDisplayName(ctx, userID)
	campaign, err := s.repo.EnsureRPGCampaign(ctx, userID, defaultName)
	if err != nil {
		return nil, nil, false, err
	}

	todayTurn, err := s.repo.GetRPGTurnByDate(ctx, userID, todayStr)
	if err != nil {
		return nil, nil, false, err
	}
	if todayTurn != nil {
		return campaign, todayTurn, false, nil
	}

	yestData, loadErr := s.repo.LoadDayData(ctx, userID, yestStr, cfg.Timezone, loc, yestStart, yestEnd, cfg.RemindersPausedUntil)
	if loadErr != nil {
		return nil, nil, false, loadErr
	}
	targets := TargetsInput{
		KcalTarget:             cfg.KcalTarget,
		ProteinGTarget:         cfg.ProteinGTarget,
		StepsTarget:            cfg.StepsTarget,
		StrengthSessionsTarget: cfg.StrengthSessionsTarget,
		CardioSessionsTarget:   cfg.CardioSessionsTarget,
	}
	ap, breakdown, restHeal := ComputeDailyAP(yestData, targets)
	if restHeal > 0 && campaign.HP < campaign.MaxHP {
		campaign.HP += restHeal
		if campaign.HP > campaign.MaxHP {
			campaign.HP = campaign.MaxHP
		}
		_ = s.repo.SaveRPGCampaign(ctx, campaign)
	}

	recentForAI, _ := s.repo.ListRecentRPGTurns(ctx, userID, 4, true)
	generated := GenerateTurnWithAI(
		ctx, s.aiRouter, s.assetsDir, campaign, overview.Profile,
		recentForAI, yestData, ap, breakdown, todayStr, yestStr, aiTimeout,
	)
	todayTurn, err = s.repo.InsertRPGTurn(ctx, &generated)
	if err != nil {
		return nil, nil, false, err
	}
	return campaign, todayTurn, true, nil
}

// PrepareRPGTurnIfMissing pre-generates today's RPG turn during the nightly 04:00 job.
// If today's turn already exists, it returns (false, nil) with zero AI calls.
func (s *Service) PrepareRPGTurnIfMissing(ctx context.Context, userID string, localNow time.Time) (bool, error) {
	todayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, localNow.Location())
	yestStart := todayStart.AddDate(0, 0, -1)
	todayStr := todayStart.Format("2006-01-02")
	yestStr := yestStart.Format("2006-01-02")

	existing, err := s.repo.GetRPGTurnByDate(ctx, userID, todayStr)
	if err != nil {
		return false, err
	}
	if existing != nil {
		return false, nil
	}

	s.syncBeforeRPGTurn(ctx, userID, 45*time.Second)

	overview, err := s.GetOverview(ctx, userID)
	if err != nil {
		return false, err
	}
	cfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return false, err
	}
	loc, locErr := time.LoadLocation(cfg.Timezone)
	if locErr != nil {
		loc = localNow.Location()
		if loc == nil {
			loc = time.UTC
		}
		cfg.Timezone = loc.String()
	}

	_, _, created, err := s.ensureTodayRPGTurn(
		ctx, userID, overview, cfg, loc, todayStr, yestStr, yestStart, todayStart, 45*time.Second,
	)
	return created, err
}

// GetRPGState returns the user's current turn-based RPG campaign state, generating today's turn on demand if nightly prep didn't run.
func (s *Service) GetRPGState(ctx context.Context, userID string) (*RPGStateResponse, error) {
	cfg, loc, todayStr, yestStr, yestStart, yestEnd, err := s.loadRPGContextDates(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Only sync integrations when today's turn has not been generated yet (keeps normal loads instant).
	if existing, checkErr := s.repo.GetRPGTurnByDate(ctx, userID, todayStr); checkErr == nil && existing == nil {
		s.syncBeforeRPGTurn(ctx, userID, 15*time.Second)
	}

	overview, err := s.GetOverview(ctx, userID)
	if err != nil {
		return nil, err
	}

	campaign, todayTurn, _, err := s.ensureTodayRPGTurn(
		ctx, userID, overview, cfg, loc, todayStr, yestStr, yestStart, yestEnd, 18*time.Second,
	)
	if err != nil {
		return nil, err
	}

	EnrichTurnOptions(todayTurn, overview.Profile, campaign)
	chronicle, err := s.repo.ListRecentRPGTurns(ctx, userID, 15, true)
	if err != nil {
		return nil, err
	}

	return &RPGStateResponse{
		Campaign:  *campaign,
		Profile:   overview.Profile,
		Level:     LevelFromTotalXP(overview.Profile.TotalXP),
		TodayTurn: *todayTurn,
		Chapters:  BuildChaptersStatus(campaign.ChapterNumber),
		Chronicle: chronicle,
	}, nil
}

// PlayRPGTurn resolves the user's single daily action deterministically and advances the campaign.
func (s *Service) PlayRPGTurn(ctx context.Context, userID, optionID string) (*RPGStateResponse, error) {
	overview, err := s.GetOverview(ctx, userID)
	if err != nil {
		return nil, err
	}
	_, _, todayStr, _, _, _, err := s.loadRPGContextDates(ctx, userID)
	if err != nil {
		return nil, err
	}

	defaultName := s.repo.GetUserDisplayName(ctx, userID)
	campaign, err := s.repo.EnsureRPGCampaign(ctx, userID, defaultName)
	if err != nil {
		return nil, err
	}
	todayTurn, err := s.repo.GetRPGTurnByDate(ctx, userID, todayStr)
	if err != nil {
		return nil, err
	}
	if todayTurn == nil {
		return nil, ErrRPGTurnNotFound
	}

	if err := ResolveTurnAction(campaign, overview.Profile, todayTurn, optionID, nil); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateRPGTurnResolution(ctx, todayTurn); err != nil {
		return nil, err
	}
	if err := s.repo.SaveRPGCampaign(ctx, campaign); err != nil {
		return nil, err
	}

	return s.GetRPGState(ctx, userID)
}

// UpdateRPGHero updates the player's hero name and title.
func (s *Service) UpdateRPGHero(ctx context.Context, userID string, in RPGHeroUpdateInput) (*RPGCampaign, error) {
	name := strings.TrimSpace(in.HeroName)
	if name == "" {
		return nil, ErrRPGInvalidHeroName
	}
	if len([]rune(name)) > 40 {
		name = string([]rune(name)[:40])
	}
	title := strings.TrimSpace(in.HeroTitle)
	if title == "" {
		title = RPGDefaultHeroTitle
	}
	if len([]rune(title)) > 50 {
		title = string([]rune(title)[:50])
	}

	defaultName := s.repo.GetUserDisplayName(ctx, userID)
	campaign, err := s.repo.EnsureRPGCampaign(ctx, userID, defaultName)
	if err != nil {
		return nil, err
	}
	campaign.HeroName = name
	campaign.HeroTitle = title
	if err := s.repo.SaveRPGCampaign(ctx, campaign); err != nil {
		return nil, err
	}
	return campaign, nil
}
