export type UserRole = 'master' | 'user';

export interface User {
  id: string;
  email: string;
  name: string;
  role: UserRole;
  is_active: boolean;
  created_at: string;
}

export interface AuthResponse {
  access_token: string;
  refresh_token: string;
  user: User;
}

export interface ImportDefaultsPayload {
  meals: boolean;
  carbs: boolean;
  workouts: boolean;
  replace?: boolean;
}

export interface ImportDefaultsResult {
  meals_inserted: number;
  carbs_inserted: number;
  workouts_inserted: number;
}

export interface Milestone {
  label: string;
  target_date?: string;
  target_weight_kg?: number | null;
  target_body_fat_pct?: number | null;
}

export type AIMode = 'dual' | 'fallback' | 'gemini' | 'cloudflare';
export type AIProvider = 'gemini' | 'cloudflare';

export interface AIProvidersAvailable {
  gemini: boolean;
  cloudflare: boolean;
}

export interface NutritionDayTargets {
  enabled: boolean;
  preset?: string;
  training_kcal_delta: number;
  training_carbs_delta: number;
  training_protein_delta: number;
  training_fat_delta: number;
}

export interface UpdateNutritionPlanPayload {
  kcal_target: number;
  protein_g_target: number;
  carbs_g_target: number;
  fat_g_target: number;
  goal_summary?: string | null;
  nutritionist_notes?: string | null;
  nutrition_day_targets: NutritionDayTargets;
}

export interface OffDay {
  date: string;
  label: string;
  skip_meals: boolean;
  skip_workouts: boolean;
  created_at?: string;
}

export interface UserSettings {
  user_id: string;
  sex: string | null;
  age: number | null;
  height_cm: number | null;
  initial_weight_kg: number | null;
  initial_body_fat_pct: number | null;
  goal_summary: string | null;
  milestones: Milestone[];
  kcal_target: number;
  protein_g_target: number;
  carbs_g_target: number;
  fat_g_target: number;
  nutrition_day_targets?: NutritionDayTargets;
  steps_target: number;
  strength_sessions_target: number;
  cardio_sessions_target: number;
  timezone: string;
  reminders_enabled: boolean;
  reminders_paused_until: string | null;
  reminder_config: Record<string, unknown>;
  ai_mode: AIMode;
  ai_providers_available?: AIProvidersAvailable;
  leaderboard_opt_in: boolean;
  leaderboard_alias: string | null;
  nutritionist_notes: string | null;
  updated_at: string;
}

export interface SyncSources {
  strength: string[];
  cardio: string[];
  daily_activity: string[];
}

export interface IntegrationsStatus {
  hevy_configured: boolean;
  hevy_enabled: boolean;
  hevy_last_sync_at: string | null;
  hevy_last_error: string | null;
  garmin_configured: boolean;
  garmin_enabled: boolean;
  garmin_email: string | null;
  garmin_last_sync_at: string | null;
  garmin_last_error: string | null;
  garmin_mfa_pending: boolean;
  coros_configured: boolean;
  coros_enabled: boolean;
  coros_last_sync_at: string | null;
  coros_last_error: string | null;
  health_connect_configured: boolean;
  health_connect_enabled: boolean;
  health_connect_last_sync_at: string | null;
  health_connect_last_error: string | null;
  sync_sources?: SyncSources;
  updated_at: string;
}

export interface HealthStatus {
  status: string;
  app: string;
  database: string;
  storage: 'r2' | 'local';
}

export interface AdminCreateUserPayload {
  email: string;
  name: string;
  password: string;
  role: UserRole;
  import_defaults: ImportDefaultsPayload;
}

export interface AdminUpdateUserPayload {
  name: string;
  role: UserRole;
  is_active: boolean;
}

export type MealType = 'breakfast' | 'lunch' | 'snack' | 'dinner' | 'other';

export interface LunchComponents {
  proteins: string[];
  carbs_cooked: string[];
  vegetables: string[];
}

