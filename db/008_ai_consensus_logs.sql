-- Historial persistent del consens entre IAs per usuari (àpats, composició corporal i pautes nutricionals)
CREATE TABLE IF NOT EXISTS ai_consensus_logs (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    task_type VARCHAR(32) NOT NULL CHECK (task_type IN ('meal', 'body', 'nutrition_plan')),
    ai_mode VARCHAR(20) NOT NULL,
    providers JSONB NOT NULL DEFAULT '[]'::jsonb,
    iterations INTEGER NOT NULL DEFAULT 1,
    max_iterations INTEGER NOT NULL DEFAULT 3,
    agreed BOOLEAN NOT NULL DEFAULT FALSE,
    input_summary TEXT NOT NULL DEFAULT '',
    result_summary TEXT NOT NULL DEFAULT '',
    rounds JSONB NOT NULL DEFAULT '[]'::jsonb,
    final_result JSONB NOT NULL DEFAULT '{}'::jsonb,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_consensus_logs_user_created
    ON ai_consensus_logs (user_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_ai_consensus_logs_user_task_created
    ON ai_consensus_logs (user_id, task_type, created_at DESC, id DESC);
