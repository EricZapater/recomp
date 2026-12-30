package gamification

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"

	"recomp/backend/internal/workouts"
)

var ErrRewardNotFound = errors.New("recompensa no trobada")

// Repository handles PostgreSQL persistence and historical activity queries for gamification.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a gamification Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) EnsureProfile(ctx context.Context, userID string) (*Profile, error) {
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO gamification_profiles (user_id)
		VALUES ($1::uuid)
		ON CONFLICT (user_id) DO NOTHING`,
		userID,
	); err != nil {
		return nil, err
	}

	var p Profile
	var lastSettled sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT user_id::text, total_xp, level, rc_balance, shields,
		       str_score, end_score, vit_score, rec_score, int_score,
		       tracking_streak, best_tracking_streak,
		       TO_CHAR(last_settled_date, 'YYYY-MM-DD'), updated_at
		FROM gamification_profiles
		WHERE user_id = $1::uuid`,
		userID,
	).Scan(
		&p.UserID, &p.TotalXP, &p.Level, &p.RCBalance, &p.Shields,
		&p.STR, &p.END, &p.VIT, &p.REC, &p.INT,
		&p.TrackingStreak, &p.BestTrackingStreak,
		&lastSettled, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if lastSettled.Valid && lastSettled.String != "" {
		s := lastSettled.String
		p.LastSettledDate = &s
	}
	return &p, nil
}

