-- Sistema de gamificació RPG multi-usuari (perfils, historial, dies flexibles, trofeus, botiga de recompenses i missions setmanals)

CREATE TABLE IF NOT EXISTS gamification_profiles (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    total_xp INTEGER NOT NULL DEFAULT 0,
    level INTEGER NOT NULL DEFAULT 1,
    rc_balance INTEGER NOT NULL DEFAULT 0,
    shields INTEGER NOT NULL DEFAULT 0,
    str_score INTEGER NOT NULL DEFAULT 50,
    end_score INTEGER NOT NULL DEFAULT 50,
    vit_score INTEGER NOT NULL DEFAULT 50,
    rec_score INTEGER NOT NULL DEFAULT 50,
    int_score INTEGER NOT NULL DEFAULT 50,
    tracking_streak INTEGER NOT NULL DEFAULT 0,
    best_tracking_streak INTEGER NOT NULL DEFAULT 0,
    last_settled_date DATE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS gamification_ledger (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_date DATE NOT NULL,
    event_key VARCHAR(120) NOT NULL,
    category VARCHAR(20) NOT NULL,
    title VARCHAR(140) NOT NULL,
    description TEXT,
    xp_delta INTEGER NOT NULL DEFAULT 0,
    rc_delta INTEGER NOT NULL DEFAULT 0,
    str_delta INTEGER NOT NULL DEFAULT 0,
    end_delta INTEGER NOT NULL DEFAULT 0,
    vit_delta INTEGER NOT NULL DEFAULT 0,
    rec_delta INTEGER NOT NULL DEFAULT 0,
    int_delta INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, event_key)
);

CREATE INDEX IF NOT EXISTS idx_gamification_ledger_user_date
    ON gamification_ledger (user_id, event_date DESC, id DESC);

CREATE TABLE IF NOT EXISTS gamification_flex_days (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    flex_date DATE NOT NULL,
    source VARCHAR(20) NOT NULL,
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, flex_date)
);

CREATE TABLE IF NOT EXISTS gamification_achievements (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code VARCHAR(60) NOT NULL,
    unlocked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, code)
);

CREATE TABLE IF NOT EXISTS gamification_rewards (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(120) NOT NULL,
    description TEXT,
    cost_rc INTEGER NOT NULL CHECK (cost_rc > 0),
    grants_flex_day BOOLEAN NOT NULL DEFAULT FALSE,
    icon VARCHAR(30) NOT NULL DEFAULT 'gift',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    times_redeemed INTEGER NOT NULL DEFAULT 0,
    last_redeemed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_gamification_rewards_user_active
    ON gamification_rewards (user_id, is_active, cost_rc);

CREATE TABLE IF NOT EXISTS gamification_weekly_missions (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    week_start DATE NOT NULL,
    code VARCHAR(60) NOT NULL,
    category VARCHAR(20) NOT NULL,
    title VARCHAR(140) NOT NULL,
    description TEXT NOT NULL,
    target_value INTEGER NOT NULL,
    current_value INTEGER NOT NULL DEFAULT 0,
    reward_xp INTEGER NOT NULL,
    reward_rc INTEGER NOT NULL,
    stat_bonus INTEGER NOT NULL DEFAULT 5,
    completed_at TIMESTAMPTZ,
    UNIQUE (user_id, week_start, code)
);
