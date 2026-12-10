# 05 — Stock: il publish parte solo dopo tutti i cut ed è seriale

**Stato:** **RISOLTO nel codice, deploy preparato e non eseguito** (2026-12-10).
Implementati stream dei cut, consumatore ordinato con finestra, pool upload
configurabile e flag di rollback. Test di overlap, ordine, failure e identità
dei nomi verdi (`go test -race` sul pacchetto stock). Il preflight del deploy
canonico passa, ma l'esecuzione è bloccata da **1 job RUNNING** e dal working
tree sporco per modifiche concorrenti: `make build-server` rifiuta un tree
non pulito. La misura end-to-end su un job stock reale resta da fare dopo il
deploy.

## Misura

Run Belén/Stefano del 2026-12-10 (log del job stock):

| Fase | Belén | Stefano |
|------|-------|---------|
| staging sorgenti | 9m41s (cache fredda) | 4m51s (1 sorgente lenta) |
| cut | parallelo, `max_concurrent_stock_cuts: 3` | idem |
| publish | **1m30s–2m05s** | **1m30s–2m05s** |
| totale | 14m36s | 8m35s |

Il publish è la coda che parte a tagli già finiti: non è sovrapposto né ai cut
né allo staging. Su 120–135 clip costa più di un minuto e mezzo.

## Causa nel codice

1. `boundedSourceCuts`
   (`internal/capabilities/assets/providers/stock/stockpipeline/extract/step_extract_clips.go`)
   esegue tutti i cut e **ritorna solo quando l'ultima sorgente ha finito**.
2. `publishSourceGroups` (stesso file) cicla sui risultati in ordine di piano e
   chiama `publishCuts` per ogni sorgente. Il primo upload Drive parte solo dopo
   che tutte le sorgenti hanno attraversato il cutter.
3. `publishCuts`
   (`.../extract/step_extract_clips_publish.go`) fa scansione, upload pool e
   commit per una sorgente alla volta.
4. `runUploadPool`
   (`.../extract/step_extract_clips_upload.go`) usa
   `const maxDriveUploadWorkers = 3`, quindi anche dentro la singola sorgente
   solo 3 file viaggiano insieme.
5. `boundedSourceCuts` ha già un pool di cut, ma il risultato è un array: non
   esiste un canale “sorgente pronta” che il publish possa consumare.

## Soluzione completa (pipelining ordinato)

Obiettivo: **il primo upload parte appena la prima sorgente ha finito i cut**,
senza perdere l'ordine di commit e senza pubblicare un gruppo parziale.

### Passo 1 — Trasformare i cut in uno stream

In `step_extract_clips.go`, affiancare a `boundedSourceCuts` una variante
`streamSourceCuts` che:

- usa lo stesso worker pool e la stessa `stockSourceCutResult`;
- espone `<-chan sourceCutEvent` con `{groupIndex, result, err}`;
- chiude il canale quando tutte le sorgenti hanno finito o il contesto è
  cancellato;
- mantiene il cancel-on-first-error attuale.

Non cambiare `boundedSourceCuts` subito: aggiungere lo stream e far usare quello
al nuovo percorso, così il rollback è un flag.

### Passo 2 — Consumatore ordinato con finestra limitata

Nuovo `publishPipeline`:

```
inFlight := map[int]sourceCutEvent{}
nextToCommit := 0
window := 2 // sorgenti con upload in corso oltre a quella in commit
```

- riceve gli eventi; per ogni gruppo pronto avvia `scanGroupItems` +
  `runUploadPool` in una goroutine (fase upload, **nessun commit**);
- salva il risultato in `inFlight[groupIndex]`;
- quando `inFlight[nextToCommit]` è pronto, esegue `mergePublishedChunks` +
  `commitPendingGroup` per quel gruppo, poi `nextToCommit++`;
- se un upload fallisce, annulla il contesto, non committa quel gruppo e
  riconcilia i gruppi preparati con `reconcileRetryable` (già esistente);
- se il commit di un gruppo fallisce, i gruppi successivi possono aver già
  caricato file su Drive: restano `PUBLISHED` e il retry li riusa tramite
  `scanGroupItems`/`resumedResults` (idempotenza già garantita da
  `VerifiedArtifact.IdempotencyKey`).

La finestra `window` limita Drive e la memoria: non serve caricare 15 sorgenti
insieme; 2–3 bastano a coprire il tempo del cut.

### Passo 3 — Commit solo in ordine di piano

`commitPendingGroup` resta l'unico punto di commit e viene chiamato solo per
`nextToCommit`. Questo preserva:

- numerazione clip e nomi deterministici;
- accumulatori `segmentCounts`, `groupBuckets`, `contractCounts`;
- la regola “nessun asset committato senza Drive location”.

Non committare in ordine di completamento: due sorgenti possono finire
invertite e cambierebbero gli ordinali.

### Passo 4 — Alzare gli upload per sorgente

Sostituire la costante con un campo configurabile:

```yaml
stock:
  max_concurrent_stock_uploads: 6   # default 6, range 1-8
```

`runUploadPool` legge `runner.Cfg().MaxConcurrentStockUploads` con fallback 6.
Non usare 12: il collo è la quota Drive, non la CPU; 6 è già 2× l'attuale.

### Passo 5 — Test

Nuovo test in `step_extract_clips_pipeline_test.go` con runner fake:

