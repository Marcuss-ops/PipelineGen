# 02 — Outbox media seriale: la coda post-estrazione da 2 minuti

**Stato:** RISOLTO nel codice, da validare su un job reale.

## Sintomo misurato

Sauce Walka (28 clip): estrazione terminata alle 09:26:31, job `SUCCEEDED` alle
09:28:32 → **2m01s** dopo l'ultimo taglio. OTF Jam (20 clip): 09:39:00 →
09:39:20 → **20 s**. Il tempo cresce con il numero di clip, non con la durata.

## Causa

`PostgresIndexWorker.Run` rivendica un batch di 32 eventi
(`ClaimBatch`) e `processClaims` li eseguiva **in un unico loop seriale**.
Ogni evento può contenere:

- enrichment Ollama (~5 s),
- upload Drive del `.mp4` e del sidecar `.txt` (~3,5–5 s per clip),
- embedding/index write.

Il job clip resta in `AwaitDelivery` finché tutti gli eventi non sono terminali;
quindi la serializzazione dell'outbox diventa direttamente la coda del job.
Il commento in `outbox_worker.go` diceva “batch” ma il batch ottimizzava solo la
lettura di `search_text`, non l'esecuzione.

## Soluzione applicata

`internal/platform/postgres/media/outbox_worker.go`:

- nuovo campo `outboxConcurrency` (default `DefaultOutboxConcurrency = 4`);
- `WithOutboxConcurrency(n)` per override (n<1 ignorato, 1 = comportamento
  storico seriale);
- `processClaims` divide il batch in **corsie ordinate per aggregate ID**:
  tutti gli eventi dello stesso asset finiscono nella stessa corsia e restano
  in ordine; asset diversi corrono in parallelo;
- helper puri `partitionOutboxClaims` / `outboxLaneFor` (FNV-1a
  sull'aggregate ID);
- log degli errori raccolti e stampati in ordine di claim dopo il join, così un
  `Logger` di test non thread-safe non viene chiamato da più goroutine;
- `processClaim` estratto per riusare la stessa dispatch logic.

Wiring: `internal/app/wiring/buildbundle/build_bundles_process.go` legge
`VELOX_MEDIA_OUTBOX_CONCURRENCY` (default 4).

## Perché corsie per aggregate e non un pool semplice

Un pool semplice può consegnare `drive.delivery` prima dell'evento di
enrichment dello stesso clip. Le corsie per aggregate preservano l'ordine
per-asset senza rinunciare al parallelismo tra clip. È la stessa proprietà che
il vecchio loop seriale garantiva, ma limitata al singolo aggregate.

## Verifica

```bash
go test ./internal/platform/postgres/media/ -run TestPartitionOutboxClaims -count=1
go build ./internal/platform/postgres/media/ ./internal/app/wiring/buildbundle/
```

Risultato: test OK, build OK, server ricostruito e `ready`.

Test aggiunti in `outbox_worker_concurrency_test.go`:

1. stesso aggregate → stessa corsia;
2. claim nil ignorati;
3. ordine interno alla corsia preservato;
4. lane singola = tutti in un bucket.

## Validazione su job (accettazione)

Rilanciare un job da 20–28 clip e misurare:

```
t_estrazione_fine = ultimo evento "Extracting clips: N/N"
t_succeeded       = "YouTube clip extraction completed"
```

Criterio: la differenza scende sotto **45 s** per 28 clip (da 2m01s). Se non
scende, controllare:

- `VELOX_MEDIA_OUTBOX_CONCURRENCY` nel processo (deve essere 4 o più);
- backlog `outbox_events` per tipo;
- latenza Ollama (`VELOX_CONCURRENT_OLLAMA_CALLS=3`) e Drive.

## Tuning

| Valore | Effetto |
|--------|---------|
| 1 | seriale storico, rollback immediato |
| 4 | default, ~4× sulla coda, carico Ollama sostenibile |
| 6–8 | solo se Ollama e Drive reggono; il batch è al massimo 32 |

Non alzare oltre il numero di clip del batch: le corsie vuote non fanno lavoro.

## Rollback

`VELOX_MEDIA_OUTBOX_CONCURRENCY=1` nell'ambiente del servizio, poi restart.
Nessuna migrazione o dato da riconciliare: le corsie cambiano solo l'ordine di
esecuzione, non il formato degli eventi.

## Rischio residuo

La concorrenza è per processo. Se in futuro girassero due worker sullo stesso
database, `FOR UPDATE SKIP LOCKED` evita la doppia presa ma non coordina il
carico Ollama; in quel caso il limite va messo sull'adapter Ollama, non qui.
