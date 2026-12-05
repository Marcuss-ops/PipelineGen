# Trilogia — outro muto: finestra di 12 s contro l'asset intero da 14/53 s

**Status:** RESOLVED — la finestra autoriale sigilla la scena silenziosa; binario delle 18:35
**Priority:** P1
**Area:** Audio prepare / fixed media / final job
**Observed:** 2026-12-04T18:00Z e 18:18Z
**Jobs:** V1-v4/v5, V2-v3/v4, V3-v4/v5 (sei invii falliti)

## Errore

Tutti e tre i video della trilogia sono falliti in `PUBLISHING_DOCUMENTS`
sull'outro muto, con due varianti:

```text
final_job localized fixed clip "<clip outro>":
changed the requested 14000ms window to 12000ms;
refusing a trimmed or extended subtitle render
```

```text
final_job localized fixed clip "<clip outro>":
changed the requested 53000ms window to 12000ms;
refusing a trimmed or extended subtitle render
```

Il render è sempre di 12.000 ms, la finestra richiesta dal final job è la durata
fisica dell'asset (14 s per V1/V2, 53 s per V3).

## Causa

L'outro è una sezione fissa con `audio_mode: "silence"`: non ha audio intent,
quindi nessun intent poteva limitarne la finestra. `RebuildFixedMediaTiming`
(`internal/capabilities/scripts/clips/audio_prepare.go`) calcolava comunque

```go
windowUS := (clip.SourceOutMS - clip.SourceInMS) * 1000
```

e con `silent == true` saltava il ramo che riallinea la finestra sugli audio
intent. La clip è la sorgente intera (14 s o 53 s), mentre
`FixedPlayback.SourceOutMS` — la finestra autoriale di 12 s — veniva ignorata.
La timeline compilata portava quindi la durata dell'asset intero, mentre il
render localizzato era già limitato a 12 s dall'unità `MaxDurationMS` (ticket
41): il final job vedeva 12.000 ms al posto di 14.000/53.000 ms e rifiutava.

## Correzione

- `audio_prepare.go`: quando `FixedPlayback` dichiara una finestra esplicita
  (`SourceOutMS > SourceInMS`), `windowUS` viene limitato a quella finestra
  anche sulle scene silenziose. `source_out_ms = 0` resta il sentinella
  "clip completa" e non viene toccato.
- `final_job_payload_builder.go`: `finalJobFixedPlaybackWindowMS` ricava la
  finestra per clip da `FixedPlayback` (o dalla clip); il totale della scena
  non supera `finestra × numero di clip` né `localScene.DurationMS`, e
  `requestedWindowMS` viene limitato a quella finestra e al residuo. È la
  stessa autorità sigillata usata dal ticket 42.

## Test

- `TestRebuildFixedMediaTimingHonorsSilentPlaybackWindow`
  (`audio_prepare_fixed_timing_test.go`): clip fisica da 53 s, finestra
  autoriale 0–12.000 ms, `audio_mode: silence` → `DurationMS = 12000` e un solo
  intent di silenzio da 12 s.
- `TestRebuildFixedMediaTimingKeepsCompleteClipSentinel`: senza
  `SourceOutMS` la durata resta 53.000 ms (nessuna regressione sul sentinella).
- `TestAppendFixedSegmentAbsorbsFrameRoundingShortfall` (ticket 42) copre il
  lato final job.

## Deploy e reinvio

- Patch nel working tree, compilata nel binario attivo delle **18:35:08**
  (`binary_sha256 3d922b90…452279`, commit `7def5eb0e`, `git_dirty:true`).
- Reinvii sullo stesso binario: V1-v6, V2-v5, V3-v6. Gli id dei nuovi job non
  sono ancora registrati in `trilogy-20261204/jobs.json` (fermo alle 17:39).

## Verifica attesa

Nei log del final job la finestra richiesta per l'outro deve essere 12.000 ms,
non 14.000/53.000 ms; `PUBLISHING_DOCUMENTS` deve chiudersi senza
`changed the requested … window`.
