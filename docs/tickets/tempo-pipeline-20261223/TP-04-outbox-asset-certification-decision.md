# TP-04 · Outbox: handler/ack per `asset.certification.decision`

**Stato:** PRONTO (codice+test; live 24h da osservare)
**Priorità:** P0
**Area:** `internal/platform/postgres/media/outbox_ack_handler.go`, `internal/platform/postgres/media/committer.go`, `internal/platform/postgres/media/outbox.go`, `internal/kernel/event/identities.go`, `internal/kernel/event/registry.go`, `internal/app/wiring/buildbundle/build_outbox_handlers.go`
**Evidenza:** **15.290 errori al giorno** nel worker media outbox: `no handler registered for event type "asset.certification.decision"`. Il committer emette l'evento a ogni ri-commit di certificazione (`committer.go:401`), ma nessun consumer era registrato: il worker ritentava all'infinito.

[Indice della wave](00-INDEX.md) · Correlati: [TP-10](TP-10-stato-prefetch-journal-stale.md)

## Problema

`PostgresAssetCommitter.CommitTxRaw` accoda nella stessa transazione un evento di audit `asset.certification.decision` con chiave idempotente. L'effetto (la decisione di certificazione) è già persistito nella riga asset: l'evento non ha lavoro da fare. Senza handler registrato il worker dell'outbox lo riprende in loop, produce migliaia di errori al giorno, sporca le metriche e maschera i guasti veri.

In più il tipo evento era una stringa letterale duplicata (`"asset.certification.decision"`) e non passava per il registro eventi, quindi il buco non si vedeva in compilazione.

## Dove intervenire

- [`outbox_ack_handler.go`](../../../internal/platform/postgres/media/outbox_ack_handler.go) — nuovo `AckOnlyOutboxHandler`
- [`committer.go`](../../../internal/platform/postgres/media/committer.go) — usa la costante evento
- [`outbox.go`](../../../internal/platform/postgres/media/outbox.go) — costante `EventAssetCertificationDecision`
- [`identities.go`](../../../internal/kernel/event/identities.go), [`registry.go`](../../../internal/kernel/event/registry.go) — identità evento registrata
- [`build_outbox_handlers.go`](../../../internal/app/wiring/buildbundle/build_outbox_handlers.go) — registrazione handler e retention metrics
- [`outbox_ack_handler_test.go`](../../../internal/platform/postgres/media/outbox_ack_handler_test.go)

## Soluzione passo per passo

1. **Costante evento unica.** `event.AssetCertificationDecision` nel kernel event; `pgmedia.EventAssetCertificationDecision` la esporta; il committer e il wiring usano solo la costante. Zero stringhe letterali.
2. **Handler ack-only.** `AckOnlyOutboxHandler.Handle` ritorna `nil` e il worker marca l'evento completato. È il comportamento giusto perché la decisione è già durevole nella stessa transazione: l'evento è un record di audit, non un comando.
3. **Registrazione fail-closed nel wiring.** In `registerPostgresMediaOutboxHandlers`, `worker.RegisterHandler(EventAssetCertificationDecision, &AckOnlyOutboxHandler{...})`; una doppia registrazione è un errore di composizione e blocca il boot. Aggiungere il tipo alla lista passata a `WithRetentionMetrics`.
4. **Test di composizione.** Un test che costruisce il bundle outbox e verifica che *ogni* tipo emesso dal committer media abbia un handler registrato. Il buco di oggi sarebbe stato colto in CI.
5. **Pulizia degli eventi accumulati.** Dopo il deploy, verificare che la coda outbox non abbia più righe `asset.certification.decision` in retry: se ce ne sono, l'ack handler le completa al primo giro. Non cancellarle a mano.
6. **Metrica di guardia.** Esportare `outbox_unhandled_event_total{type}` e aggiungere un alert se > 0 per 5 minuti.
7. **Verifica in produzione.** Dopo il deploy: `journalctl` del worker media outbox senza `no handler registered for event type` per 24 h, e contatore errori a zero.

## Test da aggiungere

- `AckOnlyOutboxHandler` su claim valido → nil, stato completed.
- Wiring: handler registrato per `asset.certification.decision`, retention metrics aggiornata.
- Doppia registrazione → errore.
- Committer: l'evento usa il tipo canonico e la chiave idempotente resta stabile.

```bash
cd refactored
go test ./internal/platform/postgres/media ./internal/kernel/event ./internal/app/wiring/buildbundle -count=1
```

## Criteri di chiusura

- [ ] Zero errori `no handler registered for event type` in 24 h di log del worker.
- [ ] Ogni tipo emesso dal committer ha un handler verificato da test di composizione.
- [ ] Retention metrics includono il tipo.
- [ ] Evidenza live: conteggio errori outbox prima/dopo il deploy.

## Non fare

- Non rimuovere l'evento di audit: serve come traccia della decisione di certificazione.
- Non rispondere con un handler che fa lavoro vero: la decisione è già nel database.

## Stato operativo — 2026-12-23

- `AckOnlyOutboxHandler` + costante `event.AssetCertificationDecision` + registrazione fail-closed in `build_outbox_handlers.go`.
- Test di composizione esteso in `outbox_media_registration_test.go` per `pgmedia.EventAssetCertificationDecision`; test unitario in `outbox_ack_handler_test.go`.
- Resta: deploy e 24h di log outbox senza `no handler registered for event type`.

**Evidenza live 2026-12-24:** server `d4daf1113` attivo dalle 07:35 UTC; `journalctl -u pipelinegen --since "2026-12-24 00:00" | grep -c asset.certification.decision` → **0** (nessun errore `no handler registered`). La finestra di 24 h si completa domani mattina; fino ad allora il ticket resta PRONTO.

**Commit:** `eb13b53e9` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.


## Aggiornamento verifica — 2026-12-24 08:00 UTC

- Deploy attivo `d4daf1113` (23/12 20:06Z, riavvio 24/12 07:35Z).
- `journalctl -u pipelinegen.service` dal 23/12 20:06Z al 24/12 08:00Z: **0** occorrenze di `no handler registered for event type`.
- Finestra 24h completa alle 20:06Z del 24/12; il criterio si spunta a fine finestra se resta 0.
