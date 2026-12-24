package gamification

import "time"

const (
	MaxShields       = 2
	StreakPerShield  = 6
	MaxBackfillDays  = 120
	LevelUpRCBonus   = 30
	StatDefaultScore = 50
)

// Profile mirrors gamification_profiles.
type Profile struct {
	UserID             string    `json:"user_id"`
	TotalXP            int       `json:"total_xp"`
	Level              int       `json:"level"`
	RCBalance          int       `json:"rc_balance"`
	Shields            int       `json:"shields"`
	STR                int       `json:"str"`
	END                int       `json:"end"`
	VIT                int       `json:"vit"`
	REC                int       `json:"rec"`
	INT                int       `json:"int"`
	TrackingStreak     int       `json:"tracking_streak"`
	BestTrackingStreak int       `json:"best_tracking_streak"`
	LastSettledDate    *string   `json:"last_settled_date"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// LevelProgress summarizes the user's current RPG level and XP progress bar.
type LevelProgress struct {
	Level          int    `json:"level"`
	Rank           string `json:"rank"`
	CurrentLevelXP int    `json:"current_level_xp"`
	NextLevelXP    int    `json:"next_level_xp"`
	ProgressPct    int    `json:"progress_pct"`
	TotalXP        int    `json:"total_xp"`
}

// ArchetypeInfo represents the user's live RPG archetype derived from the 5 attributes.
type ArchetypeInfo struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	HybridBonus bool   `json:"hybrid_bonus"`
}

// BottleneckInfo highlights the user's lowest attribute and provides an actionable hint.
type BottleneckInfo struct {
	Stat  string `json:"stat"`
	Label string `json:"label"`
	Score int    `json:"score"`
	Hint  string `json:"hint"`
}

// LedgerEntry mirrors gamification_ledger.
type LedgerEntry struct {
	ID          int64     `json:"id"`
	UserID      string    `json:"user_id"`
	EventDate   string    `json:"event_date"`
	EventKey    string    `json:"event_key"`
	Category    string    `json:"category"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	XPDelta     int       `json:"xp_delta"`
	RCDelta     int       `json:"rc_delta"`
	STRDelta    int       `json:"str_delta"`
	ENDDelta    int       `json:"end_delta"`
	VITDelta    int       `json:"vit_delta"`
	RECDelta    int       `json:"rec_delta"`
	INTDelta    int       `json:"int_delta"`
	CreatedAt   time.Time `json:"created_at"`
}

// WeeklyMission mirrors gamification_weekly_missions.
type WeeklyMission struct {
	ID           int64      `json:"id"`
	UserID       string     `json:"user_id"`
	WeekStart    string     `json:"week_start"`
	Code         string     `json:"code"`
	Category     string     `json:"category"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	TargetValue  int        `json:"target_value"`
	CurrentValue int        `json:"current_value"`
	RewardXP     int        `json:"reward_xp"`
	RewardRC     int        `json:"reward_rc"`
	StatBonus    int        `json:"stat_bonus"`
	CompletedAt  *time.Time `json:"completed_at"`
}

// AchievementDef defines a permanent trophy in the catalog.
type AchievementDef struct {
	Code        string
	Category    string
	Title       string
	Description string
	Icon        string
	RewardXP    int
	RewardRC    int
}

// AchievementView is returned to the UI combining catalog metadata with unlock state.
type AchievementView struct {
	Code        string     `json:"code"`
	Category    string     `json:"category"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Icon        string     `json:"icon"`
	RewardXP    int        `json:"reward_xp"`
	RewardRC    int        `json:"reward_rc"`
	Unlocked    bool       `json:"unlocked"`
	UnlockedAt  *time.Time `json:"unlocked_at"`
}