func (r *Repository) SaveProfile(ctx context.Context, p *Profile) error {
	var lastSettled any
	if p.LastSettledDate != nil && strings.TrimSpace(*p.LastSettledDate) != "" {
		lastSettled = strings.TrimSpace(*p.LastSettledDate)
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE gamification_profiles
		SET total_xp = $2,
		    level = $3,
		    rc_balance = $4,
		    shields = $5,
		    str_score = $6,
		    end_score = $7,
		    vit_score = $8,
		    rec_score = $9,
		    int_score = $10,
		    tracking_streak = $11,
		    best_tracking_streak = $12,
		    last_settled_date = $13::date,
		    updated_at = NOW()
		WHERE user_id = $1::uuid`,
		p.UserID, p.TotalXP, p.Level, p.RCBalance, p.Shields,
		p.STR, p.END, p.VIT, p.REC, p.INT,
		p.TrackingStreak, p.BestTrackingStreak, lastSettled,
	)
	return err
}

func (r *Repository) EnsureDefaultRewards(ctx context.Context, userID string) error {
	var count int
	if err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM gamification_rewards WHERE user_id = $1::uuid`,
		userID,
	).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	defaults := []RewardInput{
		{
			Title:         "Sopar lliure / pizza sense culpa",
			Description:   "Bescanvia-ho per gaudir d'un àpat fora de dieta i protegir el dia amb un Dia Flexible.",
			CostRC:        150,
			GrantsFlexDay: true,
			Icon:          "utensils",
		},
		{
			Title:         "Tarda lliure d'oci sense remordiments",
			Description:   "Temps lliure merescut per desconnectar completament.",
			CostRC:        100,
			GrantsFlexDay: false,
			Icon:          "sparkles",
		},
		{
			Title:         "Sessió de fisio o massatge esportiu",
			Description:   "Inversió directa en recuperació muscular.",
			CostRC:        300,
			GrantsFlexDay: false,
			Icon:          "heart",
		},
		{
			Title:         "Capritx esportiu (roba o material)",
			Description:   "Renova equipament de gimnàs, trail o gadgets esportius.",
			CostRC:        500,
			GrantsFlexDay: false,
			Icon:          "gift",
		},
	}

	for _, d := range defaults {
		if _, err := r.CreateReward(ctx, userID, d); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) InsertLedgerEvent(ctx context.Context, userID, eventDate, eventKey string, ev DayEvent) (bool, *LedgerEntry, error) {
	var entry LedgerEntry
	var desc sql.NullString
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO gamification_ledger (
			user_id, event_date, event_key, category, title, description,
			xp_delta, rc_delta, str_delta, end_delta, vit_delta, rec_delta, int_delta
		)
		VALUES ($1::uuid, $2::date, $3, $4, $5, NULLIF($6, ''), $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (user_id, event_key) DO NOTHING
		RETURNING id, user_id::text, TO_CHAR(event_date, 'YYYY-MM-DD'), event_key,
		          category, title, COALESCE(description, ''),
		          xp_delta, rc_delta, str_delta, end_delta, vit_delta, rec_delta, int_delta, created_at`,
		userID, eventDate, eventKey, ev.Category, ev.Title, ev.Description,
		ev.XPDelta, ev.RCDelta, ev.STRDelta, ev.ENDDelta, ev.VITDelta, ev.RECDelta, ev.INTDelta,
	).Scan(
		&entry.ID, &entry.UserID, &entry.EventDate, &entry.EventKey,
		&entry.Category, &entry.Title, &desc,
		&entry.XPDelta, &entry.RCDelta, &entry.STRDelta, &entry.ENDDelta, &entry.VITDelta, &entry.RECDelta, &entry.INTDelta,
		&entry.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	if desc.Valid {
		entry.Description = desc.String
	}
	return true, &entry, nil
}

func (r *Repository) ListRecentLedger(ctx context.Context, userID string, limit int) ([]LedgerEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id::text, TO_CHAR(event_date, 'YYYY-MM-DD'), event_key,
		       category, title, COALESCE(description, ''),
		       xp_delta, rc_delta, str_delta, end_delta, vit_delta, rec_delta, int_delta, created_at
		FROM gamification_ledger
		WHERE user_id = $1::uuid
		ORDER BY event_date DESC, id DESC
		LIMIT $2`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]LedgerEntry, 0)
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(
			&e.ID, &e.UserID, &e.EventDate, &e.EventKey,
			&e.Category, &e.Title, &e.Description,
			&e.XPDelta, &e.RCDelta, &e.STRDelta, &e.ENDDelta, &e.VITDelta, &e.RECDelta, &e.INTDelta,
			&e.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

func (r *Repository) ListLedgerByDate(ctx context.Context, userID, dateStr string) ([]LedgerEntry, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id::text, TO_CHAR(event_date, 'YYYY-MM-DD'), event_key,
		       category, title, COALESCE(description, ''),
		       xp_delta, rc_delta, str_delta, end_delta, vit_delta, rec_delta, int_delta, created_at
		FROM gamification_ledger
		WHERE user_id = $1::uuid AND event_date = $2::date
		ORDER BY id ASC`,
		userID, dateStr,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]LedgerEntry, 0)
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(
			&e.ID, &e.UserID, &e.EventDate, &e.EventKey,
			&e.Category, &e.Title, &e.Description,
			&e.XPDelta, &e.RCDelta, &e.STRDelta, &e.ENDDelta, &e.VITDelta, &e.RECDelta, &e.INTDelta,
			&e.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

func (r *Repository) HasFlexDay(ctx context.Context, userID, dateStr string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM gamification_flex_days
			WHERE user_id = $1::uuid AND flex_date = $2::date
		)`,
		userID, dateStr,
	).Scan(&exists)
	return exists, err
}

func (r *Repository) UpsertFlexDay(ctx context.Context, userID, dateStr, source, note string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO gamification_flex_days (user_id, flex_date, source, note)
		VALUES ($1::uuid, $2::date, $3, NULLIF($4, ''))
		ON CONFLICT (user_id, flex_date) DO UPDATE SET
			source = EXCLUDED.source,
			note = COALESCE(EXCLUDED.note, gamification_flex_days.note)`,
		userID, dateStr, source, note,
	)
	return err
}

func (r *Repository) ListUnlockedAchievements(ctx context.Context, userID string) (map[string]time.Time, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT code, unlocked_at
		FROM gamification_achievements
		WHERE user_id = $1::uuid`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[string]time.Time)
	for rows.Next() {
		var code string
		var unlockedAt time.Time
		if err := rows.Scan(&code, &unlockedAt); err != nil {
			return nil, err
		}
		res[code] = unlockedAt
	}
	return res, rows.Err()
}

