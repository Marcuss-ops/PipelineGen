# 08 — [P1] Fix reale dei 3 bug che hanno ucciso i 6 job di oggi: `media_preflight.go:565-570`, `LOCAL_ENCODE_FORBIDDEN (window_past_source)` e timeout 5s su `veloxmanager.duckdns.org`

**Data:** 2026-12-16
**Stato:** DEPLOYATO (2026-12-16): nuovo `pipelinegen` commit `164648f30` attivo con fix Bug A (`validateFixedClipAudio` fail-closed + cache ffprobe), Bug B (`CLIP_FRAME_MISMATCH` + `StreamDurationMS` + test parità `TestFinalJobFrameGridParity`) e Bug C (`CapabilityProbeUnavailableError` con retry, singleflight, cache 60s/stale 5min). Test Go mirati verdi. Manca la verifica end-to-end su un dry-run/job reale. **Aggiornamento 19:20Z:** caso reale da usare come regressione: `garlasco_only_06` v3 (13:33Z, `PUBLISHING_DOCUMENTS`, `segment-0017` `window_past_source`) è fallito col binario vecchio. Nessun job post-deploy ancora eseguito.
**Priorità:** P1 — elimina fallimenti dopo 220 s–1.157 s di TTS/render buttati e falsi errori `REMOTE_CAPABILITY_MISSING`
**Area:** `refactored/internal/capabilities/scripts/mediapreflight/media_preflight.go`, `refactored/internal/capabilities/scripts/finaljob/final_job_plan_source_range.go`, `refactored/internal/capabilities/scripts/finaljob/final_job_plan_dry_run.go`, `refactored/internal/capabilities/scripts/runner/execution.go`, `refactored/internal/capabilities/script/final_job_capability_probe.go`
**Verdetto rispetto a `perf-waste-20261216/06`:** **4 JOB SU 6 COMPLETAMENTE MAL DIAGNOSTICATI** nel ticket 06! Il ticket 06 aveva:
1. scambiato gli errori/stage di `230abec9` e `58af8f47`;
2. diagnosticato erroneamente `4c3d0a18` e `8e3f217d` come *"duplicato Drive / errore pubblicazione"* prescrivendo *"Drive idempotente"* (che **non risolverebbe nulla** — entrambi sono falliti su **`LOCAL_ENCODE_FORBIDDEN (window_past_source)`** in `finaljob`!);
3. diagnosticato erroneamente `fdb7709b` e `390ea10b` come *"capability non cablata"* (falso: è un **timeout HTTP 5s verso `veloxmanager.duckdns.org`** mal classificato come errore di configurazione fatale senza retry!).

---

## 1. Evidenza forense esatta di TUTTI i 6 job FAILED oggi (`jobs.db.sqlite`)

| # | Job ID | Stage reale | Codice reale | Messaggio esatto dal DB | Causa reale |
|---|---|---|---|---|---|
| 1 | `job_1797404965524142611_230abec9` | `COMPILING_AUDIO` | `COMPILING_AUDIO_FAILED` | `scene intro-clip-04 clip yt_HHf3cejWd4A_57_72_v1 fixed playback validation failed: source window [0,15000]ms exceeds original audio duration 1633ms` | **Bug A** (`media_preflight.go:565-570`) |
| 2 | `job_1797404982683229227_58af8f47` | `COMPILING_AUDIO` | `COMPILING_AUDIO_FAILED` | `scene intro-clip-02 clip yt_HHf3cejWd4A_81_93_v1 fixed playback validation failed: source window [0,12000]ms exceeds original audio duration 7805ms` | **Bug A** (`media_preflight.go:565-570`) |
| 3 | `job_1797410312630632930_8e3f217d` | `PUBLISHING_DOCUMENTS` | `PUBLISHING_DOCUMENTS_FAILED` | `remote final job: prepare non-stock final_job segments: segment-0017 ... at 0us for 14791667us: LOCAL_ENCODE_FORBIDDEN: ... is not copyable (window_past_source)` | **Bug B** (`window_past_source` post-render) |
| 4 | `job_1797410316629625539_4c3d0a18` | `PUBLISHING_DOCUMENTS` | `PUBLISHING_DOCUMENTS_FAILED` | `remote final job: prepare non-stock final_job segments: segment-0054 ... at 0us for 14791667us: LOCAL_ENCODE_FORBIDDEN: ... is not copyable (window_past_source)` | **Bug B** (`window_past_source` post-render) |
| 5 | `job_1797410314355537523_fdb7709b` | `MEDIA_PREFLIGHT` | `REMOTE_CAPABILITY_MISSING` (`class=configuration`) | `read remote worker capability inventory: Get "https://veloxmanager.duckdns.org/api/v1/jobs/capabilities": context deadline exceeded` | **Bug C** (timeout HTTP mal classificato fatale, 0 retry) |
| 6 | `job_1797410318724116187_390ea10b` | `MEDIA_PREFLIGHT` | `REMOTE_CAPABILITY_MISSING` (`class=configuration`) | `read remote worker capability inventory: context deadline exceeded` | **Bug C** (timeout HTTP mal classificato fatale, 0 retry) |

