# Garlasco — arricchimento metadati e indicizzazione vettoriale (2026-12-22)

## Obiettivo

Stesso trattamento applicato al corpus Corrado Malanga: per ogni clip del caso
Garlasco / Chiara Poggi già presente nel catalogo, una `vector_description`
densa (minimo 30 parole) che identifichi la fonte (emittente TV o canale
YouTube, con il titolo esatto del video), dica di cosa parla la clip, riporti
frasi reali del trascritto e aggiunga temi/persone per il retrieval vettoriale.

## Corpus

- **2337 clip live** su **195 video**, raggruppate in 4 lotti storici
  (2026-11-24, 2026-12-18, 2026-12-19, 2026-12-21: `saggezza_garlasco_*`,
  `garlasco_serie10_*`, `garlasco_garofano_serie10_*`, stock Rai/Tg1/La7).
- Scope = asset con ID `yt_<video_id>_%` per i 195 video in
  `garlasco_videos.json`. Il controllo finale vede 2361 righe nello scope:
  2337 live + 24 `DELETED` (non toccate).
- Il catalogo copre emittenti e canali eterogenei: Rai/Tg1/RaiNews, La7,
  Tgcom24/Mediaset, NOVE, Bugalalla Crime, GTA Mattia, Oltre La Tempesta,
  Archivio True Crime, approfondimenti e podcast.

### Analisi iniziale (`analysis.txt`, `analysis-snapshot*.json`)

| Indicatore | Prima |
|---|---|
| Clip totali nello scope | 2361 |
| Indice non fresco (`indexed_content_hash`) | 1015 |
| `metadata.vector_description` | 0 |
| `search_text` < 30 parole | 1140 (media 42,9) |
| Clip senza `summary`/canale (lotti vecchi) | 989 |
| Clip con `description` grezza | 154 |

## Cosa è stato aggiunto

Per ogni clip (`enrichment-manifest.json`, 2337 righe):

1. **`vector_description` + `description`** (fino a 950 caratteri):
   - attribuzione esplicita: `In questo video dell'emittente televisiva Rai
     (canale YouTube Rai, «<titolo>»), dedicato al caso Garlasco … si parla
     di …`; per i canali non televisivi, `In questo video del canale YouTube
     <canale> («<titolo>»), …`;
   - riassunto del contenuto del segmento;
   - citazione reale dalla trascrizione: `Nel segmento si dice: «…»`;
   - temi, parole chiave e persone nominate per aumentare la densità semantica.
2. **`topics`** di dominio (Garlasco, Sempio, Stasi, perizia, DNA, GIP,
   Cassazione, intercettazioni, deposizioni, depistaggio …) e **`tags`**
   lowercase deduplicati.
3. Ripristino di `source_title`, `source_channel`, `summary`,
   `mentioned_people` e `speakers` dai payload originali.
4. Ricomposizione canonica di `search_text`, nuovo hash semantico/revisione e
   evento `asset.index.requested` in transazione, con re-indicizzazione E5.

### Correzione attribuzioni mancanti

Nove clip del video `vR20fwDsaQc` non avevano canale/titolo: YouTube oEmbed
rispondeva 401, ma `yt-dlp` con i cookie operatore ha restituito il metadato
reale (`Luciano Garofano`, «Caso Garlasco: le analisi effettuate sulla porta a
soffietto | Gen. Luciano Garofano»). Manifest dedicato
`attribution-fix-manifest.json` (9 righe) applicato e ri-indicizzato.
Tre video (`JRoket8i0AU`, `tFRLHDpIcZU`, `xV4Q0RhJe4c`) risultano
non più disponibili perché l'account YouTube associato è stato chiuso: per quei clip l'attribuzione
usa i metadati storici del catalogo. Dettagli in
`attribution-fix-video-meta.json`.

## Codice condiviso (già introdotto per Malanga)

- `internal/platform/postgres/media/clip_enrichment.go` — `EnrichClipMetadata`:
  patch atomico di metadati + `search_text` + revisione indice + outbox, con
  validazione dei campi riservati.
