# 15 — Sottotitoli senza cue usabili: preflight verde, morte all'83%

**Data:** 2026-12-09
**Priorità:** P0 (25,3 minuti di GPU/LLM/TTS bruciati su un difetto noto al secondo 0)
**Area:** `internal/app/modules/media/preflight.go`,
`internal/app/wiring/localizedrender/localized_render_enqueuer.go`,
`internal/kernel/asset/detail/subtitle_source.go`,
`internal/capabilities/scripts/jobs/failure_class.go`
**Stato:** RISOLTO nel working tree

## 1. Evidenza

`job_1796817193511570337_bdbe47cf` (Garlasco v2), `run_93d821b0-…`, fallito dopo
25,3 minuti all'83% in `RENDERING_VIDEO`:

```text
localized render failed fixed-media localized render scene hook-ris-02
clip yt_gM_7UnW1YZw_220_228_v1 language it failed:
localized render: original subtitle track ... has no usable timed cues
```

L'`input_fingerprint` e il piano erano validi: il difetto era nella sorgente
sottotitoli della clip, nota e misurabile al submit.

## 2. Causa

Due predicati diversi per la stessa domanda:

- **render** (`localized_render_enqueuer.go`): richiede track autoritativa,
  cue non vuoti **e** `!invalidSubtitleText(...)` (scarta testo tipo
  `clip description:` / `source text:` persistito come transcript);
- **preflight** (`preflight.go`, `ProbeClipSubtitle`): accettava qualsiasi track
  READY autoritativa con cue, senza il controllo sul testo.

Una track READY con cue "a forma di prompt" passava il preflight e veniva
rifiutata dal render. In più il fallimento era classificato ritentabile, quindi
i tre tentativi del run avrebbero ripetuto lo stesso lavoro.

## 3. Soluzione applicata

1. `internal/kernel/asset/detail/subtitle_source.go`: predicato unico
   `UsableSubtitleSource(track, cues)` + `AuthoritativeSubtitleSource`,
   `ReliableSubtitleSource` (soglia 0.65), `InvalidSubtitleText`.
2. Il render localizzato delega ai tre helper di dominio (nessun cambio di
   semantica, una sola definizione).
3. Il preflight usa `UsableSubtitleSource` sia sul track richiesto sia su ogni
   candidato, e quando trova solo track "prompt" fallisce con
   `SOURCE_SUBTITLES_UNUSABLE` nominando clip, lingua e track.
4. `failure_class.go`: `has no usable timed cues` → `FailureDeterministic`
   (nessun retry che possa cambiare l'esito).
5. Test: `TestUsableSubtitleSourceSharesTheRenderPredicate`,
   `TestReliableSubtitleSourceConfidenceFloor`,
   `TestAssetSubtitleProberRejectsPromptTextTranscript`, caso reale in
   `TestClassifyRunFailure_MeasuredMessages`.

## 4. Criteri di accettazione

- [x] Preflight e render usano lo stesso predicato (un solo simbolo).
- [x] Un transcript "prompt" produce 422 `SOURCE_SUBTITLES_UNUSABLE` al submit.
- [x] Lo stesso difetto è `FailureDeterministic` (nessun retry inutile).
- [ ] Replay del payload di `hook-ris-02` rifiutato prima del submit (richiede
      il payload e la clip reali).

## 5. Verifica

```bash
cd refactored
go test ./internal/kernel/asset/detail ./internal/app/modules/media \
  ./internal/capabilities/scripts/jobs ./internal/app/wiring/localizedrender -count=1
```
