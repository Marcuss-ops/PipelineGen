# Batch Drive Clip Indexer — Runbook operativo

> **Stato (2026-09-13)**: il wrapper bash `scripts/batch_index_drive_clips.sh`
> **non è nel repository** (eliminato dal commit `7e6965aab`). La superficie
> canonica oggi è il comando Go `cmd/admin/index-drive-clip`, invocato una volta
> per manifest; le sezioni che descrivono il wrapper vanno lette come
> procedura manuale (pre-build del binario + loop per clip).
>
> **Stock (2026-12-06)**: per un'intera libreria stock non servono manifest né
> loop. `./bin/admin ingest-stock-folder --folder-id <id>` percorre la cartella
> Drive, sonda ogni clip (level/B-frame/avcC), ricodifica in lane canonica solo
> quelle fuori profilo, le ricarica in place e le indicizza con i fatti misurati
> (ticket `docs/tickets/produzioni-20261206/20-libreria-stock-non-assembly-ready.md`).
> Il preflight rifiuta un pool con file non assembly-ready o non misurati.

End-to-end: nuovi clip su Google Drive → indicizzati in `refactored`'s `media_assets` via
manifest JSON strict-validated. Nessun nuovo codice Go viene scritto: si riusa
esattamente `cmd/admin/index-drive-clip` per ogni manifest. Il vecchio wrapper
bash faceva pre-build del binario per evitare recompile per ogni singolo clip;
qui quel loop viene mostrato esplicitamente.

> Vincoli del codice che guidano il design:
> - `cmd/admin/internal/drive/manifest.go` usa `disallowUnknownFields` → qualunque campo extra
>   nel manifest viene rifiutato dal decoder.
> - `cmd/admin/internal/drive/manifest.go::Validate()` fallisce chiuso su qualunque campo
>   richiesto mancante (`drive_file_id`, `name`, `description`, `tags`,
>   `source`, `category|local_subdir`, `group`).
> - `cmd/admin/internal/drive/index_drive_clip.go::resolveClipDuration` fallisce chiuso se
>   `ffprobe` fallisce E non hai passato `--allow-declared-duration`.
> - `cmd/admin/internal/drive/drive_reconcile.go` è l'unico writer canonico per
>   `drive_folder_catalog` con `source='discovered'`.
> - `cmd/admin/index-drive-clip` è idempotente su `asset_id = drive_file_id`:
>   rilanciare dopo un successo parziale è sicuro.

## 1. Prerequisiti una-tantum

```bash
# (a) configurazione Go + secrets Drive + cfg runtime vedi ARCHITECTURE.md
# (b) jq per il pre-check JSON sintattico del wrapper:
which jq || sudo apt-get install -y jq
# (c) sqlite3 binary (per ispezionare il DB locale data/media/media.db.sqlite):
which sqlite3 || sudo apt-get install -y sqlite3
```

## 2. Step 0 — pre-flight del folder Drive (catalog)

Fai un dry-run, poi applica. Questo popola `drive_folder_catalog` PRIMA che i
tuoi nuovi manifest provino a scaricare da Drive (alcuni path resolver
controllano la presenza del catalog).

```bash
cd refactored
go run ./cmd/admin drive-reconcile --root "<ROOT_FOLDER_ID>"          # dry-run
go run ./cmd/admin drive-reconcile --root "<ROOT_FOLDER_ID>" --apply  # scrive catalog
go run ./cmd/admin drive-reconcile --root "<ROOT_FOLDER_ID>" --apply --sync-assets
                                                                     # aggiunge entry da media_assets
```

Aspettati output tipo: `Status: 87 discovered, 3 asset-synced, 0 errors`.

## 3. Step 1 — preparazione manifest

Per ogni nuovo clip che vuoi indicizzare:

```bash
cd refactored
cp cmd/admin/manifests/_TEMPLATE.json cmd/admin/manifests/<slug>.json
# apri <slug>.json e sostituisci TUTTI i campi "REPLACE_*"
```

