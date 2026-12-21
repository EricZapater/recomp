-- Anàlisi asíncrona d'àpats amb estat pendent i reintents en segon pla
ALTER TABLE meals
    ADD COLUMN IF NOT EXISTS analysis_status VARCHAR(20) NOT NULL DEFAULT 'completed',
    ADD COLUMN IF NOT EXISTS analysis_error TEXT,
    ADD COLUMN IF NOT EXISTS analysis_attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS analysis_next_retry_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS analysis_log_id BIGINT REFERENCES ai_consensus_logs(id) ON DELETE SET NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'meals_analysis_status_check'
    ) THEN
        ALTER TABLE meals
            ADD CONSTRAINT meals_analysis_status_check
            CHECK (analysis_status IN ('pending', 'processing', 'completed', 'failed'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_meals_analysis_pending
    ON meals (analysis_status, eaten_at DESC)
    WHERE analysis_status IN ('pending', 'processing', 'failed');