func (r *Repository) UnlockAchievement(ctx context.Context, userID, code string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO gamification_achievements (user_id, code)
		VALUES ($1::uuid, $2)
		ON CONFLICT (user_id, code) DO NOTHING`,
		userID, code,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Repository) ListRewards(ctx context.Context, userID string) ([]Reward, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id::text, title, COALESCE(description, ''), cost_rc,
		       grants_flex_day, icon, is_active, times_redeemed, last_redeemed_at, created_at
		FROM gamification_rewards
		WHERE user_id = $1::uuid AND is_active = TRUE
		ORDER BY cost_rc ASC, id ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	rewards := make([]Reward, 0)
	for rows.Next() {
		var rw Reward
		var lastRed sql.NullTime
		if err := rows.Scan(
			&rw.ID, &rw.UserID, &rw.Title, &rw.Description, &rw.CostRC,
			&rw.GrantsFlexDay, &rw.Icon, &rw.IsActive, &rw.TimesRedeemed, &lastRed, &rw.CreatedAt,
		); err != nil {
			return nil, err
		}
		if lastRed.Valid {
			t := lastRed.Time
			rw.LastRedeemed = &t
		}
		rewards = append(rewards, rw)
	}
	return rewards, rows.Err()
}

func (r *Repository) GetReward(ctx context.Context, userID string, rewardID int64) (*Reward, error) {
	var rw Reward
	var lastRed sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id::text, title, COALESCE(description, ''), cost_rc,
		       grants_flex_day, icon, is_active, times_redeemed, last_redeemed_at, created_at
		FROM gamification_rewards
		WHERE user_id = $1::uuid AND id = $2 AND is_active = TRUE`,
		userID, rewardID,
	).Scan(
		&rw.ID, &rw.UserID, &rw.Title, &rw.Description, &rw.CostRC,
		&rw.GrantsFlexDay, &rw.Icon, &rw.IsActive, &rw.TimesRedeemed, &lastRed, &rw.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRewardNotFound
	}
	if err != nil {
		return nil, err
	}
	if lastRed.Valid {
		t := lastRed.Time
		rw.LastRedeemed = &t
	}
	return &rw, nil
}

func (r *Repository) CreateReward(ctx context.Context, userID string, in RewardInput) (*Reward, error) {
	icon := strings.TrimSpace(in.Icon)
	if icon == "" {
		icon = "gift"
	}
	var rw Reward
	var lastRed sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO gamification_rewards (user_id, title, description, cost_rc, grants_flex_day, icon)
		VALUES ($1::uuid, $2, NULLIF($3, ''), $4, $5, $6)
		RETURNING id, user_id::text, title, COALESCE(description, ''), cost_rc,
		          grants_flex_day, icon, is_active, times_redeemed, last_redeemed_at, created_at`,
		userID, strings.TrimSpace(in.Title), strings.TrimSpace(in.Description), in.CostRC, in.GrantsFlexDay, icon,
	).Scan(
		&rw.ID, &rw.UserID, &rw.Title, &rw.Description, &rw.CostRC,
		&rw.GrantsFlexDay, &rw.Icon, &rw.IsActive, &rw.TimesRedeemed, &lastRed, &rw.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if lastRed.Valid {
		t := lastRed.Time
		rw.LastRedeemed = &t
	}
	return &rw, nil
}

func (r *Repository) UpdateReward(ctx context.Context, userID string, rewardID int64, in RewardInput) (*Reward, error) {
	icon := strings.TrimSpace(in.Icon)
	if icon == "" {
		icon = "gift"
	}
	var rw Reward
	var lastRed sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		UPDATE gamification_rewards
		SET title = $3,
		    description = NULLIF($4, ''),
		    cost_rc = $5,
		    grants_flex_day = $6,
		    icon = $7
		WHERE user_id = $1::uuid AND id = $2 AND is_active = TRUE
		RETURNING id, user_id::text, title, COALESCE(description, ''), cost_rc,
		          grants_flex_day, icon, is_active, times_redeemed, last_redeemed_at, created_at`,
		userID, rewardID, strings.TrimSpace(in.Title), strings.TrimSpace(in.Description), in.CostRC, in.GrantsFlexDay, icon,
	).Scan(
		&rw.ID, &rw.UserID, &rw.Title, &rw.Description, &rw.CostRC,
		&rw.GrantsFlexDay, &rw.Icon, &rw.IsActive, &rw.TimesRedeemed, &lastRed, &rw.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRewardNotFound
	}
	if err != nil {
		return nil, err
	}
	if lastRed.Valid {
		t := lastRed.Time
		rw.LastRedeemed = &t
	}
	return &rw, nil
}

