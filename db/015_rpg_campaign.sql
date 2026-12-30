-- Turn-based fantasy RPG campaign state & daily turns
-- Preserves all existing gamification_* tables untouched.

CREATE TABLE IF NOT EXISTS rpg_campaigns (
    user_id         UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    hero_name       TEXT NOT NULL DEFAULT 'Viatger del Nord',
    hero_title      TEXT NOT NULL DEFAULT 'Juramentat de la Marca',
    saga_number     INTEGER NOT NULL DEFAULT 1,
    chapter_number  INTEGER NOT NULL DEFAULT 1,
    scene_number    INTEGER NOT NULL DEFAULT 1,
    hp              INTEGER NOT NULL DEFAULT 100,
    max_hp          INTEGER NOT NULL DEFAULT 100,
    gold            INTEGER NOT NULL DEFAULT 25,
    factions_json   JSONB NOT NULL DEFAULT '[]'::jsonb,
    companions_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    inventory_json  JSONB NOT NULL DEFAULT '[]'::jsonb,
    scars_json      JSONB NOT NULL DEFAULT '[]'::jsonb,
    world_flags_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    turns_played    INTEGER NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS rpg_turns (
    id                   BIGSERIAL PRIMARY KEY,
    user_id              UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    turn_date            DATE NOT NULL,
    source_date          DATE NOT NULL,
    saga_number          INTEGER NOT NULL,
    chapter_number       INTEGER NOT NULL,
    scene_number         INTEGER NOT NULL,
    scene_type           TEXT NOT NULL,
    location             TEXT NOT NULL,
    title                TEXT NOT NULL,
    narrative            TEXT NOT NULL,
    yesterday_hook       TEXT NOT NULL DEFAULT '',
    enemy_json           JSONB,
    ap_earned            INTEGER NOT NULL DEFAULT 1,
    ap_breakdown_json    JSONB NOT NULL DEFAULT '[]'::jsonb,
    options_json         JSONB NOT NULL DEFAULT '[]'::jsonb,
    chosen_option_id     TEXT,
    roll_d20             INTEGER,
    stat_used            TEXT,
    stat_bonus           INTEGER,
    total_roll           INTEGER,
    difficulty           INTEGER,
    outcome              TEXT,
    resolution_narrative TEXT,
    state_deltas_json    JSONB,
    ai_provider          TEXT NOT NULL DEFAULT 'fallback',
    played_at            TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(user_id, turn_date)
);

CREATE INDEX IF NOT EXISTS idx_rpg_turns_user_date
    ON rpg_turns (user_id, turn_date DESC);
