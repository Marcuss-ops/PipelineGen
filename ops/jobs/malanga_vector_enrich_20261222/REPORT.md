# Corrado Malanga — arricchimento metadati e indicizzazione vettoriale (2026-12-22)

## Obiettivo

Analizzare le clip già indicizzate di Corrado Malanga e aggiungere una
`vector_description` densa (≥ 30 parole) che dica chiaramente di cosa parla la
clip, da quale canale/video YouTube proviene e riporti frasi reali del
trascritto, per migliorare il retrieval semantico (embedding E5, finestra 512
token).

## Corpus

- **666 clip** su **33 video YouTube** (6 job: `malanga_interviste_20261222` 428
  clip + lotti più vecchi del 14–15/12, di cui 238 reidratate il 18/12).
- Scope = asset con ID `yt_<video_id>_%` per i 33 video in `malanga_videos.json`.
- Include 1 clip Red Ronnie / Border Nights (oggi "MePiù: domande fondamentali").

### Analisi iniziale (`analysis.txt`, `analysis-snapshot.json`)

| Indicatore | Prima |
|---|---|
| Clip indicizzate | 666/666 |
| Indice obsoleto (`indexed_content_hash` ≠ hash contenuto) | 363 |
| `metadata.description` / `vector_description` | 0 / 666 |
| `search_text` < 30 parole | 237 (media 51,6; minimo 4) |
| Clip senza `summary`/topic/channel (lotti vecchi) | 238 |
| Clip senza trascritto | 25 |
| Titoli troncati a 40 caratteri | 98 |
| Tag rumorosi (`?`, parole vuote, duplicati) | presenti |

## Cosa è stato aggiunto

Per ogni clip (manifest in `enrichment-manifest.json`):

1. **`vector_description` + `description`** (stessa stringa, max 950 caratteri):
   - attribuzione esatta della fonte: `In questo video del canale YouTube
     <canale> («<titolo video>»), dedicato a Corrado Malanga, si parla di …`;
   - riassunto di cosa tratta la clip;
   - **citazione reale dal trascritto**: `Nel segmento si dice: «…»`;
   - temi/parole chiave;
   - soggetto e persone nominate.
2. **`topics`** puliti (concetti di dominio + parole chiave del contenuto) e
   **`tags`** lowercase senza duplicati/rumore.
3. Ripristino di `source_title`, `source_channel`, `summary`,
   `mentioned_people`, `speakers` dai payload originali (per i lotti vecchi che
   li avevano persi).
4. Stampa di `embedding_model` e `indexed_content_hash` fatta dal committer
   canonico, con nuovo evento di indicizzazione.

### Strategia di ricerca aggiornata

In `internal/platform/searchtext/strategies.go` la strategia `youtube` ora
mette prima i campi ad alto segnale (titolo, summary, description, canale,
topics, mentioned_people, speakers, hook) e poi il trascritto, perché il
trascritto da solo può saturare la finestra di 512 token di E5.

### Codice aggiunto

- `internal/platform/postgres/media/clip_enrichment.go`:
  `EnrichClipMetadata` (patch metadati + ricomposizione `search_text` canonica +
  hash semantico/revisione indice + stato `PENDING` + evento outbox
  `asset.index.requested` nella stessa transazione) e validazione della
  richiesta (`ValidateEnrichClipMetadataRequest`).
- `internal/platform/postgres/media/clip_enrichment_test.go`: 3 test unitari.
- `cmd/enrichclips/main.go`: CLI `--manifest --out [--apply] [--only ...]`.

## Risultato e verifica (`verify-final.json` / `.txt`)

- Applicazione: **666/666 righe applicate, 0 errori** (seconda passata per
  allineare `search_text` ai nuovi tag puliti; dry-run successivo: tutte
  `unchanged` tranne 1 già allineata — comportamento idempotente).
- Stato indice finale, dopo lo svuotamento della coda di indicizzazione:
  **666/666 `INDEXED`**, hash di indice fresco su 666/666 (nessun `PENDING`).
- `vector_description` presente su 666/666: **min 61 / max 158 / media 106,9
  parole** (nessuna sotto 30).
