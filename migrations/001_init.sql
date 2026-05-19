-- File: migrations/001_init.sql
-- Synthese — Nutrition Service schema (single-DB owner).
-- Keep it minimal: identify the user (sub from JWT) and store their meals.

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE IF NOT EXISTS users (
    id          UUID        PRIMARY KEY,
    email       TEXT        UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS meals (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    items           JSONB       NOT NULL,
    diet_profile    SMALLINT    NOT NULL DEFAULT 0,
    total_kcal      INTEGER     NOT NULL,
    total_protein_g INTEGER     NOT NULL,
    total_carbs_g   INTEGER     NOT NULL,
    total_fats_g    INTEGER     NOT NULL,
    consumed_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_meals_user_consumed_at
    ON meals (user_id, consumed_at DESC);

