-- Configuració de planificació d'entrenament (Hevy rotació / dies fixos / manual) i diferencial nutricional entreno vs descans
ALTER TABLE user_settings
    ADD COLUMN IF NOT EXISTS workout_plan_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS nutrition_day_targets JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE workout_plans
    ADD COLUMN IF NOT EXISTS hevy_routine_id TEXT;
