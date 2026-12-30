-- Permet registrar també els debats del Coach dins ai_consensus_logs
ALTER TABLE ai_consensus_logs DROP CONSTRAINT IF EXISTS ai_consensus_logs_task_type_check;
ALTER TABLE ai_consensus_logs ADD CONSTRAINT ai_consensus_logs_task_type_check
    CHECK (task_type IN ('meal', 'body', 'nutrition_plan', 'coach'));
