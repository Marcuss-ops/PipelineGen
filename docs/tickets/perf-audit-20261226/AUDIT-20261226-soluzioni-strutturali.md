# Audit prestazioni 2026-12-26 — verifica fattuale e soluzioni strutturali

**Stato:** ANALISI COMPLETATA — proposte di codice verificate sul sorgente; nessuna patch applicata
**Priorità:** P0/P1/P2 (per voce, vedi [indice](00-INDEX.md))
**Area:** `refactored/internal/{platform/media,capabilities/youtube,capabilities/localization,capabilities/scripts,app/modules/lifecycle,app/wiring/buildbundle}`, `refactored/config.yaml`, `BrainRust/pipelinegen-muscles/src/config.rs`, `RenderingGen/renderinggen/internal/processor/`

## 0. Metodo e prove usate

1. Ho aperto i ticketMD già esistenti sulle stesse evidenze: TP-15 (probe duplicati), RP-01 (render CPU), VS (render ripetuti), LF (final job), perf-forensic (decisioni su NVENC/assemblaggio locale).
2. Ho cercato ogni affermazione dell'audit nel codice versionato delle tre repository operative locali, citando funzioni e costanti, non solo nomi di file.
3. Ho interrogato il servizio attivo: `/health` (build `4b84f173f`), `/metrics`, `/api/jobs?limit=200`. Le letture sono del 26/12 nella sessione corrente.

```text
/metrics: ffprobe_probe_total{cache="hit"} 1
          ffprobe_probe_total{cache="miss"} 464
          ffprobe_inflight 4
          video_certificate_cache_entries 465
          script_submit_blocked_duplicate_total 0
/api/jobs (200): asset.text.materialize  85 SUCCEEDED / 4 RUNNING / 24 QUEUED
                  youtube_clip.extract    63 SUCCEEDED / 4 RUNNING / 11 RETRY_WAIT
```

---

## 1. Verifica puntuale dell'audit

| Affermazione dell'audit | Verdetto | Evidenza fattuale |
|---|---|---|
| «Tre livelli di concorrenza si moltiplicano» | **Vero** | `internal/platform/config/types.go:22` (`MaxConcurrentVideoExtracts`, default 5, env `VELOX_CONCURRENT_VIDEO_EXTRACTS`); `internal/capabilities/youtube/usecase/extraction_fanout.go:275` (`fanOutConcurrency`, dal payload `concurrency`); `internal/platform/config/video.go:157` + `config.yaml:278` (`encoder_threads: 4`). Il terzo livello, Rust, ha un limite proprio: `internal/platform/media/rustexec/executor.go:17-22,66-85` (default 2, **tetto 4**). |
| «Serve un budget globale effettivo» | **Vero** | Il tetto Rust è locale all'`Executor`; `ffprobe` ha un semaforo separato (`assemblyready.SetFFprobeMaxConcurrent`, TP-15); il fan-out YouTube e il taglio Rust non condividono alcun semaforo con esso. |
| «Correzione ffprobe già presente» | **Vero** | TP-15 committato (`907a68445`, `1d7d3812e`): `probeVideoCached` in `internal/platform/media/assemblyready/probe.go`, store SQLite in `internal/platform/sqlite/video_certificates.go`, metriche in `internal/platform/observability/metrics_mediaprobe.go`. I contatori live mostrano cache attiva. |
| «Code separate già presenti» | **Vero** | `internal/app/modules/lifecycle/lanes.go:18-23,47-92`: `PIPELINEGEN_YOUTUBE_EXTRACT_WORKERS` e `PIPELINEGEN_TEXT_MATERIALIZE_WORKERS`, default 2+2, pool separati. Il 26/12 ci sono 4 materializzazioni RUNNING e 24 in coda: è saturazione, non configurazione errata. |
| «Doppio scale + Lanczos + noise + acrusher» | **Vero** | `BrainRust/pipelinegen-muscles/src/config.rs:36-39` (`delivery_filter` con `scale=WxH`), `:95-110` (`hflip`, `crop=iw/f…,scale=…:flags=lanczos`, `noise=alls=5:allf=p`), `:119-120` (`highpass,lowpass,acrusher`). |
| «PipelineGen rifiuta encoder non canonici» | **Vero ma contestualizzato** | `internal/platform/media/rustexec/video_processor_cut.go:28-34` rifiuta `h264_nvenc` per gli stock clip; `internal/platform/media/finaljob/segment_prepare.go:277-279` pinna libx264 per i frammenti; ma `internal/kernel/media/certified_video_identity.go:28-39` certifica **due** identità (libx264 e fixed-GOP NVENC). |
| «Render in stallo su una clip en» | **Vero** | La telemetria `clip.render.localization.phase/failed` esiste in `internal/capabilities/localization/adapters/render.go:176-197,486`; il coalescer esiste (`runner_localized_render_coalesce.go`), ma non c'è un breaker per `(plan_revision, clip_sha, lang)` né timing per fase. |
| «Policache, dedup, coalescing già presenti» | **Vero** | Wave VS: fingerprint di render, deduplicazione varianti, coalescing, reuse Drive; i codici sono in HEAD. Mancano le misure `render eseguiti / placement richiesti`. |
| «Lista vuota = tutte le lingue» | **Vero** | `internal/platform/config/multilingual.go:145-156` e `internal/capabilities/assets/texttracks/fanout.go:93-99`: nil/empty mantiene l'espansione storica. `config.yaml:235` ha già `materialize_languages: [it]`. |
| «Embedding pinned su CPU» | **Vero a runtime, non nel file di servizio** | `/proc/1286/environ` del processo embedding: `PIPELINEGEN_EMBEDDING_DEVICE=cpu`; journal: `requested=cpu effective=cpu cuda_available=True`. Il codice è `scripts/services/embedding_server/__init__.py:90-116` (default `auto`); il file systemd versionato non imposta la variabile (environment ereditata). |
| «finalization.mode=auto già supportato» | **Vero** | `internal/app/modules/script/finalization_mode_submitter.go:39-105`; test dedicati; LF-01 chiuso con job reale. |
| «Assemblaggio locale totale» | **Decisione contraria già presa** | `docs/tickets/perf-forensic-20261218/README.md`: PipelineGen #141 *«ESCLUSO per richiesta esplicita: non implementare assemblaggio locale»*. È ammesso solo il percorso *clip-only* di LF-01. |

