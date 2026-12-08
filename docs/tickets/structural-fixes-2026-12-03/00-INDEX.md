# Piano Strutturale Completo — Indice Ticket (2026-12-03)

**Data:** 2026-12-03
**Ambito:** Chiusura definitiva e strutturale di tutti i colli di bottiglia e difetti di affidabilità emersi sui job longform / multilingua del 2–3 dicembre 2026 tra **Producer 77** (`refactored/`, `RenderingGen/`, `Chronon3d/`, `BrainRust/`) e **Master 51 + Worker remoto** (`Marcuss-ops/VeloxEditiingg`).

---

> **Stato implementazione (2026-12-03):** i ticket 01–06 e 08 sono implementati e
> verificati con test locali; il ticket 07 è completo solo lato Producer 77. Il
> dettaglio puntuale, i comandi eseguiti e i criteri che richiedono Master 51 o
> un job live sono in
> [`09-IMPLEMENTATION-STATUS-2026-12-03.md`](./09-IMPLEMENTATION-STATUS-2026-12-03.md).
>
> **Aggiornamento live (2026-12-08):** il ticket 01 ha una run reale con
> `encode=0` e 61/61 segmenti dalla lane copy
> (`job_1796760179697284029_6a086c6e`, output 718 MB su Drive); restano
> `split_prepare_ms` e la verifica frame-by-frame.

## 1. Sintesi dei Problemi e Impatto Misurato

| # | Ticket | Pri | Repository | Problema reale misurato | Soluzione strutturale e impatto |
|---|---|---|---|---|---|
| **01** | [01-ZERO-REENCODE-CLIP-RENDER-TO-FINAL-JOB.md](./01-ZERO-REENCODE-CLIP-RENDER-TO-FINAL-JOB.md) | **P0** | `refactored`, `RenderingGen`, `Chronon3d` | **100% dei segmenti ricodificati in `libx264` CPU** dopo il render GPU (`57/57` su `v6` = `993s` CPU; `106/106` su `v8` = **`551s` / 9m 11s wall-clock**) per disaccordo `avcC` (`fee62853…` NVENC vs `7201ce80…` x264) e output non video-only. | Output `clip.render` direttamente `final_job`-ready (`video-only`, `1/90000`, `extradata_sha256` nel receipt) + `avcC` omogeneo di piano → **`split_prepare_ms` da `551s` a `< 5s`** (`encode = 0`). |
| **02** | [02-BOUNDED-FRAMES-FOR-NARRATION-BED-CLIPS.md](./02-BOUNDED-FRAMES-FOR-NARRATION-BED-CLIPS.md) | **P1** | `refactored`, `RenderingGen` | Stessa clip da 50s renderizzata **due volte per intero su GPU** (`con ASS` per `clip-originale-*` + `senza ASS` per `contesto-*` che ne usa solo 6–8s). | Passare `DurationFrames` limitato alla durata sigillata di `contesto-*` nel `ClipRenderPlanV1` senza ASS → **-35% / -50% tempo GPU `RENDERING_VIDEO`**. |
| **03** | [03-CLOSED-GOP-SHORT-CLIPS-AND-CHRONON-RETRY-MASKING.md](./03-CLOSED-GOP-SHORT-CLIPS-AND-CHRONON-RETRY-MASKING.md) | **P0** | `RenderingGen`, `Chronon3d` | `gop_probe.go` pretende `≥ 3` keyframe, rifiutando **ogni clip `≤ 4,0s` (`≤ 96` frame)**; i retry post-render reinviano lo stesso `JobID` a Chronon3d ottenendo `duplicate completed job_id` che **maschera l'errore vero**. | Verifica Closed-GOP esatta anche su `1..96` frame + errori di profilo non-retryable + riuso `result.mp4` (o scoping `#attempt-N`) sui retry di finalize. |
| **04** | [04-TTS-CIRCUIT-BREAKER-ISOLATION-AND-PRE-TTS-CHECKPOINT.md](./04-TTS-CIRCUIT-BREAKER-ISOLATION-AND-PRE-TTS-CHECKPOINT.md) | **P1** | `refactored` | `422` lingua e `context.Canceled` aprono il **Circuit Breaker globale TTS (`30s`)** uccidendo in `<1s` le scene sane; 1 errore TTS fa **rigenerare tutti i 49 segmenti Gemma** da zero; `kind: "clip"` senza `no_voiceover` non segnalato. | Escludere `422`/cancel dal breaker globale, allineare il backoff al cooldown, fare **checkpoint dei testi validati prima di `scene_ready_wait`** + guardia preflight. |
| **05** | [05-FIXED-MEDIA-PLAYBACK-DURATION-AND-PREFLIGHT.md](./05-FIXED-MEDIA-PLAYBACK-DURATION-AND-PREFLIGHT.md) | **P1** | `refactored` | Durata stimata/non certificata (`70.800 ms` WPM) copiata in `FixedPlayback.SourceOutMS`, facendo fallire tardi `COMPILING_AUDIO` su clip da `49.002 ms` (`v5`). | Tenere `SourceOutMS = 0` (sentinel intera clip fisica) salvo trim esplicito `segment.DurationMS > 0` + validare i trim e le code senza clip già in `/api/script/preflight`. |
| **06** | [06-GEMMA-WORD-BUDGET-SSOT-AND-REQUIRED-ANCHORS.md](./06-GEMMA-WORD-BUDGET-SSOT-AND-REQUIRED-ANCHORS.md) | **P1** | `refactored` | `clipOnlySegments` sovrascrive `max_words: 24` con `Target*2 = 36` (`10/23` sforamenti in `v6`); `ResolveWordBudget` abbassa `min_words: 55` del `-40%` (`42`, accettando `46` parole) e omette fatti chiave (`17 dicembre`). | Unico word counter SSOT, rispetto hard di `min_words`/`max_words` espliciti, **repair bidirezionale** (espansione + compressione) pre-TTS e supporto `required_anchors`. |
| **07** | [07-MASTER51-DIRECT-DRIVE-AUTH-STORAGE-AND-CACHE.md](./07-MASTER51-DIRECT-DRIVE-AUTH-STORAGE-AND-CACHE.md) | **P0** | `refactored`, `VeloxEditiingg` | Su Master 51 (`ceaa674d`) il relay Drive è pronto ma **spento lato 77** (`-75s / -166s` doppio hop); `probeArtifact` usa admin token e prende `401` su route M2M; `9.041` righe `READY/local` orfane nel DB Master; `CAS hit = 0%`. | Cablare `folder_id`/`subfolder_name`/`filename` + `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID`, allineare auth M2M su `HEAD`/`Range`, reconciler DB Master e placement cache-aware (`≥ 95%` hit). |
| **08** | [08-AUDIO-FASTPATH-EDITORIAL-AUTOREPAIR-RETENTION-AND-VERIFY-MAIN.md](./08-AUDIO-FASTPATH-EDITORIAL-AUTOREPAIR-RETENTION-AND-VERIFY-MAIN.md) | **P1** | `refactored`, `BrainRust`, `RenderingGen` | `voiceover_only` inietta comunque BGM (`52s` mix); `editorial_gate: strict` fallisce al 58% dopo 5–8 min senza auto-repair; sweeper ObjectStore senza guardia freschezza (`RG-AUD-10`); `make verify-main` bloccato (`deadcode` `258 > 214`). | Rispettare `MixVoiceoverOnly` + fast-path `concat` (`< 5s`), gap-filling deterministico pre-gate `strict`, timer + fail-closed `RG-AUD-10`, e chiusura `editorialcomposition` / segreti / `verify-main`. |

