# 02 — Prefetch immagine entità con Drive ID stantio → `ASSET_CONTENT_MISMATCH` al 40%

**Data:** 2026-12-12
**Priorità:** P0
**Area:** `refactored/` `internal/platform/renderinggen/queue_asset_prefetch.go`,
`internal/app/modules/vidrush/`, catalogo media PostgreSQL, materializzazione
entity-image, `asset_locations`
**Stato:** APERTO — evidenza live del 2026-12-12 10:07Z
**Job:** `job_1797070069299884676_4ab19ef4` (FAILED 40%,
`GENERATING_SCENE_TEXT`)

## 1. Sintomo

```text
generate job handler: durable run failed: run=run_05a3b3d9-… status=FAILED
stage=GENERATING_SCENE_TEXT code=ASSET_CONTENT_MISMATCH
message=chronon queue prepare submit failed: renderinggen asset prefetch:
asset d21f7ffcd09b57bf8b35e33534bd23e1513097516c782dcfba819c55f2ab4667
from "https://drive.google.com/uc?export=download&id=1Iu-bOwp0s7o74-Yfu7GgiVrhdCLhInlQ":
asset content address mismatch (HTTP 422: content does not match its content
address: key d21f7ff…, content dec99e24…)
```

Lo stesso SHA `d21f7ff…` è registrato nel catalogo entity-image come:

```text
entity_image_catalog_candidates
  candidate_id=38745
  canonical_entity_id=person:bel-n-rodr-guez
  provider=duckduckgo
  source_url=https://album.mediaset.es/eimg/2024/11/30/fiesta2_2a51.jpg
  content_sha256=d21f7ffcd09b57bf8b35e33534bd23e1513097516c782dcfba819c55f2ab4667

entity_image_catalog_materializations
  candidate_id=38745
  asset_id=entity-image-38745
  drive_file_id=1I9GWtiFv4x1TOfz7Z3dzUqWMZPbZ6zQD
  content_sha256=d21f7ff…
  materialized_at=2026-12-12T10:19:07Z

entity_image_catalog_materialization_attempts
  10:08:22Z materialized
  10:08:23Z materialized
```

Il job invece ha risolto lo stesso SHA verso il Drive ID **`1Iu-b…`**, il cui
contenuto è `dec99e24…`. Il prefetch ha fatto la cosa giusta: ha rifiutato.
Il difetto è nel binding SHA → Drive ID, non nella CAS.

## 2. Perché è pericoloso

- Il job muore a 40%, dopo la generazione del testo e prima del render: si
  paga LLM/TTS e non si consegna nulla.
- Lo stesso SHA può avere più Drive ID (copia vecchia, ri-upload in place,
  materializzazione nuova). Senza una riga canonica, ogni consumatore sceglie
  quella che capita.
- È la stessa classe del conflitto `04fc1e33…` del 2026-12-11 (size stantie),
  ma qui la divergenza è sul **Drive ID**, non sulla size. La lezione è la
  stessa: una sola identità certificata per contenuto.

## 3. Verifica del binding (prima di toccare il codice)

### 3.1 PostgreSQL (catalogo media)

Dalla shell dell'host, dentro la rete/container del Producer:

```sql
-- 1. La riga dell'asset usata dal job
SELECT id, source, name, drive_file_id, content_sha256, binary_sha256,
       metadata_json->>'size_bytes' AS size_bytes, updated_at
FROM media_assets
WHERE id = 'entity-image-38745'
   OR content_sha256 = 'd21f7ffcd09b57bf8b35e33534bd23e1513097516c782dcfba819c55f2ab4667'
   OR binary_sha256  = 'd21f7ffcd09b57bf8b35e33534bd23e1513097516c782dcfba819c55f2ab4667';

-- 2. Tutte le location dello stesso asset
SELECT id, asset_id, location_kind, uri, file_size_bytes, is_primary,
       content_sha256, updated_at, created_at
FROM asset_locations
WHERE asset_id = 'entity-image-38745'
ORDER BY is_primary DESC, updated_at DESC;

-- 3. Eventuali righe che puntano ai due Drive ID
SELECT id, asset_id, location_kind, uri, is_primary, content_sha256, updated_at
FROM asset_locations
WHERE uri LIKE '%1Iu-bOwp0s7o74-Yfu7GgiVrhdCLhInlQ%'
   OR uri LIKE '%1I9GWtiFv4x1TOfz7Z3dzUqWMZPbZ6zQD%';

-- 4. Outbox: la materializzazione ha aggiornato il catalogo?
SELECT * FROM media_index_outbox
WHERE asset_id = 'entity-image-38745'
ORDER BY created_at DESC LIMIT 20;
```

Atteso: **una sola** location `is_primary=true` per asset, con
`content_sha256=d21f7ff…` e `uri` che contiene `1I9GW…` (la materializzazione
più recente). Se la riga primaria contiene `1Iu-b…`, il binding è stantio.

### 3.2 Byte reali sui due Drive ID

```bash
cd refactored
export VELOX_TOKEN_FILE=/home/pierone/.config/velox/token.json
for id in 1Iu-bOwp0s7o74-Yfu7GgiVrhdCLhInlQ 1I9GWtiFv4x1TOfz7Z3dzUqWMZPbZ6zQD; do
  echo "--- $id"
  ./scripts/with-velox-media-env ./bin/admin drive-stat --file-id "$id" 2>&1 | tail -5
done
```

