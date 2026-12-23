# Analisi job `script.generate` recenti — 2026-12-23

**Fonte:** `GET /api/jobs?limit=120` su `http://127.0.0.1:8000`, filtrato per `type=script.generate`; 96 job dal 2026-12-21T21:22Z al 2026-12-23T07:45Z. Coda `RUNNING` al momento della lettura: 0.

**Nota:** analisi basata su payload/risultati/errori dell'API. I MP4 non sono stati aperti: non è stata valutata la qualità visiva.

## Sintesi

- Ultimi 96 job `script.generate`: **12 SUCCEEDED, 55 FAILED, 29 CANCELLED**.
- Ultimi 24 h: **12 SUCCEEDED, 53 FAILED, 27 CANCELLED**; ultime 6 h: **11 SUCCEEDED, 25 FAILED**.
- I 12 successi sono 11 longform italiani + 1 canary senza final job. **Tutti gli 11 longform sono `published` e `final_video_delivered=true`**.
- Totale longform pubblicati: **8,56 h**, **52.024 parole**, **38 scene ciascuno**, **496 segmenti renderizzati** (173 `fresh_gpu`, 323 `deterministic_render_cache` = 65,1% cache), **0 render falliti**, **9,68 GB** di artifact.
- Il tempo master per il final job è costante (~5,0–6,1 min di esecuzione); la varianza end-to-end è soprattutto coda: 0,1–33,7 min.
- I 29 `CANCELLED` sono in maggioranza retry/wave soppiantate da versioni successive, non difetti dei video consegnati.
- **Ultimo batch (07:45Z): 4 job, tutti FAILED** — 3 con `remote PREPARE: HTTP 404` in `PUBLISHING_DOCUMENTS`, 1 con finestra audio 17.000 ms su clip da 9.794 ms in `COMPILING_AUDIO`.

## Video longform pubblicati (2026-12-23)

| Video | Durata | Parole | Render fresh/cache | Artifact | Coda master | Exec master |
|---|---:|---:|---:|---:|---:|---:|
| saggezza-conoscenza-e-responsabilita | 47,3 min | 4.754 | 40 / 0 | 1.118 MB | 3,3 min | 5,9 min |
| biglino-testi-antichi-e-contesto | 46,3 min | 4.701 | 0 / 30 | 964 MB | 1,1 min | 6,1 min |
| garlasco_news-intercettazioni-e-versioni | 46,0 min | 4.691 | 0 / 69 | 686 MB | 2,7 min | 5,0 min |
| garlasco_news-dna-ris-e-documenti | 47,2 min | 4.860 | 0 / 70 | 703 MB | 0,1 min | 5,2 min |
| biglino-ipotesi-e-fonti | 47,5 min | 4.823 | 0 / 31 | 975 MB | 0,1 min | 5,8 min |
| malanga-scienza-ipotesi | 45,8 min | 4.515 | 28 / 8 | 806 MB | 1,9 min | 5,7 min |
| malanga-coscienza-realta | 45,8 min | 4.555 | 28 / 13 | 798 MB | 6,8 min | 5,6 min |
| malanga-ipnosi-memoria | 46,6 min | 4.711 | 37 / 0 | 825 MB | 33,7 min | 5,7 min |
| saggezza-ascolto-e-scelte | 47,1 min | 4.799 | 40 / 2 | 1.107 MB | 8,0 min | 5,9 min |
| biglino-elohim-e-traduzione | 47,2 min | 4.790 | 0 / 31 | 972 MB | 1,6 min | 5,9 min |
| garlasco_news-cronaca-nuovi-elementi | 47,1 min | 4.825 | 0 / 69 | 722 MB | 0,9 min | 5,5 min |

Canary `vs-canary-nofinal-v4-c3d320e6e`: SUCCEEDED, 15,0 min, 2.577 parole, 20 scene, nessun final job / pubblicazione Drive.

## Failure analysis (55 FAILED)

