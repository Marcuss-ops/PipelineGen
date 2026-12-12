# Audit Lean 180 domande — 2026-12-07: ticket aperti

> **ARCHIVIATI 2026-12-12** — i ticket 01, 03, 04 e 05 sono chiusi con prova e
> si trovano in [`archive/`](archive/). Restano aperti 02, 06 e 07.

**Data della verifica:** 2026-12-07 (UTC), 17:00–17:40
**Oggetto:** audit Lean *evidence-based* sulla pipeline VeloxEditing, secondo il
piano a 180 domande (8 categorie di muda, macroaree A–F).
**Perimetro effettivamente misurato:** Producer 77 (`refactored`), job e run DB,
outbox e catalogo media PostgreSQL; log `journalctl -u pipelinegen`,
`-u chronon3d`, `-u renderinggen`.
**Perimetro non misurato:** Master 51 / Worker 57 (host remoti, ticket 15),
qualità percettiva dei video, GPU utilization live (nessun render dopo le 12:57).

## Metodo

Sola lettura. Nessun file di produzione modificato, nessun job inviato, nessun
dato cancellato. Le cifre vengono da:

| Fonte | Uso |
|---|---|
| `data/jobs/jobs.db.sqlite` (mode=ro) | job, dead letter, payload, code di attesa |
| `data/observability/api_requests.db.sqlite` (mode=ro) | run, stage, operation, cache, encode |
| PostgreSQL `pipelinegen_media` (via `docker exec psql`) | catalogo media, outbox, embedding |
| `journalctl` | errori reali, non aggregati dai ticket |
| lettura del codice citato | causa radice, non sintomo |

Regola applicata: nessun ticket senza una misura o un riferimento di codice
verificabile. I problemi già coperti da un ticket esistente **non** sono
duplicati: sono elencati in fondo con il rimando.

## Ticket di questa area

| # | Ticket | Priorità | Muda | Evidenza sintetica | Stato |
|---|---|---|---|---|---|
| 01 | [location_kind `objectstore` viola il CHECK](archive/01-asset-location-kind-objectstore-viola-check.md) | **P0** | Difetti + Inventario | 176 commit falliti/run, ~113 s; 0 immagini nuove in catalogo dopo le 14:00 | **CHIUSO-ARCHIVIATO** — 155 immagini, 524 eventi Drive, 0 CHECK |
| 02 | [TTS 907 s per scena e secondo run intero](02-tts-timeout-per-tentativo-e-preflight-remy.md) | **P1** | Attese + Difetti | job `0e9c9ef5`: 15m07s persi + 300 s; job 32,6 min | PARZIALE — probe pre-fan-out `14e44879f`; resta il fallback whole-scene |
| 03 | [Run duplicate e failure non persistita](archive/03-run-duplicati-e-failure-non-persistita.md) | **P1** | Difetti + Inventario | 266 run wrapper senza stage; 174 FAILED senza `finished_at`; `UNKNOWN_STAGE` | **CHIUSO-ARCHIVIATO** — 268 righe chiuse, fallimento live con `finished_at` |
| 04 | [450 dead letter `asset.index` / 441 asset](archive/04-indice-asset-dead-letter-search-text-vuoto.md) | **P1** | Difetti + Inventario | 155 asset ancora `DISCOVERED`; 217 immagini con `search_text` vuoto | **CHIUSO-ARCHIVIATO** — 0 dead letter, 0 immagini vuote, 0 immagini `DISCOVERED` |
| 05 | [12.810 embedding di asset `DELETED`](archive/05-embedding-asset-cancellati.md) | P2 | Inventario + Potenziale | 33,6% dell'indice ANN è su asset cancellati | **CHIUSO-ARCHIVIATO** — prune 12.810 vettori, join su `DELETED` = 0 |
| 06 | [Fasi non misurate: `remote_final_job`, `scene_analysis`](06-fasi-non-misurate-remote-final-job-scene-analysis.md) | P2 | Potenziale + Attese | 12.198 s di handoff, 86% dei run senza operation; 92 s su 146 non attribuiti | **PARZIALE** — `remote_final_job` CHIUSO (5 op, 183%); `ollama/generate` aperto |
| 07 | [482 file Drive ridondanti per content hash](07-duplicati-contenuto-libreria-immagini.md) | P3 | Trasporto + Inventario | 325 gruppi, 807 righe, 807 file Drive distinti | APERTO |