---

## 2. P0 — Budget CPU / media globale

### Causa radice verificata

Non esiste un unico proprietario del budget CPU per i processi media. Oggi:

- `MaxConcurrentVideoExtracts` (default 5) limita i video YouTube in volo (`service.go:225,308`);
- `fanOutConcurrency(req)` (`extraction_fanout.go:275`) limita i segmenti per job secondo il payload;
- `video.encoder_threads: 4` (`config.yaml:278`) è passato a ogni taglio Rust;
- `rustexec.configuredExecutionSlots()` (`executor.go:66-85`) dà 2 slot, tetto 4, **solo al pool Rust**;
- `assemblyready` ha un semaforo ffprobe separato.

5 video × 4 segmenti × 4 thread = 80 thread richiesti su 24 core. Il tetto Rust a 4 processi non limita il numero di segmenti che attendono né i processi ffmpeg avviati fuori dal pool Rust (`clipmerge`, `finaljob/fragment_pipeline`, `deliveryburn`, `audiopitch`).

### Soluzione file-per-file

1. **Nuovo `internal/platform/media/budget.go`** — unico proprietario:
   ```go
   type MediaBudget struct {
       cpu      chan struct{} // slot per encode/cut/filtro
       probe    chan struct{} // slot per ffprobe (già esistente, qui confluisce)
       waitHist prometheus.Observer
   }
   func Shared() *MediaBudget              // singleton del composition root
   func NewMediaBudget(cpu, probe int) *MediaBudget
   func (b *MediaBudget) AcquireEncode(ctx context.Context) (ReleaseFunc, error)
   // AcquireProbe resta un alias di assemblyready finché TP-15 non confluisce
   ```
   La capacità `cpu` è `floor(NumCPU * media.cpu_budget_percent / 100) / max(1, encoder_threads)`. Con 24 core, 80% e 4 thread → **4 tagli simultanei**, esattamente il benchmark richiesto (3–4 tagli × 3–4 thread).

2. **`internal/platform/media/rustexec/executor.go`** — rimuovere `runnerPool` privato e usare `Shared().AcquireEncode(ctx)`; mantenere il tetto di 4 come proprietà del budget, non come costante duplicata (`maxRustExecutionSlots` diventa un limite derivato). `configuredExecutionSlots()` resta solo come override operativo.

3. **`internal/capabilities/youtube/usecase/extraction_fanout.go`** — `fanOutConcurrency` non può superare `MediaBudget.EncodeSlots()`; il valore del payload è un *desiderio* che viene clampato, non una concessione di thread. Aggiungere un campo `clamped_from` nella telemetria di job.

4. **`internal/platform/media/clipmerge/merge.go`, `finaljob/fragment_pipeline.go`, `deliveryburn/burn.go`, `audiopitch/pitch.go`** — ogni `exec.Command(ffmpeg)` che codifica acquisisce lo stesso slot; i sole operazioni copy/remux restano fuori budget. Ciò elimina il caso «taglio finito ma encoder locale continua a 20 thread».

