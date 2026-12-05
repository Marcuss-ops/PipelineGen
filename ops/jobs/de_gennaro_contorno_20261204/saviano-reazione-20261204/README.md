# Saviano / Contorno / De Gennaro — 2026-12-04

Compilation singola costruita sul formato della trilogia De Gennaro/Contorno:
cinque estratti intro con audio originale, sedici clip d'archivio seguite da
una micro-descrizione parlata, diciotto parti di epilogo e coda muta.

## Video consegnato

| Campo | Valore |
|---|---|
| Titolo | Saviano Reagisce ai Nuovi Video di Contorno che Uccide De Gennaro |
| Progetto | `saviano-reagisce-contorno-de-gennaro-20261204` |
| Job | `job_1796416392025426393_5e7290f1` |
| Idempotency key | `saviano-reagisce-contorno-de-gennaro-20261204-v2` |
| Durata | **36:02** (2.162.084 ms) |
| Drive file | [1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H](https://drive.google.com/file/d/1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H/view) |
| Cartella | `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS` / `saviano-reagisce-contorno-de-gennaro-20261204` |
| Esito | `SUCCEEDED`, `final_video_delivered:true`, `drive_publication:published` |

## Formato

- **Intro**: 5 hook brevi di Saviano dal video `yt_xZBdMoRjtKs`, 9 secondi
  ciascuno con audio originale.
- **Corpo**: 16 clip integrali con audio originale — 12 analisi di Saviano sul
  caso De Gennaro e 4 clip d'archivio su Contorno/De Gennaro. Dopo ogni clip
  arriva una micro-descrizione parlata di 15–35 parole (target 25).
- **Epilogo**: 18 parti consecutive con target 150 parole (minimo 80, massimo
  200). Il job ha prodotto 83–109 parole per parte, media 94,3 (ticket 51).
- **Coda**: 12 secondi di visual muto.
- 50 segmenti in totale (16 clip + 16 descrizioni + 18 epilogo).
- Sottotitoli burn-in e grid nativa su intro/clip. Le scene stock dell'epilogo
  sono caption-free per contratto: il testo parlato resta in voiceover.

## Epilogo stock

L'epilogo non usa un solo clip in loop. Le 18 parti sono legate a **18 clip
diverse da 4 secondi**, tutte indicizzate e provenienti dalla cartella stock De
Gennaro `1QoYtmTOUHD0w7aLNDCx846StULFEHJDI`:

- 5 da `yt_pR91fQFxIy8` (Maxiprocesso V);
- 4 da `yt_Qjvt-waE_go` (interrogatorio);
- 4 da `yt_hgLYUlIUM8Y` (trasferimento);
- 5 da `yt_h3DQGJ1AfR0` (intervista, finestre a 0/10/20/30/40 minuti).

I binding sono in `stock-meta.json` e vengono proiettati dal builder in
`output.stock_bindings` con `asset_id` come unica sorgente, `start_ms:0`,
`end_ms:4000`. Il final job ripete il clip da 4 secondi per coprire la durata
della parte, ma ogni parte ha un clip diverso. Il pool shuffle della cartella è
stato scartato dopo il fallimento del primo job (ticket 50): il Master aveva
scelto un file Drive non indicizzato e non riusciva a risolverlo.

## Stato dei problemi (chiusura 2026-12-05)

La consegna 36:02 resta quella certificata; i difetti sotto sono stati
corretti nel codice o nel payload e sono pronti per un eventuale v3.

- **Epilogo sotto target** — RISOLTO nel codice (ticket 51): il brief di piano
  entra nel prefisso condiviso come background fattuale e un draft valido sotto
  il 75% del target riceve UN tentativo di espansione, con fallback all'ultimo
  draft valido.
- **Meta-commentary** — RISOLTO (ticket 53): i 18 `source_text` sono ora fatti
  dichiarativi (media 39,8 parole), i vincoli sono nel `style`, e due filtri
  deterministici rimuovono istruzioni dal brief e metadiscorso dal parlato.
- **Clip stock da 4 s in loop** — ACCETTATO (ticket 52): 18 clip diversi; per
  il prossimo video si usano tagli indicizzati da 30–60 s.
- **Fallimento tardivo del pool** — RISOLTO (ticket 54): preflight e
  `/generate` risolvono ogni file video della cartella contro il catalogo e
  rispondono 422 elencando i file non indicizzati.
- **Warning accettato** — `TARGET_WORDS_WIDE` (ticket 55), ora 3100 contro 1404
  parole fornite dopo la riscrittura dei brief.

## Avvertenze editoriali

- **Nessun video di Contorno che uccide De Gennaro**: i «nuovi video» sono
  intercettazioni, verbali, documenti e servizi giornalistici. Contorno fu
  arrestato nel 1989 per un covo armato, non per l'omicidio di De Gennaro.
- **Nessuna reazione registrata di Saviano**: il materiale disponibile è un
  approfondimento sul caso De Gennaro, non una reazione ai nuovi video. Il
  titolo è una formula editoriale e la narrazione lo dice (ticket 49).
- **De Gennaro è morto nella tenuta in Maremma**, non in ospedale, in
  circostanze descritte dalle autorità come suicidio.
- Le tesi di Saviano su apparati, ricatti, carte distrutte, Prestipino,
  Eurolink e Polizia/ROS sono analisi giornalistiche, non sentenze.

## Verifiche

```bash
go run ./cmd/payloadlint -mode=compilation \
  ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204
# payloadlint: ok — 1 envelope checked
```

Warning accettati: `CONCURRENCY_PIN_BELOW_DEFAULT` (pin a 1 voluto) e
`TARGET_WORDS_WIDE` (target aggregato 3100 contro 1404 parole di source_text
dopo la riscrittura dei brief; i target dei singoli segmenti sono coerenti). Il
secondo è documentato nel ticket 55.

`POST /api/script/preflight`: `ok:true`, `verified:true`, `items:1`, `clips:22`,
`delivery_mode:final_video`, `effective_tts_rate:-5%`. Warning atteso:
`media_mode=mixed` + subtitles → le scene stock restano caption-free.

## Riproducibilità

```bash
python3 ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/build_saviano.py
cd refactored
scripts/submit-and-poll.sh \
  ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/saviano-reagisce-contorno-de-gennaro-20261204.generate.json \
  saviano-reagisce-contorno-de-gennaro-20261204 \
  saviano-reagisce-contorno-de-gennaro-20261204-v2 5400
```

## Giri del job

| Giro | Job | Esito | Motivo |
|---|---|---|---|
| v1 | `job_1796415375126587576_d1e0a41e` | FAILED | `PUBLISHING_DOCUMENTS`: stock pool su file Drive non indicizzato (ticket 50) |
| v2 | `job_1796416392025426393_5e7290f1` | SUCCEEDED 36:02 | binding concreti a 18 clip indicizzate |

Dettagli in `jobs.json`; il manifest di build è in `manifest.json`.
