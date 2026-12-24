# TP-06 · Guardia ai retry duplicati per `payload_sha256`

**Stato:** PRONTO (codice+test; live da certificare)
**Priorità:** P0
**Area:** `internal/capabilities/script/preflight_duplicate_retry.go`, `internal/platform/sqlite/jobs/recent_failed_submits.go`, `internal/app/wiring/scriptpreflight/recent_failed_submits.go`, `internal/capabilities/script/handler_generate_handler.go`, `internal/capabilities/script/handler_deps.go`, `internal/app/wiring/wire_script.go`
**Evidenza:** 23/12: **55 submit per 15 famiglie video**, 40 falliti, ~2.362 minuti di job-tempo buttati. Whack Timeline 8 tentativi, Bond/Clips/Saggezza 6 ciascuno, sempre con lo stesso difetto deterministico e lo stesso payload (o quasi).

[Indice della wave](00-INDEX.md) · Correlati: [TP-01](TP-01-preflight-probe-rotta-capability-remota.md), [TP-03](TP-03-soft-floor-clip-only.md), [SG-11](../script-generate-20261220/11-errori-terminali.md), [SG-13](../script-generate-20261220/13-coda.md)

## Problema

Nessuna memoria tra i submit: `submit-and-poll.sh` generava una chiave di idempotenza nuova a ogni lancio, e il server accettava un nuovo job anche quando lo stesso progetto aveva già bruciato due o più tentativi terminali con gli **stessi byte canonici** del payload. Il retry cambiava solo il numero di tentativo, non la causa dell'errore.

## Dove intervenire

- [`preflight_duplicate_retry.go`](../../../internal/capabilities/script/preflight_duplicate_retry.go)
- [`payload_identity.go`](../../../internal/kernel/script/payload_identity.go) — `CanonicalPayloadSHA256`
- [`recent_failed_submits.go`](../../../internal/platform/sqlite/jobs/recent_failed_submits.go)
- [`recent_failed_submits.go` (wiring)](../../../internal/app/wiring/scriptpreflight/recent_failed_submits.go)
- [`handler_generate_handler.go`](../../../internal/capabilities/script/handler_generate_handler.go), [`handler_deps.go`](../../../internal/capabilities/script/handler_deps.go), [`wire_script.go`](../../../internal/app/wiring/wire_script.go)
- [`preflight_duplicate_retry_test.go`](../../../internal/capabilities/script/preflight_duplicate_retry_test.go)

## Soluzione passo per passo

1. **Identità canonica del payload.** `CanonicalPayloadSHA256(env)` calcola lo SHA dei byte canonici (JSON normalizzato, senza campi volatili). Due payload equivalenti devono avere lo stesso SHA anche se cambia l'ordine delle chiavi. Test dedicato.
2. **Budget di tentativi.** `DuplicateRetryWindow = 24h`, `DuplicateRetryMaxAttempts = 2` per `project + payload_sha256`. Al terzo submit con gli stessi byte, il server rifiuta con `DUPLICATE_RETRY_LIMIT` (HTTP 422, `retryable: false`), indicando progetto, SHA troncato, numero tentativi e cosa fare (correggere il payload o attendere).
3. **Doppio punto di applicazione.** La guardia deve girare sia nel preflight (`collectDuplicateRetryGuard` → `report.Errors`) **sia** in `Generate` (`duplicateRetryProblems` → `writeDuplicateRetrySubmissionError`), perché `/generate` è chiamabile direttamente e un gate solo-preflight è aggirabile. Il working tree lo fa.
4. **Fail-closed sul lettore.**
   - reader `nil` → il preflight marca `DuplicateRetry = "unverified"` (non un via libera silenzioso; il wiring di produzione deve sempre fornirlo);
   - errore di lettura → problema bloccante `DUPLICATE_RETRY_UNVERIFIED` nel preflight, 422 nel submit. Non deve mai trasformarsi in un terzo tentativo in coda.
