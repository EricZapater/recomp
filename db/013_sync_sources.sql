-- Orígens de sincronització configurables per categoria (força, cardio, activitat diària)
ALTER TABLE user_integrations
    ADD COLUMN IF NOT EXISTS sync_sources JSONB NOT NULL DEFAULT '{}'::jsonb;