func (r *Repository) DeleteReward(ctx context.Context, userID string, rewardID int64) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE gamification_rewards
		SET is_active = FALSE
		WHERE user_id = $1::uuid AND id = $2 AND is_active = TRUE`,
		userID, rewardID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrRewardNotFound
	}
	return nil
}

func (r *Repository) MarkRewardRedeemed(ctx context.Context, userID string, rewardID int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE gamification_rewards
		SET times_redeemed = times_redeemed + 1,
		    last_redeemed_at = NOW()
		WHERE user_id = $1::uuid AND id = $2`,
		userID, rewardID,
	)
	return err
}

func (r *Repository) ListWeeklyMissions(ctx context.Context, userID, weekStart string) ([]WeeklyMission, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id::text, TO_CHAR(week_start, 'YYYY-MM-DD'), code, category,
		       title, description, target_value, current_value, reward_xp, reward_rc,
		       stat_bonus, completed_at
		FROM gamification_weekly_missions
		WHERE user_id = $1::uuid AND week_start = $2::date
		ORDER BY id ASC`,
		userID, weekStart,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	missions := make([]WeeklyMission, 0)
	for rows.Next() {
		var m WeeklyMission
		var compAt sql.NullTime
		if err := rows.Scan(
			&m.ID, &m.UserID, &m.WeekStart, &m.Code, &m.Category,
			&m.Title, &m.Description, &m.TargetValue, &m.CurrentValue,
			&m.RewardXP, &m.RewardRC, &m.StatBonus, &compAt,
		); err != nil {
			return nil, err
		}
		if compAt.Valid {
			t := compAt.Time
			m.CompletedAt = &t
		}
		missions = append(missions, m)
	}
	return missions, rows.Err()
}

func (r *Repository) InsertWeeklyMission(ctx context.Context, userID, weekStart string, tpl MissionTemplate) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO gamification_weekly_missions (
			user_id, week_start, code, category, title, description,
			target_value, reward_xp, reward_rc, stat_bonus
		)
		VALUES ($1::uuid, $2::date, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (user_id, week_start, code) DO NOTHING`,
		userID, weekStart, tpl.Code, tpl.Category, tpl.Title, tpl.Description,
		tpl.TargetValue, tpl.RewardXP, tpl.RewardRC, tpl.StatBonus,
	)
	return err
}

func (r *Repository) UpdateWeeklyMissionProgress(ctx context.Context, missionID int64, currentVal int, markCompleted bool) error {
	if markCompleted {
		_, err := r.db.ExecContext(ctx, `
			UPDATE gamification_weekly_missions
			SET current_value = $2,
			    completed_at = COALESCE(completed_at, NOW())
			WHERE id = $1`,
			missionID, currentVal,
		)
		return err
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE gamification_weekly_missions
		SET current_value = $2
		WHERE id = $1`,
		missionID, currentVal,
	)
	return err
}

func (r *Repository) EarliestActivityDate(ctx context.Context, userID, tz string) (*string, error) {
	var minDate sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT TO_CHAR(MIN(d), 'YYYY-MM-DD')
		FROM (
			SELECT MIN(DATE(eaten_at AT TIME ZONE $2)) AS d FROM meals WHERE user_id = $1::uuid
			UNION ALL
			SELECT MIN(DATE(started_at AT TIME ZONE $2)) AS d FROM workouts WHERE user_id = $1::uuid
			UNION ALL
			SELECT MIN(activity_date) AS d FROM daily_activity WHERE user_id = $1::uuid
			UNION ALL
			SELECT MIN(recorded_at) AS d FROM body_metrics WHERE user_id = $1::uuid
		) sub
		WHERE d IS NOT NULL`,
		userID, tz,
	).Scan(&minDate)
	if err != nil {
		return nil, err
	}
	if !minDate.Valid || strings.TrimSpace(minDate.String) == "" {
		return nil, nil
	}
	s := minDate.String
	return &s, nil
}

