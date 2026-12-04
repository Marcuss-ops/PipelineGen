# Compilation carte v2f: durata clip localizzata diversa nel final job

**Status:** RESOLVED — asset sostituito in v2g/v2h; confronto durata corretto nel codice e durate del catalogo realignate
**Priority:** P1
**Area:** Final job / localized fixed clip / subtitle render
**Observed:** 2026-12-04T15:00Z
**Job:** `job_1796396080808814768_39300fee`
**Clip:** `yt_1qjQUuvJAYE_518_624_v1`

## Errore

Il job v2f ha completato script, voiceover, render e `COMPILING_AUDIO`, poi è
fallito in `PUBLISHING_DOCUMENTS`:

```text
remote final job: resolve intro clip yt_1qjQUuvJAYE_518_624_v1:
final_job localized fixed clip "yt_1qjQUuvJAYE_518_624_v1"
changed duration from 106000ms to 105541ms;
refusing a trimmed or extended subtitle render
```

La correzione `duration_ms: 105549` ha sbloccato l’audio locale, ma la clip
localizzata risultante dura 105.541 ms; il final job la confronta con la
finestra fissa da 106.000 ms e rifiuta il render sottotitoli.

## Causa

La durata non è allineata tra payload locale, artifact localizzato e piano del
final job. Il final job non accetta che la clip localizzata cambi la durata
della finestra fissa, perché i sottotitoli sarebbero tagliati o estesi.

## Correzione

- Allineare la durata della clip localizzata (105.541 ms) al piano del final
  job e al payload, oppure rigenerare la clip con la durata canonica e padding
  esplicito.
- Non usare un `duration_ms` intermedio (105.549) che non coincide né con
  l’audio misurato né con la finestra fissa.
- Aggiungere un controllo preflight che confronti la durata localizzata con la
  finestra fissa prima di `PUBLISHING_DOCUMENTS`.

## Alternativa in preparazione

L’altra sessione sta preparando la sostituzione della clip 13 con un asset già
processato e con durata canonica, così il render localizzato non deve tagliare
la finestra e i sottotitoli restano sincronizzati.

## Esito

Il job v2f non ha pubblicato il video “carte”. Il video “arresto” resta
consegnato; il job carte è in attesa del payload con la clip sostitutiva.

## Esito finale (2026-12-04 15:25)

La clip con durata discordante è stata sostituita con `yt_4IpB8dN6p9Y_13_25_v1`; il v2h è stato pubblicato con sottotitoli burn-in e senza accorciare la finestra canonica. Job riuscito: `job_1796397244239700472_0b90bfa2`.

## Riallineamento DB (2026-12-04 16:35)

Le durate del catalogo PostgreSQL (`pipelinegen_media.media_assets`) sono state
riallineate ai byte reali con `ffprobe`:

- 155 asset video/audio hanno un file locale; 155 probe riusciti;
- 18 righe aggiornate (17 clip/planner con delta 0–583 ms, più il voiceover
  `vo_5829f41332f00b63` che aveva `duration_ms=0` e dura 48.888 ms);
- nessun aggiornamento oltre 2.000 ms di delta, per non sovrascrivere una
  durata quando il path punta a un file diverso;
- la clip 13 (`yt_1qjQUuvJAYE_518_624_v1`) non ha byte locali, quindi il suo
  `106000` resta nel catalogo: il codice non lo usa più come termine di
  confronto (vedi `resolveFinalJobFixedMediaAsset`).

Script applicato e rollback: `refactored/data/maintenance/duration-realign-20261204.sql`
e `duration-rollback-20261204.sql` (directory `data/` ignorata da git).