## Esecuzione del 2026-12-07 18:40–19:10 UTC

| Azione | Esito |
|---|---|
| Fix e deploy P0 `location_kind` (ticket 01) | mapping canonico + validazione fail-closed; test verdi; prova PostgreSQL in transazione: `object_storage` accettato, `objectstore` rifiutato con 23514, 0 righe residue; unit `active` |
| Fix failure persistita (ticket 03) | `FailRun` su `context.WithoutCancel` + timeout 5 s; test del ctx cancellato verde |
| Repair `search_text` | 286 + 218 righe aggiornate; immagini con testo vuoto 217 → **0** |
| Replay dead letter + immagini senza evento | 450 eventi riaccodati + 85 immagini `DISCOVERED`; `asset.index.requested` 0 pending, **0 dead letter** |
| Prune embedding (ticket 05) | 12.810 vettori eliminati; join su `DELETED` = **0**; 25.685 embedding tutti `INDEXED` |
| Proiezione receipt final job (ticket 06) | 7 fasi misurabili → operation sotto `remote_final_job`; test verde |
| Verifica ANN | ricerca `robot intelligenza artificiale` restituisce immagini `internet_images` riparate (score 0.815) |

## Prova live del 2026-12-07 19:10–19:30 UTC

Due run reali sullo stesso payload a 6 scene, con il binario che contiene i fix
(la seconda anche con `FailRun` che chiude `finished_at`):

| Criterio | Misura | Ticket | Esito |
|---|---|---|---|
| `location_kind_check` su run nuove | **0** | 01 | ✅ |
| immagini nuove in `media_assets` | **155** (`internet_images`) | 01 | ✅ |
| eventi `image.drive_delivery.requested` | **524** (373 pending, 138 completed, 13 processing) | 01 | ✅ |
| operation su `remote_final_job` | **5** su 123.944 ms di stage (183% nominale) | 06 | ✅ |
| run terminale con `finished_at` | FAILED `ENQUEUE_FAILED` a 19:29:05.132 | 03 | ✅ |
| righe terminali senza `finished_at` dopo backfill | **0** (268 chiuse) | 03 | ✅ |
| `failed to persist run failure` / `UNKNOWN_STAGE` | **0 / 0** | 03 | ✅ |

Le due run sono finite FAILED sul renderer remoto (`video.assemble.copy.v1`,
`PACKET_COPY_FAILED` in `staging_copy_inputs`), dopo che il percorso immagini e
l'outbox Drive avevano già scritto. Il rosso è dell'executor remoto, non dei fix
verificati.

## Pareto dello spreco misurato (solo ciò che è misurato qui)

| # | Spreco | Tempo/risorsa | Persistenza |
|---|---|---|---|
| 01 | Commit immagini falliti | 455 s cumulati il 7/12 | ogni run |
| 02 | TTS bloccato | 907 s × 6 scene + 300 s | per evento provider |
| 06 | Handoff remoto non attribuito | 12.198 s su 105 run (~116 s/run) | ogni run |
| 03 | Run/fallimenti senza stato | 174 run FAILED senza fine | ogni cancellazione |
| 05 | Indice ANN morto | 12.810 vettori (33,6%) | permanente |
| 04 | Asset fuori indice | 155 asset + 217 immagini | permanente finché non si ripara |
| 07 | File Drive ridondanti | 482 file | permanente |

## Lettura Lean

- **Difetti**: 01 è una regressione che *sembra* un successo (job SUCCEEDED). 03
  rende il fallimento non diagnosticabile. 04 è un errore terminale corretto ma
  senza recupero.
- **Attese**: 02 è attesa pura (provider appeso) e 06 nasconde l'attesa remota.
- **Sovra-elaborazione**: nessuna nuova, oltre i ticket già aperti (05 avcC,
  08 pre-audio) — non ho trovato un secondo giro di ricodifica oltre quello noto.
- **Inventario**: 05 e 07 sono accumulo di dati derivati che non vengono mai
  potati; 03 è accumulo di righe di osservabilità.
- **Potenziale inutilizzato**: 06 impedisce di rispondere alle domande LLM/token
  dell'audit; 04 impedisce alla libreria di essere interrogata per contenuto.

## Cosa NON ho potuto verificare (e perché)

