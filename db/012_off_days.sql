-- 012_off_days.sql
-- Adds per-user off days ("dies lliures / sense report") for meals and/or workouts.

CREATE TABLE IF NOT EXISTS user_off_days (
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    off_date      DATE NOT NULL,
    label         TEXT,
    skip_meals    BOOLEAN NOT NULL DEFAULT TRUE,
    skip_workouts BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, off_date)
);

CREATE INDEX IF NOT EXISTS idx_user_off_days_user_date
    ON user_off_days (user_id, off_date DESC);
