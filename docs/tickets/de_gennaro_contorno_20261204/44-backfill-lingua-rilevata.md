# Backfill text-tracks: lingua rilevata a bassa confidenza persistita come originale

**Status:** FIXED AND VERIFIED — 2026-12-04 13:35 UTC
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

## Bonifica DB

- Backup completo in
  `ops/jobs/de_gennaro_contorno_20261204/db-backup-20261204/`
  (`asset_text_tracks_before.csv`, `asset_text_track_segments_before.csv`).
- Tutte le 12 righe `es/hr/bn` delle 6 clip sono state marcate `is_current=0`
  (le 6 originali + le 6 ricreate dal backfill).

## Correzione nel codice

- `tryAcquire` rifiuta il salvataggio quando la lingua rilevata differisce
  da quella richiesta e la confidenza è `< 0.65`; non crea più un originale
  avvelenato.
- `localized_render_enqueuer.go` ignora le sorgenti con `confidence < 0.65` e
  rigenera nella lingua del job.
- Preflight `clip_subtitles`: una traccia presente ma inaffidabile fallisce
  prima della generazione; una clip mai trascritta resta transcribile.
- **Lingua forzata end-to-end** (ticket 45): il backfill ora usa
  `WhisperLanguagePort.TranscribeAudioWithLanguage`, l'adapter passa
  `--language` al bridge, il ramo Drive e il decorator di cache inoltrano la
  lingua e la includono nella chiave di cache. Un decode forzato espone
  `DetectedLanguage=it` e `Confidence=nil` (non è una detection).
- `lookupBackfillSource` propaga il source acquisito; un source nil dopo il
  lookup fallisce chiuso invece di andare in panic.
- Test: `TestTryAcquire_RejectsLowConfidenceMisdetectedLanguage`,
  `TestLocalizedRenderEnqueuer_IgnoresLowConfidenceMisdetectedSource`,
  `TestAssetSubtitleProberRejectsLowConfidenceMisdetectedSource`,
  `TestAcquireService_Priority5_ForcesRequestedLanguage`,
  `TestAcquireService_DriveFallback_ForcesRequestedLanguage`,
  `TestProcessAsset_AcquiredSourceIsPropagatedToMaterialize`,
  `TestCachedWhisperForcedLanguageIsADistinctArtifact`.

## Esito verificato

Dopo la correzione, il backfill sulle 6 clip ha prodotto:

```text
processed=6
source_ready_count=6
source_missing_count=0
created_total=50
index_repaired_total=6
subtitles_delivered_total=60
failed_lang_total=0
```

Nel DB ogni clip ha una traccia `it` `is_original=1`, `is_current=1`,
`status=READY`, con cue temporizzati (1–2 per clip); nessuna traccia originale
corrente in `es`/`hr`/`bn`. La `confidence` è NULL sulle tracce forzate: la
lingua è stata imposta dal chiamante, non rilevata dal modello.

Nota: la verifica riguarda le tracce e i sottotitoli. I due video già consegnati
restano soggetti ai ticket editoriali 21 e 22.
