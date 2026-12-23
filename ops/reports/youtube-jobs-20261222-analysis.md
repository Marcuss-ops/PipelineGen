# Analisi job YouTube processati il 2026-12-22 (via endpoint)

**Fonte:** `GET /api/jobs?limit=600` su `http://127.0.0.1:8000`, con token via `scripts/with-velox-auth`; cross-check su `GET /api/jobs/{id}` per un job di estrazione e uno fallito. Filtro: `created_at` con data `2026-12-22` (UTC). La lista copre `2026-12-19T10:07Z … 2026-12-23T07:45Z`.

**Nota:** `GET /api/jobs/{id}` conferma `stats`/`delivery` ma espone `completed_at=null`; per i tempi ho usato la view di `GET /api/jobs`. Non sono stati aperti MP4 né verificati i file su Drive: non è stata valutata la qualità visiva.

## Sintesi

- **56 job creati il 22/12**: 12 `youtube_clip.extract` (tutti `SUCCEEDED`), 39 `script.generate` (1 `SUCCEEDED`, 11 `FAILED`, 27 `CANCELLED`), 5 `system.cleanup` (`SUCCEEDED`).
- **Estrazione YouTube: 12/12 successi, 468 clip** (11 × 40 + 1 × 28), **0 failed, 0 skipped**, **468 caricate su Drive e 468 indicizzate**, `delivery.terminal=true` per ogni job.
- Tempo: **attesa in coda 7,9–64,4 min** (media 39,7), **esecuzione 1,2–5,2 min** (media 3,5). Il collo di bottiglia è la coda, non l'estrazione.
- 11 video sono interviste Malanga; 1 è il video Garlasco/Grimaldi (Bugalalla Crime).

## Job `youtube_clip.extract` (2026-12-22)

| Video ID | Sorgente (troncata) | Clip | Attesa min | Esec min | Failed | Drive/Index |
|---|---|---:|---:|---:|---:|---|
| `RcxlPOdvvXY` | Garlasco News – Un sasso nel bagno dei Poggi | 40 | 7,9 | 2,3 | 0 | 40/40 |
| `Mhk0zdEoJ2s` | Intervista a Corrado Malanga (Lorenzini) | 28 | 20,1 | 3,5 | 0 | 28/28 |
| `KHAlGKZEaHU` | Ipnosi Regressiva – Centro Studi Akhenaton | 40 | 20,9 | 4,4 | 0 | 40/40 |
| `BtwRqdCMGj4` | Malanga – Piramidi, origini, Dio, religione, alieni | 40 | 21,8 | 5,2 | 0 | 40/40 |
| `LIz2GaZOkgs` | Malanga: chi comanda davvero? | 40 | 23,6 | 4,8 | 0 | 40/40 |
| `RKTem1p_gog` | Trilogia della Coscienza | 40 | 28,4 | 4,7 | 0 | 40/40 |
| `ZfcVfnYPMBo` | Malanga intervistato da Antonietta Gatti | 40 | 49,4 | 5,0 | 0 | 40/40 |
| `o1lKY-KZegY` | Oltre la verità – Il Metodo Naturale | 40 | 51,1 | 4,2 | 0 | 40/40 |
| `xkOdZvrjXjY` | TCT 2.0 – Intervista Malanga | 40 | 62,0 | 2,7 | 0 | 40/40 |
| `pN-Lj5G8Y2Y` | La fine di un'era – Eugenio Miccoli | 40 | 62,5 | 2,7 | 0 | 40/40 |
| `nSGgTISx3w0` | Intervista Malanga – EVIDEON (30.10.2014) | 40 | 63,9 | 1,2 | 0 | 40/40 |
| `pstZklJDFUo` | COSCIENZA e INTELLIGENZAARTIFICIALE | 40 | 64,4 | 1,7 | 0 | 40/40 |

Totale: **12 job, 468 clip, 468 upload, 468 indicizzazioni, 0 errori**. Le cartelle Drive risultano `20261222-malanga-clips-<videoId>` (11 job) e `20261222-clips-RcxlPOdvvXY - …` (Garlasco).

## Contesto: `script.generate` del 22/12

39 job, di cui **1 successo** (`vs-canary-nofinal-v4-c3d320e6e`, 20:07Z), **11 falliti**, **27 cancellati**.

Fasce dei fallimenti (11):

| Fase | N | Codici / cause |
|---|---:|---|
| `PUBLISHING_DOCUMENTS` | 4 | `INCOMPLETE_RENDER_SET` (expected=5, successful=122), `ASSET_NOT_REGISTERED` (2), `source_range_out_of_bounds` su stock |
| `COMPILING_AUDIO` | 4 | `DURATION_SHORTFALL_AT_RUNTIME` (900,9 s e 1.544,6 s vs minimo 1.800 s), `ENQUEUE_FAILED` per overlay category `entities` sconosciuta (2) |
| `RENDERING_VIDEO` | 1 | `LOCALIZED_RENDER_FAILED` |
| `GENERATING_SCENE_TEXT` | 1 | `TTS_DURATION_EXCEEDS_CLIP_SOURCE` |
| `MEDIA_PREFLIGHT` | 1 | durata stimata 965 s fuori da [1800, 2700] s |

Cancellati (27): 12 senza errore esplicito (wave soppiantate da retry), 12 con `NO_ERROR_CODE` su run rimasta `RUNNING`, 1 `REMOTE_JOB_STALE`, 2 con errori di run precedenti. I longform pubblicati il 23/12 (Biglino, Garlasco, Malanga, Saggezza) corrispondono ai retry di questi job: i `CANCELLED` non indicano video difettosi.

## Conclusioni e prossimo intervento

- La giornata YouTube è **pulita**: estrazione, upload Drive e indicizzazione completi per tutti i 12 job.
- Il ritardo percepito è attesa in coda (fino a ~64 min), non elaborazione.
- I fallimenti `script.generate` sono problemi di configurazione/contenuto (durata, overlay category, asset non registrati, bounds stock), separati dal pipeline di estrazione.

**Prossimo intervento concreto:** se serve ridurre la latenza, aumentare la concorrenza dei worker `youtube_clip.extract` o sbatchare i 12 submit in più wave; Verificare poi con `GET /api/jobs?type=youtube_clip.extract&limit=50` che l'attesa media scenda sotto ~20 min.
