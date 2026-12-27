# SG-08 — Unica query per duplicate e payload attivo

**Stato:** FATTO
**Priorità:** P2
**Area:** `script.generate` / deduplica
**Evidenza:** SubmissionLedger/RecentSubmits in preflight_duplicate_retry.go, sqlite/jobs/recent_submits.go, adapter; preflight_duplicate_ledger_test.go

## Problema
`duplicateRetryProblems` e `activeDuplicatePayloadProblems` eseguono due query separate per progetto, ricalcolano `CanonicalPayloadSHA256` e scandiscono le stesse righe recenti. Inoltre il controllo avviene due volte (preflight e generate).

Evidenza: `preflight_duplicate_retry.go:64-168`.

## Soluzione strutturale
Un solo metodo di lettura che restituisce sia i falliti sia gli attivi/succeeded per progetto, con hash calcolato una volta e cache per-request.

### File: `internal/capabilities/scripts/ports/submission_ledger.go` (o simile)
```go
type SubmissionLedger interface {
    RecentSubmits(ctx context.Context, project string, since time.Time, limit int) ([]SubmissionRecord, error)
}
type SubmissionRecord struct {
    JobID, Status, PayloadSHA256 string
    CreatedAt time.Time
}
```

### File: `internal/capabilities/script/preflight_duplicate_retry.go`
Fondere le due funzioni in:
```go
func (h *HandlerGenerate) duplicateProblems(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, sha string) []GateError
```
- una chiamata `RecentSubmits` per progetto
- un solo passaggio con `switch status`
- output con codici `DUPLICATE_RETRY_LIMIT`, `DUPLICATE_PAYLOAD_ACTIVE`, `DUPLICATE_PAYLOAD_SUCCEEDED`.

### File: adapter SQLite
Implementare `RecentSubmits` con query unica:
```sql
SELECT job_id, status, payload_hash, created_at
FROM jobs
WHERE project = ? AND created_at >= ?
ORDER BY created_at DESC LIMIT ?
```
Aggiungere indice `(project, created_at DESC)` se manca; per payload hash valutare indice parziale.

### File: `handler_generate_handler.go`
Calcolare `sha` una volta e passarlo a preflight e gate; non richiamare `CanonicalPayloadSHA256` nei due helper.

### Test di chiusura
- Conta query: una sola per progetto.
- Stessi codici e messaggi di oggi.
- Test con job attivo, succeeded e due falliti.
