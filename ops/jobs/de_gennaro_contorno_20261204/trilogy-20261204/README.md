# Trilogia De Gennaro / Contorno / Riina — 2026-12-04

Tre compilation separate, costruite con lo stesso formato delle consegne
`carte v2h` / `arresto v2e` e con **clip diverse** per ogni video.

## I tre video

| # | Titolo | ID progetto | Payload |
|---|---|---|---|
| V1 | Nuovi video rivelano gli Ultimi Momenti di De Gennaro in Ospedale | `de-gennaro-ultimi-momenti-20261204` | `v1-de-gennaro-ultimi-momenti-20261204.generate.json` |
| V2 | Nuovi Video di Totuccio Contorno Mentre Uccide De Gennaro CAMBIANO TUTTO! | `contorno-nuovi-video-20261204` | `v2-contorno-nuovi-video-20261204.generate.json` |
| V3 | Figlio Di Riina Reagisce Alla Morte Di De Gennaro! | `figlio-riina-reazione-20261204` | `v3-figlio-riina-reazione-20261204.generate.json` |

## Formato

- **Intro**: 5 estratti d'archivio con audio originale, 9 secondi ciascuno.
- **Corpo**: 16 clip integrali con audio originale. Dopo ogni clip arriva una
  micro-descrizione parlata di 15–35 parole (ordine clip → descrizione, come
  richiesto il 2026-12-04).
- **Epilogo**: 18 parti consecutive in chiusura (150 parole per parte su V1/V2,
  220 su V3).
- **Coda**: 12 secondi di visual muto.
- Sottotitoli burn-in (`subs-young`, giallo, stroke nero) e grid nativa.
- `render_concurrency: 1` per non saturare l'host con tre render lunghi.

Il limite di 50 segmenti impone `16 clip + 16 descrizioni + 18 epilogo = 50`.
Per questo V3, le cui clip durano 45–60 s, usa 220 parole per parte di epilogo
(le altre due 150). Dettagli nel ticket 38; il minimo dell'epilogo è 80 parole
(ticket 48).

## Clip e sovrapposizione

| Coppia | Clip condivise | % sul set più piccolo |
|---|---|---|
| V1 ∩ V2 | `yt_THUUsopcG8Q_3245_3304_v1` | 6,2% |
| V1 ∩ V3 | nessuna | 0% |
| V2 ∩ V3 | nessuna | 0% |

Il limite richiesto era 30%: la trilogia sta sotto in ogni combinazione.
Le 16 clip del corpo sono elencate in `manifest.json`; `clip-meta.json` contiene
titolo, summary, durata e disponibilità locale/Drive di tutte le 65 clip usate
(intro, corpo, coda).

Quattro clip non hanno file locale ma hanno il file Drive e vengono
materializzate dal job: `Ex1UOVTg8jE_main_01/03/10_part01` e
`yUlPGkr8NiE_main_04_part01`.

## Durata consegnata

Durata certificata dal render finale (audio master):

| Video | Job | Durata | File Drive |
|---|---|---|---|
| V1 | `job_1796411968558849177_aea3a68d` | **36:39** | [1zS94tIHmIu9JXLuJWCzku_GNt3u0T5RQ](https://drive.google.com/file/d/1zS94tIHmIu9JXLuJWCzku_GNt3u0T5RQ/view) |
| V2 | `job_1796412624023136280_cf48e287` | **35:29** | [1q1uIPVtfrV-RnrYaWTcFU68joCkg3WXK](https://drive.google.com/file/d/1q1uIPVtfrV-RnrYaWTcFU68joCkg3WXK/view) |
| V3 | `job_1796411165880532388_8706a69b` | **36:05** | [1kpoumM3utqxgG5wFJMcxy1IA2qVoMADP](https://drive.google.com/file/d/1kpoumM3utqxgG5wFJMcxy1IA2qVoMADP/view) |

Tutti dentro la forbice richiesta 35–50 minuti, pubblicati in
`1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`. Le versioni precedenti di V1 (34:08) e
V2 (34:52) restano nella stessa cartella ma sono superate; il file V3 è stato
sovrascritto nello stesso ID Drive ed è già la versione 36:05. I file da
consegnare sono quelli della tabella.

## Verifiche eseguite

```bash
go run ./cmd/payloadlint -mode=compilation \
  ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204
# payloadlint: ok — 3 envelope(s) checked
```

Warning accettati: `CONCURRENCY_PIN_BELOW_DEFAULT` (pin a 1 voluto) e
`TARGET_WORDS_WIDE` (il target aggregato supera le parole delle istruzioni
`source_text`; i target dei singoli segmenti sono coerenti).

`POST /api/script/preflight` su tutti e tre: `ok:true`, `verified:true`,
`items:1`, `clips:22`, `delivery_mode:final_video`, `effective_tts_rate:-5%`.

## Submit

```bash
cd refactored
scripts/submit-and-poll.sh \
  ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/v1-de-gennaro-ultimi-momenti-20261204.generate.json \
  de-gennaro-ultimi-momenti-20261204 de-gennaro-ultimi-momenti-20261204-v1 5400
```

Stessa forma per V2 (`contorno-nuovi-video-20261204-v1`) e V3
(`figlio-riina-reazione-20261204-v1`). Il polling può essere lasciato in
background: il job vive sul server anche se il comando locale termina.

## Job ID

| Video | Job ID | Idempotency key | Esito |
|---|---|---|---|
| V1 | `job_1796411968558849177_aea3a68d` | `...-v9` | SUCCEEDED 36:39 |
| V2 | `job_1796412624023136280_cf48e287` | `...-v10` | SUCCEEDED 35:29 |
| V3 | `job_1796411165880532388_8706a69b` | `...-v8` | SUCCEEDED 36:05 |

Dettagli, versioni superate e giri falliti in `jobs.json`. I tre job sono
stati inviati con `scripts/submit-and-poll.sh` dal checkout `7def5eb0ea5e`, lo
stesso commit del binario in esecuzione (`sha256
9f70c040…37acc8`, `git_dirty:true` per le patch non committate dei ticket
41/42/43).

## Avvertenze editoriali

I tre titoli sono quelli richiesti dall'operatore, ma due affermano cose che le
fonti non sostengono e uno promette una reazione che non esiste. I payload
contengono guardrail espliciti e gli epiloghi chiariscono la differenza:

- **V1** — la morte è avvenuta nella tenuta in Maremma, non in ospedale
  ([ticket 35](../../../docs/tickets/de_gennaro_contorno_20261204/35-v1-titolo-ospedale-non-supportato.md)).
- **V2** — non esiste un video di Contorno che uccide De Gennaro; i «nuovi
  video» sono intercettazioni e documenti
  ([ticket 36](../../../docs/tickets/de_gennaro_contorno_20261204/36-v2-titolo-contorno-uccide-non-supportato.md)).
- **V3** — l'intervista di Salvo Riina è del settembre 2025, prima della morte;
  non risulta una reazione pubblica
  ([ticket 37](../../../docs/tickets/de_gennaro_contorno_20261204/37-v3-figlio-riina-reazione-non-esiste.md)).

## Riproducibilità

```bash
python3 ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/build_trilogy.py
```

Lo script riscrive i tre payload e `manifest.json` da `clip-meta.json`. I clip
ID sono deterministici; un rerun con la stessa idempotency key non duplica il
job.