- `cmd/enrichclips/main.go` — CLI `--manifest --out [--apply] [--only ...]`.
- `internal/platform/searchtext/strategies.go` — la strategia `youtube`
  mette titolo, summary, description, canale, topics e persone prima del
  trascritto, così la finestra E5 da 512 token contiene il segnale ad alto
  valore prima del testo lungo.

## Risultato finale (`verify-final.json` / `.txt`)

Verifica eseguita dopo che il worker ha svuotato la coda (`PENDING=0`):

| Indicatore | Risultato |
|---|---:|
| Applicazione manifest principale | 2337/2337, 0 errori |
| Correzione attribuzione | 9/9, 0 errori |
| Clip live `INDEXED` | 2337/2337 |
| Hash di indice fresco (live) | 2337/2337 |
| `vector_description` presente | 2337/2337 |
| `vector_description` ≥ 30 parole | 2337/2337 (min 80, media 119,1, max 159) |
| Attribuzione fonte esplicita | 2337/2337 |
| Citazione da trascrizione nella clip | 2337/2337 |
| Canale nei metadati | 2361/2361 (incluse le 24 `DELETED`) |
| Topics/tags | 2337/2337 |
| `search_text` | min 53 parole, media 232,3 |
| Modello embedding | `intfloat/multilingual-e5-base` su tutte le clip live |

Le 24 righe `DELETED` nello scope non sono state modificate.

### Completamento sui lotti storici

Un audit successivo ha trovato 166 clip Garlasco indicizzate con ID diversi
(alias Drive del 2026-12-05 e video non inclusi nei 195 iniziali) ancora senza
`vector_description`. Sono state arricchite nella cartella
`../garlasco_vector_enrich_extra_20261222` (166/166 `INDEXED`, min 74 parole):
vedi il suo `REPORT.md` per il dettaglio.

### Controllo ANN

`velox clips search --query "perizia DNA unghie Sempio Garlasco" --mode ann`
restituisce come primi risultati clip Garlasco con score ~0,90; la ricerca
`reato di opinione e libertà di espressione in Italia` conferma il corpus
Malanga (prima hit `yt_4s7AR9k6Rck_337_364_v1`, score 0,881). Controllo
qualitativo, non benchmark.

## File del job

- `garlasco_videos.json` — 195 video sorgente.
- `analysis.txt`, `analysis-snapshot.json`, `analysis-snapshot-all.json`.
- `asset_details.json`, `payload_meta.json`, `video_meta.json`,
  `video_meta_errors.json`.
- `enrichment-manifest.json`, `enrichment-dryrun-stats.json`,
  `enrichment-apply-report.json`, `apply.log`.
- `fix_missing_channel.py`, `attribution-fix-video-meta.json`,
  `attribution-fix-manifest.json`, `attribution-fix-apply-report.json`.
- `verify_final.go` non presente: si riutilizza
  `../malanga_vector_enrich_20261222/verify_enrichment.go` con il config
  Garlasco; output `verify-final.json` / `verify-final.txt`.

## Comandi

```bash
cd refactored
./scripts/with-velox-media-env env HOME="$HOME" PATH="/usr/local/go/bin:$PATH" \
  go run ./ops/jobs/malanga_vector_enrich_20261222/verify_enrichment.go \
    ops/jobs/garlasco_vector_enrich_20261222/garlasco_videos.json \
    ops/jobs/garlasco_vector_enrich_20261222/verify-final.json

./scripts/with-velox-auth python3 ops/jobs/garlasco_vector_enrich_20261222/fix_missing_channel.py
./scripts/with-velox-media-env /tmp/enrichclips \
  --manifest ops/jobs/garlasco_vector_enrich_20261222/attribution-fix-manifest.json \
  --out ops/jobs/garlasco_vector_enrich_20261222/attribution-fix-apply-report.json --apply
```

## Verifica codice

`go test ./internal/platform/searchtext/... ./internal/platform/postgres/media/... ./cmd/enrichclips/... -count=1` → tutti i pacchetti OK.
