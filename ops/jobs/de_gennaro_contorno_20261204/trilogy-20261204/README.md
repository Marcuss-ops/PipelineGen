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
- **Epilogo**: 18 parti consecutive in chiusura.
- **Coda**: 12 secondi di visual muto.
- Sottotitoli burn-in (`subs-young`, giallo, stroke nero) e grid nativa.
- `render_concurrency: 1` per non saturare l'host con tre render lunghi.

Il limite di 50 segmenti impone `16 clip + 16 descrizioni + 18 epilogo = 50`.
Per questo V3, le cui clip durano 45–60 s, usa 180 parole per parte di epilogo
(le altre due 120). Dettagli nel ticket 38.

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

## Durata stimata

Stima conservativa (clip integrali + 25 parole di raccordo a 150 wpm + epilogo
al target):

| Video | Clip | Racconti | Epilogo | Intro | Totale |
|---|---|---|---|---|---|
| V1 | 20,9 min | 2,7 min | 14,4 min | 0,75 min | **38,9 min** |
| V2 | 20,0 min | 2,7 min | 14,4 min | 0,75 min | **38,0 min** |
| V3 | 14,4 min | 2,7 min | 21,6 min | 0,75 min | **39,6 min** |

Tutti dentro la forbice richiesta 35–50 minuti. La durata reale sarà certificata
dal render.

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

| Video | Job ID | Stato al submit |
|---|---|---|
| V1 | `job_1796403360911876426_ff973d51` | QUEUED / NORMALIZING |
| V2 | `job_1796403423209928711_67799fba` | QUEUED / NORMALIZING |
| V3 | `job_1796403487681950406_afb1c273` | QUEUED / NORMALIZING |

Dettagli e idempotency key in `jobs.json`. I job sono stati inviati dal
worktree temporaneo `.submit-7addd0c25` (stesso commit del server,
`7addd0c25`): il gate di drift del submit script non è stato aggirato, è stato
soddisfatto con un checkout identico al binario in esecuzione. Il worktree è
stato rimosso dopo l'invio.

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