5. **Store dei falliti.** `RecentFailedSubmits(ctx, project, since, limit)` legge i job terminali `FAILED`/`CANCELLED` del progetto con `payload_sha256`, `job_id`, `correlation_id`, `created_at`. Nel working tree esiste l'adapter SQLite; se il Producer di produzione usa PostgreSQL, aggiungere l'adapter PG equivalente e testarlo.
6. **Sblocco legittimo.** Un payload corretto (nuovo SHA) riparte subito, anche se la versione precedente aveva esaurito il budget. Un'evidenza operativa di override (es. flag esplicito autorizzato) deve essere tracciata nel journal del job, non silenziosa.
7. **Allineare `submit-and-poll.sh`.** Il wrapper deve stampare chiaramente lo SHA del payload e, se riceve `DUPLICATE_RETRY_LIMIT`, uscire senza ritentare. Non deve generare automaticamente una chiave nuova per lo stesso file.
8. **Misura.** Contatore `script_submit_blocked_duplicate_total{project}`; criterio ≤ 2 submit per famiglia video finché lo SHA non cambia.

## Test da aggiungere

- Stesso payload, 2 fallimenti terminali → terzo submit rifiutato 422 `DUPLICATE_RETRY_LIMIT`.
- Payload con una modifica sostanziale → nuovo SHA, submit ammesso.
- 2 fallimenti di progetti diversi con lo stesso SHA → nessun blocco incrociato.
- Tentativi più vecchi di 24 h → non contati.
- Reader in errore → blocco fail-closed.
- `CanonicalPayloadSHA256` stabile su riordino chiavi e indentazione.

```bash
cd refactored
go test ./internal/capabilities/script ./internal/kernel/script ./internal/app/wiring/scriptpreflight -run 'DuplicateRetry|PayloadSHA|Canonical' -count=1
```

## Criteri di chiusura

- [ ] Nessuna famiglia video supera 2 submit con lo stesso payload SHA in 24 h.
- [ ] `/generate` diretto è bloccato quanto `/api/script/preflight`.
- [ ] Errore store fail-closed testato.
- [ ] Evidenza live: un terzo submit reale rifiutato con 422 e messaggio leggibile; contatore metrico visibile.

## Non fare

- Non confrontare i payload "a occhio" o per titolo: l'identità è lo SHA canonico.
- Non bloccare per sempre: la finestra di 24 h e il cambio SHA sono le valvole di sblocco.

## Stato operativo — 2026-12-23

- Guardia attiva sia in preflight sia in `/generate` (`DUPLICATE_RETRY_LIMIT`, 422, `retryable:false`), budget 2 tentativi/24h per `project + canonical payload SHA`.
- Aggiunto test dello store SQLite `RecentFailedSubmits` (finestra, progetto, payload canonico, fail-closed) in `internal/platform/sqlite/jobs/recent_failed_submits_test.go`.
- Aggiunta la metrica `script_submit_blocked_duplicate_total` (`internal/platform/observability/metrics_scripts.go`), incrementata sia dal preflight sia da `/generate` (`preflight_duplicate_retry.go`), con test `TestDuplicateRetryGuardCountsBlockedSubmissions` (commit `ab35e32c1`).
- Resta: deploy e un terzo submit reale rifiutato con 422 con la metrica osservata dal vivo.

**Evidenza live 2026-12-24 (server `d4daf1113`):** la guardia è attiva nel binario distribuito (preflight v21/v23 `ok:true` con `SCRIPT_DUPLICATE_OVERLAP` gestito come `ALLOWED` tracciato). Resta il terzo submit reale rifiutato con 422 e la lettura della metrica `script_submit_blocked_duplicate_total`.

**Commit:** `76d0d6ae3` + `ab35e32c1` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok. Test `TestDuplicateRetryGuardCountsBlockedSubmissions` verde.
