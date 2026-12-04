# Backfill: lingua forzata ignorata su Drive/cache e source nil dopo l'acquisizione

**Status:** FIXED AND VERIFIED — 2026-12-04 13:35 UTC
**Priority:** P1
**Area:** Text tracks / ASR / backfill
**Observed:** 2026-12-04 13:28–13:35 UTC
**Assets:** `yt_pR91fQFxIy8_8_12_v1`, `yt_pR91fQFxIy8_32_36_v1`, `yt_Qjvt-waE_go_40_44_v1`, `yt_kInoApibnOw_32_36_v1`, `yt_kInoApibnOw_8_12_v1`, `yt_kInoApibnOw_16_20_v1`

## Errore 1 — `--languages it` restava un hint, non una lingua forzata

Il backfill chiamava `TranscribeAudioWithDetection` sul ramo Drive (priority 2.5),
che esegue l'auto-detect. Il bridge Python supportava già `--language`, ma
l'adapter Go non lo passava e il decorator di cache non inoltrava l'operazione.
Risultato: le sei clip venivano rifiutate dal guard low-confidence con
`detected "es"/"hr"/"bn" ... while requested source is "it"`, senza creare la
traccia italiana.

## Errore 2 — source nil dopo un'acquisizione riuscita

In `lookupBackfillSource` il risultato di `acquireMissingSource` era assegnato
con `:=`, shadowando la variabile esterna. Quando l'acquisizione riusciva
(`done=false`, `acqErr=nil`), il flusso proseguiva con il vecchio `source=nil`
e `ProcessAsset` andava in panic su `source.TextHash`. Il bug era latente perché
in precedenza l'acquisizione falliva quasi sempre; è emerso appena la lingua
forzata ha iniziato a salvare tracce valide.

## Correzione

- `WhisperLanguagePort` opzionale in `texttracks/acquire.go`; il ramo priority 5
  usa `TranscribeAudioWithLanguage` quando il chiamante dichiara la lingua.
- `WhisperTranscriberAdapter.TranscribeAudioWithLanguage` passa
  `--language <tag>` al bridge; la lingua del testo è `language` (decode
  forzato), non `detected_language` (guess non forzato).
- Per un decode forzato `Confidence` è `nil`: non è una detection, quindi non
  deve alimentare il filtro low-confidence del renderer.
- `CachedWhisperTranscriber.TranscribeAudioWithLanguage` inoltra la lingua e la
  include nella chiave di cache (`language=it` vs `language=auto`), così un
  risultato italiano non può essere servito da una vecchia entry spagnola.
- Il ramo Drive (priority 2.5) usa lo stesso helper forzato.
- `lookupBackfillSource` propaga il source acquisito e `ProcessAsset` /
  `repairUntimedSource` falliscono chiusi se il source è nil.

## Test aggiunti

- `TestAcquireService_Priority5_ForcesRequestedLanguage`
- `TestAcquireService_DriveFallback_ForcesRequestedLanguage`
- `TestProcessAsset_AcquiredSourceIsPropagatedToMaterialize`
- `TestWhisperTranscriberAdapter_ForcedLanguagePassesFlagAndUsesDecodeLanguage`
- `TestCachedWhisperForcedLanguageIsADistinctArtifact`

## Verifica live

Comando eseguito con l'ambiente della unit e come utente `pierone`:

```bash
pipelinegen-admin text-tracks-backfill \
  --source youtube --languages it \
  --asset-ids 'yt_pR91fQFxIy8_8_12_v1,...' --all --apply --json
```

Report: `processed=6`, `source_ready_count=6`, `source_acquired_count=0`
(le tracce erano già state create nei run precedenti), `created_total=50`,
`subtitles_delivered_total=60`, `failed_lang_total=0`, `failed_reason_*=0`.

Verifica DB: 6/6 clip con traccia `it` `is_original=1`, `is_current=1`,
`status=READY`, cue temporizzati (1–2 per clip), `confidence` NULL perché
lingua forzata. Nessuna traccia originale corrente in `es`/`hr`/`bn`.