---

## 2. Ordine di Esecuzione Consigliato (Dipendenze Tecniche)

```mermaid
flowchart TD
    W1["Fase 1 — Sblocco P0 Render & Zero Ricodifica<br/>Ticket 01 (Zero Re-encode) + Ticket 03 (GOP ≤4s & Retry) + Ticket 07.1-07.2 (Master 51 Drive & Auth)"] --> W2["Fase 2 — Contratti Input/LLM/TTS Fail-Fast<br/>Ticket 04 (TTS Breaker & Checkpoint) + Ticket 05 (Fixed Duration Preflight) + Ticket 06 (Word-Budget SSOT)"]
    W2 --> W3["Fase 3 — Taglio Tempi GPU/Audio & Cache Cluster<br/>Ticket 02 (Trim Frame GPU) + Ticket 07.3-07.4 (DB Reconcile & CAS ≥95%) + Ticket 08.A-B (Audio <5s & Auto-Repair Gate)"]
    W3 --> W4["Fase 4 — Sicurezza Retention & CI Gate Verde<br/>Ticket 08.C (RG-AUD-10 Fail-Closed) + Ticket 08.D (make verify-main = 0)"]
```

1. **Fase 1 (Impatto immediato più alto — elimina ~10–12 minuti di puro spreco per ogni longform):**
   - **Ticket 01** + **Ticket 03** eliminano i `5–9 minuti` di ricodifica `libx264` CPU in `SegmentPreparer` e i falsi fallimenti GOP / retry mascherati su clip brevi.
   - **Ticket 07 (Passi 1–2)** attiva il relay diretto Master 51 → Google Drive già deployato oggi in `ceaa674d` (eliminando altri `1,5–2,5 minuti` di doppio trasferimento MP4).
2. **Fase 2 (Stabilità 100% pre-render — zero rigenerazioni inutili):**
   - **Ticket 04, 05 e 06** blindano preflight, limiti parole/ancore di Gemma e isolamento TTS, garantendo che nessun job arrivi al render con durate errate o testi fuori range e che un singolo errore TTS non butti via il copione generato.
