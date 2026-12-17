-- Integracions COROS MCP (OAuth 2.1 + PKCE) i Google Health Connect (Webhook + Importador)

ALTER TABLE user_integrations
    ADD COLUMN IF NOT EXISTS coros_server_url TEXT,
    ADD COLUMN IF NOT EXISTS coros_token_endpoint TEXT,
    ADD COLUMN IF NOT EXISTS coros_client_id TEXT,
    ADD COLUMN IF NOT EXISTS coros_client_secret_enc TEXT,
    ADD COLUMN IF NOT EXISTS coros_access_token_enc TEXT,
    ADD COLUMN IF NOT EXISTS coros_refresh_token_enc TEXT,
    ADD COLUMN IF NOT EXISTS coros_token_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS coros_last_sync_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS coros_last_error TEXT,
    ADD COLUMN IF NOT EXISTS health_ingest_token_hash VARCHAR(64),
    ADD COLUMN IF NOT EXISTS health_ingest_token_enc TEXT,
    ADD COLUMN IF NOT EXISTS health_ingest_last_sync_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS health_ingest_last_error TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS idx_user_integrations_health_token_hash
    ON user_integrations (health_ingest_token_hash)
    WHERE health_ingest_token_hash IS NOT NULL;

CREATE TABLE IF NOT EXISTS oauth_states (
    state VARCHAR(128) PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider VARCHAR(30) NOT NULL,
    code_verifier TEXT NOT NULL,
    redirect_uri TEXT NOT NULL,
    client_id TEXT NOT NULL,
    client_secret_enc TEXT,
    token_endpoint TEXT NOT NULL,
    mcp_url TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_oauth_states_expires ON oauth_states (expires_at);

ALTER TABLE workouts
    DROP CONSTRAINT IF EXISTS workouts_source_check;

ALTER TABLE workouts
    ADD CONSTRAINT workouts_source_check CHECK (source IN ('hevy', 'garmin', 'coros', 'health_connect', 'merged'));

ALTER TABLE workouts
    ADD COLUMN IF NOT EXISTS coros_external_id VARCHAR(120),
    ADD COLUMN IF NOT EXISTS health_connect_external_id VARCHAR(120),
    ADD COLUMN IF NOT EXISTS wearable_source VARCHAR(20);

CREATE UNIQUE INDEX IF NOT EXISTS idx_workouts_user_coros_ext
    ON workouts (user_id, coros_external_id)
    WHERE coros_external_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_workouts_user_hc_ext
    ON workouts (user_id, health_connect_external_id)
    WHERE health_connect_external_id IS NOT NULL;