---

## 2. Piano di risoluzione completo (per filo e per segno)

### Fix Bug A — `media_preflight.go:565-570` che lascia passare finestre audio impossibili (`return nil`)
1. **Codice difettoso verificato** (`refactored/internal/capabilities/scripts/mediapreflight/media_preflight.go:565-570`):
   ```go
   if resolved.DurationUS <= 0 {
       if fixed.SourceOutMS == 0 {
           return fmt.Errorf("complete-clip source window requires a certified original audio duration")
       }
       return nil   // <-- BUG! Se DurationUS non è noto e SourceOutMS=15000, il preflight dice OK!
   }
   ```
   Quando il resolver audio non popola `resolved.DurationUS` (0) ma il payload dichiara `SourceOutMS > 0` (es. 15.000 ms), `validateFixedClipAudio` ritorna `nil`! Il job brucia 6–25 minuti in LLM/TTS/render e poi muore in `COMPILING_AUDIO` quando `audio_prepare.go` fa `ffprobe` e scopre che l'audio dura solo 1.633 ms!
2. **Correzione esatta:**
   - Prima di `validateFixedClipAudio`: se `resolved.DurationUS <= 0` e `resolved.Path != ""`, eseguire una **probe audio veloce** (cached per `sha256` / `asset_id`, ~15 ms) per ottenere `DurationUS` reale.
   - Se dopo la probe `resolved.DurationUS <= 0`: **fallire chiuso sempre** (sia con `SourceOutMS == 0` che con `SourceOutMS > 0`!), restituendo errore strutturato che cita `scene_id`, `clip_id`, `source_window_ms` e `path`.
   - Esporre lo stesso controllo in `POST /api/script/preflight` (HTTP **422**) così il payload viene bloccato in < 500 ms PRIMA di accodare il job!
3. **Test di regressione** in `media_preflight_test.go`:
   - `SourceInMS=0, SourceOutMS=15000` con `resolved.DurationUS=0` e file reale da 1.633 ms → rifiutato con 422 in preflight (e se il file è illeggibile/durata 0 → rifiutato fail-closed, MAI `nil`).

### Fix Bug B — `LOCAL_ENCODE_FORBIDDEN (window_past_source)` in `finaljob` (dopo 1.157 s di render!)
1. **Diagnosi del caso esatto** (`segment-0017` e `segment-0054`, entrambi `at 0us for 14791667us` = esattamente **355 frame @ 24 fps = 14,791667 s**):
   - In `final_job_plan_source_range.go:64-92`, il codice clamp-a uno `shortfall == 1` frame, ma rifiuta se `shortfall > 1` (es. 2–3 frame persi in coda durante la quantizzazione/encode della clip localizzata — vedi anche `postmortem-sessione-20261215/06-finaljob-frame-mancanti-coda-quantizzazione.md` — oppure la clip sorgente `yt_` ha durata fisica leggermente inferiore ai 15 s nominali del nome file, es. 14,70 s = 353 frame invece di 355!).
   - Il dramma è che questo errore viene scoperto **in `PUBLISHING_DOCUMENTS` dopo che tutti gli 83 render GPU e il TTS sono già finiti (1.157 s buttati!)**.
2. **Correzione in 2 livelli (prevenzione in preflight + coerenza frame-count al render):**
   - **Livello 1 (Preflight / Dry-Run, costo ~0 ms):** in `handler_preflight.go:538` (`collectFinalJobPlanDryRun`) e `media_preflight.go`: confrontare per ogni segmento `clip` la durata richiesta nel payload (`duration_ms` / `source_out_ms - source_in_ms`) con la **durata fisica certificata in frame** (`FrameCount / FPS`) dell'asset in catalogo. Se `requested_frames > physical_asset_frames` → **HTTP 422 in preflight** con indicazione esatta `segment_id`, `asset_id`, `requested_us`, `physical_us`!
   - **Livello 2 (Coerenza al boundary `LocalizedClipCompiler` → `finaljob`):**
     - Verificare perché l'asset renderizzato `final-fragment-...` (prodotto dal render localizzato Chronon) aveva durata inferiore a `14791667us`: assicurarsi che `LocalizedClipCompiler` (`compiler.go:149`) e `final_job_compiled_plan.go` usino la **stessa esatta formula di arrotondamento frame** (`Floor` vs `Round` su `DurationUS * fpsNum / (1e6 * fpsDen)`), così Chronon non produce mai 353/354 frame quando `finaljob` ne richiede 355!
     - In `final_job_plan_source_range.go`: verificare lo `shortfall` reale di quei due asset (`e2df88f9...` e `c3ccc1d5...`); se Chronon ha droppato 2 frame in chiusura muxer, chiudere il bug di frame drop in Chronon/RenderingGen (receipt `frames_done < frames_total` deve fallire il singolo render clip con retry, NON promuovere un artefatto tronco!).
     - **Nota forense dai log live di `renderinggen-worker` di oggi:** abbiamo visto righe reali con `frames=336 frames_done=319 progress=94.9%` e `frames=240 frames_done=223 progress=92.9%`! Se un artefatto viene marcato `rendered` con meno frame di `frames_total` (o il contatore `frames_done` è solo progress sampling, verificare con `ffprobe`!), un mismatch anche di 2 frame scatena esattamente `window_past_source` in `PUBLISHING_DOCUMENTS`!
