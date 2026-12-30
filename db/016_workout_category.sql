-- Explicit user override for workout categorization (strength vs cardio).
-- NULL = auto-classified from source/activity_type. Re-syncs never overwrite this column.
ALTER TABLE workouts
  ADD COLUMN IF NOT EXISTS category TEXT CHECK (category IN ('strength', 'cardio'));