Se `drive-stat` non esiste, scaricare in `/tmp` con il client Drive e
calcolare:

```bash
sha256sum /tmp/drive-$id
stat -c '%s %n' /tmp/drive-$id
```

Il Drive ID con SHA `d21f7ff…` è quello canonico per `entity-image-38745`.
L'altro va marcato come `stale` o rimosso dal catalogo, non cancellato da
Drive senza backup.

## 4. Correzione, per filo e per segno

### Passo A — Una sola scrittura del binding

Nel punto in cui la materializzazione entity-image aggiorna Drive (cerca
`entity_image_catalog_materializations` e `CommitAsset`), l'aggiornamento deve
essere **una transazione**:

1. `UPDATE entity_image_catalog_materializations SET drive_file_id=$1,
   content_sha256=$2, status='materialized', updated_at=now() WHERE
   candidate_id=$3;`
2. `UPDATE media_assets SET drive_file_id=$1, content_sha256=$2,
   updated_at=now() WHERE id=$4;`
3. `UPDATE asset_locations SET is_primary=false WHERE asset_id=$4;`
4. `INSERT INTO asset_locations (asset_id, location_kind, uri, is_primary,
   content_sha256, file_size_bytes, updated_at) VALUES ($4,'drive',$uri,true,
   $2,$size,now());`

Se una delle quattro fallisce, rollback. Oggi la materializzazione scrive la
propria riga ma il catalogo può restare indietro: è esattamente ciò che ha
prodotto `1I9G` nella tabella entity e `1Iu-b` nel prefetch.

### Passo B — Il prefetch risolve per `asset_id`, non per SHA

In `queue_asset_prefetch.go` (e nel resolver che costruisce `DriveLink`):

1. risolvere l'asset con `WHERE id = $assetID` (o `content_sha256` solo come
   fallback);
2. scegliere la location con
   `ORDER BY is_primary DESC, updated_at DESC LIMIT 1`;
3. verificare che `content_sha256` della location sia uguale allo SHA atteso;
4. se non coincide, **non** usare la location: ricaricare la riga
   `entity_image_catalog_materializations` per `candidate_id`/`asset_id` e
   riprovare una sola volta;
5. se anche il secondo tentativo fallisce, restituire un errore tipizzato
   `ASSET_LOCATION_STALE` con asset ID, SHA atteso, SHA trovato e Drive ID,
   invece di un generico 422.

Questo evita due cose: usare la copia vecchia e ritentare all'infinito.

### Passo C — Invalidazione

Quando il prefetch riceve 422 `content does not match`:

- invalidare la cache locale `drive_id → sha` per quella coppia;
- marcare la location come `stale` (non cancellarla);
- emettere una metrica `prefetch_content_mismatch_total{asset_id}`;
- al prossimo job, la risoluzione deve trovare la location nuova.

### Passo D — Riparazione dati

Dopo il fix, eseguire una query di controllo:

```sql
SELECT asset_id, COUNT(*) FILTER (WHERE is_primary) AS primaries
FROM asset_locations
WHERE asset_id = 'entity-image-38745'
GROUP BY asset_id;
```

Atteso `primaries=1`. Ripetere per tutti gli asset entity-image che hanno più
di una location primaria:

```sql
SELECT asset_id, COUNT(*) FILTER (WHERE is_primary) AS primaries
FROM asset_locations
GROUP BY asset_id
HAVING COUNT(*) FILTER (WHERE is_primary) > 1
ORDER BY primaries DESC;
```

Se la query restituisce righe, correggerle in una transazione (tenere la più
recente con SHA corretto).

## 5. Test di regressione

1. **Unit resolver** con due location: la prima `is_primary=true` ma SHA
   sbagliato, la seconda `is_primary=false` ma SHA giusto → il resolver sceglie
   la seconda o fallisce con `ASSET_LOCATION_STALE`, mai la prima.
2. **Unit prefetch** con risposta 422 → una sola retry, poi errore tipizzato;
   nessun loop.
3. **Integrazione** su `entity-image-38745`: il job usa `1I9G…`, il prefetch
   calcola `d21f7ff…` e il render parte.
4. **Test dati**: query `primaries > 1` → 0 righe.

## 6. Criteri di accettazione

- [ ] Il job `4ab19ef4` (o un replay con lo stesso payload) non fallisce più
      a 40% per `ASSET_CONTENT_MISMATCH`.
- [ ] Il prefetch usa il Drive ID della materializzazione corrente.
- [ ] `asset_locations` non ha più di una `is_primary` per asset.
- [ ] La metrica `prefetch_content_mismatch_total` è a 0 dopo la riparazione.
- [ ] Il test unit con location stantia è verde.
- [ ] Output e query incollati nel ticket.

## 7. Rollback

- Ripristinare le righe `asset_locations` e `media_assets` dal backup
  PostgreSQL prima della riparazione.
- Non cancellare il Drive ID vecchio: marcarlo `stale` e conservarlo fino a
  conferma del canary.
- Se il fix al prefetch causa un loop, ripristinare il binario precedente
  (ticket 01) e tornare al comportamento fail-closed.

## 8. Dipendenze

- Ticket 01: senza `/ready` 200 non si può fare il replay.
- `belen-stefano-postmortem-20261211/03` (identità Drive duplicate) e
  `04` (durata stream): stessa famiglia, ma qui l'evidenza è nuova e riguarda
  le immagini entità.
- `entity-image-runtime-20261211/09` (CAS immutabile): chiuso, non riaprire.