// Reward mirrors gamification_rewards.
type Reward struct {
	ID            int64      `json:"id"`
	UserID        string     `json:"user_id"`
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	CostRC        int        `json:"cost_rc"`
	GrantsFlexDay bool       `json:"grants_flex_day"`
	Icon          string     `json:"icon"`
	IsActive      bool       `json:"is_active"`
	TimesRedeemed int        `json:"times_redeemed"`
	LastRedeemed  *time.Time `json:"last_redeemed_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

// RewardInput is the payload for creating or updating a reward.
type RewardInput struct {
	Title         string `json:"title"`
	Description   string `json:"description"`
	CostRC        int    `json:"cost_rc"`
	GrantsFlexDay bool   `json:"grants_flex_day"`
	Icon          string `json:"icon"`
}

// TargetsInput supplies user daily/weekly goals to the deterministic rule engine.
type TargetsInput struct {
	KcalTarget             int
	ProteinGTarget         int
	StepsTarget            int
	StrengthSessionsTarget int
	CardioSessionsTarget   int
}

// OffDayInfo exposes off-day metadata inside TodayPreview.
type OffDayInfo struct {
	Label        string `json:"label"`
	SkipMeals    bool   `json:"skip_meals"`
	SkipWorkouts bool   `json:"skip_workouts"`
}

// DayData aggregates all real user activity for a single local calendar day.
type DayData struct {
	Date               string
	Weekday            string
	MealsCount         int
	ConsumedKcal       int
	ConsumedProteinG   float64
	StrengthWorkouts   int
	CardioWorkouts     int
	MaxSessionVolumeKG float64
	PriorMaxVolumeKG   float64
	PlannedSessionType string
	Steps              int
	SleepMinutes       *int
	HasWeighIn         bool
	HasVisualLog       bool
	HasCoachChat       bool
	IsPaused           bool
	IsFlexDay          bool
	OffDaySkipMeals    bool
	OffDaySkipWorkouts bool
	OffDayLabel        string
}

// IsOffDay reports whether the day is marked as optional for meals and/or workouts.
func (d DayData) IsOffDay() bool {
	return d.OffDaySkipMeals || d.OffDaySkipWorkouts
}

// IsFullOffDay reports whether both meal and workout reporting are optional.
func (d DayData) IsFullOffDay() bool {
	return d.OffDaySkipMeals && d.OffDaySkipWorkouts
}

// DayEvent represents one deterministic ledger event produced by EvaluateDay.
type DayEvent struct {
	KeySuffix   string `json:"key_suffix"`
	Category    string `json:"category"`
	Title       string `json:"title"`
	Description string `json:"description"`
	XPDelta     int    `json:"xp_delta"`
	RCDelta     int    `json:"rc_delta"`
	STRDelta    int    `json:"str_delta"`
	ENDDelta    int    `json:"end_delta"`
	VITDelta    int    `json:"vit_delta"`
	RECDelta    int    `json:"rec_delta"`
	INTDelta    int    `json:"int_delta"`
}

// TodayPreview shows provisional RPG gains/penalties for today before settlement.
type TodayPreview struct {
	Date      string     `json:"date"`
	XPDelta   int        `json:"xp_delta"`
	RCDelta   int        `json:"rc_delta"`
	STRDelta  int        `json:"str_delta"`
	ENDDelta  int        `json:"end_delta"`
	VITDelta  int        `json:"vit_delta"`
	RECDelta  int        `json:"rec_delta"`
	INTDelta  int        `json:"int_delta"`
	IsFlexDay bool        `json:"is_flex_day"`
	IsPaused  bool        `json:"is_paused"`
	OffDay    *OffDayInfo `json:"off_day,omitempty"`
	Events    []DayEvent  `json:"events"`
}

// DaySettlementSummary captures settlement output for morning briefing and push notifications.
type DaySettlementSummary struct {
	YesterdayDate        string          `json:"yesterday_date"`
	SettledDays          int             `json:"settled_days"`
	YesterdayXP          int             `json:"yesterday_xp"`
	YesterdayRC          int             `json:"yesterday_rc"`
	YesterdaySTR         int             `json:"yesterday_str"`
	YesterdayEND         int             `json:"yesterday_end"`
	YesterdayVIT         int             `json:"yesterday_vit"`
	YesterdayREC         int             `json:"yesterday_rec"`
	YesterdayINT         int             `json:"yesterday_int"`
	YesterdayEvents      []LedgerEntry   `json:"yesterday_events"`
	LeveledUpTo          *int            `json:"leveled_up_to,omitempty"`
	NewAchievements      []string        `json:"new_achievements,omitempty"`
	NewCompletedMissions []string        `json:"new_completed_missions,omitempty"`
	Profile              Profile         `json:"profile"`
	LevelProgress        LevelProgress   `json:"level_progress"`
	Archetype            ArchetypeInfo   `json:"archetype"`
	Bottleneck           BottleneckInfo  `json:"bottleneck"`
	ActiveMissions       []WeeklyMission `json:"active_missions"`
}

// OverviewResponse is the full payload for GET /api/gamification.
type OverviewResponse struct {
	Profile       Profile           `json:"profile"`
	LevelProgress LevelProgress     `json:"level_progress"`
	Archetype     ArchetypeInfo     `json:"archetype"`
	Bottleneck    BottleneckInfo    `json:"bottleneck"`
	Missions      []WeeklyMission   `json:"missions"`
	Achievements  []AchievementView `json:"achievements"`
	Rewards       []Reward          `json:"rewards"`
	Ledger        []LedgerEntry     `json:"ledger"`
	TodayPreview  TodayPreview      `json:"today_preview"`
	FlexDayToday  bool              `json:"flex_day_today"`
}

// AchievementStats holds lifetime aggregates used to evaluate permanent trophies.
type AchievementStats struct {
	TotalMealsLogged   int
	StrengthThisWeek   int
	StrengthGoal       int
	CardioThisWeek     int
	CardioGoal         int
	MaxStepsInADay     int
	ProteinTargetDays  int
	GoodSleepStreak    int
	MaxSessionVolumeKG float64
	WeightLostKG       float64
}

// WeeklyProgressCounts holds current-week metrics for updating weekly missions.
type WeeklyProgressCounts struct {
	StrengthSessions int
	CardioSessions   int
	ProteinDays      int
	KcalDays         int
	StepsDays        int
	SleepDays        int
	LoggedMealDays   int
}

// LeaderboardPreferencesInput updates a user's opt-in and display alias for the RPG leaderboard.
type LeaderboardPreferencesInput struct {
	OptIn bool   `json:"opt_in"`
	Alias string `json:"alias"`
}

// LeaderboardEntry represents one opted-in user on the Weekly League or Global leaderboard (zero sensitive health data).
type LeaderboardEntry struct {
	Rank           int    `json:"rank"`
	UserID         string `json:"user_id"`
	DisplayName    string `json:"display_name"`
	IsCurrentUser  bool   `json:"is_current_user"`
	Level          int    `json:"level"`
	RankTitle      string `json:"rank_title"`
	Archetype      string `json:"archetype"`
	TotalXP        int    `json:"total_xp"`
	WeeklyXP       int    `json:"weekly_xp"`
	TrackingStreak int    `json:"tracking_streak"`
	STR            int    `json:"str"`
	END            int    `json:"end"`
	VIT            int    `json:"vit"`
	REC            int    `json:"rec"`
	INT            int    `json:"int"`
}

// LeaderboardResponse bundles weekly and global leaderboards alongside the user's opt-in state.
type LeaderboardResponse struct {
	OptedIn   bool               `json:"opted_in"`
	Alias     string             `json:"alias"`
	WeekStart string             `json:"week_start"`
	Weekly    []LeaderboardEntry `json:"weekly"`
	Global    []LeaderboardEntry `json:"global"`
}