| Fase | N | Cause principali |
|---|---:|---|
| `PUBLISHING_DOCUMENTS` | 32 | `source_range_out_of_bounds` su stock (4,791666 s richiesti vs 4,041667 s certificati), `asset_not_registered` (SHA `758e5e24…`, `8bfe31fb…`), `remote PREPARE: HTTP 404`, `ffprobe timeout`, `INCOMPLETE_RENDER_SET expected=5 successful=69/70/122`, CAS conflict sullo spool |
| `MEDIA_PREFLIGHT` | 13 | 12 × capability remota mancante `video_source_certification.v1`; 1 × durata stimata 965 s fuori dal range [1800 s, 2700 s] |
| `COMPILING_AUDIO` | 5 | finestra sorgente 17 s su clip 9,794 ms; `DURATION_SHORTFALL_AT_RUNTIME` (900,9 s e 1.544,6 s vs minimo 1.800 s); categoria overlay `entities` sconosciuta |
| `RENDERING_VIDEO` | 4 | timing sidecar Chronon mancante, traduzione sottotitoli `en` non disponibile, frozen plan cambiato, enqueue render fallito |
| `GENERATING_SCENE_TEXT` | 1 | TTS 33 s su finestra clip 12 s (`TTS_DURATION_EXCEEDS_CLIP_SOURCE`) |

Osservazioni:
- Le cause sono ripetute su più tentativi della stessa famiglia (Whack 100, Saggezza pensiero critico, Biglino/Garlasco del 00:48Z): il retry non ha cambiato il difetto, solo il numero di tentativo.
- `INCOMPLETE_RENDER_SET expected=5 successful=69/70/122` indica un disallineamento tra conteggio atteso e render effettivi, non un render mancante.
- L'HTTP 404 in `remote PREPARE` nel batch delle 07:45Z **è stato diagnosticato nella sessione** `codex-session-01a29f3e-3a3a-76a2-995b-1133287c3f713.md`: il Master 51 non espone `POST /api/v1/jobs/pre` (e nemmeno `POST /api/v1/assets/prewarm`), ma era stata aggiunta la rotta `GET /api/v1/jobs/capabilities` che dichiara `overlay_projection_finalize` e `video_source_certification.v1`. Il preflight passa perché le capability sono dichiarate, poi il client (`internal/platform/remotejob/client.go:430`) chiama `/api/v1/jobs/pre` e riceve 404. Anche il flusso seriale usa lo stesso endpoint, quindi disattivare lo split non risolve.

## Prossimi interventi consigliati

1. **Batch 07:45Z**: implementare sul Master 51 il flusso finale M2M `POST /api/v1/jobs/pre` → `POST /api/v1/jobs/{id}/finalize` con creazione durevole/idempotente del job e ritorno del job ID; dichiarare le capability solo quando le rotte corrispondenti sono davvero presenti. Verificare anche `/api/v1/assets/prewarm`. Poi rilanciare i 3 job Whack. `saggezza-pensiero-critico` non va rilanciato come video (decisione dell'utente) e comunque richiederebbe la correzione della finestra `yt_ACwHv3PdYRA_65_82_v1` da 17.000 ms a ≤9.794 ms.
2. **Whack 100**: fissare i bounds degli stock da 4,041667 s (tagliare a ≤4,041667 s o sostituire con asset certificato più lungo) e aggiungere il controllo in preflight, così il job non arriva fino al `PUBLISHING_DOCUMENTS`.
3. **Saggezza pensiero critico**: rivalidare/registrare l'asset `758e5e24e34c06b5ec7ed62c1403291ab196b04cbf459481b31288763c04effa` prima di un nuovo submit.
4. **Capability remota**: ripristinare `video_source_certification.v1` sul Master per sbloccare i 12 job `MEDIA_PREFLIGHT`.

## Aggiornamento 09:24Z — Whack Timeline consegnato

- Job padre `job_1798014761845405506_521fa912`: **SUCCEEDED**, `final_video_delivered=true`, `drive_publication=published`, Drive file `1ra_axQW8q1Fq0bVTkxYofRPiR40xVlQG`.
- MP4 finale: 716.504.952 byte, SHA-256 `0e4495b3a40336bebae9b0b1c4fb68be58d6b94496116f6c352dd837637cd448`.
- Il primo final job remoto `job_a761f691c0f05c7b` aveva assemblato lo stesso artefatto ma era terminato in delivery `BLOCKED_AUTH` per credenziali Drive scadute. Dopo il riavvio del Producer, il job padre ha ripreso con `job_7c39baeb0544c9ee`, che ha pubblicato lo stesso SHA senza ri-render.
- Il 404 PREPARE iniziale era dovuto al processo sbagliato sul Master 51 (PipelineGen invece di DataServer); il blocco successivo era un rifiuto idempotente del finalizer su Master v1.4.94, risolto con v1.4.95.
