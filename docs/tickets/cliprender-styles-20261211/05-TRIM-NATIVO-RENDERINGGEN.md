# 05 — Trim nativo RenderingGen/Chronon (zero generazioni intermedie)

**Stato:** APERTO
**Priorità:** P2
**Bloccante per:** trim a costo/qualità ottimali, non per la correttezza (il
ticket 04 è chiuso e consegna durate coerenti).

## Obiettivo

Rendere una finestra `[start_ms, end_ms)` senza produrre un file intermedio:
il renderer decodifica i frame della finestra e il mux taglia **lo stesso**
intervallo audio.

## Cosa esiste già

- `refactored/internal/capabilities/cliprender/chunk_plan.go` — partizione
  deterministica in frame, allineata ai keyframe.
- `refactored/internal/platform/renderinggen/chunk_producer.go` — invia
  `FrameRange{Start, End}` al queue.
- `RenderingGen/renderinggen/internal/processor/gpu_execution_policy.go` —
  converte il range in `FirstFrame/LastFrame`.
- `RenderingGen/renderinggen/internal/chronon/render_args.go` — emette
  `--start-frame/--end-frame`.
- `Chronon3d/src/media/video/mux/packet_assembler.cpp` — copia l'audio
  **intero** (`while av_read_frame(audio_source)` senza finestra).

## Modifiche necessarie

### 1. Chronon — finestra audio nel mux

In `Chronon3d` aggiungere al `RenderJobRequest`/mux:

```cpp
struct AudioWindow {
    int64_t start_us{0};
    int64_t end_us{0}; // 0 = fino a EOF
    bool enabled{false};
};
```

In `packet_assembler.cpp`, nel loop di copia audio:

- scartare i pacchetti con `pts + duration <= start_us`;
- fermarsi quando `pts >= end_us` (se abilitata);
- azzerare il PTS del primo pacchetto incluso (`pts -= start_us`), come già fa
  il path video con `timeline_offset_us`;
- preservare i pacchetti di priming AAC negativi solo se il loro PTS cade
  nella finestra; altrimenti scartarli.

Aggiungere un test unitario in
`Chronon3d/tests/media/test_mux_audio_window.cpp`:

- sorgente 20 s, finestra 12,5–22,5 → 10 s di audio;
- primo PTS = 0;
- nessun pacchetto oltre `end_us`;
- A/V duration entro un frame.

### 2. RenderingGen — propagare la finestra

- `prepare_stages.go`: quando `job.FrameRange != nil` e il piano ha audio,
  calcolare `start_us = FrameRange.Start * 1e6 * fps_den / fps_num` e
  `end_us = FrameRange.End * …`;
- `gpu_request.go`: passare la finestra a `chronon.RenderRequest`;
- `render_args.go`: emettere `--audio-start-us/--audio-end-us`;
- `validator.go`: rifiutare una finestra audio che eccede la durata del piano
  (stessa regola di `frame_range`).

Il piano resta quello completo: il range seleziona, non ribasa. Il piano
ClipRender dovrà quindi portare la **durata sorgente** e un `render_window`,
non una durata già tagliata.

### 3. PipelineGen — usare la finestra

- `ClipRenderPlanV1.Trim` esiste già (ticket 04); aggiungere
  `Source.OriginalDurationMS` e lasciare `DurationMS` = durata della finestra;
- `MapClipPlanToOverlayPlan` deve emettere il range di frame della finestra
  (oggi il mapper non ha un campo range: aggiungerlo come `frame_range`
  opzionale, consumato solo dal worker RenderingGen, non dal compilatore
  semantico);
- `applyTrim` diventa: nessun taglio, solo `DurationMS` e range;
- i cue si rebasano come oggi (`rebaseCues`), perché il piano parte da zero
  anche se il decoder parte da `start_frame`.

### 4. Test di accettazione

| Test | Verifica |
|---|---|
| `trim_audio_window_test` | video 10 s = audio 10 s |
| `trim_first_frame_pts` | il primo frame consegnato è `start_ms` |
| `trim_keyframe_misaligned` | seek al keyframe precedente + scarto del preroll, nessun frame duplicato |
| `trim_no_audio` | video-only: nessun errore di mux |
| `trim_cache_identity` | due finestre diverse → due fingerprint |

## Rischi

- L'allineamento al GOP può richiedere la decodifica dal keyframe precedente:
  il decoder Chronon deve supportare "seek + discard" (verificare
  `--start-frame` già lo fa).
- Il piano Chunk usa `frame_range` per partizionare; un trim non deve essere
  confuso con un chunk. Aggiungere un campo distinto
  (`source_window`) o un flag `is_trim` e testare che la validazione
  "families start at 0" non si applichi al trim single-job.
- Il PTS audio azzerato deve restare compatibile con il contratto
  `start_pts` del profilo di output.

## Criterio di chiusura

Un render `clip.render` con `trim` produce un artifact in cui:

1. `ffprobe` riporta durata video e audio pari alla finestra (±1 frame);
2. non esiste alcun file intermedio nel workspace;
3. il piano non contiene un path derivato dal taglio;
4. i quattro test sopra sono verdi su GPU reale.

Fino ad allora il ticket 04 resta la soluzione supportata.
