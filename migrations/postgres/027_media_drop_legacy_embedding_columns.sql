-- 027_media_drop_legacy_embedding_columns.sql
-- The legacy JSON embedding columns on media_assets duplicated the canonical
-- pgvector surface (media_embeddings) and were still written by the retired
-- PersistEmbeddingJSON path. The application now writes only media_embeddings;
-- the redundant columns are dropped (audit 2026-12-23, ticket 07).
ALTER TABLE media_assets
    DROP COLUMN IF EXISTS embedding_json,
    DROP COLUMN IF EXISTS transcript_embedding,
    DROP COLUMN IF EXISTS visual_embedding,
    DROP COLUMN IF EXISTS audio_embedding;
