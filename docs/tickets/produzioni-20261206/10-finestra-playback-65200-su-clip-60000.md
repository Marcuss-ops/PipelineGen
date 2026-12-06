# `duration_ms` assente sul clip: la finestra fissa da 65.200 ms supera una clip da 60.000 ms

**Status:** RESOLVED (2026-12-06) — finestra dalla durata fisica e preflight sui segmenti narrati
**Priority:** P2 (job perso in `COMPILING_AUDIO`)
**Area:** Script generation / compilazione audio / validazione finestra di playback
**Observed:** 2026-12-05, primo giro `contorno-ritorno-arresto-1989`
**Job:** `job_1796495718362825276_3ab7d909`
(`run_ccb2fe3d-2d5c-409a-8781-873638783101`)
**Payload:** `ops/jobs/produzioni-20261205/contorno-ritorno-arresto-1989.generate.json`

## Problema

Il job si è fermato in `COMPILING_AUDIO`:

```text
generate job handler: durable run failed: stage=COMPILING_AUDIO
code=COMPILING_AUDIO_FAILED
message=prepare original clip audio failed: scene clip-originale-01
clip yt_R4cvKf7y3e8_531_591_v1 fixed playback validation failed:
source window [0,65200]ms exceeds original audio duration 60000ms
```

Il clip dura 60 secondi esatti; il piano ha chiesto la finestra `[0, 65200]`.
Non è una finestra scritta nel payload: è una lunghezza dedotta dal compilatore
quando il segmento non dichiara `duration_ms`.

## Causa

Il mapper RenderingGen traduce un segmento clip senza `duration_ms` in una
finestra di default (qui 65.200 ms). Proprio nel commento del mapper:

```go
// duration_ms is derived from the source clip duration carried in the plan's
// Output contract. When the caller has not set it explicitly the mapper emits 0
// and lets the compiler derive it from items; for clip render jobs with items:[]
// the caller MUST set DurationMS.
```

Nel payload `items:[]` non c'era una durata per clip, quindi il compilatore ha
usato il default e ha superato la sorgente.

## Impatto

- Job perso dopo la generazione dello script.
- La classe di errore colpisce qualsiasi clip più corta della finestra di
  default e qualsiasi payload che non ripeta `duration_ms` per ogni clip.

## Correzione applicata (workaround)

`duration_ms` canonico aggiunto a **tutte** le clip di tutti e sei i payload.
Il terzo avvio (`job_1796496061922248323_93f5c1e3`) è tornato a generare lo
script (24/26 scene) e ha completato.

## Correzione richiesta

1. Se `duration_ms` manca, derivarla dalla durata reale del clip (metadato
   asset/`ffprobe`), non da un default.
2. In preflight, confrontare la finestra richiesta con la durata nota della
   sorgente e rifiutare con clip, scena e millisecondi in eccesso.
3. Non chiedere all'operatore di ripetere un dato che il catalogo già conosce.

## Criteri di accettazione

- [x] Un payload con `items:[]` e senza `duration_ms` non può produrre una
      finestra più lunga della sorgente: `clipVisualWindowUS` usa
      `clip.DurationUS` e il preflight misura ogni segmento con clip.
- [x] Il preflight nomina il clip e lo scarto prima del submit:
      `[fixed_clip_audio] <clip>: source window [0,65200]ms exceeds ...`
      (`TestPreflightRejectsOutOfRangeNarratedSegmentDuration`).
- [x] Esiste un test con clip da 60.000 ms e finestra da 65.200 ms
      nello stesso test (narrato) e con 70.800 ms su 49.002 ms (no_voiceover).

## Correzione applicata il 2026-12-06

- `clipVisualWindowUS` usa `clip.DurationUS` come sorgente completa quando non
  esiste una finestra editoriale, invece di lasciare la scena senza durata.
- `ApplySegmentClipBindings`/`ApplySegmentNoVoiceoverScenes` non sovrascrivono
  più una `DurationUS` nota con il trim: `duration_ms` è una finestra, non la
  durata dell'asset. Solo un asset senza durata usa la finestra come totale
  provvisorio.
- Il preflight misura la finestra di OGNI segmento con `duration_ms` e clip
  (narrato o `no_voiceover`), non solo `no_voiceover`.
- Test: `resolved_scene_window_test.go`,
  `TestPreflightRejectsOutOfRangeNarratedSegmentDuration` e
  `TestApplySegmentNoVoiceoverScenes...` (PASS).
