-- Toggles per activar o pausar individualment la sincronització de cada integració

ALTER TABLE user_integrations
    ADD COLUMN IF NOT EXISTS hevy_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS garmin_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS coros_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS health_connect_enabled BOOLEAN NOT NULL DEFAULT TRUE;
