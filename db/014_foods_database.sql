-- Base de dades local d'aliments (BEDCA + aliments afegits per l'usuari amb seguiment d'origen)
CREATE TABLE IF NOT EXISTS foods (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NULL REFERENCES users(id) ON DELETE CASCADE,
    source TEXT NOT NULL CHECK (source IN ('bedca', 'usda', 'ai_inferred', 'manual')),
    bedca_id INT NULL UNIQUE,
    usda_fdc_id INT NULL,
    name_es TEXT NOT NULL,
    name_en TEXT NOT NULL DEFAULT '',
    search_text TEXT NOT NULL,
    edible_portion DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    kcal_per_100g DOUBLE PRECISION NOT NULL DEFAULT 0,
    protein_per_100g DOUBLE PRECISION NOT NULL DEFAULT 0,
    carbs_per_100g DOUBLE PRECISION NOT NULL DEFAULT 0,
    fat_per_100g DOUBLE PRECISION NOT NULL DEFAULT 0,
    fiber_per_100g DOUBLE PRECISION NULL,
    sugar_per_100g DOUBLE PRECISION NULL,
    sat_fat_per_100g DOUBLE PRECISION NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_foods_user_id ON foods(user_id);
CREATE INDEX IF NOT EXISTS idx_foods_source ON foods(source);
CREATE INDEX IF NOT EXISTS idx_foods_search_text ON foods(search_text);
