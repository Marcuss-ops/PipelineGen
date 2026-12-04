# Ticket 08 — Chiusura strutturale Audio Fast-Path, Auto-Repair Gate Editoriale, Retention Reference-Gated (`RG-AUD-10`) e Baseline `verify-main`

**Data:** 2026-12-03
**Priorità:** **P1** — abbatte il 58% di fallimenti tardivi su gate strict, taglia 45s su `audio_compile`, protegge ObjectStore da data-loss e rende verde `make verify-main`
**Stato:** IMPLEMENTATO — Aree A (BGM), B (gap repair), C (RG-AUD-10) e D (verify-main) verdi; timing audio non misurato e riparazione a frase non implementata (vedi [09-IMPLEMENTATION-STATUS-2026-12-03.md](./09-IMPLEMENTATION-STATUS-2026-12-03.md)) *(consolida il piano esecutivo finale dei residui strutturali in [`../pipeline-speed-optimization-2026-12-02/`](../pipeline-speed-optimization-2026-12-02/00-INDEX.md), [`../2026-12-03-baseline-audit-closure/`](../2026-12-03-baseline-audit-closure/00-INDEX.md) e `RenderingGen/docs/tickets/render-audit-2026-12-03/`)*
**Repository coinvolti:** `refactored/`, `BrainRust/`, `RenderingGen/`

---

## 1. I Quattro Blocchi Strutturali Residui

Dall'incrocio di tutti i ticket aperti del 2–3 dicembre 2026 restano quattro colli di bottiglia/rischi sistemici indipendenti dai Ticket 01–07:

1. **`audio_compile` lento (`38s–54s`) e BGM iniettata per errore su `mix_policy: "voiceover_only"`** ([Speed #08](../pipeline-speed-optimization-2026-12-02/08-AUDIO-COMPILE-VOICEOVER-ONLY-BGM-AND-FIFO-OVERHEAD.md)):
   - Su `de-r8-final` (`mix_policy: "voiceover_only"`), `applyBackgroundMusicSelection` aggiunge comunque `bgm3` loopato su 19 minuti con 5 rampe di ducking, costringendo `pipelinegen-muscles` a decodificare, mixare e ricodificare AAC per `52,5s`.
2. **`editorial_gate_policy: "strict"` fallisce tardi senza auto-repair (58% failure rate dopo 4–8 min)** ([Speed #10](../pipeline-speed-optimization-2026-12-02/10-STRICT-EDITORIAL-GATE-LATE-FAILURES-AND-RETRY-WASTE.md)) + serializzazione `image_overlay` ([Speed #07](../pipeline-speed-optimization-2026-12-02/07-OVERLAY-GPU-SERIALIZATION-AND-IMAGE-CLIP-OVERHEAD.md)):
   - Un singolo buco visivo di `28,1s` contro la soglia di `25,0s` in `COMPILING_AUDIO` fa abortire l'intero job senza provare a riempire il gap con gli asset già estratti, e il rilancio con nuova chiave rigenera testo + TTS da zero.
3. **Rischio perdita dati nello sweeper ObjectStore se l'export dei riferimenti si ferma (`RG-AUD-10`):**
   - La retention reference-gated di `RenderingGen/objectstore` protegge gli artefatti leggendo l'export prodotto da `queue/cmd/artifact-keys`, ma l'export non è ancora schedulato con guardia di freschezza fail-closed.
4. **`make verify-main` bloccato in `refactored/`** ([Baseline `00-INDEX`](../2026-12-03-baseline-audit-closure/00-INDEX.md) e [`01-DEADCODE-RATCHET`](../2026-12-03-baseline-audit-closure/01-DEADCODE-RATCHET.md)):
   - `check-deadcode-baseline.sh` segna `258 > 214` (`+44`, di cui **42** nel solo package `internal/kernel/overlayplan/editorialcomposition` non ancora cablato in `rustexec`, più 4–5 piccoli file orfani);
   - `verify-no-secrets` rileva 1 segreto nel file untracked `ops/jobs/salvo_riina_20261203/manifest.json:21`;
   - warning di debito scaduto `MONITOR-YOUTUBE-DIRECT-IMPORT` in `internal/capabilities/assets/monitor/ports_enqueuer.go:20`.

---

## 2. Piano di Risoluzione Strutturale Completo

### Area A — Fix `MixVoiceoverOnly` + Fast-Path `concat` per `audio_compile` (`52s → <5s`)
1. **In `refactored/` (builder del piano audio, `applyBackgroundMusicSelection`):**
   - Se `audio.mix_policy == "voiceover_only"` (e il chiamante non ha fornito esplicitamente `audio.background_music[]`), **non aggiungere alcuna traccia `BGM` né automazioni di ducking**.
2. **In `BrainRust` (`pipelinegen-muscles` `render_audio_plan`) / `refactored`:**
   - Quando il piano audio non ha sovrapposizioni attive (nessuna BGM, nessuna automazione di gain/ducking, solo sequenza ordinata di segmenti `VOICEOVER` e `CLIP_AUDIO` separati da silenzi noti), usare un **fast-path deterministico** (generazione diretta frame AAC di silenzio per i gap + mux/encode lineare singolo senza grafo filtro multi-traccia/FIFO), portando 20 minuti di audio sotto i `3–5s`.

### Area B — Auto-Repair deterministico dell'`overlay_plan` pre-gate `strict` + Checkpoint riusabile
1. **In `internal/capabilities/scripts/overlayplan/` / `editorialgate/`:**
   - Prima di valutare `editorialgate.Evaluate` in modalità `strict`, eseguire un passo puro e deterministico `RepairOverlayPlanGaps`:
     - per ogni finestra `> MaxGapMS` (`25.000 ms`) priva di elemento visivo, selezionare dal pool già candidato e verificato della scena (immagini contestuali non ancora piazzate o frasi chiave estratte sotto il cap) un overlay nel punto mediano del gap, rispettando anti-collisione e safe-zone;
     - loggare e registrare nel report `auto_repaired_gaps` così la riparazione è trasparente e auditabile; il gate `strict` continua a fallire chiuso se e solo se il pool è esaurito e il gap resta `> 25s`.
2. **Parallelismo GPU & Batching Overlay ([Speed #07](../pipeline-speed-optimization-2026-12-02/07-OVERLAY-GPU-SERIALIZATION-AND-IMAGE-CLIP-OVERHEAD.md)):**
   - Completare il test di 5 run sequenziali sul binario `chronon3d_cli` `ed8ccdb7b` (retirement VRAM `VulkanSurfaceAuthority` + unload Ollama a fine `generate`), poi portare `gpu_lanes: 2` e usare `RENDER_BATCH` / composizione multi-item per scena sugli `image_overlay` semplici invece di 49 job singoli in fila indiana.

### Area C — Export riferimenti schedulato e Fail-Closed su staleness (`RG-AUD-10` in `RenderingGen`)
1. **In `RenderingGen/objectstore/`:**
   - Aggiungere `OBJECTSTORE_REFERENCES_MAX_AGE` (es. `30m`). Se il file dei riferimenti attivi manca, è illeggibile o ha `mtime` / timestamp interno più vecchio di `MAX_AGE`, **lo sweeper TTL/LRU salta il ciclo di cancellazione (fail-closed)**, incrementa una metrica Prometheus `objectstore_sweep_skipped_stale_refs_total` e degrada `/ready` (o emette `ERROR`).
2. **Sull'host (`systemd`):**
   - Installare `renderinggen-artifact-keys.service` + `.timer` (ogni `5m`, scrittura atomica `temp + rename` tramite `queue/cmd/artifact-keys`) così il set di chiavi protette è sempre fresco.

### Area D — Sblocco definitivo di `make verify-main` in `refactored/`
1. **Chiusura Dead-Code Ratchet (`258 → ≤ 214`):**
   - Cablare `editorialcomposition.Decode` + `Validate` nel confine `internal/platform/media/rustexec/semantic_engine_editorial_plan.go` (previa verifica sui fixture `BrainRust` attuali, rendendo vive ~40 delle 42 funzioni della wave ED), **oppure** spostare l'oracolo sperimentale sotto test/build-tag finché il produttore Rust non lo emette in produzione.
   - Rimuovere con i relativi test i 4 piccoli file realmente orfani (`final_audio_publisher.go`, `outboxevents/envelope_decode.go`, `observability/registry.go`, `voiceover/service/upload_intent.go`) e cablare `ProviderMD5Checksum` dove previsto (o rimuoverlo se sostituito da SHA-256).
2. **Pulizia segreti e import architetturale:**
   - Redigere il segreto in `ops/jobs/salvo_riina_20261203/manifest.json:21` (e aggiungere pattern di guardia per i dump operativi non tracciati).
   - Sostituire l'import diretto `youtube` in `internal/capabilities/assets/monitor/ports_enqueuer.go:20` con un port nel dominio `monitor` implementato nel wiring (`MONITOR-YOUTUBE-DIRECT-IMPORT`).

---

## 3. Test e Criteri di Accettazione

1. **`audio_compile`:** un payload con `mix_policy: "voiceover_only"` senza `background_music` esplicito produce `0` tracce `BGM` in `audio_plan.tracks` e compila 20 minuti di audio in **`< 5s`**.
2. **Auto-repair gate `strict`:** un piano con un gap di `32s` e candidati immagine/frase disponibili viene riparato deterministicamente a `< 25s` e passa `editorial_gate` al primo colpo senza retry del job.
3. **`RG-AUD-10`:** un file riferimenti vecchio di `31m` (con `MAX_AGE=30m`) blocca `0` cancellazioni nello sweeper ObjectStore e viene segnalato dalle metriche.
4. **Baseline `refactored/`:** `make verify-main` (`go build`, `go vet`, `verify-architecture`, `verify-no-secrets`, `verify-deadcode` con `MAX=214`) termina con **`exit 0`**.

---

## 4. Esito Area D (2026-12-03)

- **Dead-code ratchet chiuso:** `211 ≤ 214`, guardia exit 0. L'oracolo ED (42
  funzioni raggiungibili solo dai test) è in
  `internal/kernel/overlayplan/editorialcomposition/oracle_test.go`; tre helper
  test-only sono nei rispettivi `_test.go`. `MAX` invariato, nessuna esclusione,
  nessun test cancellato. Dettaglio in
  [`../2026-12-03-baseline-audit-closure/01-DEADCODE-RATCHET.md`](../2026-12-03-baseline-audit-closure/01-DEADCODE-RATCHET.md) §5.
- **Segreto:** `scripts/ci/ci-no-secrets-audit.sh` è verde (`gitleaks`: no leaks,
  59,5 MB). Il manifest `salvo_riina` non contiene più il valore segnalato.
- **`MONITOR-YOUTUBE-DIRECT-IMPORT` chiuso:** `ExtractionSegment` e
  `LocalizedClipText` sono DTO monitor-owned; l'adapter traduce campo per campo.
  Record rimosso dal registro con `index.yaml`/`audit.yaml` riallineati;
  `make verify-architecture` → exit 0, 0 violazioni, warning assente.
- **Verifica finale:** `make verify-main` → **exit 0** (foundation, static,
  test, changed components, architecture). Resta solo la push autorizzata per
  la prova CI.