func (r *Repository) LoadDayData(ctx context.Context, userID, dateStr, tz string, loc *time.Location, dayStart, dayEnd time.Time, pausedUntil *string) (DayData, error) {
	weekday := strings.ToLower(dayStart.In(loc).Weekday().String())
	d := DayData{
		Date:     dateStr,
		Weekday:  weekday,
		IsPaused: pausedUntil != nil && strings.TrimSpace(*pausedUntil) != "" && dateStr <= strings.TrimSpace(*pausedUntil),
	}

	// 1. Flex day
	flex, err := r.HasFlexDay(ctx, userID, dateStr)
	if err != nil {
		return d, err
	}
	d.IsFlexDay = flex

	// 1b. Off day ("dia lliure / sense report")
	var offLabel sql.NullString
	var skipMeals, skipWorkouts bool
	err = r.db.QueryRowContext(ctx, `
		SELECT COALESCE(label, ''), skip_meals, skip_workouts
		FROM user_off_days
		WHERE user_id = $1::uuid AND off_date = $2::date`,
		userID, dateStr,
	).Scan(&offLabel, &skipMeals, &skipWorkouts)
	if err == nil {
		d.OffDaySkipMeals = skipMeals
		d.OffDaySkipWorkouts = skipWorkouts
		if offLabel.Valid {
			d.OffDayLabel = offLabel.String
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return d, err
	}

	// 2. Meals
	if err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)::int, COALESCE(SUM(kcal), 0)::int, COALESCE(SUM(protein_g), 0)::float8
		FROM meals
		WHERE user_id = $1::uuid AND eaten_at >= $2 AND eaten_at < $3`,
		userID, dayStart.UTC(), dayEnd.UTC(),
	).Scan(&d.MealsCount, &d.ConsumedKcal, &d.ConsumedProteinG); err != nil {
		return d, err
	}

	// 3. Workouts (strength vs cardio + volume PR check, filtered by configured sync sources)
	sources := workouts.LoadUserSyncSources(ctx, r.db, userID)
	strengthFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Strength)
	cardioFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Cardio)
	var maxVol sql.NullFloat64
	if err := r.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN `+workouts.SQLIsStrengthCondition+` AND `+strengthFilter+` THEN 1 ELSE 0 END), 0)::int,
			COALESCE(SUM(CASE WHEN NOT `+workouts.SQLIsStrengthCondition+` AND `+cardioFilter+` THEN 1 ELSE 0 END), 0)::int,
			MAX(CASE WHEN `+workouts.SQLIsStrengthCondition+` AND `+strengthFilter+` THEN total_volume_kg ELSE NULL END)::float8
		FROM workouts
		WHERE user_id = $1::uuid AND started_at >= $2 AND started_at < $3`,
		userID, dayStart.UTC(), dayEnd.UTC(),
	).Scan(&d.StrengthWorkouts, &d.CardioWorkouts, &maxVol); err != nil {
		return d, err
	}
	if maxVol.Valid {
		d.MaxSessionVolumeKG = maxVol.Float64
		var priorVol sql.NullFloat64
		if err := r.db.QueryRowContext(ctx, `
			SELECT MAX(total_volume_kg)::float8
			FROM workouts
			WHERE user_id = $1::uuid AND started_at < $2
			  AND `+workouts.SQLIsStrengthCondition+` AND `+strengthFilter,
			userID, dayStart.UTC(),
		).Scan(&priorVol); err == nil && priorVol.Valid {
			d.PriorMaxVolumeKG = priorVol.Float64
		}
	}

	// 4. Planned session for weekday
	var plannedType sql.NullString
	err = r.db.QueryRowContext(ctx, `
		SELECT session_type
		FROM workout_plans
		WHERE user_id = $1::uuid AND day_of_week = $2 AND is_active = TRUE`,
		userID, weekday,
	).Scan(&plannedType)
	if err == nil && plannedType.Valid {
		d.PlannedSessionType = plannedType.String
	} else if !errors.Is(err, sql.ErrNoRows) && err != nil {
		return d, err
	}

	// 5. Garmin daily activity
	var sleep sql.NullInt64
	err = r.db.QueryRowContext(ctx, `
		SELECT steps, sleep_minutes
		FROM daily_activity
		WHERE user_id = $1::uuid AND activity_date = $2::date`,
		userID, dateStr,
	).Scan(&d.Steps, &sleep)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return d, err
	}
	if sleep.Valid {
		v := int(sleep.Int64)
		d.SleepMinutes = &v
	}

	// 6. Body metrics (weigh-in & visual check)
	var hasWeight, hasVisual bool
	err = r.db.QueryRowContext(ctx, `
		SELECT (weight_kg IS NOT NULL),
		       (front_photo_key IS NOT NULL OR side_photo_key IS NOT NULL OR waist_cm IS NOT NULL)
		FROM body_metrics
		WHERE user_id = $1::uuid AND recorded_at = $2::date`,
		userID, dateStr,
	).Scan(&hasWeight, &hasVisual)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return d, err
	}
	d.HasWeighIn = hasWeight
	d.HasVisualLog = hasVisual

	// 7. Coach chat interaction on that day
	if err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM chat_messages
			WHERE user_id = $1::uuid AND role = 'user'
			  AND DATE(created_at AT TIME ZONE $2) = $3::date
		)`,
		userID, tz, dateStr,
	).Scan(&d.HasCoachChat); err != nil {
		return d, err
	}

	return d, nil
}

func (r *Repository) LoadWeeklyProgressCounts(
	ctx context.Context,
	userID, tz string,
	weekStartStr, weekEndStr string,
	weekStart, weekEnd time.Time,
	proteinTarget, stepsTarget int,
) (WeeklyProgressCounts, error) {
	var counts WeeklyProgressCounts
	protMin := float64(proteinTarget) * 0.90

	// Meal days, protein days, kcal days
	rows, err := r.db.QueryContext(ctx, `
		SELECT DATE(eaten_at AT TIME ZONE $2) AS local_day,
		       SUM(protein_g)::float8 AS day_prot
		FROM meals
		WHERE user_id = $1::uuid AND eaten_at >= $3 AND eaten_at < $4
		GROUP BY local_day`,
		userID, tz, weekStart.UTC(), weekEnd.UTC(),
	)
	if err != nil {
		return counts, err
	}
	defer rows.Close()
	for rows.Next() {
		var d time.Time
		var dayProt float64
		if err := rows.Scan(&d, &dayProt); err != nil {
			return counts, err
		}
		counts.LoggedMealDays++
		if dayProt >= protMin {
			counts.ProteinDays++
		}
	}
	if err := rows.Err(); err != nil {
		return counts, err
	}

	// Strength & cardio sessions this week (filtered by configured sync sources)
	sources := workouts.LoadUserSyncSources(ctx, r.db, userID)
	strengthFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Strength)
	cardioFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Cardio)
	if err := r.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN `+workouts.SQLIsStrengthCondition+` AND `+strengthFilter+` THEN 1 ELSE 0 END), 0)::int,
			COALESCE(SUM(CASE WHEN NOT `+workouts.SQLIsStrengthCondition+` AND `+cardioFilter+` THEN 1 ELSE 0 END), 0)::int
		FROM workouts
		WHERE user_id = $1::uuid
		  AND started_at >= $2 AND started_at < $3`,
		userID, weekStart.UTC(), weekEnd.UTC(),
	).Scan(&counts.StrengthSessions, &counts.CardioSessions); err != nil {
		return counts, err
	}

	// Steps days meeting target
	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE WHEN steps >= $4 THEN 1 ELSE 0 END), 0)::int,
		       COALESCE(SUM(CASE WHEN sleep_minutes >= 420 THEN 1 ELSE 0 END), 0)::int
		FROM daily_activity
		WHERE user_id = $1::uuid AND activity_date BETWEEN $2::date AND $3::date`,
		userID, weekStartStr, weekEndStr, stepsTarget,
	).Scan(&counts.StepsDays, &counts.SleepDays); err != nil {
		return counts, err
	}

	return counts, nil
}

func (r *Repository) LoadAchievementStats(
	ctx context.Context,
	userID, tz string,
	weekStart, weekEnd time.Time,
	proteinTarget, strengthGoal, cardioGoal int,
	initialWeight *float64,
) (AchievementStats, error) {
	stats := AchievementStats{
		StrengthGoal: strengthGoal,
		CardioGoal:   cardioGoal,
	}

	_ = r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)::int FROM meals WHERE user_id = $1::uuid`,
		userID,
	).Scan(&stats.TotalMealsLogged)

	sources := workouts.LoadUserSyncSources(ctx, r.db, userID)
	strengthFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Strength)
	cardioFilter := workouts.BuildWorkoutSourceSQLFilter(sources.Cardio)
	_ = r.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN `+workouts.SQLIsStrengthCondition+` AND `+strengthFilter+` THEN 1 ELSE 0 END), 0)::int,
			COALESCE(SUM(CASE WHEN NOT `+workouts.SQLIsStrengthCondition+` AND `+cardioFilter+` THEN 1 ELSE 0 END), 0)::int
		FROM workouts
		WHERE user_id = $1::uuid
		  AND started_at >= $2 AND started_at < $3`,
		userID, weekStart.UTC(), weekEnd.UTC(),
	).Scan(&stats.StrengthThisWeek, &stats.CardioThisWeek)

	_ = r.db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(steps), 0)::int
		FROM daily_activity
		WHERE user_id = $1::uuid`,
		userID,
	).Scan(&stats.MaxStepsInADay)

	protMin := float64(proteinTarget) * 0.90
	_ = r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)::int
		FROM (
			SELECT DATE(eaten_at AT TIME ZONE $2) AS d, SUM(protein_g)::float8 AS p
			FROM meals
			WHERE user_id = $1::uuid
			GROUP BY d
			HAVING SUM(protein_g) >= $3
		) sub`,
		userID, tz, protMin,
	).Scan(&stats.ProteinTargetDays)

	var maxVol sql.NullFloat64
	if err := r.db.QueryRowContext(ctx, `
		SELECT MAX(total_volume_kg)::float8
		FROM workouts
		WHERE user_id = $1::uuid`,
		userID,
	).Scan(&maxVol); err == nil && maxVol.Valid {
		stats.MaxSessionVolumeKG = maxVol.Float64
	}

	// Best consecutive nights >= 7h (420m)
	sRows, err := r.db.QueryContext(ctx, `
		SELECT activity_date, COALESCE(sleep_minutes, 0)
		FROM daily_activity
		WHERE user_id = $1::uuid AND sleep_minutes IS NOT NULL
		ORDER BY activity_date ASC`,
		userID,
	)
	if err == nil {
		defer sRows.Close()
		curStreak := 0
		var prevDate time.Time
		for sRows.Next() {
			var dt time.Time
			var sm int
			if sRows.Scan(&dt, &sm) == nil {
				if sm >= 420 {
					if !prevDate.IsZero() && dt.Sub(prevDate).Hours() <= 26 {
						curStreak++
					} else {
						curStreak = 1
					}
					if curStreak > stats.GoodSleepStreak {
						stats.GoodSleepStreak = curStreak
					}
					prevDate = dt
				} else {
					curStreak = 0
					prevDate = time.Time{}
				}
			}
		}
	}

	// Weight lost vs initial_weight_kg (or earliest recorded weight)
	var baseWeight float64
	if initialWeight != nil && *initialWeight > 0 {
		baseWeight = *initialWeight
	} else {
		var firstW sql.NullFloat64
		if err := r.db.QueryRowContext(ctx, `
			SELECT weight_kg::float8
			FROM body_metrics
			WHERE user_id = $1::uuid AND weight_kg IS NOT NULL
			ORDER BY recorded_at ASC
			LIMIT 1`,
			userID,
		).Scan(&firstW); err == nil && firstW.Valid {
			baseWeight = firstW.Float64
		}
	}
	if baseWeight > 0 {
		var minW sql.NullFloat64
		if err := r.db.QueryRowContext(ctx, `
			SELECT MIN(weight_kg)::float8
			FROM body_metrics
			WHERE user_id = $1::uuid AND weight_kg IS NOT NULL`,
			userID,
		).Scan(&minW); err == nil && minW.Valid && baseWeight > minW.Float64 {
			stats.WeightLostKG = math.Round((baseWeight-minW.Float64)*10) / 10
		}
	}

	return stats, nil
}

func (r *Repository) ResetDailyHistoryForRecalculate(ctx context.Context, userID string) (int, error) {
	var redeemedRC int
	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(-rc_delta), 0)::int
		FROM gamification_ledger
		WHERE user_id = $1::uuid AND event_key LIKE 'reward:redeem:%'`,
		userID,
	).Scan(&redeemedRC); err != nil {
		return 0, err
	}

	if _, err := r.db.ExecContext(ctx, `
		UPDATE gamification_profiles
		SET total_xp = 0,
		    level = 1,
		    rc_balance = 0,
		    shields = 0,
		    str_score = 50,
		    end_score = 50,
		    vit_score = 50,
		    rec_score = 50,
		    int_score = 50,
		    tracking_streak = 0,
		    best_tracking_streak = 0,
		    last_settled_date = NULL,
		    updated_at = NOW()
		WHERE user_id = $1::uuid`,
		userID,
	); err != nil {
		return 0, err
	}

	if _, err := r.db.ExecContext(ctx, `
		DELETE FROM gamification_ledger
		WHERE user_id = $1::uuid AND event_key NOT LIKE 'reward:redeem:%'`,
		userID,
	); err != nil {
		return 0, err
	}

	if _, err := r.db.ExecContext(ctx, `
		DELETE FROM gamification_achievements WHERE user_id = $1::uuid`,
		userID,
	); err != nil {
		return 0, err
	}

	if _, err := r.db.ExecContext(ctx, `
		DELETE FROM gamification_weekly_missions WHERE user_id = $1::uuid`,
		userID,
	); err != nil {
		return 0, err
	}

	return redeemedRC, nil
}