1. **Overlap**: sorgente A (cut veloce) e B (cut lento). Verificare che
   `runUploadPool` di A sia chiamato prima che il cut di B finisca (canale o
   timestamp nel fake).
2. **Ordine commit**: A e B finiscono invertiti; verificare che i commit siano
   A poi B.
3. **Failure**: upload di B fallisce; A è committato, B no; nessun asset di B
   nel repository.
4. **Retry**: dopo il failure, il retry trova i file già caricati e non li
   ricarica (`resumedResults`).
5. **Nomi**: stessi path/ordinali del percorso seriale.

### Passo 6 — Flag e rollback

`VELOX_STOCK_PIPELINE_PUBLISH=0` (default 1) seleziona il percorso seriale
storico. Il flag deve essere letto una volta in `Run`, non dentro il loop.

## Implementazione (2026-12-10)

| Elemento | File |
|---|---|
| Stream dei cut (emette appena una sorgente finisce) | `extract/step_extract_clips.go` (`streamSourceCuts`, `runSourceCut`) |
| Consumatore ordinato con finestra di 3 gruppi | `extract/step_extract_clips_pipeline.go` (`publishPipeline`) |
| Pool upload configurabile (default 6, tetto 8) | `extract/step_extract_clips_upload.go` (`driveUploadWorkerCount`) |
| Knob operatore | `concurrency.max_concurrent_stock_uploads` / `VELOX_CONCURRENT_STOCK_UPLOADS` |
| Rollback senza redeploy | `VELOX_STOCK_PIPELINE_PUBLISH=0` |

Regole mantenute: scan e commit restano sul goroutine consumatore in ordine di
piano; solo `commitPendingGroup` scrive il media SSOT; un errore annulla i cut
non avviati, attende gli upload in volo e il chiamante riconcilia i gruppi
`EXTRACTING` con `reconcileRetryable`.

Test aggiunti in `extract/step_extract_clips_pipeline_test.go`: overlap
upload/cut, commit in ordine di piano, gruppo fallito non committato, nomi e
ordine identici al percorso seriale, limiti del pool upload.

### Deploy e misura

Preflight eseguito il 2026-12-10:

```text
scripts/deploy/pipelinegen_deploy.sh --dry-run   → OK (piano build/restart/identità)
scripts/deploy/pipelinegen_deploy.sh --status    → MATCH (binario su disco == processo)
GET /api/jobs?status=RUNNING                      → count 1 (restart non sicuro)
git status --porcelain                            → tree sporco (build-server rifiuta)
```

Sequenza da eseguire quando il drain è a zero e il tree è pulito:

```bash
cd refactored
scripts/deploy/pipelinegen_deploy.sh
# verifica: sha256(/proc/<MainPID>/exe) == sha256(bin/pipelinegen)
```

Misura del tail sul primo job stock successivo (2+ sorgenti):

```bash
SINCE='2026-12-10 11:00:00'
journalctl -u pipelinegen.service --since "$SINCE" -o short-iso --no-pager \
  | grep -E 'stock\.extract_clips: (source complete|publish start|SUCCEEDED)' \
  | tee /tmp/stock-tail.log
```

```python
import re, sys
from datetime import datetime
rows = []
for line in open('/tmp/stock-tail.log'):
    ts = re.match(r'(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)', line)
    if not ts:
        continue
    t = datetime.fromisoformat(ts.group(1))
    if 'publish start' in line: rows.append((t, 'publish'))
    elif 'source complete' in line: rows.append((t, 'source'))
    elif 'SUCCEEDED' in line: rows.append((t, 'done'))
first_publish = min(t for t, k in rows if k == 'publish')
last_source = max(t for t, k in rows if k == 'source')
done = max(t for t, k in rows if k == 'done')
print('overlap:', first_publish < last_source)
print('tail_s:', (done - last_source).total_seconds())
```

Criteri: `overlap: True` e `tail_s < 30`. Se il log usa il percorso seriale
(`VELOX_STOCK_PIPELINE_PUBLISH=0`) non compare `publish start`: in quel caso la
misura non è valida per questo ticket.

## Criteri di accettazione

- [x] Il primo upload parte mentre una sorgente successiva sta ancora
  tagliando (test `PipelineStartsUploadBeforeSlowCutFinishes`).
- [ ] La coda publish scende da 1m30s–2m05s a **<30 s** — da misurare sul
  prossimo job stock reale; l'unit test prova l'overlap, non il wall time.
- [x] Nessun asset committato senza Drive file; nessun file orfano su Drive
  (il commit resta dopo l'upload; failure test).
- [x] I nomi clip e i metadata sono identici al percorso seriale (test
  `PipelineNamesMatchSerial`).
- [x] Retry dopo failure: zero upload duplicati (percorso `resumedResults` /
  `publishedRowReusable` invariato e coperto dai test esistenti).

## Rischi

- **Memoria**: tenere in volo i risultati dei cut di 2–3 sorgenti può pesare se
  i clip sono grandi; la finestra limita.
- **Drive**: più upload concorrenti possono incontrare rate limit; il publisher
  ha già retry/idempotenza, ma va misurato.
- **Commit**: qualunque scorciatoia che commetta fuori ordine rompe gli
  ordinali; il test 2 è il guardiano.

## Rollback

`VELOX_STOCK_PIPELINE_PUBLISH=0` + restart. I file già caricati restano su
Drive e vengono riusati dal percorso seriale al retry. Per ridurre solo il
Drive: `concurrency.max_concurrent_stock_uploads: 3`.
