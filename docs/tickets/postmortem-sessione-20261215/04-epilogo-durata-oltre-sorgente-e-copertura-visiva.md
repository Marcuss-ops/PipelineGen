# Ticket 04 — Epilogo da 724s legato a una clip singola da 62s: errore scoperto solo al 98% del render

**Stato:** APERTO nel codice (nel payload canarino è stato aggirato passando al binding `stock_pool`, ma il buco di validazione in preflight e nel builder resta aperto)
**Priorità:** P0 (spreca 40+ minuti di GPU/render prima di fallire)
**Area:** Preflight / Localized Render / Copertura Visiva (`internal/capabilities/script`, `internal/app/wiring/localizedrender`, `internal/capabilities/scripts/renderunits`)

---

## 1. Sintomo osservato ed evidenze

Durante il primo canarino sul binario `ff9d63a7e` (`job_1797325204796503654_5319358e`, `codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, righe 59132–59850):
- `/api/script/preflight` risponde `ok: true`, zero errori su 51 clip.
- Il job esegue 50/51 render di scena sul worker remoto (circa 35–40 secondi a scena).
- Al **98%** (scena 51: `epilogo-finale`, `source_text_verbatim`, 1.810 parole → ~724 secondi di TTS), il render fallisce perché il segmento era associato a una singola clip fissa `yt_jdr5-Qx479g_592_654_v1` lunga **62 secondi** (`source_out_ms` richiesto = 724s > durata sorgente 62s).

---

## 2. Causa radice nel codice

1. **Preflight cieco alla durata TTS rispetto alla sorgente visiva:** `/api/script/preflight` verifica che ogni `clip_id` esista e che eventuali finestre esplicite `(source_in_ms, source_out_ms)` stiano dentro la durata della clip, **ma non confronta** la durata stimata del testo parlato (`source_text` / `target_words`) di una scena `narration` con la durata effettiva delle clip fisse (`clip_ids`) assegnate a quella scena.
2. **Semantica ambigua tra clip di evidenza e B-roll continuo:** quando `runner_phase_voiceover_synthesis.go:150-175` calcola `scene.DurationMS` dal TTS reale (724.000 ms) per una scena senza `duration_ms` fisso, passa quella durata a `localizedRenderEnqueuerAdapter` con una singola clip sorgente da 62.000 ms. Non esiste alcuna politica dichiarata per coprire il delta (662 secondi scoperti!).
3. **Mancanza di un gate intermedio post-TTS / pre-render:** anche dopo che il TTS è stato sintetizzato (pochi secondi di wall time), il runner accoda tutti i 50 render prima di accorgersi che la scena 51 chiede 724s da una sorgente di 62s.

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.**
Scoprire un'impossibilità matematica (`724s > 62s`) dopo 50 render remoti è un difetto di architettura del contratto di validazione. Servono tre livelli di difesa coordinati: **preflight deterministico**, **gate post-TTS prima del fan-out video**, e **politica esplicita di copertura visiva** per scene lunghe.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Gate deterministico in `/api/script/preflight` (fail-fast in < 1 secondo)
1. In `internal/capabilities/script/handler_preflight.go` (e `internal/capabilities/scripts/payloadcheck/payloadcheck.go`):
   - Per ogni segmento con `no_voiceover != true` e `len(clip_ids) > 0` (e senza `stock_binding` / `stock_pool` associato):
     1. Calcolare `estimated_tts_ms` dal numero di parole (`source_text` se verbatim, altrimenti `target_words`) usando il rate reale del profilo voce (es. `150 WPM` nominale + banda minima prudenziale `175 WPM` per non creare falsi positivi, o `min_estimated_ms` al 180 WPM).
     2. Calcolare `available_visual_ms` come somma delle durate certificate delle clip fisse assegnate al segmento (o della singola finestra `source_out_ms - source_in_ms`).
     3. Se `min_estimated_ms > available_visual_ms` (e il segmento non dichiara `stock_pool` né `visual_fill_policy: "loop_source"`), **rifiutare il payload in preflight** con codice strutturato:
        ```text
        SCENE_TTS_EXCEEDS_VISUAL_SOURCE: segment "epilogo-finale" estimates ~724s of narration (1810 words) but bound clip "yt_jdr5-Qx479g_592_654_v1" lasts only 62s; bind a certified stock_pool, add more clips, or split the segment
        ```

### Fase B — Gate esatto post-TTS / pre-render (prima di accodare i render sul worker remoto)
1. In `internal/capabilities/scripts/runner_phase_voiceover_phase.go` (o subito prima di lanciare `EnqueueLocalizedRender` in `runner_phase_voiceover_synthesis.go` / `scene_ready_coordinator.go`):
   - Una volta noto `audioRef.Duration` esatto per una scena, verificare che:
     - se la scena è coperta da clip fisse non-stock (senza loop policy), `ceil(audioRef.Duration * 1000) <= sum(clip_window_duration_ms)` (con eventuale tolleranza sub-frame di 1 frame).
     - Se viola il vincolo, fallire **subito** con errore `class=deterministic_contract` (`TTS_DURATION_EXCEEDS_CLIP_SOURCE`) **prima** di inviare i render delle altre scene (o cancellando immediatamente il contesto del fan-out).

### Fase C — Politica esplicita di copertura visiva per scene lunghe (`stock_pool` / `loop_source`)
1. Formalizzare nello schema payload (`docs/operations/script-generate-payload-schema.md` e `internal/kernel/script/generation_envelope.go`) le tre modalità consentite quando una scena narrata supera la durata di una singola clip:
   - **Modalità 1 (Raccomandata per epiloghi lunghi): `stock_bindings` mirato per scena** — il builder espande la scena lunga su clip distinte del pool stock certificato, ruotandole senza stirare alcuna sorgente (come applicato su `canary2-stock`).
   - **Modalità 2: `visual_fill_policy: "loop_source"` (opzionale e opt-in)** — se l'utente chiede esplicitamente di ciclare una singola sorgente B-roll compatibile, il builder emette $N$ `SceneRenderUnit` / segmenti di timeline contigui di lunghezza $\le \text{source\_duration\_ms}$ anziché un'unica richiesta da 724s.
   - **Modalità 3: split esplicito in più segmenti narrati**, ciascuno accoppiato a una propria clip certificata.
2. In tutti i casi, **vietare** l'emissione di qualsiasi `LocalizeInput` con `MaxDurationMS > ClipDurationMS` (o `SourceOutMS > ClipDurationMS`) aggiungendo un'asserzione esplicita in `localizedRenderEnqueuerAdapter.localizeInput` (`internal/app/wiring/localizedrender/localized_render_request.go`).

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Preflight test: un payload equivalente a `canary1` (1.810 parole su clip fissa da 62s senza `stock_binding`) viene **rifiutato in preflight** con `SCENE_TTS_EXCEEDS_VISUAL_SOURCE` prima di creare alcun job. (`TestScriptPreflightRejectsEpilogueExceedingBoundClip`; test verdi `go test ./internal/capabilities/script`.)
- [x] Unit test post-TTS: se il TTS effettivo supera la durata della clip fissa di una scena, il runner fallisce in fase voiceover senza eseguire 50 render remoti inutili. (`TestValidateNarrationVisualCoverageRejectsTTSPastClip`; gate chiamato in `runner_phase_voiceover_synthesis.go` prima di sigillare la scena e accodare il render; `TestValidateNarrationVisualCoverageAllowsOneFrameHold`.)
- [x] Unit test `localizedRenderEnqueuerAdapter`: rifiuta `SourceOutMS > ClipDurationMS` o `MaxDurationMS > ClipDurationMS` per sorgenti non-loop. (`TestLocalizedRenderRejectsWindowLongerThanClip` e `TestValidateLocalizedRenderSourceWindowAcceptsWithinClip` verdi.)
- [ ] Canarino Ep.01 con epilogo verbatim da ~1.810 parole coperto da `stock_bindings` (o `loop_source` esplicito) completa 100% dei render senza superamento della durata sorgente.
