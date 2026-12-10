# 06 — Stock: pipelining `cut → publish` e upload concurrency

**Data:** 2026-12-10
**Priorità:** **P1** — 1 m 30 s – 2 m 05 s di coda dopo i tagli su Belén
**Area:** `internal/capabilities/assets/providers/stock/stockpipeline/extract/`
**Stato:** APERTO

---

## 1. Il problema

Il run Belén (135 clip, 9 sorgenti) impiega 9 m 41 s di staging a freddo e
poi, dopo i tagli, altri **1 m 30 s – 2 m 05 s** prima di chiudere. La causa è
la struttura di `StockExtractClipsStep.Run`:

1. `boundedSourceCuts` taglia **tutte** le sorgenti in parallelo (fino a
   `MaxConcurrentJobs`) e **aspetta che tutte finiscano**
   (`step_extract_clips.go:104-190`);
2. solo allora `publishSourceGroups` parte e pubblica **una sorgente alla
   volta** (`step_extract_clips.go:340-410`);
3. per ogni sorgente, `publishCuts` fa hash → upload pool con
   `maxDriveUploadWorkers = 3` → commit
   (`step_extract_clips.go:49`, `step_extract_clips_publish.go:60-92`).

Quindi il primo upload Drive parte solo dopo l'ultimo taglio, e i 9 gruppi si
susseguono. Il tempo di upload non è sovrapposto a nulla.

## 2. Evidenza verificata

| Fatto | File / riga |
|---|---|
| I tagli aspettano tutti i gruppi | `step_extract_clips.go:104-190` (`wg.Wait()`) |
| La pubblicazione è un `for` sequenziale sui risultati | `step_extract_clips.go:340-410` |
| Upload pool per gruppo = 3 | `step_extract_clips.go:49`; `step_extract_clips_upload.go:47-60` |
| Commit solo dopo tutti gli upload del gruppo | `step_extract_clips_publish.go:60-92` |
| `max_concurrent_stock_cuts: 3` | `config.yaml` sezione `concurrency` |
| Staging già a 6 download | `config.yaml` (`max_concurrent_stock_downloads: 6`) |

## 3. Soluzione: pipeline produttore/consumatore

### Passo 1 — Emettere i gruppi appena pronti

Sostituire `boundedSourceCuts` + `publishSourceGroups` con un'unica fase:

```go
cutResults := make(chan stockSourceCutResult, len(groups))
go runCutWorkers(ctx, groups, stagedBySource, noAudio, cutResults)
// consumatore: publisher pool
```

`runCutWorkers` mantiene il pool attuale (larghezza `MaxConcurrentJobs`,
`MaxParallelCuts` per sorgente), ma invia ogni `stockSourceCutResult` sul canale
**appena** il gruppo finisce, senza aspettare gli altri. Il consumatore avvia
`publishCuts` per quel gruppo mentre le altre sorgenti continuano a tagliare.

### Passo 2 — Publisher pool con upload globale

- `publisherWorkers = 2` gruppi in parallelo (configurabile,
  `VELOX_STOCK_PUBLISH_WORKERS`).
- Sostituire `maxDriveUploadWorkers = 3` per gruppo con un **semaforo globale**
  di 6–8 upload (`VELOX_STOCK_UPLOAD_WORKERS`), condiviso da tutti i gruppi.
  Ogni gruppo mantiene comunque un limite locale per non accodare 135 task in
  una volta.
- Il semaforo globale è la leva per il Drive; se compaiono 429, scendere a 4.

### Passo 3 — Commit deterministico

I commit non sono la parte costosa (~ms), ma `writer.WriteAndEnqueue` potrebbe
non essere thread-safe. Funnel:

- i gruppi pubblicano in concorrenza;
- un **unico goroutine di commit** consuma i `stockPendingCommit` in ordine di
  gruppo e di clip, chiama `commitPendingGroup` e aggiorna i buffer
  `segmentCounts`/`groupBuckets`;
- `writeTimestampGroups` e `finalizeExtractRun` girano solo dopo che tutti i
  gruppi sono pubblicati e committati, con i buffer mergiati in ordine di piano.

In alternativa, se `writer` è dimostrabilmente thread-safe, un mutex attorno a
`commitPendingGroup`; l'ordine di piano resta obbligatorio per nomi e
metadati.

### Passo 4 — Buffer per gruppo

`segmentCounts` e `groupBuckets` oggi sono mappe condivise passate a
`publishCuts`. Con gruppi concorrenti servono:

- una mappa locale per gruppo (`localSegmentCounts`, `localBuckets`);
- merge finale in ordine di `group.index` (stesso ordine del piano), così i
  nomi `clip_NNN` e i timestamp group sono identici alla versione seriale.

### Passo 5 — Gestione errori

Mantenere il contratto attuale: un errore di pubblicazione di un gruppo è
fatale per il run (riconciliazione `reconcileRetryable`), ma:

- annullare i tagli non ancora avviati;
- lasciare finire gli upload già in corso (sono idempotenti) e non committare
  il gruppo incompleto;
- non fare commit parziali: il gruppo è tutto-o-niente.

## 4. Test

1. `step_extract_clips_pipeline_test.go` (nuovo):
   - cutter fake: sorgente A lenta (2 s), sorgente B veloce (50 ms);
   - publisher fake che registra `start(source)` e `end(source)`;
   - asserzione: `start(B)` avviene **prima** di `end(A)`.
2. `step_extract_clips_order_test.go`: con 3 gruppi, `CutPaths`, nomi dei
   segmenti e ordine dei chunk sono identici alla versione seriale.
3. `step_extract_clips_publish_failure_test.go`: un upload fallito su B non
   committa B, annulla A se non ancora partito, e non lascia righe
   `EXTRACTING`.
4. `go test -race ./internal/capabilities/assets/providers/stock/stockpipeline/...`.

## 5. Criteri di accettazione

- [ ] Su Belén (135 clip, 9 sorgenti): la coda dopo lo staging scende da
      **3 m 45 s – 4 m 55 s** a **≤ 2 m 30 s**; il tail di pubblicazione
      (dopo l'ultimo taglio) ≤ 30 s.
- [ ] Il primo upload Drive parte mentre almeno una sorgente sta ancora
      tagliando (prova nei log: timestamp `source complete` vs `upload start`).
- [ ] Nomi, ordine e `folder_id` dei 135 file sono identici alla baseline.
- [ ] Nessun file duplicato su Drive; `verified`/`published` coerenti.
- [ ] `go test -race` verde.

## 6. Rollback

Env `VELOX_STOCK_PUBLISH_WORKERS=1` + `VELOX_STOCK_UPLOAD_WORKERS=3` riporta
al comportamento seriale senza redeploy. Se il problema è il Drive, ridurre
solo gli upload.

## 7. Rischi

- **Rate limit Drive.** 6–8 upload concorrenti possono produrre 429; il
  publisher deve rispettare il `Retry-After` e il semaforo è la valvola.
- **Memoria.** Due gruppi in pubblicazione tengono in vita i percorsi dei clip
  e i buffer; su 15 clip da 4 s sono pochi MB, ma su sorgenti lunghe va
  misurato.
- **Determinismo.** Se il merge dei buffer non è in ordine di piano, i nomi
  cambiano e la cache Drive si rompe. Il test 2 è obbligatorio.
- **Commit concorrenti.** Se si sceglie il mutex invece del goroutine unico,
  verificare che `WriteAndEnqueue` non apra una transazione annidata o condivida
  stato non protetto.
