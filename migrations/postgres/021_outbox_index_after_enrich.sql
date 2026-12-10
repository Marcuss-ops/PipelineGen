-- 021_outbox_index_after_enrich.sql — index the enriched snapshot, not the
-- freshly committed row.
--
-- A YouTube clip commit writes metadata.enrich.requested and
-- asset.index.requested in the SAME transaction. The outbox worker used to be
-- free to claim the index first, so the semantic snapshot could be embedded
-- before enrichment wrote search_text: the text channel then held the raw
-- text, and the delivery barrier observed INDEXED while enrichment was still
-- running.
--
-- The claim now carries `NOT EXISTS (pending|processing enrich for the same
-- aggregate)`. This partial index makes that predicate an index scan instead
-- of a per-candidate table scan, and it only covers the handful of rows that
-- are actually pending enrichment.
CREATE INDEX IF NOT EXISTS idx_outbox_enrich_pending_aggregate
ON outbox_events (aggregate_id)
WHERE event_type = 'metadata.enrich.requested'
  AND status IN ('pending', 'processing');
