-- Extensions requerides
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 1. Configuració global del sistema (ex: claus VAPID auto-generades)
CREATE TABLE IF NOT EXISTS system_settings (
    key TEXT PRIMARY KEY,
    value JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Usuaris del sistema (master + N usuaris)
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) UNIQUE NOT NULL,
    name VARCHAR(150) NOT NULL,
    password_hash TEXT NOT NULL,
    role VARCHAR(20) NOT NULL DEFAULT 'user' CHECK (role IN ('master', 'user')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Refresh tokens persistents per a sessió mòbil PWA
CREATE TABLE IF NOT EXISTS refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_id ON refresh_tokens (user_id);

-- 4. Perfil, objectius i preferències editables per usuari (font única de veritat)
CREATE TABLE IF NOT EXISTS user_settings (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    sex VARCHAR(20),
    age INTEGER,
    height_cm INTEGER,
    initial_weight_kg NUMERIC(5,2),
    initial_body_fat_pct NUMERIC(4,1),
    goal_summary TEXT,
    milestones JSONB NOT NULL DEFAULT '[]'::jsonb,
    kcal_target INTEGER NOT NULL DEFAULT 2100,
    protein_g_target INTEGER NOT NULL DEFAULT 180,
    carbs_g_target INTEGER NOT NULL DEFAULT 185,
    fat_g_target INTEGER NOT NULL DEFAULT 70,
    steps_target INTEGER NOT NULL DEFAULT 7500,
    strength_sessions_target INTEGER NOT NULL DEFAULT 4,
    timezone VARCHAR(64) NOT NULL DEFAULT 'Europe/Madrid',
    reminders_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    reminders_paused_until DATE,
    reminder_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. Credencials i estat de salut de les integracions per usuari (xifrades AES-256-GCM)
CREATE TABLE IF NOT EXISTS user_integrations (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    hevy_api_key_enc TEXT,
    hevy_last_sync_at TIMESTAMPTZ,
    hevy_last_error TEXT,
    garmin_email VARCHAR(255),
    garmin_password_enc TEXT,
    garmin_last_sync_at TIMESTAMPTZ,
    garmin_last_error TEXT,
    garmin_mfa_pending BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. Mètriques corporals i fotos de progrés (claus R2 privades)
CREATE TABLE IF NOT EXISTS body_metrics (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    recorded_at DATE NOT NULL,
    weight_kg NUMERIC(5,2),
    waist_cm NUMERIC(5,1),
    body_fat_est_pct NUMERIC(4,1),
    body_fat_range VARCHAR(30),
    front_photo_key TEXT,
    side_photo_key TEXT,
    ai_visual_analysis TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, recorded_at)
);

CREATE INDEX IF NOT EXISTS idx_body_metrics_user_date ON body_metrics (user_id, recorded_at DESC);

-- 7. Plantilles d'àpats editables per usuari (importables des de data/meal_templates.json)
CREATE TABLE IF NOT EXISTS meal_templates (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    meal_type VARCHAR(20) NOT NULL CHECK (meal_type IN ('breakfast', 'lunch', 'snack', 'dinner', 'other')),
    code VARCHAR(40),
    name VARCHAR(150) NOT NULL,
    description TEXT NOT NULL,
    components JSONB,
    kcal INTEGER NOT NULL,
    protein_g NUMERIC(5,1) NOT NULL,
    carbs_g NUMERIC(5,1) NOT NULL,
    fat_g NUMERIC(5,1) NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_meal_templates_user_type ON meal_templates (user_id, meal_type);

-- 8. Equivalències de carbohidrats en pes cuit editables per usuari
CREATE TABLE IF NOT EXISTS carb_equivalents (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    food VARCHAR(150) NOT NULL,
    raw_g INTEGER,
    cooked_g VARCHAR(50) NOT NULL,
    visual TEXT,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_carb_equivalents_user_id ON carb_equivalents (user_id);

-- 9. Registre d'àpats i macros
CREATE TABLE IF NOT EXISTS meals (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    eaten_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    meal_type VARCHAR(20) NOT NULL CHECK (meal_type IN ('breakfast', 'lunch', 'snack', 'dinner', 'other')),
    template_id BIGINT REFERENCES meal_templates(id) ON DELETE SET NULL,
    user_description TEXT,
    photo_key TEXT,
    kcal INTEGER NOT NULL,
    protein_g NUMERIC(5,1) NOT NULL,
    carbs_g NUMERIC(5,1) NOT NULL,
    fat_g NUMERIC(5,1) NOT NULL,
    ai_raw_json JSONB,
    is_verified BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_meals_user_eaten_at ON meals (user_id, eaten_at DESC);

-- 10. Rutina setmanal editable per usuari (importable des de data/workout_plan.json)
CREATE TABLE IF NOT EXISTS workout_plans (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day_of_week VARCHAR(15) NOT NULL CHECK (day_of_week IN ('monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday')),
    name VARCHAR(150) NOT NULL,
    session_type VARCHAR(20) NOT NULL DEFAULT 'strength' CHECK (session_type IN ('strength', 'cardio', 'rest', 'other')),
    duration_minutes INTEGER NOT NULL DEFAULT 45,
    default_rir VARCHAR(20),
    exercises JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, day_of_week)
);

-- 11. Entrenaments sincronitzats (Hevy, Garmin i fusionats per dia/hora)
CREATE TABLE IF NOT EXISTS workouts (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source VARCHAR(20) NOT NULL CHECK (source IN ('hevy', 'garmin', 'merged')),
    external_id VARCHAR(120) NOT NULL,
    hevy_external_id VARCHAR(120),
    garmin_external_id VARCHAR(120),
    activity_type VARCHAR(50),
    started_at TIMESTAMPTZ NOT NULL,
    ended_at TIMESTAMPTZ,
    duration_minutes INTEGER,
    title VARCHAR(150),
    total_volume_kg NUMERIC(10,2),
    avg_hr INTEGER,
    calories_burned INTEGER,
    raw_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    garmin_payload JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, external_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_workouts_user_hevy_ext
    ON workouts (user_id, hevy_external_id)
    WHERE hevy_external_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_workouts_user_garmin_ext
    ON workouts (user_id, garmin_external_id)
    WHERE garmin_external_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_workouts_user_started_at ON workouts (user_id, started_at DESC);

-- 12. Activitat diària (Garmin Daily Summary)
CREATE TABLE IF NOT EXISTS daily_activity (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    activity_date DATE NOT NULL,
    steps INTEGER NOT NULL DEFAULT 0,
    active_kcal INTEGER NOT NULL DEFAULT 0,
    sleep_minutes INTEGER,
    resting_hr INTEGER,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, activity_date)
);

-- 13. Sessions de Xat Coach
CREATE TABLE IF NOT EXISTS chat_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(150) NOT NULL DEFAULT 'Nova conversa',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_chat_sessions_user_updated ON chat_sessions (user_id, updated_at DESC);

-- 14. Historial de missatges del Xat Coach
CREATE TABLE IF NOT EXISTS chat_messages (
    id BIGSERIAL PRIMARY KEY,
    session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(15) NOT NULL CHECK (role IN ('user', 'assistant', 'tool')),
    content TEXT NOT NULL,
    tool_calls JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_chat_messages_session_created ON chat_messages (session_id, created_at ASC);

-- 15. Subscripcions Web Push per dispositiu
CREATE TABLE IF NOT EXISTS push_subscriptions (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL UNIQUE,
    p256dh TEXT NOT NULL,
    auth_secret TEXT NOT NULL,
    user_agent TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_push_subscriptions_user_id ON push_subscriptions (user_id);

-- 16. Registre de deduplicació de recordatoris enviats
CREATE TABLE IF NOT EXISTS notification_logs (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    notification_type VARCHAR(40) NOT NULL,
    scheduled_date DATE NOT NULL,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, notification_type, scheduled_date)
);