Validazione locale in due click prima di passare al batch:

```bash
# Sintassi JSON:
jq -e . cmd/admin/manifests/<slug>.json

# Validazione completa del manifest loader (richiede il package cmd/admin):
go run ./cmd/admin index-drive-clip --manifest cmd/admin/manifests/<slug>.json
# Se la validazione fallisce, vedrai i campi mancanti nel log prima di
# qualunque chiamata Drive.
```

Per uno schema canonico osserverai questo formato (uguale a `beluga.json` e
`stargazer-fish.json`):

| campo                     | required | note                                                           |
| ------------------------- | -------- | -------------------------------------------------------------- |
| `drive_file_id`           | sì       | ID Drive del clip (44 caratteri, parte di `https://drive.google.com/file/d/<id>/view`) |
| `name`                    | sì       | titolo human-readable                                          |
| `description`             | sì       | paragrafo principale; entra in `SearchText`                    |
| `description_alt`         | no       | variante localizzata (es. IT)                                  |
| `tags`                    | sì (≥1)  | lista non-vuota, anche in `SearchText`                         |
| `source`                  | sì       | enum atteso: `clip_drive`, `ai_generated`, `stock`, `youtube_clip` |
| `category`                | sì*      | *serve `category` OPPURE `local_subdir`                       |
| `group`                   | sì       | es. `funny_animals`, `topfive_fish`                            |
| `local_subdir`            | no       | override di `category` per la directory di storage locale      |
| `default_filename`        | no       | usato SOLO se Drive restituisce `name=""` (raro)               |
| `duration_fallback_seconds` | no     | `> 0` richiede `--allow-declared-duration` su index-drive-clip |
| `metadata`                | no       | mappa `string→string`, valori `content_type`, `subject`, `visual_summary`, `timeline_json`, `hook`, `audio_policy`, `sound_design_plan` |

## 4. Step 2 — validazione batch (pre-flight)

Non esiste più un `--dry-run` di wrapper: il comando Go non ha una modalità
dry-run (qualsiasi invocazione reale contatta Drive). Il pre-flight canonico è
la validazione JSON + del manifest loader, fatta su ogni file PRIMA del run:

```bash
cd refactored
for f in cmd/admin/manifests/*.json; do
    jq -e . "$f" >/dev/null || { echo "INVALID JSON: $f"; exit 1; }
done
# Validazione semanticamente completa (senza toccare Drive): il loader rifiuta
# campi sconosciuti e campi obbligatori mancanti.
go build -o ./bin/admin ./cmd/admin
```