3. **Fase 3 (Ottimizzazione profonda GPU, Audio e Multi-lingua):**
   - **Ticket 02**, **Ticket 07 (Passi 3–4)** e **Ticket 08 (A–B)** dimezzano i frame GPU sulle clip di contesto, portano `audio_compile` sotto i `5s`, attivano il riuso CAS `≥ 95%` sul worker remoto e abbattono il 58% di fallimenti tardivi su `editorial_gate: strict`.
4. **Fase 4 (Protezione dati e Governance CI):**
   - **Ticket 08 (C–D)** mette in sicurezza lo sweeper ObjectStore (`RG-AUD-10`) e porta `make verify-main` stabilmente a `exit 0`.

---

## 5. Stato di Chiusura Verificato (2026-12-03, Producer 77 + RenderingGen)

Ogni riga elenca il criterio di accettazione **raggiungibile da questa macchina** e il
comando che lo prova. I criteri che richiedono un render GPU reale su Chronon3d, un job
longform su Master 51 o un upload Drive non sono eseguibili qui e restano aperti
(«Residuo esterno»).

| # | Criterio raggiungibile | Prova | Esito |
|---|---|---|---|
| 01 | Negoziazione `avcC` di piano, reuse/copy a 0 encode, fail-closed su identità mista | `go test ./internal/platform/media/finaljob/ -run 'Identity\|AVCC'` | PASS |
| 01 | L'artefatto renderizzato proietta i campi certificati (`profile_id`, `copy_eligible`, `extradata_sha256`) | `go test ./internal/capabilities/scripts/finaljob/ -run 'Certif\|Asset'` | PASS |
| 02 | Durata di render limitata (la finestra sigillata vince, non estende mai) | `go test ./internal/app/wiring/localizedrender/` | PASS |
| 02 | Il fingerprint del piano include `duration_ms` e `video_only` (nessuna collisione in cache) | `go test ./internal/capabilities/localization/` | PASS |
| 03 | Cadenza Closed-GOP certificata per finestre da 1 a 96 frame | `go test ./renderinggen/internal/media/ -run ClosedGOP` (RenderingGen) | PASS |
| 03 | Rifiuto canonico non-retryable; il retry riprende l'artefatto completato | `go test ./renderinggen/internal/processor/` (RenderingGen) | PASS |
| 04 | Il breaker ignora cancel/422, porta il cooldown residuo, checkpoint pre-TTS | `go test ./internal/app/modules/voiceover/` | PASS |
| 05 | Sentinel `FixedPlayback.SourceOutMS` + validazione preflight della finestra | `go test ./internal/capabilities/scripts/` | PASS |
| 06 | Hard `min_words`/`max_words`, repair bidirezionale, gate dei fatti obbligatori | `go test ./internal/capabilities/scripts/usecase/gencore/ ./internal/kernel/script/` | PASS |
| 07 | Destination Drive per-job (folder/subfolder/filename) + credenziale M2M con 401 fail-closed | `go test ./internal/app/modules/script/` | PASS |
| 08 A | `mix_policy: voiceover_only` non aggiunge alcuna traccia BGM | `go test ./internal/capabilities/scripts/ -run 'EditingAssetPolicy'` | PASS |
| 08 B | Il gate strict ripara i gap > `MaxGapMS` e riporta `auto_repaired_gaps` | `go test ./internal/capabilities/scripts/overlayplan/ ./internal/capabilities/scripts/editorialgate/` | PASS |
| 08 C | La retention rifiuta un export di riferimenti stale (fail-closed, 0 cancellazioni) | `go test ./objectstore/internal/store/ -run 'Stale\|Retention'` (RenderingGen) | PASS |
| 08 D | Architettura, dead-code ratchet (`211 ≤ 214`), no-secrets, componenti di `verify-main` | `make verify-architecture verify-deadcode verify-no-secrets` | PASS |

### Residuo esterno (non eseguibile da questa macchina)

1. **01/02/03 — certificazione live su un longform reale**: richiede un job `final_job`
   con `≥ 50` segmenti su Chronon3d + Master 51 (`encode == 0`,
   `split_prepare_ms < 5s`, `segment_prep.reused + copied + derived == segments`).
2. **07 Passi 3–4 — lato Master 51 (`VeloxEditiingg`)**: reconciler
   `reconcile-local-storage` (patch `0001`, **applicato live il 2026-12-03**),
   placement cache-aware con pin automatico `PREPARE → FINALIZE` (patch `0002`,
   implementato e testato, **non deployato**), `worker_timing` completo e
   `DELETE` → `CancelTask` gRPC. Il repository Master 51 non è presente in questo
   workspace: nessuna modifica è stata committata lì.
3. **07 — deploy operativo**: `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` nei drop-in
   systemd di Producer 77 e destination Drive registrata sul Master.
4. **08 A — `audio_compile < 5s`** misurato su un payload da 20 minuti con
   `mix_policy: voiceover_only`.
5. **08 B — gate strict su piano reale** con gap da `32s` e candidati disponibili.
