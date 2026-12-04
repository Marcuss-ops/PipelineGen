# Backfill text-tracks: lingua rilevata a bassa confidenza persistita come originale

**Status:** FIXED IN CODE — bonifica DB in corso
**Priority:** P1
**Area:** Text tracks / ASR / backfill
**Observed:** 2026-12-04 12:53 UTC
**Comando:** `pipelinegen-admin text-tracks-backfill --source youtube --languages it --asset-ids ... --all --apply --json`

## Errore

Il backfill forzato su `it` ha processato le 6 clip ma ha salvato nuove tracce
con la lingua **auto-rilevata** da Whisper (`es`, `hr`, `bn`) invece di `it`:

```text
backfill: acquired source track and cues saved
  asset_id=yt_Qjvt-waE_go_40_44_v1 language=es source_type=whisper
  ...
source_ready_count=0 source_acquired_count=0 source_missing_count=6
failed_reason_no_source=6
```

`AcquireCommand.Language` è solo un hint per i file VTT/SRT locali; il ramo
Whisper usa `TranscribeAudioWithDetection` e restituisce la lingua rilevata.
`tryAcquire` salvava quella lingua come `IsOriginal=true` senza confrontarla
con la lingua sorgente richiesta. Il risultato erano 6 nuove righe
`is_current=1` con lo stesso testo/confidenza sbagliati delle righe originali.

## Bonifica

- Backup completo in
  `ops/jobs/de_gennaro_contorno_20261204/db-backup-20261204/`
  (`asset_text_tracks_before.csv`, `asset_text_track_segments_before.csv`).
- Tutte le 12 righe `es/hr/bn` delle 6 clip sono state marcate `is_current=0`
  (le 6 originali + le 6 ricreate dal backfill).
- Il render v11, non trovando una sorgente originale corrente, rigenera la
  traccia `it` con la lingua forzata dal job.

## Correzione nel codice

- `tryAcquire` ora rifiuta il salvataggio quando la lingua rilevata differisce
  da quella richiesta e la confidenza è `< 0.65`; non crea più un originale
  avvelenato.
- `localized_render_enqueuer.go` ignora le sorgenti con `confidence < 0.65` e
  rigenera nella lingua del job.
- Preflight `clip_subtitles`: una traccia presente ma inaffidabile fallisce
  prima della generazione; una clip mai trascritta resta transcribile.
- Test: `TestTryAcquire_RejectsLowConfidenceMisdetectedLanguage`,
  `TestLocalizedRenderEnqueuer_IgnoresLowConfidenceMisdetectedSource`,
  `TestAssetSubtitleProberRejectsLowConfidenceMisdetectedSource`.

## Esito

Nessun video finale prodotto da questo comando. La bonifica DB è applicata; la
traccia `it` definitiva viene creata dal render v11 e va verificata con
`is_original=1`, `is_current=1`, confidenza e cue temporizzati.