3. **Test di regressione:**
   - Test unitario in `handler_preflight_duration_budget_test.go`: clip sorgente da 14,70 s richiesta per 14,79 s → 422 in preflight.
   - Test di parità frame count tra `LocalizedClipCompiler` e `final_job_compiled_plan.go` su 100 durate non intere @ 24fps.

### Fix Bug C — Timeout HTTP 5s verso `veloxmanager.duckdns.org` classificato come `REMOTE_CAPABILITY_MISSING` (fatale, 0 retry)
1. **Codice difettoso:** `CheckFinalJobCapabilities` (chiamato da `runner/execution.go:224` e `final_job_capability_probe.go:52`) fa una `GET https://veloxmanager.duckdns.org/api/v1/jobs/capabilities` con timeout corto (~5 s), e su `context.DeadlineExceeded` / errore di rete **wrappa l'errore con `code=REMOTE_CAPABILITY_MISSING` e `class=configuration`**!
   - Siccome `class=configuration` è non-ritentabile, il job muore definitivamente in 5 s al primo singhiozzo DNS/TLS/rete di DuckDNS!
2. **Correzione esatta:**
   - **Separare errore di trasporto da assenza reale di capability:**
     - Se `errors.Is(err, context.DeadlineExceeded)` o `net.Error` o HTTP `502/503/504` → restituire errore tipizzato **`REMOTE_CAPABILITY_PROBE_UNAVAILABLE`** con **`class=transient` (retryable!)**, NON `REMOTE_CAPABILITY_MISSING` (`class=configuration`)!
   - **Retry breve con backoff + cache TTL 60 s (con stale-while-revalidate fino a 5 min):**
     - Fare 3 tentativi (timeout 4 s ciascuno, backoff 500 ms → 1,5 s) protetti da `singleflight` (così 4 job che partono nello stesso secondo fanno **1 sola** chiamata HTTPS invece di 4!).
     - Cachare l'inventario capability per **60 s**; in caso di timeout transitorio usare lo stale cache se ha < 5 minuti (loggando `WARN`), evitando che un glitch di 2 s su DuckDNS uccida i batch!
   - **Opzionale (ancora meglio):** se il worker remoto è raggiungibile anche via IP diretto / WireGuard / LAN senza passare da DNS esterno `veloxmanager.duckdns.org`, configurare l'URL interno/primario nel drop-in systemd!
3. **Test di regressione:**
   - Server mock che va in timeout al 1º tentativo e risponde 200 al 2º → preflight passa senza errore.
   - Server mock che va sempre in timeout → errore `REMOTE_CAPABILITY_PROBE_UNAVAILABLE` (`retryable=true`), **MAI** `REMOTE_CAPABILITY_MISSING` (`class=configuration`).

---

## 3. Criteri di accettazione

- [ ] `media_preflight.go:565-570` corretto: `[0,15000]ms` su audio da `1633ms` rifiutato con **422** in `/api/script/preflight` (< 1 s).
- [ ] `collectFinalJobPlanDryRun` rifiuta con **422** ogni segmento la cui finestra supera i frame fisici certificati dell'asset sorgente; parità di arrotondamento frame verificata tra `LocalizedClipCompiler` e `finaljob`.
- [ ] Verificato se gli asset `e2df88f9...` e `c3ccc1d5...` avevano frame mancanti in coda e aggiunto gate fail-closed su `actual_frames < planned_frames` subito dopo il render clip.
- [ ] Timeout verso `/api/v1/jobs/capabilities` gestito con `singleflight` + 3 retry + cache 60 s + classificazione `transient` (0 falsi `REMOTE_CAPABILITY_MISSING`).

---

## 4. Rischi e rollback

- **Cache stale su capabilities:** limitata a max 5 minuti e usata solo su timeout di rete (se il server risponde HTTP 200 con capability mancante, fallisce immediatamente `REMOTE_CAPABILITY_MISSING`).
- **Rollback:** i controlli preflight sono fail-closed e deterministici (nessun dato mutato); la cache capability si disattiva con TTL=0.
