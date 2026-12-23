-- 014_media_schema_migrations.sql — ledger DEDICATO al piano media.
--
-- PLANE_INVENTORY.md divergence D2: il piano media PostgreSQL non aveva un
-- ledger. Il nome `schema_migrations` è posseduto dal runner RenderingGen
-- (schema `version TEXT, applied_at`); due ledger con lo stesso nome nello
-- stesso database si annullavano a vicenda (audit 2026-12-23). Questo file
-- crea quindi il ledger separato `media_schema_migrations`, che
-- RunMediaMigrations popola con versione, filename, SHA-256 del DDL,
-- durata e revisione di build. Un checksum registrato che non corrisponde
-- più al DDL embedded fallisce chiuso.
CREATE TABLE IF NOT EXISTS media_schema_migrations (
    version BIGINT PRIMARY KEY,
    migration_id TEXT NOT NULL DEFAULT '',
    filename TEXT NOT NULL,
    checksum_sha256 TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    duration_ms BIGINT NOT NULL DEFAULT 0,
    app_git_sha TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_media_schema_migrations_applied_at
    ON media_schema_migrations (applied_at);