5. **`internal/platform/config/types.go` + `config.yaml` + `internal/app/knobs/registry.go`** — nuovo `media.cpu_budget_percent` (default 80) e `velox.media_budget.mode=global|legacy`; `legacy` è il rollback esplicito. Validation all'avvio: `encoder_threads × min(fanout, extract) ≤ budget` altrimenti fail-closed con errore che indica quale knob abbassare.

6. **`internal/app/modules/lifecycle/lanes.go`** — i due pool restano separati (non si riunifica la coda): `ExtractWorkerBudget` eredita dal budget globale, `TextMaterializeWorkerBudget` resta indipendente e non deve soffrire del picco ffmpeg.

7. **`internal/platform/observability/metrics_mediaprobe.go`** — aggiungere `media_budget_inflight{class="encode|probe"}`, `media_budget_wait_seconds`, `media_budget_clamped_total`; `ops/tools/job_inspect.py` li mostra con `--media-budget`.

### Test e verifica

- `internal/platform/media/budget_test.go`: 10 acquire concorrenti su budget 4 → max 4 slot occupati; `ctx.Done()` in coda ritorna subito; release sempre eseguito anche su errore ffmpeg.
- `go test -race ./internal/platform/media/... -count=1`.
- Benchmark operativo: 3 e 4 tagli × 3 e 4 thread, misurando `p50/p95 clip wall`, `wait_seconds`, load a 1/5/15 min e GPU NVENC occupancy. **Non** partire da 5×4.

### Criterio di chiusura