export interface MealTemplate {
  id: number;
  user_id: string;
  meal_type: MealType;
  code: string | null;
  name: string;
  description: string;
  components?: LunchComponents | null;
  kcal: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
  sort_order: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface TemplatePayload {
  meal_type: MealType;
  code?: string | null;
  name: string;
  description: string;
  components?: LunchComponents | null;
  kcal: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
  sort_order?: number;
  is_active?: boolean;
}

export interface CarbEquivalent {
  id: number;
  user_id: string;
  food: string;
  raw_g: number | null;
  cooked_g: string;
  visual: string | null;
  sort_order: number;
  created_at: string;
}

export interface CarbPayload {
  food: string;
  raw_g: number | null;
  cooked_g: string;
  visual: string | null;
  sort_order?: number;
}

export type MealAnalysisStatus = 'pending' | 'processing' | 'completed' | 'failed';

export type FoodSource = 'bedca' | 'usda' | 'ai_inferred' | 'manual';

export interface MacroPer100g {
  kcal: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
}

export interface FoodItem {
  id: number;
  user_id?: string | null;
  source: FoodSource;
  bedca_id?: number | null;
  usda_fdc_id?: number | null;
  name_es: string;
  name_en: string;
  edible_portion: number;
  kcal_per_100g: number;
  protein_per_100g: number;
  carbs_per_100g: number;
  fat_per_100g: number;
  fiber_per_100g?: number | null;
  sugar_per_100g?: number | null;
  sat_fat_per_100g?: number | null;
  created_at: string;
  updated_at: string;
}

export interface CreateFoodPayload {
  name_es: string;
  name_en?: string;
  source: Exclude<FoodSource, 'bedca'>;
  usda_fdc_id?: number | null;
  kcal_per_100g: number;
  protein_per_100g: number;
  carbs_per_100g: number;
  fat_per_100g: number;
  fiber_per_100g?: number | null;
  sugar_per_100g?: number | null;
  sat_fat_per_100g?: number | null;
  meal_id?: number | null;
  item_index?: number | null;
}

export interface Meal {
  id: number;
  user_id: string;
  eaten_at: string;
  meal_type: MealType;
  template_id: number | null;
  user_description: string | null;
  photo_key?: string | null;
  photo_url?: string | null;
  kcal: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
  is_verified: boolean;
  analysis_status?: MealAnalysisStatus;
  analysis_error?: string | null;
  analysis_attempts?: number;
  analysis_log_id?: number | null;
  analysis_items?: MealAnalysisItem[];
  created_at: string;
  updated_at: string;
}

export interface RecentMeal {
  meal_type: MealType;
  template_id: number | null;
  user_description: string | null;
  kcal: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
  last_eaten_at: string;
  times_logged: number;
}

export interface MacroTotals {
  kcal: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
}

export interface DailyMealsResponse {
  date: string;
  timezone: string;
  meals: Meal[];
  totals: MacroTotals;
}

export interface CreateMealPayload {
  eaten_at?: string;
  meal_type?: MealType;
  template_id?: number;
  user_description?: string;
  photo_key?: string;
  kcal?: number;
  protein_g?: number;
  carbs_g?: number;
  fat_g?: number;
  ai_raw_json?: unknown;
  is_verified?: boolean;
}

export interface MealAnalysisItem {
  name: string;
  bedca_query?: string;
  usda_query?: string;
  estimated_grams: number;
  kcal: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
  source?: FoodSource;
  from_local_db?: boolean;
  suggest_add_to_db?: boolean;
  food_id?: number;
  bedca_id?: number;
  matched_name?: string;
  per_100g?: MacroPer100g;
  usda_fdc_id?: number;
  usda_description?: string;
  usda_data_type?: string;
}

export interface MealCompositionItem {
  name: string;
  bedca_query?: string;
  usda_query: string;
  estimated_grams: number;
  kcal: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
}

export interface MealProviderProposal {
  provider: string;
  label: string;
  model?: string;
  meal_summary?: string;
  items?: MealCompositionItem[];
  agreed: boolean;
  consensus_comment?: string;
  error?: string;
}

export interface MealConsensusRound {
  iteration: number;
  proposals: MealProviderProposal[];
  agreed: boolean;
  summary?: string;
}

export interface MealConsensusSummary {
  iterations: number;
  max_iterations: number;
  agreed: boolean;
  providers: string[];
  rounds: MealConsensusRound[];
}

export interface USDAValidationSummary {
  validated_items: number;
  fallback_items: number;
  total_items: number;
  bedca_items?: number;
  local_custom_items?: number;
  usda_items?: number;
  ai_inferred_items?: number;
  using_demo_key?: boolean;
  warning?: string;
}

export interface MealAnalysisResult {
  meal_summary: string;
  items: MealAnalysisItem[];
  totals: MacroTotals;
  confidence: 'low' | 'medium' | 'high';
  notes: string;
}

export interface MealProviderAnalysis {
  provider: string;
  label: string;
  model?: string;
  analysis?: MealAnalysisResult;
  raw_json?: unknown;
  error?: string;
}

export interface AnalyzeMealResponse {
  suggested_meal_type: MealType;
  photo_key?: string;
  photo_url?: string;
  ai_mode?: AIMode;
  provider?: string;
  analysis: MealAnalysisResult;
  raw_json: unknown;
  results?: MealProviderAnalysis[];
  consensus?: MealConsensusSummary;
  usda_validation?: USDAValidationSummary;
  consensus_log_id?: number;
}

export interface UpdateMealPayload {
  eaten_at?: string;
  meal_type?: MealType;
  user_description?: string;
  kcal?: number;
  protein_g?: number;
  carbs_g?: number;
  fat_g?: number;
  is_verified?: boolean;
}

export interface DashboardData {
  date: string;
  timezone: string;
  targets: {
    kcal: number;
    protein_g: number;
    carbs_g: number;
    fat_g: number;
    steps: number;
    strength_sessions: number;
    cardio_sessions: number;
    day_mode?: 'standard' | 'training' | 'rest';
    preset?: string;
    base_kcal?: number;
  };
  daily: {
    consumed: MacroTotals;
    remaining: MacroTotals;
    activity: {
      steps: number;
      active_kcal: number;
      sleep_minutes: number | null;
      resting_hr: number | null;
    };
  };
  today_plan: {
    day_of_week: string;
    name: string;
    session_type: string;
    duration_minutes: number;
    default_rir: string | null;
    exercises_count: number;
    source_mode?: WorkoutPlanMode;
    source_label?: string;
    routine_id?: string;
  } | null;
  workout_plan_mode?: WorkoutPlanMode;
  last_hevy_workout?: {
    title: string;
    started_at: string;
    duration_minutes?: number | null;
    total_volume_kg?: number | null;
  } | null;
  off_day?: OffDay | null;
  weekly: {
    week_start: string;
    week_end: string;
    days_logged_meals: number;
    avg_kcal: number;
    avg_protein_g: number;
    days_on_kcal_target: number;
    days_on_protein_target: number;
    strength_sessions_done: number;
    strength_sessions_goal: number;
    cardio_sessions_done: number;
    cardio_sessions_goal: number;
    avg_steps: number;
    weigh_ins_count: number;
    avg_weight_kg: number | null;
  };
  meals: Meal[];
  storage: 'r2' | 'local';
}

export type WorkoutSource = 'hevy' | 'garmin' | 'coros' | 'health_connect' | 'manual' | 'merged';
export type WorkoutCategory = 'strength' | 'cardio';
export type DayOfWeek = 'monday' | 'tuesday' | 'wednesday' | 'thursday' | 'friday' | 'saturday' | 'sunday';
export type SessionType = 'strength' | 'cardio' | 'rest' | 'other';

export interface HevySetPayload {
  index?: number;
  type?: string;
  weight_kg?: number | null;
  reps?: number | null;
  rpe?: number | null;
}

export interface HevyExercisePayload {
  index?: number;
  title?: string;
  notes?: string;
  sets?: HevySetPayload[];
}

export interface Workout {
  id: number;
  user_id: string;
  source: WorkoutSource;
  external_id: string;
  hevy_external_id?: string | null;
  garmin_external_id?: string | null;
  coros_external_id?: string | null;
  health_connect_external_id?: string | null;
  wearable_source?: string | null;
  activity_type: string | null;
  category?: WorkoutCategory;
  category_manual?: boolean;
  started_at: string;
  ended_at: string | null;
  duration_minutes: number | null;
  title: string | null;
  total_volume_kg: number | null;
  avg_hr: number | null;
  calories_burned: number | null;
  raw_payload: {
    exercises?: HevyExercisePayload[];
    [key: string]: unknown;
  };
  garmin_payload?: Record<string, unknown> | null;
  created_at: string;
  updated_at: string;
}

export interface DailyActivity {
  activity_date: string;
  steps: number;
  active_kcal: number;
  sleep_minutes: number | null;
  resting_hr: number | null;
  synced_at: string;
}

export interface WorkoutPlanExercise {
  name: string;
  sets: number;
  reps: string;
  rest_sec: number;
}

export type WorkoutPlanMode = 'hevy_rotation' | 'hevy_fixed' | 'hevy_trainer' | 'manual';
export type HevySourceType = 'folder' | 'my_routines' | 'recent_history';

export interface WorkoutPlanDay {
  id: number;
  user_id: string;
  day_of_week: DayOfWeek;
  name: string;
  session_type: SessionType;
  duration_minutes: number;
  default_rir: string | null;
  exercises: WorkoutPlanExercise[];
  hevy_routine_id?: string | null;
  is_active: boolean;
  updated_at: string;
}

export interface UpsertPlanDayPayload {
  name: string;
  session_type: SessionType;
  duration_minutes: number;
  default_rir: string | null;
  exercises: WorkoutPlanExercise[];
  is_active: boolean;
}

export interface SyncHevyResult {
  synced: number;
  merged: number;
}

export interface SyncGarminResult {
  status: 'ok' | 'mfa_required';
  daily_synced: number;
  workouts_synced: number;
  merged: number;
}

export interface SyncCorosResult {
  daily_synced: number;
  workouts_synced: number;
  merged: number;
  warnings?: string[];
}

export interface HealthConnectTokenResponse {
  configured: boolean;
  token?: string | null;
  webhook_url: string;
}

export interface HealthIngestResult {
  daily_synced: number;
  workouts_synced: number;
  merged: number;
}

export interface SyncProviderSummary {
  provider: string;
  label: string;
  status: 'ok' | 'mfa_required' | 'error';
  daily_synced?: number;
  workouts_synced?: number;
  merged?: number;
  error?: string;
  warnings?: string[];
}

export interface SyncAllResult {
  providers: SyncProviderSummary[];
  mfa_required: boolean;
  notes?: string[];
}

export interface CreateManualWorkoutPayload {
  activity_type: string;
  title?: string;
  started_at?: string;
  duration_minutes: number;
  distance_km?: number | null;
  avg_hr?: number | null;
  calories_burned?: number | null;
  notes?: string;
}

export interface UpsertDailyActivityPayload {
  steps?: number;
  active_kcal?: number;
  sleep_minutes?: number | null;
  resting_hr?: number | null;
}

export interface BodyTapeMeasurements {
  lean_mass_kg?: number | null;
  neck_cm?: number | null;
  shoulder_cm?: number | null;
  chest_cm?: number | null;
  left_bicep_cm?: number | null;
  right_bicep_cm?: number | null;
  left_forearm_cm?: number | null;
  right_forearm_cm?: number | null;
  waist_cm?: number | null;
  abdomen_cm?: number | null;
  hips_cm?: number | null;
  left_thigh_cm?: number | null;
  right_thigh_cm?: number | null;
  left_calf_cm?: number | null;
  right_calf_cm?: number | null;
}

export interface BodyMetric {
  id: number;
  user_id: string;
  recorded_at: string;
  weight_kg: number | null;
  waist_cm: number | null;
  body_fat_est_pct: number | null;
  body_fat_range: string | null;
  measurements?: BodyTapeMeasurements;
  front_photo_key?: string | null;
  side_photo_key?: string | null;
  front_photo_url?: string | null;
  side_photo_url?: string | null;
  ai_visual_analysis: string | null;
  notes: string | null;
  hevy_synced_at?: string | null;
  hevy_sync_error?: string | null;
  created_at: string;
  updated_at: string;
}

export interface HevyBodyImportResult {
  imported: number;
  updated_dates: string[];
}

export interface BodyTrendPoint {
  recorded_at: string;
  weight_kg: number | null;
  moving_avg_7d: number | null;
  waist_cm: number | null;
  body_fat_est_pct: number | null;
}

export interface BodyMetricsResponse {
  metrics: BodyMetric[];
  trends: BodyTrendPoint[];
  milestones: Milestone[];
  initial_weight_kg: number | null;
  initial_body_fat_pct: number | null;
  hevy_configured?: boolean;
}

export interface BodyProgressAIResult {
  estimated_body_fat_pct: number;
  body_fat_range: string;
  report_markdown: string;
}

export interface BodyProviderAnalysis {
  provider: string;
  label: string;
  model?: string;
  analysis?: BodyProgressAIResult;
  error?: string;
}

export interface BodyProviderProposal {
  provider: string;
  label: string;
  model?: string;
  estimated_body_fat_pct?: number;
  body_fat_range?: string;
  report_markdown?: string;
  agreed: boolean;
  consensus_comment?: string;
  error?: string;
}

export interface BodyConsensusRound {
  iteration: number;
  proposals: BodyProviderProposal[];
  agreed: boolean;
  summary?: string;
}

export interface BodyConsensusSummary {
  iterations: number;
  max_iterations: number;
  agreed: boolean;
  providers: string[];
  rounds: BodyConsensusRound[];
}

export interface BodyAnalyzeResponse {
  mode: 'day0' | 'short' | 'full';
  ai_mode?: AIMode;
  provider?: string;
  metric: BodyMetric;
  analysis: BodyProgressAIResult;
  results?: BodyProviderAnalysis[];
  consensus?: BodyConsensusSummary;
  consensus_log_id?: number;
}

export interface ChatSession {
  id: string;
  user_id: string;
  title: string;
  created_at: string;
  updated_at: string;
}

export interface ChatToolCall {
  name: string;
  label: string;
  args?: unknown;
  ok: boolean;
}

export interface ChatMessage {
  id: number;
  session_id: string;
  user_id: string;
  role: 'user' | 'assistant' | 'tool';
  provider?: string;
  content: string;
  tool_calls?: ChatToolCall[];
  created_at: string;
}

export interface GamificationProfile {
  user_id: string;
  total_xp: number;
  level: number;
  rc_balance: number;
  shields: number;
  str: number;
  end: number;
  vit: number;
  rec: number;
  int: number;
  tracking_streak: number;
  best_tracking_streak: number;
  last_settled_date: string | null;
  updated_at: string;
}

export interface LevelProgress {
  level: number;
  rank: string;
  current_level_xp: number;
  next_level_xp: number;
  progress_pct: number;
  total_xp: number;
}

export interface ArchetypeInfo {
  code: string;
  name: string;
  description: string;
  hybrid_bonus: boolean;
}

export interface BottleneckInfo {
  stat: 'str' | 'end' | 'vit' | 'rec' | 'int';
  label: string;
  score: number;
  hint: string;
}

export interface WeeklyMission {
  id: number;
  user_id: string;
  week_start: string;
  code: string;
  category: string;
  title: string;
  description: string;
  target_value: number;
  current_value: number;
  reward_xp: number;
  reward_rc: number;
  stat_bonus: number;
  completed_at: string | null;
}

export interface AchievementView {
  code: string;
  category: string;
  title: string;
  description: string;
  icon: string;
  reward_xp: number;
  reward_rc: number;
  unlocked: boolean;
  unlocked_at: string | null;
}

export interface Reward {
  id: number;
  user_id: string;
  title: string;
  description: string;
  cost_rc: number;
  grants_flex_day: boolean;
  icon: string;
  is_active: boolean;
  times_redeemed: number;
  last_redeemed_at: string | null;
  created_at: string;
}

export interface RewardPayload {
  title: string;
  description: string;
  cost_rc: number;
  grants_flex_day: boolean;
  icon?: string;
}

export interface LedgerEntry {
  id: number;
  user_id: string;
  event_date: string;
  event_key: string;
  category: string;
  title: string;
  description: string;
  xp_delta: number;
  rc_delta: number;
  str_delta: number;
  end_delta: number;
  vit_delta: number;
  rec_delta: number;
  int_delta: number;
  created_at: string;
}

export interface DayEventPreview {
  key_suffix: string;
  category: string;
  title: string;
  description: string;
  xp_delta: number;
  rc_delta: number;
  str_delta: number;
  end_delta: number;
  vit_delta: number;
  rec_delta: number;
  int_delta: number;
}

export interface TodayPreview {
  date: string;
  xp_delta: number;
  rc_delta: number;
  str_delta: number;
  end_delta: number;
  vit_delta: number;
  rec_delta: number;
  int_delta: number;
  is_flex_day: boolean;
  is_paused: boolean;
  off_day?: {
    label: string;
    skip_meals: boolean;
    skip_workouts: boolean;
  } | null;
  events: DayEventPreview[];
}

export interface GamificationOverview {
  profile: GamificationProfile;
  level_progress: LevelProgress;
  archetype: ArchetypeInfo;
  bottleneck: BottleneckInfo;
  missions: WeeklyMission[];
  achievements: AchievementView[];
  rewards: Reward[];
  ledger: LedgerEntry[];
  today_preview: TodayPreview;
  flex_day_today: boolean;
}

export interface LeaderboardEntry {
  rank: number;
  user_id: string;
  display_name: string;
  is_current_user: boolean;
  level: number;
  rank_title: string;
  archetype: string;
  total_xp: number;
  weekly_xp: number;
  tracking_streak: number;
  str: number;
  end: number;
  vit: number;
  rec: number;
  int: number;
}

export interface LeaderboardResponse {
  opted_in: boolean;
  alias: string;
  week_start: string;
  weekly: LeaderboardEntry[];
  global: LeaderboardEntry[];
}

export interface ImportedMealTemplate {
  meal_type: MealType;
  name: string;
  description: string;
  kcal: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
}

export interface ImportedCarbEquivalent {
  food: string;
  raw_g: number;
  cooked_g: string;
  visual: string;
}

export interface ParsedNutritionPlan {
  kcal_target: number;
  protein_g_target: number;
  carbs_g_target: number;
  fat_g_target: number;
  goal_summary: string;
  nutritionist_notes: string;
  meal_templates: ImportedMealTemplate[];
  carb_equivalents: ImportedCarbEquivalent[];
}

export interface PlanProviderProposal {
  provider: string;
  label: string;
  model?: string;
  kcal_target?: number;
  protein_g_target?: number;
  carbs_g_target?: number;
  fat_g_target?: number;
  templates_count: number;
  carbs_count: number;
  agreed: boolean;
  consensus_comment?: string;
  error?: string;
}

export interface PlanConsensusRound {
  iteration: number;
  proposals: PlanProviderProposal[];
  agreed: boolean;
  summary?: string;
}

export interface PlanConsensusSummary {
  iterations: number;
  max_iterations: number;
  agreed: boolean;
  providers: string[];
  has_pdf: boolean;
  rounds: PlanConsensusRound[];
}

export interface ParseNutritionPlanResponse {
  provider: string;
  plan: ParsedNutritionPlan;
  consensus?: PlanConsensusSummary;
  consensus_log_id?: number;
}

export interface CoachProviderProposal {
  provider: string;
  label: string;
  model?: string;
  final_message?: string;
  key_points?: string[];
  agreed: boolean;
  consensus_comment?: string;
  error?: string;
}

export interface CoachConsensusRound {
  iteration: number;
  proposals: CoachProviderProposal[];
  agreed: boolean;
  summary?: string;
}

export type AIConsensusTaskType = 'meal' | 'body' | 'nutrition_plan' | 'coach';

export interface AIConsensusLogListItem {
  id: number;
  task_type: AIConsensusTaskType;
  ai_mode: string;
  providers: string[];
  iterations: number;
  max_iterations: number;
  agreed: boolean;
  input_summary: string;
  result_summary: string;
  metadata?: {
    usda_validation?: USDAValidationSummary;
    has_pdf?: boolean;
    pdf_filenames?: string[];
    images_count?: number;
    mode?: string;
    recorded_at?: string;
    [key: string]: unknown;
  };
  duration_ms: number;
  created_at: string;
}

export interface AIConsensusLog extends AIConsensusLogListItem {
  rounds: Array<MealConsensusRound | BodyConsensusRound | PlanConsensusRound | CoachConsensusRound>;
  final_result: unknown;
}

export interface AIConsensusLogsResponse {
  logs: AIConsensusLogListItem[];
  total: number;
}

export interface ApplyNutritionPlanPayload {
  plan: ParsedNutritionPlan;
  replace_templates: boolean;
  replace_carbs: boolean;
  update_targets: boolean;
  update_notes: boolean;
}

export interface ApplyNutritionPlanResult {
  templates_inserted: number;
  carbs_inserted: number;
  settings_updated: boolean;
}

export interface HevyRoutineSummary {
  id: string;
  title: string;
  folder_id?: number | null;
  duration_minutes: number;
  exercises: WorkoutPlanExercise[];
}

export interface ImportHevyRoutineAssignment {
  day_of_week: DayOfWeek;
  title: string;
  session_type?: SessionType;
  duration_minutes: number;
  exercises: WorkoutPlanExercise[];
  hevy_routine_id?: string | null;
}

export interface WorkoutPlanConfig {
  mode: WorkoutPlanMode;
  hevy_source_type?: HevySourceType;
  hevy_folder_id?: number | null;
  hevy_source_label?: string;
  rotation_order?: string[];
  rotation_override_id?: string;
  rotation_override_set_at?: string | null;
  auto_sync_exercises: boolean;
  cached_routines?: HevyRoutineSummary[];
  last_synced_at?: string | null;
}

export interface HevyDetectedSource {
  key: string;
  source_type: HevySourceType;
  folder_id?: number | null;
  name: string;
  bucket_label: string;
  recent_sessions_14d: number;
  recommended: boolean;
  routines: HevyRoutineSummary[];
}

export interface HevyDiscoveryResponse {
  hevy_configured: boolean;
  sources: HevyDetectedSource[];
  config: WorkoutPlanConfig;
  active_routine?: HevyRoutineSummary | null;
  active_index: number;
  last_completed_title?: string | null;
  last_completed_at?: string | null;
  has_legacy_plan: boolean;
}

export interface SaveWorkoutPlanConfigPayload {
  mode: WorkoutPlanMode;
  hevy_source_type?: HevySourceType;
  hevy_folder_id?: number | null;
  hevy_source_label?: string;
  rotation_order?: string[];
  auto_sync_exercises?: boolean;
  routines?: HevyRoutineSummary[];
  fixed_assignments?: ImportHevyRoutineAssignment[];
  replace_legacy_plan?: boolean;
}

export interface RPGFaction {
  id: string;
  name: string;
  sigil: string;
  description: string;
  reputation: number;
  standing: string;
}

export interface RPGCompanion {
  id: string;
  name: string;
  role: string;
  stat: string;
  bio: string;
  loyalty: number;
}

export interface RPGItem {
  name: string;
  stat_bonus: string;
  bonus: number;
  origin: string;
}

export interface RPGScar {
  name: string;
  stat_penalty: string;
  description: string;
  created_date: string;
}

export interface RPGAPSource {
  code: string;
  label: string;
  ap: number;
  met: boolean;
  detail: string;
}

export interface RPGEnemy {
  name: string;
  threat: string;
  hp: number;
}

export interface RPGOption {
  id: string;
  label: string;
  description: string;
  cost_ap: number;
  stat: 'STR' | 'END' | 'VIT' | 'REC' | 'INT';
  difficulty: number;
  risk: 'low' | 'medium' | 'high';
  faction_id: string;
  success_text: string;
  fail_text: string;
  reward_hint: string;
  loot_item: string;
  scar_on_fail: string;
  estimated_success_pct: number;
  locked: boolean;
}

export interface RPGStateDeltas {
  hp_delta: number;
  gold_delta: number;
  faction_id?: string;
  faction_name?: string;
  faction_delta?: number;
  item_gained?: string;
  scar_added?: string;
  scar_healed?: string;
  rescued?: boolean;
  chapter_completed?: boolean;
  saga_completed?: boolean;
}

export interface RPGCampaign {
  user_id: string;
  hero_name: string;
  hero_title: string;
  saga_number: number;
  chapter_number: number;
  scene_number: number;
  hp: number;
  max_hp: number;
  gold: number;
  factions: RPGFaction[];
  companions: RPGCompanion[];
  inventory: RPGItem[];
  scars: RPGScar[];
  world_flags: string[];
  turns_played: number;
  created_at: string;
  updated_at: string;
}

export interface RPGTurn {
  id: number;
  user_id: string;
  turn_date: string;
  source_date: string;
  saga_number: number;
  chapter_number: number;
  scene_number: number;
  scene_type: 'exploration' | 'council' | 'combat' | 'camp' | 'boss' | string;
  location: string;
  title: string;
  narrative: string;
  yesterday_hook: string;
  enemy?: RPGEnemy | null;
  ap_earned: number;
  ap_breakdown: RPGAPSource[];
  options: RPGOption[];
  chosen_option_id?: string | null;
  roll_d20?: number | null;
  stat_used?: string | null;
  stat_bonus?: number | null;
  total_roll?: number | null;
  difficulty?: number | null;
  outcome?: 'critical' | 'success' | 'complication' | string | null;
  resolution_narrative?: string | null;
  state_deltas?: RPGStateDeltas | null;
  ai_provider: string;
  played_at?: string | null;
  created_at: string;
}

export interface RPGChapterInfo {
  number: number;
  title: string;
  region: string;
  boss: string;
  scenes_total: number;
  status: 'completed' | 'current' | 'upcoming';
}

export interface RPGStateResponse {
  campaign: RPGCampaign;
  profile: GamificationProfile;
  level: LevelProgress;
  today_turn: RPGTurn;
  chapters: RPGChapterInfo[];
  chronicle: RPGTurn[];
}
