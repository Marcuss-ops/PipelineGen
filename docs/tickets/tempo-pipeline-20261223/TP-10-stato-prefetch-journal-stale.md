# TP-10 · Stato prefetch/journal affidabile e diagnosi non fuorviante

**Stato:** PARZIALE — diagnosi esposta da `job_inspect.py` (`006e00008`, `1d7d3812e`); la vista derivata e la scadenza delle issue stanno sul Master/Worker
**Priorità:** P1
**Area:** Master/Worker final job (`VeloxEditiingg/RemoteCodex`, DataServer), journal del Producer, report di stato
**Evidenza:** 23/12 il journal riportava `blocking_reason = worker_prefetch_in_progress`, `prepared_assets = 407 / 422`, `prefetch_issue = prefetch.prefetch_preparation_waiting`, mentre 422/422 asset risultavano verificati e il vero blocco era il **finalizer v1.4.94** (hash del piano cambiato dopo certificazione, commit rifiutato come riuso della chiave idempotente). L'operatore ha passato tempo a cercare l'asset `885b4695…` mancante che non era il problema.

[Indice della wave](00-INDEX.md) · Correlati: [TP-09](TP-09-allineamento-binario-route-capability.md), [TP-08](TP-08-polling-long-poll-ispezione.md), [SG-11](../script-generate-20261220/11-errori-terminali.md)

## Problema

Lo stato mostrato era una fotografia vecchia di un tentativo precedente, non derivata dagli eventi più recenti: `blocking_reason` e `prefetch_issue` non venivano scadute quando arrivava un `TASK_RESULT`/certificazione successiva. In più la causa reale (un rifiuto del finalizer) conviveva nel journal con un blocco prefetch non più vero, e la UI/report mostrava il più vecchio dei due. Questo produce diagnosi sbagliate, ticket sbagliati e attese inutili.

## Dove intervenire

- Master/Worker: calcolo di `blocking_reason`, `prepared_assets/required_assets`, `prefetch_issue` (repo `VeloxEditiingg`, non in `refactored/`)
- Producer: lettura del journal/stato per il report e `job_inspect`
- Eventi e journal: `internal/platform/postgres/...` / storage del journal nel Producer

## Soluzione passo per passo

1. **Stato derivato, non accumulato.** `blocking_reason` deve essere calcolato dall'ultimo evento valido per ciascuna fase (prefetch, certify, finalize, delivery), non scelto per anzianità. Se l'ultimo `TASK_RESULT` dice 422/422 certificati, `prefetch_preparation_waiting` non può più essere il blocco.
2. **Scadenza esplicita delle issue.** Ogni `prefetch_issue` porta `observed_at` e `resolved_by_event_id`. Al primo evento che la risolve viene chiusa; dopo N minuti senza riscontro si marca `stale` e non viene mostrata come causa bloccante.
3. **Un solo blocco attivo con causa primaria.** Il journal espone `blocking_reason` (una sola), `since`, `source_event`, `details` delle cause secondarie in coda. Il report legge quella e non l'ultimo messaggio testuale.
4. **Errori del finalizer in chiaro.** Un rifiuto `idempotency key reused` deve portare `blocking_reason = finalize_commit_rejected` con `plan_hash`, `idempotency_key`, `master_version`; non deve convivere con un vecchio blocco prefetch.
5. **Coerenza contatori.** `prepared_assets` e `required_assets` devono essere ricavati dallo stesso set (per SHA) usato dal gate di prefetch, e mostrare l'elenco degli eventuali mancanti solo se realmente mancanti. `prepared == required` ⇒ prefetch non bloccante.
6. **Journal immutabile + proiezione.** Non riscrivere il journal (perde la storia), ma costruire una vista `state_snapshot` aggiornata a ogni evento. Il Producer legge la vista; il journal resta per il debug.
7. **Test di regressione dal caso reale.** Fixture con: prefetch incompleto, poi certificazione completa, poi finalizer rifiutato per chiave → la vista deve mostrare `finalize_commit_rejected` come unico blocco, `prepared=required=422`, nessuna issue prefetch attiva.
8. **Scadenza lato lettore.** Anche se il Master non espone ancora `stale`, il Producer deve diffidare di un `prefetch_issue` più vecchio dell'ultimo evento di certificazione riuscito.

## Test da aggiungere

- Sequenza eventi del 23/12 → snapshot con causa primaria finalizer.
- Issue prefetch risolta → scompare dalla vista e dall'output di `job_inspect.py`.
- Due cause reali contemporanee → una primaria per priorità esplicita (finalize > delivery > prefetch) e le altre in `details`.
- `prepared/required` coerenti per set di SHA.

```bash
cd refactored
go test ./internal/app/modules/script ./internal/platform/... -run 'Journal|BlockingReason|Prefetch|Snapshot' -count=1
```

## Criteri di chiusura

- [ ] Nessuna diagnosi mostra un blocco prefetch quando il prefetch è completo.
- [ ] `blocking_reason` unico, con `since` e `source_event`, derivato dall'ultimo evento valido.
- [ ] Test di regressione sul caso 23/12 verde.
- [ ] Evidenza live: `job_inspect.py` su un job reale mostra causa primaria e contatori coerenti.

## Non fare

- Non cancellare il journal storico per "pulire": serve alla diagnosi.
- Non decidere il blocco in base all'ordine di arrivo dei messaggi.

## Stato operativo — 2026-12-23

- Lato Producer: `ops/tools/job_inspect.py` mostra blocking reason, prefetch issue, prepared/required e final job in un'unica risposta, riducendo le diagnosi fuorvianti.
- `job_inspect.py --probe-metrics` aggiunge i contatori probe/cache da `/metrics` (commit `1d7d3812e`).
- Ultimo controllo 23/12: nessuna modifica lato Master/Worker (fuori `refactored/`).
- Resta (repo `VeloxEditiingg`): `blocking_reason` derivato dall'ultimo evento valido, scadenza automatica delle issue stale, regressione sul caso 407/422 vs finalizer.

**Commit:** `-` (lato Producer in `006e00008` + `1d7d3812e`) · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.


## Lato Master — 2026-12-24 (`VeloxEditiingg` commit `00c7802e`, rilasciato in v1.4.101 (`66b063d5`))

- `blocking_reason` usa stati finalize precisi (`finalization_queued|running|retry_wait|failed`) e `finalize_commit_rejected` quando il payload riporta `idempotency_key_reused`/`finalize_idempotency_conflict`.
- `prefetch_issue` porta `observed_at` e viene scaduta su evidenza successiva (`prefetch.asset_ready`, `prefetch.prefetch_prepared`, eventi `finalize.*`/`assembly.*`).
- Aggiunta vista derivata `state_snapshot` nella risposta di polling (status, blocking_reason, dispatch_status, future_asset_plan, prefetch_issue, source_event/at).
- Test di regressione aggiunti in `enqueue_persistence_prefetch_test.go` (issue stantia 407/422, stati finalize, snapshot).
