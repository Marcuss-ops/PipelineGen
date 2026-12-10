# 12 — Test 4: i sottotitoli tengono il job al 95%, delivery seriale per asset

**Data:** 2026-12-10
**Priorità:** **P0** — il tail di delivery è >10 min contro il target di 25 s
**Area:** `texttracks.materialize`, `backfill_subtitles_delivery`,
`drive/publisher`, post-delivery
**Stato:** **RISOLTO nel codice** (`52320b2ac`); misura E2E da rifare sul binario nuovo

---

## 1. Evidenza

Job E2E: `job_1796902966997532976_890dc7de`
(20 clip, `probe=false`, `register=true`, delivery reale su sottocartella
`20261210-final-acceptance-e2e`).

```text
11:45:44  Extracting clips: 20/20 segments done
11:45:44  inizio post-delivery
11:51:24  texttracks.materialize.subtitles_delivered asset=…844_855…
11:51:36  texttracks.materialize.subtitles_delivered asset=…396_455…
11:51:44  texttracks.materialize.subtitles_delivered asset=…405_414…
11:51:57  texttracks.materialize.subtitles_delivered asset=…893_967…
11:56+   status=RUNNING progress=95, ancora nessun terminale
```

Ogni asset produce:

```text
texttracks.subtitles: aligned translated cues with per-cue translation
texttracks.subtitles: aligned translated cues onto source timing
drive upload verified (2 file per asset)
delivery: file published (destination=clip_metadata)
texttracks.materialize.subtitles_delivered delivered=2 failed=0
```

I due upload vanno in `youtube_subtitles/Q3FOSF662C0`
(`folder_id=1G8WxLOy6cYqNytdQha03oNqS85aNoJ1K`). Il lavoro è **sequenziale per
asset**: 20 asset × ~10–20 s = 3–6+ minuti, e il job resta al 95% fino
all’ultimo.

## 2. Impatto

- Il Test 4 non può passare: il target `Post/Delivery ≤ 25 s` è superato di
  oltre un ordine di grandezza.
- Il job occupa la corsia e impedisce il drain per i test successivi
  (Test 5 stock).
- La causa non è il cut (20/20 in ~2 min) né l’outbox media: è la
  materializzazione dei sottotitoli, che non è parallelizzata.

## 3. Procedura completa

### Passo 1 — Confermare il set

```bash
cd refactored
./scripts/with-velox-auth bash -c '
  curl -sS "$VELOX_BASE_URL/api/jobs/job_1796902966997532976_890dc7de/full" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
' > /tmp/e2e_full.json
jq '{status, progress, current_stage, result: .result.delivery}' /tmp/e2e_full.json
```

Estrarre i timestamp di `texttracks.materialize.subtitles_delivered` per
asset: la distanza tra il primo e l’ultimo è il tail reale.

### Passo 2 — Parallelizzare per asset

Il materializer deve processare **N asset in parallelo** con un pool bounded
(4–6), non un ciclo seriale:

- un worker per asset;
- `errgroup`/`semaphore` con cancellazione al primo errore;
- idempotenza per asset (`asset_id` + lingua) già presente;
- nessun ordine richiesto tra asset (i file sono indipendenti).

Se il materializer è invocato sincrono dentro `process_segment`, spostarlo su
un evento outbox per asset (`texttracks.materialize`) e lasciare che il pool
lo consumi. Il commit del media resta dove è; qui si scrivono solo i sidecar
dei sottotitoli.

### Passo 3 — Ridurre le chiamate Drive

Oggi ogni asset fa **2 upload** (probabilmente due lingue/formati). Valutare:

- batch upload nella stessa cartella;
- riuso della cartella `youtube_subtitles/<video>` (già risolta) senza
  `GetOrCreate` per asset;
- se i due file sono per la stessa lingua in formati diversi, caricarli in
  parallelo dentro l’asset.

### Passo 4 — Metriche e test

- aggiungere `texttracks.materialize.duration_ms` per asset e per job;
- test con 20 asset fake: il pool deve completare in ≤25 s con 4 worker;
- test di idempotenza: retry non ricarica i file già presenti;
- test di failure: un asset fallito non blocca gli altri e il job riporta
  `failed>0`.

### Passo 5 — Criterio di chiusura

