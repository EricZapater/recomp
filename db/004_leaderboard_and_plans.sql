-- Camps per al rànquing RPG opt-in i pautes de nutricionista per al Coach IA

ALTER TABLE user_settings
    ADD COLUMN IF NOT EXISTS leaderboard_opt_in BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS leaderboard_alias VARCHAR(60),
    ADD COLUMN IF NOT EXISTS nutritionist_notes TEXT;