Output atteso: `jq` exit 0 su tutti i file e una `./bin/admin` aggiornata.
Se hai modificato `cmd/admin/**/*.go`, il rebuild esplicito qui sopra è ciò che
applica le modifiche (non c'è più un `--build` del wrapper).

## 5. Step 3 — esecuzione reale

Un manifest alla volta. Modalità **continue-on-error**: anche se un manifest
fallisce, il loop tenta gli altri. Consigliata per run iniziali dove potresti
avere qualche metadata sbagliata.

```bash
cd refactored
failed=0
for f in cmd/admin/manifests/*.json; do
    echo "— [$f]"
    ./bin/admin index-drive-clip --manifest "$f" || failed=$((failed+1))
done
echo "failed: $failed"
```

Modalità **strict**: ferma tutto al primo errore. Consigliata quando sei
sicuro di voler fall-closed su qualunque problema (es. CI).

```bash
cd refactored
set -e
for f in cmd/admin/manifests/*.json; do ./bin/admin index-drive-clip --manifest "$f"; done
```

Per manifest con `duration_fallback_seconds > 0` (es. beluga.json ha 9s):

```bash
./bin/admin index-drive-clip \
    --manifest cmd/admin/manifests/beluga.json \
    --allow-declared-duration
```

Per re-usare lo stesso manifest contro un Drive ID nuovo (es. hai rifatto
l'upload):

```bash
./bin/admin index-drive-clip \
    --manifest cmd/admin/manifests/<slug>.json \
    --drive-file-id "<NUOVO_DRIVE_ID>"
```

Output atteso: una riga di summary per manifest (`indexed` / `failed`) e, a
fine loop, il conteggio dei fallimenti. Rilanciare è sicuro:
`index-drive-clip` è idempotente su `asset_id = drive_file_id`.

## 6. Step 4 (opzionale) — re-embedding di massa

I nuovi asset sono indicizzati ma potrebbero non avere ancora embeddings
semantic/transcript. Per generarli in parallelo:

```bash
cd refactored
# richiedi la reindicizzazione via il consumer canonico dell'outbox PostgreSQL:
# il job type `media.reindex` NON esiste più (rimosso con il binding clipindexer,
# POSTGRES-MEDIA-CUTOVER 2026-09-12). Usare la superficie operatore canonica,
# che accoda asset.index.requested nel PG outbox; il drain è di PostgresIndexWorker.
curl -sS -X POST "$VELOX_URL/api/assets/operator/assets/<asset_id>/reindex" \
  -H "Authorization: Bearer $VELOX_ADMIN_TOKEN"
# oppure programmaticamente via il package canonico
# internal/platform/pgvector/indexing/clipindexer (il vecchio
# batch.go::HandleJob non esiste più: vedi wire_envelope.go per la nota storica).
```

## 7. Note operative

- **Idempotenza**: `index-drive-clip` non duplica asset (EnqueueAndIndex upsert
  su `asset_id = drive_file_id`); `drive-reconcile` non duplica catalog rows.
  Rilanciare il wrapper dopo un parziale fallimento è quindi sicuro.
- **Re-run safety**: il Summary finale del wrapper lo dichiara esplicitamente
  per rassicurare l'operatore. La `--drive-file-id OVERRIDE` permette di
  re-usare un singolo manifest contro un Drive ID nuovo (es. dopo re-upload).
- **Fail closed**: non lanciare `--allow-declared-duration` a meno che il
  manifest non dichiari esplicitamente `duration_fallback_seconds > 0` (vedi
  validator strict). Altrimenti ottieni un errore con mention del flag.
- **Race**: due run concorrenti sullo stesso `drive_file_id` sono serializzati
  da `EnqueueAndIndex` ma possono produrre log rumoreggi. Evita di lanciare il
  wrapper in parallelo.
- **Cleanup**: i clip locali vengono salvati in
  `cfg.Storage.MediaDir/<local_subdir|category>`. Per liberare lo spazio usa i
  sottocomandi admin sotto `cmd/admin/internal/cleanup/` (es.
  `go run ./cmd/admin cleanup-all-orphans`, `cleanup-stock-orphans`), non
  documentati in questo runbook per non fare overlap con procedure di storage
  esistenti.

## 8. Troubleshooting

| errore                                     | causa                                           | rimedio                                                      |
| ------------------------------------------ | ----------------------------------------------- | ------------------------------------------------------------ |
| `--manifest is required`                   | hai invocato `index-drive-clip` senza `--manifest` | passa `--manifest <path>` (il wrapper bash che lo faceva non esiste più) |
| `disallowUnknownFields: ...`               | hai aggiunto un campo custom al manifest        | rimuovilo: lo strict decoder rifiuta qualunque chiave extra  |
| `manifest: name is required`              | placeholder `REPLACE_*` non sostituito          | modifica il manifest                                         |
| `Drive file is missing or trashed`         | ID Drive sbagliato o file eliminato              | verifica con `go run ./cmd/admin list-drive-folder`          |
| `probe clip duration failed`               | `ffprobe` non disponibile o clip corrotto        | aggiungi `--allow-declared-duration` (solo se manifest ha `duration_fallback_seconds > 0`) |
| `outbox baseline read failed`              | DB locked / permessi                            | rilancia dopo qualche secondo                                |