- [ ] Il job E2E arriva a `SUCCEEDED`.
- [ ] `Post/Delivery` (ultimo clip → terminale) ≤ 25 s.
- [ ] `delivery.drive.failed=0`, `delivery.index.failed=0`,
  `delivery.terminal=true`.
- [ ] 20/20 asset con `subtitles_delivered delivered=2 failed=0`.
- [ ] Il Test 5 stock può partire senza la corsia occupata.

## 3-bis. Datapoint indipendente (2026-12-10 11:51–12:04)

Job `job_1796903512702012512_0d8e35b3`: 18 clip nuove su `xqUHX9QWUeI`
(finestre +5 s), destinazione `Clips/_bench_20261205` (`15CViufK…`).

```text
11:59:49  18/18 tagli fatti; 2 batch asset.text.materialize accodati (9+9)
12:00:30  job SUCCEEDED (drive+index terminali, 41 s dopo l'ultimo taglio)
12:03:57  i 2 batch sono ancora QUEUED (job_…29de10eb, job_…d207c8ef)
```

- Drive: 18/18 `completed`, 1 tentativo, `drive.failed=0`.
- Indice: 54/54 `completed` (3 eventi per asset), `index.failed=0`.
- Sidecar transcript: 18/18 consegnati, 0 miss ASR.
- Post-delivery del job: **41 s**, sopra il target di 25 s ma lontano dai
  >10 min del job `890dc7de`.
- I sottotitoli non sono partiti: la corsia `asset.text.materialize` era
  occupata dal job `890dc7de`. Non è un difetto nuovo, è la stessa corsia
  seriale; il datapoint serve a dimensionare il fix del passo 2.

## 4. Esito implementazione (2026-12-10)

Commit: `52320b2ac` — `perf(texttracks): materializzare il batch con un pool
di quattro worker`.

`handleBatch` in `internal/capabilities/assets/texttracks/jobs.go` non percorre
più gli asset in sequenza:

- `materializeBatchWorkers = 4`, eseguito con `concurrent.ParallelMap`;
- i risultati restano nell'ordine del payload, quindi il report del job è
  deterministico;
- il fallimento di un asset non annulla gli altri: il job raccoglie tutti gli
  errori e fallisce alla fine, così il retry è idempotente per asset;
- un panic dentro un item viene convertito in errore dell'item (niente
  goroutine che muore e lascia il batch a metà);
- il progress iniziale viene emesso prima del fan-out.

Verifica eseguita:

```bash
go test ./internal/capabilities/assets/texttracks/ -count=1
# ok (incluso TestMaterializeJobHandler_BatchRunsItemsConcurrently,
#     barriera sul traduttore: peak >= 2)
go build ./...
# exit 0
```

Criteri verificati nel repository:

- [x] Il batch processa più asset contemporaneamente (test di concorrenza).
- [x] Ordine dei risultati e isolamento del fallimento per item.
- [x] Un panic per item non aborta il processo.
- [ ] Job E2E `890dc7de`/equivalente su binario nuovo: `SUCCEEDED`.
- [ ] `Post/Delivery ≤ 25 s` misurato live: richiede deploy e un job reale.
- [ ] `delivery.drive.failed=0`, `delivery.index.failed=0`,
  `delivery.terminal=true` sul job nuovo.

## 4-bis. Test live sul binario nuovo (2026-12-10 13:27–13:44)

Il candidato `64b69f24…` è stato deployato e il Test 4 è stato rilanciato con
20 clip su `Clips/_bench_20261205`. L'estrazione è arrivata a 20/20 in ~3m45s,
ma il job è rimasto al 95%: il batch `texttracks.materialize` **non è stato
creato** per una collisione `UNIQUE constraint failed: jobs.active_key` con un
batch identico già `SUCCEEDED` alle 11:51. Il difetto è indipendente dal pool
da 4 worker ed è tracciato nel **ticket 16** (risolto nel codice, da
deployare). Il job di test è stato cancellato alle 13:44.

Conseguenza: il parallelismo del batch non è ancora stato esercitato su un job
reale; il criterio `Post/Delivery ≤ 25 s` resta non misurato. Il rerun va fatto
solo dopo il deploy della migrazione `011_active_key_nonterminal.sql`.

## 5. Rollback

Il fix è nel scheduling dei sidecar, non nel bitstream. Un flag
`VELOX_TEXTRACKS_DELIVERY_PARALLEL=0` può riportare al ciclo seriale; il job
resta corretto, solo più lento.
