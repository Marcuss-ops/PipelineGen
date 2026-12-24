# LF-04 · `LOCALIZED_RENDER_ENQUEUE_FAILED` per finestra scena più lunga della clip

**Stato:** IN CORSO (fix + test verdi, manca evidenza live)
**Priorità:** P0
**Area:** validazione finestre localized render, preflight, clamp runtime
**Impatto:** 11 job falliti dal 23/12 (categoria più frequente dopo publishing/capability).

## Evidenza misurata

`job_1798061838069575208_98ba59c8` (23/12 21:37):
```
stage=GENERATING_SCENE_TEXT code=LOCALIZED_RENDER_ENQUEUE_FAILED
scene capitolo-08 language it clip yt_rLccejx00HA_0_59_v1:
LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP:
scene "capitolo-08" max_duration_ms=60000 exceeds clip_duration_ms=59000;
bind stock or split the scene instead of asking the source for missing frames
```
Il job ha già pagato la generazione testo (fase GENERATING_SCENE_TEXT) prima di scoprire
che la finestra richiesta è più lunga di 1 s della clip.

## Causa radice

1. `internal/app/wiring/localizedrender/localized_render_request.go` righe 406-428
   (`validateLocalizedRenderSourceWindow`) rifiuta a runtime quando
   `in.MaxDurationMS > in.ClipDurationMS` con errore non tipizzato.
2. Il preflight `internal/capabilities/script/handler_preflight_visual_coverage.go`
   valida la copertura della clip primaria per il TTS, ma **non** clampa/verifica
   `max_duration_ms` della scena rispetto alla durata reale della clip su tutte le scene.
3. Non usa il clamp canonico `ResolveClipPlaybackWindow` (già usato per le finestre fisse,
   TP-07) per allineare la finestra alla durata certificata.

## Soluzione file-per-file

### 1. Preflight: fail-fast prima del TTS

`internal/capabilities/script/handler_preflight_visual_coverage.go`
(nuova funzione chiamata da `collectSceneVisualCoverage` / editorial check):
```go
func validateSceneRenderWindow(item itemPlan, seg segmentPlan, clipClipDurMS map[string]int64) []string {
    var problems []string
    for _, clipID := range primaryAndPostClips(seg) {
        dur := clipClipDurMS[clipID]
        if dur <= 0 { continue }
        if seg.EstimatedDurationMS > dur+clipWindowToleranceMS {
            problems = append(problems, fmt.Sprintf(
                "LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP: scene %q max_duration_ms=%d exceeds clip_duration_ms=%d (clip=%s): riduci la scena o aggiungi una clip di copertura",
                seg.ID, seg.EstimatedDurationMS, dur, clipID))
        }
    }
    return problems
}
```
Emettere `422` in preflight con codice stabile `LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP`.

### 2. Clamp runtime (flusso continuo, nessun rifiuto inutile)

`internal/app/wiring/localizedrender/localized_render_request.go`:
```go
func validateLocalizedRenderSourceWindow(in scriptgeneration.LocalizedRenderInput) error {
    if in.ClipDurationMS <= 0 { return nil }
    if in.SourceOutMS > in.ClipDurationMS {
        return fmt.Errorf("LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP: ... source_out ...")
    }
    // clamp del render alla durata fisica certificata: non chiedere frame inesistenti
    if in.MaxDurationMS > in.ClipDurationMS {
        in.MaxDurationMS = in.ClipDurationMS // già loggato come CLIP_WINDOW_CLAMPED
    }
    return nil
}
```
Aggiungere il warning `CLIP_WINDOW_CLAMPED` al report preflight (come già fa TP-07 per le
finestre fisse) e la funzione condivisa `clampSceneWindow(clipDurMS, maxDurationMS)` in
`internal/kernel/script/window.go` (unica implementazione preflight/runtime).

### 3. Origine del piano

`internal/capabilities/scripts/usecase/gencore` (dove viene costruito il piano scene):
usare `clampSceneWindow` prima di serializzare `media_plan` e `scene.max_duration_ms`.
Test di regressione sul caso capitolo-08: clip 59_000 ms, scena 60_000 ms → piano clampato
a 59_000 ms; il preflight non fallisce e il job arriva a `SUCCEEDED` con durata 59 s.

## Test

1. `internal/app/wiring/localizedrender/localized_render_window_test.go`:
   aggiungere casi `max_duration > clip` → clamp, `source_out > clip` → errore.
2. `internal/capabilities/script/handler_preflight_primary_clip_test.go`:
   `TestPreflightRejectsOrClampsSceneWindowLongerThanClip` (atteso clamp con warning
   oppure 422 con codice stabile).
3. E2E canary con scena 60s su clip 59s: nessun `LOCALIZED_RENDER_ENQUEUE_FAILED`.

## Criteri di chiusura

- [ ] 0 `LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP` su job nuovi per 7 giorni.
- [ ] `CLIP_WINDOW_CLAMPED` visibile nel report preflight e nel job event.
- [ ] Canary che riproduce il caso capitolo-08 completa con `SUCCEEDED`.

## Implementazione

Implementazione 2026-12-24: `normalizeLocalizedRenderSourceWindow` clampa `MaxDurationMS` a `ClipDurationMS` prima della validazione; test finestra/clamp verdi.
