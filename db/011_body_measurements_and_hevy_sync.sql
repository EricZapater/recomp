-- 011_body_measurements_and_hevy_sync.sql
-- Adds full tape measurements JSONB column and Hevy sync timestamp to body_metrics.

ALTER TABLE body_metrics
    ADD COLUMN IF NOT EXISTS measurements JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE body_metrics
    ADD COLUMN IF NOT EXISTS hevy_synced_at TIMESTAMPTZ;
