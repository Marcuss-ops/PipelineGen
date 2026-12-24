# LF-09 · 45% dei job su payload duplicati: dedup canonico alla schedulazione

**Stato:** IN CORSO (fix + test verdi, manca evidenza live)
**Priorità:** P1
**Area:** submit API, preflight, store jobs
**Impatto:** 47 job su 105 (22 hash duplicati, max 3 usi) hanno bruciato capacità con
gli stessi byte; il solo guard TP-06 copre i fallimenti, non i duplicati attivi/riusciti.

## Evidenza misurata

- `jobs.db.sqlite` (23–24/12): 105 job `script.generate`, 80 payload hash distinti,
  22 hash duplicati, **47 job** su payload duplicati.
- `internal/capabilities/script/preflight_duplicate_retry.go` implementa solo il limite
  sui tentativi **falliti** (`RecentFailedSubmits`, budget 2/24h, metric
  `script_submit_blocked_duplicate_total`).
- Un payload identico già `QUEUED`/`RUNNING`/`SUCCEEDED` non viene bloccato né deduplicato:
  nascono job paralleli con stessa `payload_sha256` (la `active_key` copre solo lo
  stesso `client_id`/`idempotency_key`).

## Causa radice

1. La deduplica è basata su `client_id + idempotency_key` (indice `idx_jobs_client_idempotency`),
   non sul contenuto canonico (`payload_sha256`) per progetto.
2. Il preflight chiama `RecentFailedSubmits` solo per i terminali falliti; non esiste un
   `RecentSucceededSubmits`/`ActiveSubmitBySHA`.
3. Il client può ri-submittare lo stesso payload con idempotency key diversa.

## Soluzione file-per-file

### 1. Store: ricerca per SHA canonico

`internal/platform/sqlite/jobs/` nuovo metodo:
```go
func (s *SQLiteStore) FindActiveOrRecentByPayloadSHA(ctx context.Context, project, sha string, since time.Time) ([]JobSummary, error)
```
query su `jobs.payload_hash` + `project` + stato in (`QUEUED`,`RUNNING`,`SUCCEEDED`) e
`created_at > since`, indice aggiuntivo in `migrations/sqlite`:
```sql
CREATE INDEX IF NOT EXISTS idx_jobs_project_payload_sha
  ON jobs(project, payload_hash, status, created_at);
```

### 2. Preflight e `/generate`: dedupe e risposta idempotente

`internal/capabilities/script/preflight_duplicate_retry.go`:
```go
func (h *HandlerGenerate) duplicateContentProblems(ctx, env) []string {
    sha := scriptpkg.CanonicalPayloadSHA256(env)
    for _, project := range projects(env) {
        hits, _ := h.payloadLookup.FindActiveOrRecentByPayloadSHA(ctx, project, sha, now-24h)
        switch {
        case hasStatus(hits, "SUCCEEDED"):
            return []string{fmt.Sprintf("DUPLICATE_PAYLOAD_SUCCEEDED: %s ha già un job SUCCEEDED (%s) con payload_sha256=%s", project, hits[0].ID, sha[:16])}
        case hasActive(hits):
            return []string{fmt.Sprintf("DUPLICATE_PAYLOAD_ACTIVE: %s job già in corso (%s) con payload_sha256=%s", project, hits[0].ID, sha[:16])}
        }
    }
    return nil
}
```
- in `collectDuplicateRetryGuard`: aggiungere il nuovo check con codice stabile
  `DUPLICATE_PAYLOAD_ACTIVE` (409/422, `retryable:false`) e `extra.existing_job_id`;
- in `handler_generate.go` (POST /api/script/generate): se esiste un job attivo con stesso
  SHA, **restituire quel job** (200 con `deduplicated:true`, `job_id`) invece di crearne
  un secondo (idempotenza per contenuto).
- metrica: `script_submit_deduplicated_total{outcome="active|succeeded"}` in
  `internal/platform/observability/metrics_scripts.go`.

### 3. Test

- SQLite: indice/query per progetto+SHA; stato SUCCEEDED/ACTIVE.
- Preflight: secondo submit identico → 422 `DUPLICATE_PAYLOAD_ACTIVE` (o dedup 200).
- Integrazione: submit doppio con idempotency key diverse → un solo job creato,
  `script_submit_deduplicated_total` incrementato.

## Criteri di chiusura

- [ ] 0 job duplicati attivi su stessa SHA/progetto per 7 giorni.
- [ ] Il submit duplicato ritorna il job esistente (`deduplicated:true`).
- [ ] Metrica visibile in `/metrics`.

## Implementazione

Implementazione 2026-12-24: nuovo `RecentPayloadSubmits` su SQLite + lettore opzionale `DuplicatePayloadReader`, blocco submit/preflight con `DUPLICATE_PAYLOAD_ACTIVE`/`DUPLICATE_PAYLOAD_SUCCEEDED` e metrica; test script/sqlite verdi.
