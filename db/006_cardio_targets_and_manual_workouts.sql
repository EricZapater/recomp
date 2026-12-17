-- Objectiu setmanal de sessions de cardio i suport per a entrenaments manuals

ALTER TABLE user_settings
    ADD COLUMN IF NOT EXISTS cardio_sessions_target INTEGER NOT NULL DEFAULT 0;

ALTER TABLE workouts
    DROP CONSTRAINT IF EXISTS workouts_source_check;

ALTER TABLE workouts
    ADD CONSTRAINT workouts_source_check CHECK (source IN ('hevy', 'garmin', 'coros', 'health_connect', 'manual', 'merged'));