- Attribuzione fonte su 666/666; citazione dalla clip su 666/666; canale su
  666/666; topics/tags su 666/666.
- `search_text` risultante: **min 105 parole, media 237,5** (prima media 51,6).
- Modello embedding: `intfloat/multilingual-e5-base` su tutte le 666.
- Canali distinti nei metadati: 30 (inclusi quelli dei lotti vecchi ripristinati
  dai payload, es. "MePiù: domande fondamentali", "Centro Studi Akhenaton",
  "Corrado Malanga Conferences", "EVIDEON - Corrado Malanga").

Temi principali per frequenza (topic): coscienza 453, ipnosi 402, alieni 98,
tempo 90, piramidi 85, universo 78, consapevolezza 75, Dio 69, realtà 56,
religione 48.

### Controllo di ricerca semantica (ANN)

Query di prova `POST /api/media/search` / `velox clips search --mode ann`:
- "il reato di opinione in Italia" → clip Malanga `yt_4s7AR9k6Rck_337_364_v1`
  in 1ª posizione (0.879) e `yt_4s7AR9k6Rck_309_322_v1` in 3ª (0.859);
- "ipnosi regressiva e coscienza" → 5 clip del canale `KHAlGKZEaHU` ai primi
  posti (0.876–0.869).
Il test è qualitativo, non un benchmark.

## File del job

- `malanga_videos.json` — i 33 video sorgente.
- `analysis.txt`, `analysis-snapshot.json` — analisi pre-intervento.
- `asset_details.json` — dettagli operatore (trascritti + metadati) delle 666 clip.
- `payload_meta.json`, `video_meta.json` — metadati ricavati dai payload e da
  YouTube per titolo/canale esatti.
- `enrichment-manifest.json` — 666 righe di patch (input di `enrichclips`).
- `enrichment-dryrun-stats.json`, `build-manifest.log`.
- `enrichment-apply-report.json`, `apply.log`, `apply2.log`.
- `verify-enrichment.json`, `verify-enrichment.txt` (verifica intermedia),
  `verify-final.json`, `verify-final.txt` (verifica a coda svuotata).
- Script: `analyze2.go`, `fetch_details.py`, `prep_sources.py`,
  `build_manifest.py`, `verify_enrichment.go`, `dbsql.go`.

## Comandi

```bash
cd refactored
./scripts/with-velox-media-env env HOME="$HOME" PATH="/usr/local/go/bin:$PATH" \
  go run ./ops/jobs/malanga_vector_enrich_20261222/analyze2.go \
    ops/jobs/malanga_vector_enrich_20261222/malanga_videos.json \
    ops/jobs/malanga_vector_enrich_20261222/analysis-snapshot.json

./scripts/with-velox-auth python3 ops/jobs/malanga_vector_enrich_20261222/fetch_details.py
python3 ops/jobs/malanga_vector_enrich_20261222/prep_sources.py
python3 ops/jobs/malanga_vector_enrich_20261222/build_manifest.py

./scripts/with-velox-media-env /tmp/enrichclips \
  --manifest ops/jobs/malanga_vector_enrich_20261222/enrichment-manifest.json \
  --out ops/jobs/malanga_vector_enrich_20261222/enrichment-apply-report.json --apply

./scripts/with-velox-media-env env HOME="$HOME" PATH="/usr/local/go/bin:$PATH" \
  go run ./ops/jobs/malanga_vector_enrich_20261222/verify_enrichment.go \
    ops/jobs/malanga_vector_enrich_20261222/malanga_videos.json \
    ops/jobs/malanga_vector_enrich_20261222/verify-final.json
```

## Note e limiti

- Le descrizioni sono generate in modo deterministico (niente LLM): usano
  titolo video, riassunto/payload, frase migliore del trascritto, concetti di
  dominio e parole chiave. Restano quindi formule ripetute tra clip simili.
- 25 clip non avevano trascritto: la citazione usa il riassunto/titolo e la
  descrizione resta ≥ 30 parole.
- Il vecchio comando `bin/admin apply-asset-metadata-batch` non è utilizzato
  (percorso legacy che non vede gli asset solo-pgmedia); si usa il committer
  canonico `pgmedia`.
