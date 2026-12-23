-- init-media.sql — bootstrap di produzione gestito da init-media.sh.
--
-- Il primo avvio del volume crea il ruolo bootstrap superuser
-- `pipelinegen_admin` (POSTGRES_USER) e, tramite init-media.sh, il ruolo
-- applicativo non-superuser `pipelinegen` (owner di pipelinegen_media),
-- più le estensioni vector, pgstattuple e pg_stat_statements.
SELECT 1;