func (r *Repository) GetUserLeaderboardPrefs(ctx context.Context, userID string) (bool, string, error) {
	var optIn bool
	var alias sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT leaderboard_opt_in, COALESCE(leaderboard_alias, '')
		FROM user_settings
		WHERE user_id = $1::uuid`,
		userID,
	).Scan(&optIn, &alias)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return optIn, alias.String, nil
}

func (r *Repository) UpdateUserLeaderboardPrefs(ctx context.Context, userID string, optIn bool, alias string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_settings (user_id, leaderboard_opt_in, leaderboard_alias, updated_at)
		VALUES ($1::uuid, $2, NULLIF(LEFT(TRIM($3), 60), ''), NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			leaderboard_opt_in = EXCLUDED.leaderboard_opt_in,
			leaderboard_alias = EXCLUDED.leaderboard_alias,
			updated_at = NOW()`,
		userID, optIn, alias,
	)
	return err
}

func (r *Repository) ListOptedInLeaderboardRows(ctx context.Context, weekStartStr string) ([]LeaderboardEntry, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT u.id::text,
		       COALESCE(NULLIF(TRIM(us.leaderboard_alias), ''), u.name) AS display_name,
		       COALESCE(gp.total_xp, 0)::int,
		       COALESCE(gp.level, 1)::int,
		       COALESCE(gp.tracking_streak, 0)::int,
		       COALESCE(gp.str_score, 50)::int,
		       COALESCE(gp.end_score, 50)::int,
		       COALESCE(gp.vit_score, 50)::int,
		       COALESCE(gp.rec_score, 50)::int,
		       COALESCE(gp.int_score, 50)::int,
		       COALESCE(w.weekly_xp, 0)::int
		FROM users u
		JOIN user_settings us ON us.user_id = u.id
		LEFT JOIN gamification_profiles gp ON gp.user_id = u.id
		LEFT JOIN (
			SELECT user_id, COALESCE(SUM(xp_delta), 0)::int AS weekly_xp
			FROM gamification_ledger
			WHERE event_date >= $1::date AND xp_delta > 0
			GROUP BY user_id
		) w ON w.user_id = u.id
		WHERE u.is_active = TRUE AND us.leaderboard_opt_in = TRUE`,
		weekStartStr,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]LeaderboardEntry, 0)
	for rows.Next() {
		var e LeaderboardEntry
		if err := rows.Scan(
			&e.UserID, &e.DisplayName, &e.TotalXP, &e.Level, &e.TrackingStreak,
			&e.STR, &e.END, &e.VIT, &e.REC, &e.INT, &e.WeeklyXP,
		); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}
