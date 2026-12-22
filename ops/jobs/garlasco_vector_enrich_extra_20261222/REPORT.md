# Garlasco — completamento arricchimento sui lotti storici (2026-12-22)

## Perché

Il batch principale (`../garlasco_vector_enrich_20261222`) copriva 195 video
con asset ID `yt_<video_id>_<start>_<end>_v1`. Un audit successivo ha trovato
**166 clip Garlasco live** indicizzate ma prive di `vector_description`,
provenienti da lotti del 2026-12-04/05 con ID diversi:

- 126 clip `yt_<video-id>_…` di video non inclusi nei 195 iniziali
  (Fabrizio Corona, Vox ON AIR, Bugalalla/Galt Right, DarkSideItalia,
  Roberto Saviano, Luciano Garofano, Burnout, Le Iene);
- 40 alias Drive il cui ID è il `drive_file_id` e il cui metadata punta a
  `catalog_asset` (27 già arricchiti, 13 da ricostruire).

Le 252 voci `stock` (`sync-stock-…:metadata`, sidecar da 1,7 KB), le immagini
e i render derivati non sono clip sorgente e **non** sono state toccate.

## Metodo

1. `assets-raw.json` — dump read-only delle 166 clip + 40 asset target.
2. `prepare.py` — classifica gli asset:
   - gli alias con target già arricchito copiano description/topic/tags del
     catalogo (`copy-manifest.json`, 27 righe);
   - gli altri ricostruiscono canale/titolo dai metadati o con `yt-dlp` e
     preparano lo snapshot per il builder condiviso (139 righe).
3. `fetch_details.py` + `build_manifest.py` — riutilizzano il builder del
   batch Garlasco: descrizione densa con attribuzione YouTube, temi, persone e
   citazione dalla trascrizione quando disponibile.
4. `cmd/enrichclips` — due manifest applicati atomicamente (27 + 139 righe),
   con ricomposizione `search_text`, nuovo revision index ed evento outbox.

### Nota qualità

26 clip non hanno alcuna traccia di trascrizione (video `7Zlo_inISoc`).
Il builder **non** trasforma il titolo in una citazione: la descrizione dice
esplicitamente `Il segmento è presentato con il titolo «…»`. Le restanti
140 clip riportano una frase reale con `Nel segmento si dice: «…»`.

## Risultato finale (`verify-extra.json`)

| Indicatore | Risultato |
|---|---:|
| Asset verificati | 166/166 |
| `INDEXED` | 166/166 |
| Hash di indice fresco | 166/166 |
| `vector_description` presente | 166/166 |
| ≥ 30 parole | 166/166 (min 74, media 115,1, max 150) |
| Attribuzione fonte YouTube | 166/166 |
| Canale / topics / tags | 166/166 |
| Citazione reale dalla clip | 140/166 (26 senza trascrizione, dichiarato) |
| `search_text` | min 92 parole, media 305,2 |
| Modello embedding | `intfloat/multilingual-e5-base` |

Dopo l'esecuzione: nessun `PENDING` globale e nessun evento
`asset.index.requested` in `dead_letter` del 2026-12-22. Audit finale:
zero clip YouTube che menzionano Garlasco senza `vector_description`, e zero
alias senza descrizione anche per il corpus Malanga.

## File

`assets-raw.json`, `prepare.py`, `prepare-summary.json`, `copy-manifest.json`,
`analysis-snapshot.json`, `asset_details.json`, `payload_meta.json`,
`video_meta.json`, `garlasco_videos.json`, `fetch_details.py`,
`build_manifest.py`, `build-manifest.log`, `enrichment-manifest.json`,
`enrichment-dryrun-stats.json`, `copy-apply-report.json`,
`enrichment-apply-report.json`, `verify_extra.py`, `verify-extra.json`.

## Comandi

```bash
cd refactored
./scripts/with-velox-auth python3 ops/jobs/garlasco_vector_enrich_extra_20261222/prepare.py
./scripts/with-velox-auth python3 ops/jobs/garlasco_vector_enrich_extra_20261222/fetch_details.py
python3 ops/jobs/garlasco_vector_enrich_extra_20261222/build_manifest.py
./scripts/with-velox-media-env /tmp/enrichclips --manifest ops/jobs/garlasco_vector_enrich_extra_20261222/copy-manifest.json \
  --out ops/jobs/garlasco_vector_enrich_extra_20261222/copy-apply-report.json --apply
./scripts/with-velox-media-env /tmp/enrichclips --manifest ops/jobs/garlasco_vector_enrich_extra_20261222/enrichment-manifest.json \
  --out ops/jobs/garlasco_vector_enrich_extra_20261222/enrichment-apply-report.json --apply
./scripts/with-velox-media-env env HOME="$HOME" PATH="/usr/local/go/bin:$PATH" \
  python3 ops/jobs/garlasco_vector_enrich_extra_20261222/verify_extra.py
```
