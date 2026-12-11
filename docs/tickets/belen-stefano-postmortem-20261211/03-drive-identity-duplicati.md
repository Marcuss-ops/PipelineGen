# 03 — Righe duplicate PG, `ORDER BY created_at` e cache Master senza SHA

**Data:** 2026-12-11
**Priorità:** P0 (range offset e conflitti di identità al 70%)
**Area:** `internal/platform/postgres/media/asset_store.go`,
`cmd/admin/internal/drive/reconcile_drive_identities.go`,
`VeloxEditiingg/DataServer` (cache Drive)
**Stato:** `CHIUSO-CODICE` in `ec003941c`; restano 4 locator e la verifica
della cache Master, `BLOCCATI` dal DB media.

## Aggiornamento 2026-12-11 — cosa è cambiato

- `reconcile_drive_identities.go` scrive `updated_at` e `updated_at_ts` dallo
  stesso bind (`NULLIF($2,'')::timestamptz`): niente più disallineamento tra le
  due colonne.
- Il filtro dei locator ambigui usa un parametro (`HAVING ... > $1`) invece di
  una costante interpolata.
- Rimosso il probe `information_schema` per `updated_at_ts`: la colonna fa
  parte del contratto della migration 004.
- Il report di riconciliazione viene scritto in modo atomico.

Residuo: i 4 locator richiedono il DB (`pipelinegen_media`) e 3 di essi sono
file Drive in 404. Procedura in `consolidation-20261211/03`.

## 1. Sintomo

La stessa clip aveva più righe `media_assets` con lo stesso
`drive_file_id` ma SHA/size diversi:

- 7 job falliti con `range offset no longer valid`;
- 3 job falliti con `asset "04fc1e33…" was referenced with conflicting
  identity` (size 808.583 vs 1.870.981);
- il Master serviva byte vecchi da una cache keyed solo su
  `velox-drive://<id>`, mentre il file Drive era stato aggiornato in place.

## 2. Evidenza verificata

- `asset_store.go`: `ResolveByDriveFileID` e `ResolveByDriveFileIDs` ora
  ordinano `CASE WHEN id = drive_file_id THEN 0 ELSE 1 END, updated_at DESC,
  created_at DESC` (commit `d177b02c1`).
- `reconcile_drive_identities.go` + `admin reconcile-drive-identities`:
  94 locator iniziali, 90 risolti, 101 righe legacy distaccate, 4 file Drive
  in 404 lasciati intatti (dettaglio in `ecosystem-audit-20261210/01`).
- `VeloxEditiingg` `origin/main` contiene `92d4db7f` (cache Drive legata allo
  SHA) e `795005f0` (rollout su 51/57).
- Il DB Producer conserva 3 errori `conflicting identity` e 3
  `range offset no longer valid` nella wave.

## 3. Causa

1. L'ingest creava una riga planner (id `planner:*`) e una canonica
   (`id = drive_file_id`) per lo stesso file.
2. Il consumer prendeva `assets[0]` con `ORDER BY created_at ASC`, quindi
   poteva scegliere la riga vecchia.
3. La cache del Master usava il Drive ID come chiave, non lo SHA: un update
   in place dello stesso ID restituiva i byte precedenti.
4. La riconciliazione non copre i file che il provider restituisce 404.

## 4. Procedura completa

### Passo 1 — Audit residuo

```sql
SELECT drive_file_id,
       COUNT(*) AS records,
       COUNT(DISTINCT COALESCE(NULLIF(binary_sha256,''), NULLIF(content_sha256,''), content_sha256)) AS identities
FROM media_assets
WHERE COALESCE(lifecycle_state,'') <> 'DELETED'
  AND drive_file_id <> ''
GROUP BY drive_file_id
HAVING COUNT(DISTINCT COALESCE(NULLIF(binary_sha256,''), NULLIF(content_sha256,''), content_sha256)) > 1
ORDER BY identities DESC;
```

Atteso attuale: 4 locator (3 file 404 + `d58696…` che è uno SHA usato come
`drive_file_id`).

### Passo 2 — Chiudere i 4 residui

- **3 file 404:** verificare se sono stati cancellati/rinominati. Se non
  esistono più, marcare le righe `lifecycle_state='DELETED'` solo dopo aver
  verificato che nessun artifact le referenzia; altrimenti ripristinare il
  file e rifare l'ingest.
- **`d58696…`:** non è un Drive ID. Correggere la riga con
  `admin index-drive-clip` dal file reale o marcarla come provenienza
  storica; non inventare un ID.
- Dopo ogni blocco, rieseguire la query del Passo 1: deve restituire 0 righe.

### Passo 3 — Cache Master legata allo SHA

Su `VeloxEditiingg/DataServer`:

1. Verificare che `92d4db7f` sia nel binario live:

```bash
curl -fsS https://<master>/api/v1/health | jq '.build.git_commit'
```

2. Aprire `internal/assets/resolvers.go` (o il resolver Drive) e verificare
   che la chiave della cache includa `sha256` e `size`, non solo
   `velox-drive://<id>`.
3. Test: aggiornare un file Drive in place, cambiare SHA, richiedere lo
   stesso ID → la cache deve mancare e scaricare i byte nuovi.
4. Se il fix non è nel checkout locale (ahead 6/behind 52), fare rebase su
   `origin/main` prima di modificare (ticket 13).

### Passo 4 — Impedire il ritorno

- CI query: il catalogo di test non deve avere locator con più di
  un'identità.
- `selectDriveAssetIdentity` deve restare l'unico selettore nel consumer
  final job e nel prewarm (il residuo `byDrive` last-wins è nel ticket 12 /
  `ecosystem-audit-20261210/01`).
- Il preflight deve rifiutare due referenze dello stesso `asset_id` con
  size/SHA diversi **prima** del render (vedi `incident-2026-12-10/02`).

## 5. Verifica

```bash
cd refactored
go test ./internal/app/modules/script/ -run TestSelectDriveAssetIdentity -count=1
go test ./internal/app/wiring/scriptpreflight/ -count=1
go test ./cmd/admin/internal/drive/ -run Reconcile -count=1
```

Live:

```bash
go run ./cmd/admin reconcile-drive-identities --dry-run
# atteso: 0 locator ambigui, 0 winner da distaccare
```

Job canary: un payload che usa lo stesso Drive ID aggiornato deve passare
`video.source.certify.v1` senza `range offset` e senza `conflicting identity`.

## 6. Criteri di accettazione

- [ ] Query di audit = 0 righe.
- [ ] I 4 residui sono risolti o esplicitamente quarantinati con prova.
- [ ] La cache del Master è keyed su SHA e il test in-place passa.
- [ ] Zero `range offset no longer valid` e zero `conflicting identity` nel
      canary.
- [ ] Nessun consumer usa più `assets[0]`.

## 7. Rollback e rischi

- Non cancellare righe: usare `lifecycle_state` e conservare
  `drive_link`/metadata come provenienza.
- Un `UPDATE` manuale di SHA/size è vietato: l'identità si cambia con un
  nuovo ingest.
- La cache del Master può essere svuotata come rollback immediato, ma il
  fix corretto è la chiave con SHA.