- **Master 51 / Worker 57**: host remoti non raggiungibili (ticket 15).
- **GPU utilization e lane wait live**: dopo le 12:57 non c'è traffico
  `render_segment`; i dati di RG-LAT restano quelli del ticket RenderingGen.
- **Chiamate LLM e token**: non instrumentate (vedi ticket 06); non posso
  contarle.
- **Qualità percettiva** (immagini sbagliate, lingua): solo parte strumentale.
- **Numeri storici** di audit precedenti (66,5% job falliti, 72% attese GPU):
  non ricalcolati qui; restano citati nel ticket 00-INDEX dell'audit a 8 categorie.

## Problemi trovati ma già tracciati (nessun nuovo ticket)

| Problema | Ticket esistente |
|---|---|
| 35/74 segmenti ri-encodati per `avcC` | [audit-lean 05](../audit-lean-20261207/archive/05-avcc-profilo-canonico-unico.md) |
| Contesa build / swap / 8+ `cc1plus` | [audit-lean 01](../audit-lean-20261207/01-build-contention-nodo-produzione.md) |
| YouTube 429/409, 60 job in dead letter | [audit-lean 02](../audit-lean-20261207/02-youtube-upload-instaedit-429-409.md) |
| Cache `scene_analysis` (6/6 hit) | [audit-lean 04](../audit-lean-20261207/04-cache-scene-analysis.md) |
| Handoff pre-audio / doppio hop | [audit-lean 08](../audit-lean-20261207/08-prepare-pre-audio-e-upload-diretto.md) |
| GPU lane wait, tripla decodifica, finalizer doppio | `RenderingGen/docs/tickets/pipeline-latency-2026-12-05/` |
| Immagini entità: upload sincrono, clip VidRush, GC | [drive-locale 00](../drive-locale-20261207/00-INDEX.md) |
| Contesa `asset.text.materialize` / sweeper | [speed-opt 09](../pipeline-speed-optimization-2026-12-02/09-BACKGROUND-JOB-CONTENTION-AND-IDLE-SWEEPERS.md) |
| Retention DB e VACUUM | [audit-lean 10](../audit-lean-20261207/archive/10-retention-ttl-database.md) |

## Ordine consigliato

1. ~~**01** — è una perdita attiva di dati e si corregge con una funzione di
   mapping + test; sblocca anche l'archivio Drive asincrono.~~ Fatto e archiviato.
2. ~~**03** — senza diagnosi affidabile gli altri ticket non sono verificabili.~~
   Fatto e archiviato.
3. **02** — il costo è certo (15–20 min per evento) e il fix è circoscritto.
4. ~~**04** — restituisce valore alla libreria già esistente (replay + repair).~~
   Fatto e archiviato.
5. **06** — sblocca la contabilità LLM/token che l'audit richiede.
6. ~~**05**~~ (archiviato), **07** — pulizia programmata, dopo la chiusura di 01/04.

## Stato live al 2026-12-07 19:10 UTC

| Componente | Stato |
|---|---|
| Producer | binario del fix P0 distribuito, PID 833967, unit `active` |
| Outbox media | 19.689 `asset.index.requested` completed, 0 pending, 0 dead letter `asset.index` (restano 6 `clip.render`) |
| Catalogo | immagini `DISCOVERED` 0; embeddings 25.685 tutti su asset `INDEXED` |

## Stato live al 2026-12-07 17:30 UTC

| Componente | Stato |
|---|---|
| Producer 77 | `bin/pipelinegen --mode all` PID 414514, `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables`, checkpoint dual-write/resume attivi |
| Ultimo `script.generate` | `ccfa656e` SUCCEEDED 492 s (15:22), `9c79a502` 602 s (14:54) |
| Ultimo job riuscito oggi | 30 `asset.text.materialize` (17:16–17:18), 2 worker |
| PostgreSQL media | 39.569 asset, 456 outbox dead letter, 38.085 embedding |
| Chronon3d / RenderingGen | nessun render dopo 12:57; nessun errore registrato dopo il restart |
| Git `refactored` | working tree con la wave Drive + preflight avcC non committata |

## Come si chiude un ticket

Come da indice root: il fix deve essere committato **e** distribuito; il ticket
riporta lo SHA e il comando che lo verifica; un ticket senza prova resta APERTO.
Per questa area la prova minima è una run nuova con la query citata nel ticket.
