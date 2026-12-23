-- 031_outbox_status_superseded.sql
-- The 028 status CHECK omitted the terminal statuses the worker actually
-- writes: 'superseded' (MarkSuperseded on retired assets) and the historical
-- 'dead' spelling (event.OutboxStatusDeadLegacy). Recreate the constraint
-- with the canonical OutboxLifecycleStatuses set (audit 2026-12-23, ticket 11).
ALTER TABLE outbox_events DROP CONSTRAINT IF EXISTS outbox_events_status_check;
ALTER TABLE outbox_events ADD CONSTRAINT outbox_events_status_check
    CHECK (status IN ('pending','processing','completed','dead_letter','superseded','dead')) NOT VALID;
ALTER TABLE outbox_events VALIDATE CONSTRAINT outbox_events_status_check;