`load average 1m < 12` su 24 core durante una wave di 55 clip, `media_budget_inflight.encode ≤ 4`, p50 estrazione in direzione 15–20 s (target dell'audit, non ancora misurato) e nessun aumento di `RETRY_WAIT`.

---

## 3. P0 — Certificare una volta sola (già implementato)

Qui l'audit chiede correttamente di **non riscrivere**. Il codice è in HEAD e in produzione:

- `internal/platform/media/assemblyready/probe.go` → `probeVideoCached`: chiave `v1|policy|ffprobe(path,size,mtime)|content_sha256`, L1 4096 voci + L2 SQLite, `singleflight.DoChan`, stat prima/dopo per non cachare un file riscritto.
- `internal/platform/sqlite/video_certificates.go` → store persistente (`data/cache/media_certificates.db.sqlite`).
- `internal/capabilities/youtube/usecase/process_segment_canonical_publish.go` → i `VideoFacts` della prima certificazione non vengono più scartati; `measureAssemblyFactsWithFacts` li riusa.
- `internal/app/wiring/scriptpreflight/preflight_gate.go` → niente più mappa locale privata.
- TP-15 elenca commit, test `-race` e verifica live parziale.

**Azioni residue (nessuna patch di codice):**

1. Aggiornare TP-15 con la misura della wave del 26/12: `miss` attesi ≈ clip nuove, `hit` sui retry; il rapporto non si deduce dal contatore assoluto (464 miss / 1 hit oggi because molte clip sono nuove).
2. Verificare `ffprobe_inflight ≤ FFprobeMaxConcurrent` durante la wave: il valore live è 4, coerente con il default `max(2, NumCPU/4)=6` (4 in volo al campionamento).
3. Chiudere TP-15 solo con job ID + delta contatori + load, come già scritto nel ticket.

---

## 4. P0 — Code separate: misurare e governare l'attesa

Il codice separa già i pool (`lanes.go:47-92`). Il 26/12, però, 24 job `asset.text.materialize` sono QUEUED mentre 4 sono RUNNING: la coda non è condivisa con l'estrazione, ma è comunque saturata dai 4 worker.

**Causa strutturale dell'attesa misurata (fino a 9 min):** la materializzazione è fan-out post-commit (`fanout.go`) e ogni clip genera più lingue/tracce; con `[it]` dovrebbe generarne una, ma il backlog del 26/12 è stato creato da wave con configurazione precedente e da retry. Inoltre non esiste una metrica di età della coda per lane, quindi l'operatore vede solo «QUEUED».

**Soluzione file-per-file:**

1. `internal/app/modules/lifecycle/lanes.go` — esporre `LaneBudget(name)` e `LaneQueueAge(pool)` come funzioni pure, usate sia dal dispatcher sia dalle metriche.
2. `internal/capabilities/jobs/scheduling/` — aggiungere `oldest_first` come politica di selection per la lane `asset.text.materialize` (oggi l'ordine è FIFO ma non è osservabile); non toccare la priorità dei job `script.generate` interattivi.
3. `internal/capabilities/scripts/jobs/generation_handler.go` + `disk_admission_adapter.go` — pubblicare `lane_queue_age_seconds{pool="extract|text"}` e `lane_inflight`; il disco resta un gate comune, ma deve essere counted per lane.
4. `config.yaml` — `PIPELINEGEN_TEXT_MATERIALIZE_WORKERS` resta 2 finché la misura non mostra che il collo è il worker; aumentarlo senza budget cpu (§2) sposterebbe solo la contesa.
5. `ops/tools/job_inspect.py` — stampare età mediana/p90 per lane e numero di job in attesa, così il criterio «p50 < 60 s» è verificabile.

**Criterio di chiusura:** p50 attesa materializzazione < 60 s su una wave di almeno 50 job, con lo stesso `encoder_threads` e senza aumento del load.

---

## 5. P0 — Render in stallo: phase telemetry, breaker e reuse

### Cosa c'è già

`internal/capabilities/localization/adapters/render.go` emette un solo evento `clip.render.localization.failed` per clip con `phase`, `plan_revision`, `cause` (funzioni `logPhase`, `logPhaseFailure`, righe 176-197 e 486). Il coalescer (`internal/capabilities/scripts/runner_localized_render_coalesce.go`) unisce richieste equivalenti. I receipt di render sono registrati in `runner_dag_join_binding.go`. Manca la **memoria del fallimento ripetuto**: due job diversi ripetono lo stesso piano `(clip_sha, lang)` e aspettano ciascuno 3–5 minuti su `frames 0`.

### Soluzione file-per-file

1. **`internal/capabilities/localization/adapters/render.go`** — arricchire `logPhase` con `phase_ms` e `phase_attempt`; le fasi devono essere `asset_load`, `plan_compile`, `decoder_open`, `encoder_open`, `first_frame`. Oggi un unico timeout di 3 minuti non dice dove si è bloccato; la riproduzione isolata diventa possibile solo con questa suddivisione. Nessun aumento di timeout.

2. **`internal/capabilities/scripts/runner_fixed_render.go`** — introdurre `renderFailureBreaker` con chiave `sha256(plan_revision + "|" + clip_sha256 + "|" + lang)`:
   - `Record(phase, err)` su ogni `clip.render.localization.failed`;
   - `Allow(key) bool` rifiuta (con errore typed `LOCALIZED_RENDER_REPEATED_STALL`) dopo N=2 fallimenti identici nella stessa finestra di job;
   - contatori persistiti nello stato del run (`GenerationRun`), non in una map di processo, così il terzo job non ripete il tentativo.

3. **`internal/capabilities/scripts/jobs/failure_class_rules.go`** — aggiungere la classe `LOCALIZED_RENDER_REPEATED_STALL` con ragione `JobFailure` (fail-fast del job padre, non retry cieco) e relativo test in `failure_class_table_test.go` (il file ha già la tabella per il circuit breaker del testo).

4. **`internal/capabilities/scripts/runner.go` + `runner_dag_join_binding.go`** — all'avvio del job, prima di fan-out, filtrare le unità il cui receipt certificato esiste già (`renderReceipts`) o il cui breaker è aperto; il job riparte dai render completati invece di rifare l'episodio. È il «recupero dei render già completati» richiesto dall'audit, senza meccanismi nuovi.

5. **Nuovo test `internal/capabilities/localization/adapters/render_stall_test.go`** — fa fail `encoder_open` due volte, verifica che la terza chiamata non parta e che l'errore sia typed; verifica che un `first_frame` lento con progresso non apra il breaker.

6. **Procedura di riproduzione isolata (operativa, non codice)** — usare il `plan_revision` e il `clip_id` dal payload del job fallito,ieseguire un singolo `clip.render.localization` con la stessa lingua; il log di fase dice se lo stallo è prima del decoder (asset/compilazione) o all'encoder.

**Criterio di chiusura:** zero retry identici su `yt_qHb2Oeo_g6A_43_137_v1` in una wave di 3 job; tempo bruciato per quel piano da 86,5 min a 0 (perché non viene più tentato);Timings di fase presenti nel log di almeno un job reale.

---

## 6. P1 — BrainRust: ridurre il costo del filtro senza rompere il fingerprint

Il filtro attuale (`BrainRust/pipelinegen-muscles/src/config.rs`) è:

```text
delivery_filter: fps → scale=WxH → pad → setsar
copyright_video_filter: [hflip] → crop=iw/1.05:ih/1.05 → scale=WxH:flags=lanczos → noise=alls=5:allf=p → setsar
copyright_audio_filter: highpass=300,lowpass=3400,acrusher=bits=8:mix=0.35
```

Con `zoom_percent=5` (valore tipico del batch clips) l'immagine viene scalata due volte e la seconda usa Lanczos: è il costo maggiore dopo l'encode.

**Soluzione file-per-file:**

1. `BrainRust/pipelinegen-muscles/src/config.rs` — `delivery_filter(fps, w, h)` diventa `delivery_filter(fps, w, h, geometry: Option<Crop>)`: se c'è zoom, si calcola il crop **nelle coordinate di input** e si emette **una sola** `scale=w:h`; altrimenti si mantiene la catena attuale byte-identica. `copyright_video_filter` non deve più concatenare un secondo `scale`.
2. `config.rs` — `noise` e `acrusher` diventano campi opt-in del payload (`copyright.grain`, `copyright.old_tv_audio`) invece di effetti applicati a ogni clip con copyright; il default dei batch storici resta `true` per parità, i nuovi batch possono dichiararli `false`.
3. `BrainRust/pipelinegen-muscles/tests/` — aggiungere un test che confronta i byte/fingerprint della vecchia e della nuova catena su un frame campione: se il fingerprint cambia, la modifica richiede ri-certificazione `avcC`; il test deve fallire *in modo esplicito* finché la parità non è accettata dall'operatore.
4. `refactored/internal/platform/config/video.go` — non toccare `encoder_threads` in questa fase: prima si misura il costo dei filtri, poi si ridistribuisce il budget CPU (§2).

**Criterio:** -30% sul tempo di taglio a parità di fingerprint/qualità percepita, oppure rollback del solo ramo `zoom`.

---

## 7. P1 — NVENC end-to-end senza flippare il codec globale

### Cosa è vero e cosa no

- Vero: `internal/platform/media/rustexec/video_processor_cut.go:28-34` rifiuta NVENC per gli stock clip; `internal/platform/media/finaljob/segment_prepare.go:277-279` pinna libx264 dei frammenti.
- Vero: `RenderingGen/renderinggen/internal/processor/canonical_encode.go:42-73` ricodifica sempre in `libx264 veryfast crf23 refs1 bf0 …`.
- Ma: `internal/kernel/media/certified_video_identity.go:28-39` certifica già `h264_nvenc fixed-GOP` come seconda identità; `canonical_encode.go:82-86` lascia intatto un artifact NVENC il cui avcC è in allowlist; `canonical_profile.go:33-47` **disabilita** il lane `canonical_x264` perché l'A/B del 16/11 ha misurato 39,86 s contro 4,88 s + 0,93 s del post-pass (6,9× peggioramento).

Quindi la direzione «attiva NVENC ovunque» è sbagliata: serve un'**identità video scelta prima del render**.

### Soluzione file-per-file

1. `internal/kernel/media/canonical_video.go` + `certified_video_identity.go` — l'identità (`libx264` oppure `nvenc-fixed-gop`) diventa un campo del piano `GenerationItemV2`/`finaljob contract`, con valore di default `libx264`. Non è una config globale: piani diversi nello stesso job possono avere identità diverse, ma il piano finale deve averne una sola.
2. `internal/capabilities/assets/videomuscles/youtube_pipeline.go:155` — togliere il divieto generico di selezionare un encoder; sostituirlo con la risoluzione dell'identità dal piano. I punti che restano libx264-only (`video_processor_cut.go`, `segment_prepare.go`) devono dichiarare *perché* (packet-copy con avcC non riconciliato) e rifiutare con un codice typed quando ricevono l'altra identità.
3. `RenderingGen/renderinggen/internal/processor/canonical_profile.go` — `canonicalEncoderProfileFor` riceve l'identità richiesta; se è NVENC fixed-GOP e l'avcC è nell'allowlist certificata, `isCanonicalizedOutputProfile` ritorna false e il post-pass viene saltato. La decisione resta in un solo file di policy.
4. `RenderingGen/renderinggen/internal/processor/canonical_encode.go` — mantenere la ricetta x264 per i piani che la richiedono; non aggiungere una seconda ricetta NVENC qui (il byte NVENC nasce dal renderer, non dal post-pass).
5. `refactored/config.yaml` — `video.codec: libx264` resta il default; l'override è per job/piano, non globale, così non si rompono i 61/61 segmenti copy del ticket 05.
6. Benchmark di certificazione (prima del merge): 35 s 1080p24, `libx264 9,23 s / 4,3 MB` contro `NVENC 3,50 s / 8,6 MB`; ripetere con CQ calibrato e misurare la qualità percepita e le dimensioni, non solo la velocità. Il guadagno reale atteso sul render è 30–40%, non 2,6× (RP-01).

**Criterio:** una corsia NVENC end-to-end con lo stesso `avcC` dal taglio al Master, 0 ricodifiche canonica in quella corsia, benchmark A/B con job ID e parità qualità; otherwise resta libx264.

---

## 8. P1 — Cache e deduplicazione dei render: misurare, non ricreare

Il codice presente (wave VS) copre: fingerprint che esclude `PlanRevision`/`SceneID` dalla ricevuta (`3ff228b71`), dedup preventiva del piano, coalescing per chiave, riutilizzo artefatti Drive, cache persistente.

**Soluzione:** non scrivere una nuova cache. Aggiungere una sola misura:

- `internal/capabilities/scripts/runner.go` — contatori `render_placements_requested`, `render_unique_variants`, `render_executed`, `render_reused`, `render_coalesced` per job, esposti in `timing`/`render_status`.
- `ops/tools/job_inspect.py` — stampa `eseguiti/placement` e `riutilizzati/placement`.
- `docs/tickets/perf-generation-speed-20261222/GOAL.md` — aggiornare con la misura di una wave reale (es. 49 render / 80 placement).

**Criterio:** dichiarare «cache efficace» solo se `render_executed` è significativamente minore di `render_placements_requested` su due wave consecutive con gli stessi asset; il 58,5% di lavoro ripetuto del 22/12 è il baseline da battere, non un dato post-fix.

---

## 9. P1 — Traduzioni solo su richiesta

Il meccanismo è già corretto e configurato:

- `internal/platform/config/multilingual.go:145-156`: `materialize_languages` vuoto = tutte le lingue (non «nessuna»); l'audit ha ragione su questo punto.
- `config.yaml:235`: `materialize_languages: [it]` già attivo (canary ticket #143).
- `internal/capabilities/assets/texttracks/fanout.go:93-99`: il subset limita il fan-out post-commit; la lingua mancante è materializzata da `BackfillService.EnsureTranslatedSubtitleTrack`.
- `internal/capabilities/translation/fallback_translator_batch_test.go`: esiste già un percorso batch.Argos/Ollama.

**Soluzione operativa (no patch strutturale):**

1. Per i progetti italiani mantenere `[it]`; per quelli bilingui usare `[it,en]`; mai `[]` «per sicurezza» perché significa 9 lingue per clip.
2. Se una lingua viene richiesta dopo la pubblicazione, usare il backfill, non ri-materializzare l'intera clip.
3. Per i fallback Argos→Ollama: misurare `degenerate answer rejected` / `cue batch translation unusable` sui log del 26/12; se il batch produce scarti, la correzione è aumentare la dimensione del batch e deduplicare le chiavi identical già risolte in `internal/capabilities/translation/fallback_translator.go`, non cambiare la policy delle lingue.

**Criterio:** zero job `asset.text.materialize` per lingue non richieste su una wave italiana; il tempo di coda della §4 deve scendere di conseguenza.

---

## 10. P1 — Finalizzazione locale e consegna asincrona

**Già fatto:** `finalization_mode_submitter.go` implementa `auto` (clip-only → locale, mixed/stock → Master) e `local` fail-closed; LF-01 è chiuso con job `job_1798102611562933506_efcec988` (wall 10,16 s, `remote_final_job` 2,3%). Il King Azoulay di oggi (3m37s remotely) è un piano che **non** rientra nel percorso locale: va capito perché (`media_mode`, stock bindings, overlay) prima di attribuire il tempo al Master.

**Soluzione file-per-file:**

1. `internal/app/modules/script/finalization_mode_submitter.go` — aggiungere al log di instradamento `reason_code`, `stock_bindings`, `media_mode`, così ogni job remoto dichiara perché non è locale. Non cambiare la decisione.
2. `internal/app/modules/script/remote_final_job.go` + `remote_final_job_prewarm.go` — il prewarm resta mirato (LF-02); se il Master rifiuta un asset, il codice typed `source_uri_rejected` deve riportare l'asset ID nel payload del job per il retry.
3. `docs/tickets/perf-forensic-20261218/README.md` — **non rimuovere l'esclusione #141**: l'assemblaggio locale totale è fuori scope per decisione esplicita. L'unica estensione ammessa è ampliare la classe dei piani clip-only localmente assemblabili, con test e misura.
4. Master/VeloxEditiingg (fuori da queste repo): upload Drive asincrono e `DELIVERED` solo dopo consegna restano nei ticket RemoteMasterWorker #05; qui non si può verificare né modificare.

**Criterio:** ogni job `remote_final_job` riporta `reason_code`; almeno un piano oggi remoto diventa locale **solo se** passa i test `TestFinalizationModeAuto*`.

---

## 11. P2 — Embedding GPU solo dopo la CPU

Il processo embedding gira con `PIPELINEGEN_EMBEDDING_DEVICE=cpu` (verificato in `/proc/<pid>/environ`) e logga `cuda_available=True`, `effective=cpu`; il default del codice è `auto`. È una scelta deliberata per lasciare la GPU a Chronon/NVENC.

Non spostarlo ora: il guadagno (63 slow request / 1.158 s, p90 38 s) è inseparabile dalla contesa CPU descritta in §2. L'ordine corretto è: budget CPU (§2) → misura embedding a parità di carico → eventuale `PIPELINEGEN_TEXT_EMBEDDING_DEVICE=cuda` con budget GPU condiviso. Un singolo snapshot con 8 GB liberi non dimostra capacità per l'intero episodio, come osserva l'audit.

File da toccare solo dopo la misura: `scripts/services/embedding_server/__init__.py:90-116` (override per modello), `config.yaml` (documentazione del default) e la configurazione del servizio sull'host di produzione (fuori repo).

---

## 12. P2 — Render unico per episodio e Chronon3d

L'idea di un render per episodio/lingua è un **benchmark comparativo**, non una soluzione: il retry di un render monolitico costa molto più del retry di una clip. Prima servono i contatori della §8; poi un esperimento su 1 episodio con confronto `wall`, `GPU-seconds`, `costo retry`, `qualità sottotitoli`.

Chronon3d (handoff NV12 diretto all'encoder, lock dell'atlante glifi) ha ticket dedicati (`docs/tickets/perf-forensic-20261218/Chronon3d/`, wave `TICKET-*`) e resta dopo l'eliminazione di doppi render e stalli: ottimizzare il trasferimento di un render che non doveva essere fatto non riduce il lavoro duplicato.

---

## 13. Ordine operativo corretto

| # | Azione | Perché prima delle altre |
|---|---|---|
| 1 | §3 TP-15: chiudere la misura del probe (codice già pronto) | Zero rischio, evita di misurareFFmpeg mentre i probe duplicati sono ancora in coda |
| 2 | §2 budget CPU globale | È il moltiplicatore comune di estrazione, traduzione ed embedding |
| 3 | §5 breaker/telemetria stalli | Brucia 86,5 minuti senza produrre nulla |
| 4 | §4 metriche di coda e §9 lingue su richiesta | Riducono l'attesa senza aumentare la contesa |
| 5 | §6 filtri BrainRust → §7 NVENC certificato | Richiedono parità/fingerprint, quindi dopo aver stabilizzato il carico |
| 6 | §8 misure cache, §10 finalizzazione, §11 embedding, §12 benchmark | Lavoro di certificazione, non di rimozione dello spreco |

## 14. Cosa non fare

- Non alzare `max_concurrent_video_extracts`, `fanOutConcurrency` o `encoder_threads` per «recuperare»: senza budget comune si moltiplicano (§2).
- Non riscrivere la cache ffprobe di TP-15 (§3).
- Non riunificare le code extract/text in un solo pool (§4).
- Non aumentare i timeout dei render in stallo: serve telemetria di fase e breaker (§5).
- Non attivare NVENC globalmente con `video.codec`: serve identità per piano e certificazione avcC (§7).
- Non creare una seconda cache di render: misurare quella esistente (§8).
- Non impostare `materialize_languages: []` per «disattivare» le traduzioni: significa tutte le lingue (§9).
- Non riaprire #141 (assemblaggio locale totale) senza una nuova decisione esplicita (§10).

## Comandi di verifica usati / da usare

```bash
cd refactored
NO_AUTH=1 scripts/velox preflight --payload <payload> --offline --json
scripts/with-velox-auth bash -c 'curl -sS -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  http://127.0.0.1:8000/metrics' | grep -E 'ffprobe_probe_total|ffprobe_inflight|video_certificate_cache_entries'
scripts/with-velox-auth bash -c 'curl -sS -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  "http://127.0.0.1:8000/api/jobs?limit=200"'
go test ./internal/platform/media/... ./internal/capabilities/localization/... \
  ./internal/capabilities/scripts/... -count=1
bash scripts/ci/check-tickets.sh docs/tickets/perf-audit-20261226/00-INDEX.md
```

---

## 15. Stato di attuazione — 2026-12-26 (dopo il lavoro in repository)

| Voce | Stato | Codice / prova |
|---|---|---|
| §2 Budget CPU/media | **IMPLEMENTATO (parziale wiring)** | Nuovo `internal/platform/media/budget.go` + `metrics.go` (shared capacity, acquire context-aware, gauge `media_budget_inflight/capacity`, `media_budget_wait_seconds_total`, `media_budget_clamped_total`); `rustexec.NewExecutor` acquista lo slot condiviso; `youtube/extraction_fanout.go` clampa il payload; `clipmerge/merge.go` acquista prima dell'encode; knobs `VELOX_MEDIA_CPU_BUDGET_PERCENT`/`VELOX_MEDIA_BUDGET_MODE` e artefatti rigenerati; `budget_test.go` verde. **Residuo**: gli altri launcher ffmpeg diretti (`deliveryburn`, `audiopitch`, `finaljob`) non sono ancora strumentati. |
| §3 TP-15 | **MISURATO, NON CHIUSO** | Vedi aggiornamento in `tempo-pipeline-20261223/TP-15`: 502 miss, 1 hit, 503 voci, ma manca il delta su wave controllata. |
| §4 Code | **OSSERVABILITÀ IMPLEMENTATA** | `job_inspect.py --queue-ages` raggruppa i QUEUED per tipo con età mediana/oldest; test `test_queue_age_summary_groups_by_lane`. La priorità `oldest_first` lato dispatcher resta da misurare. |
| §5 Render in stallo | **IMPLEMENTATO** | `localization/adapters/render_breaker.go` (2 fallimenti identici per `plan_revision`, reset su successo), `ErrRepeatedRenderStall` typed, failure rule `localized_render_repeated_stall`, `render_start`/`render_failed` con `source_sha256`, test breaker + tabella classi verdi. |
| §6 BrainRust filtri | **IMPLEMENTATO (single-scale)** | `pipelinegen-muscles/src/config.rs`: il crop con zoom viene fuso nella `scale` esistente di `delivery_filter` invece di aggiungere un secondo `scale=lanczos`; test `copyright_filter_scales_only_once_when_base_is_delivery_chain`; `cargo test -p pipelinegen-muscles --lib` → 186 passed. Il grain resta obbligatorio per il fingerprint copyright (deviazione documentata). |
| §7 NVENC end-to-end | **BLOCCATO (benchmark)** | Serve certificazione avcC condivisa e A/B qualità; non eseguita in questa sessione. Il codice esistente (due identità certificate, allowlist NVENC, gate RenderingGen) è stato verificato e non Alterato. |
| §8 Cache render | **MISURABILE** | `observability.PublishRenderSnapshot` pubblica `script_render_units{outcome=executed|reused|failed|placements}`; il runner lo aggiorna con lo snapshot SG-41; test SG-41 esistenti verdi. |
| §9 Traduzioni | **GIÀ CONFIGURATO** | `materialize_languages: [it]` e semantica empty=all confermati; nessuna modifica. |
| §10 Finalizzazione | **IMPLEMENTATO (reason_code)** | `finalization_mode_submitter.go` logga `reason_code=needs_stock|clip_only|not_assemblable`; test `TestFinalizationModeAuto*` verdi. |
| §11 Embedding | **VERIFICATO, NON MODIFICATO** | Device CPU confermato a runtime; resta dopo la CPU (§2). |
| §12 Render per episodio / Chronon3d | **BLOCCATO (benchmark / altre repo)** | Nessun benchmark comparativo eseguito. |

### Comandi di verifica eseguiti

```bash
cd refactored
go build ./...                                                  # OK
go test ./internal/platform/media/... ./internal/capabilities/youtube/usecase \
  ./internal/capabilities/scripts/... ./internal/app/modules/script -count=1   # OK
go test ./internal/app/knobs -count=1                            # OK (artefatti rigenerati)
python3 -m pytest ops/tools/tests/test_job_inspect.py -q         # 6 passed
bash scripts/ci/check-tickets.sh docs/tickets/00-INDEX.md ...    # OK
cd ../BrainRust && cargo test -p pipelinegen-muscles --lib       # 186 passed
```

### Esito finale della verifica (dopo l'attuazione)

```text
go build ./...                         OK
go test ./... -count=1                 OK (tutti i pacchetti, 0 FAIL)
pytest (builder + clip + job_inspect)  41 passed
preflight payload mafia/malanga        10/10 ok
preflight payload garlasco             0/1 (atteso: template connector + virgolette)
check-tickets (7 file)                 OK
cargo test -p pipelinegen-muscles      186 passed
```

Durante il primo run completo era emerso un conflitto con il payload canonico
`compilation-reference-20261204.json`: le compilation usano **brief imperativi
ripetuti di proposito** tra cutaway audio-originale. Le guardie QT-01/04/05 e
quella anti-template ora riconoscono questa forma (`isCompilationShape`:
cutaway + bridge 15–35 parole) e non la trattano come boilerplate di longform.
Il caso resta coperto dai test canonici di `cmd/payloadlint`, verdi.

**Non deployato**: il servizio in esecuzione resta sul build `4b84f173f`; il
budget CPU globale e le nuove metriche richiedono rebuild+restart per essere
attivi in produzione. Nessun servizio è stato riavviato in questa sessione.
