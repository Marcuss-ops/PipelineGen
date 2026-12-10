# 01 — Identità Drive: un locator, una sola identità di contenuto

**Priorità:** P0
**Stato:** codice corretto e testato; audit del catalogo e riconciliazione
transazionale ancora da eseguire sul database live.

## Sintomo

Il Master ha rifiutato con `HTTP 409` due sorgenti prewarm perché i byte Drive
non corrispondevano allo SHA dichiarato. Il Master ha fatto la cosa giusta: il
difetto è a monte, nella risoluzione del Producer.

La firma nel codice era:

```go
assets, _ := a.media.ResolveByDriveFileID(ctx, id)
if len(assets) > 0 {
    mediaAsset = assets[0]
}
```

`ResolveByDriveFileID` restituisce **tutte** le righe vive che condividono un
`drive_file_id`, ordinate per data. Se un file Drive è stato aggiornato
mantenendo il proprio ID, il catalogo può contenere:

| id | drive_file_id | SHA | size |
| --- | --- | --- | --- |
| `planner-old` | `1ABC` | A | 10 |
| `1ABC` (canonical) | `1ABC` | B | 20 |

`assets[0]` poteva scegliere la riga vecchia, pubblicare SHA A e far scaricare
al Master i byte B. Il `409` arrivava dopo che il Producer aveva già speso il
render.

## Causa

Sono state confuse cinque identità diverse:

| Identità | Significato |
| --- | --- |
| `drive_file_id` | locator esterno, mutabile |
| SHA-256 | identità dei byte, immutabile |
| asset id | identità del record media |
| revisione Drive | versione del locator |
| certificato video | evidenza valida per SHA + revisione del profilo |

L'ordinamento da solo non è una dimostrazione: `ASC`/`DESC` sceglie una riga,
non dice quale identità sia corrente.

## Correzione nel repository

### 1. Consumer final job: canonical o rifiuto esplicito

File: `internal/app/modules/script/remote_final_job_objectstore.go`

`selectDriveAssetIdentity` applica questa regola:

1. se esiste una riga canonica (`asset.id == drive_file_id`), quella è
   l'identità di ingest e vince;
2. senza riga canonica, righe con lo stesso SHA-256 **e** la stessa size
   descrivono gli stessi byte e sono intercambiabili;
3. righe con SHA o size diversi sono un catalogo ambiguo: la funzione
   restituisce un errore che nomina entrambe le identità;
4. le righe senza SHA canonico non battono una riga certificata.

Il chiamante non usa più `assets[0]`.

Errore atteso:

```text
Drive file "1ABC" resolves to conflicting catalog identities
(aaaa… size 10 and bbbb… size 20); reconcile the drive_file_id rows before publishing
```

### 2. Preflight stock: scelta indipendente dall'ordine SQL

File: `internal/app/wiring/scriptpreflight/stock_gate.go`

La mappa `byDrive` non lascia più vincere l'ultima riga. `preferStockPoolAsset`
preferisce, in ordine:

1. la riga canonica;
2. la riga certificata (`stockPoolAssetVerdict == ""`);
3. altrimenti la prima riga incontrata.

Due righe certificate con SHA diversi non vengono risolte qui: il consumer del
final job le rifiuta, come sopra.

### 3. Ordinamento del repository

Nel working tree `ResolveByDriveFileID` e `ResolveByDriveFileIDs` ordinano già
`CASE WHEN id = drive_file_id THEN 0 ELSE 1 END, updated_at DESC, created_at
DESC`. Questa modifica è di una sessione concorrente e **non è ancora
committata**: i due fix sopra non dipendono dall'ordine, quindi sono corretti
anche se quella modifica non viene pubblicata.

## Test eseguiti

```bash
cd refactored
go test ./internal/app/modules/script/ -run TestSelectDriveAssetIdentity -count=1
go test ./internal/app/wiring/scriptpreflight/ -count=1
```

Casi pinnati:

- `TestSelectDriveAssetIdentityPrefersCanonicalRow`
- `TestSelectDriveAssetIdentityAcceptsAgreeingLegacyRows`
- `TestSelectDriveAssetIdentityRefusesConflictingLegacyRows`
- `TestSelectDriveAssetIdentityEmpty`

## Audit eseguito sul database live (2026-12-10, 19:58 UTC)

Query read-only sul PostgreSQL del Producer, tramite il DSN del processo
live. Nessuna scrittura.

| Misura | Valore |
| --- | --- |
| `drive_file_id` con più di una identità SHA | **94** |
| … con una riga canonica (`id = drive_file_id`) | **89** |
| … senza riga canonica | **5** |
| Asset `clip`/`video` senza `video_probe` | **6.965** |

I 5 locator senza canonica:

```text
1eSzAhTgr41FEPmeRtD3r2noLZ_YhufPV  records=13 identities=13
1RW4fgavpEVqd45FFz7K8o7aoKnyfofL_  records=3  identities=3
1V6FC8wRmEshsjXIwZwNrmK_uAmQiQHyo  records=3  identities=3
d58696c09884d1338cc004fd219c072197c363fa072e7b8c03fd6d299201db76  records=2 identities=2
14XGJtS35yzt_hPZUGVDmjqNM2xWfyED3  records=2  identities=2
```

Il quarto valore è una stringa SHA-256 usata come `drive_file_id`: è un dato
corrotto, non un locator. Va corretto prima di ogni riconciliazione.

Con il deploy `1d0a19ff9` il consumer live:

- sceglie la riga canonica nei 89 casi;
- rifiuta esplicitamente i 5 senza canonica, invece di scegliere `assets[0]`.

La riconciliazione dei 94 record è stata eseguita il 2026-12-10 (vedi
"Esecuzione della riconciliazione"): 90 locator risolti, 4 file Drive
inesistenti (404) lasciati intatti.

## Audit del catalogo (read-only, da eseguire sul DB live)

Verificare prima i nomi delle colonne; nel repository la proiezione canonica è
`COALESCE(NULLIF(binary_sha256,''), NULLIF(content_sha256,''), content_sha256)`.

```sql
SELECT
    drive_file_id,
    COUNT(*) AS records,
    COUNT(DISTINCT COALESCE(NULLIF(binary_sha256,''), NULLIF(content_sha256,''), content_sha256)) AS identities,
    MIN(created_at) AS first_seen,
    MAX(updated_at) AS last_updated
FROM media_assets
WHERE drive_file_id IS NOT NULL
  AND drive_file_id <> ''
  AND COALESCE(lifecycle_state,'') <> 'DELETED'
GROUP BY drive_file_id
HAVING COUNT(DISTINCT COALESCE(NULLIF(binary_sha256,''), NULLIF(content_sha256,''), content_sha256)) > 1
ORDER BY identities DESC, records DESC;
```

Dettaglio di un locator:

```sql
SELECT
    id,
    drive_file_id,
    lifecycle_state,
    COALESCE(NULLIF(binary_sha256,''), NULLIF(content_sha256,'')) AS sha,
    metadata_json->>'size_bytes' AS size_bytes,
    created_at,
    updated_at
FROM media_assets
WHERE drive_file_id = $1
ORDER BY (id = drive_file_id) DESC, updated_at DESC;
```

## Riconciliazione: procedura completa

Non cancellare righe: possono essere referenziate da job, progetti o artifact
immutabili.

1. **Congelare la scrittura** del locator (nessun ingest o rename che tocchi
   quel `drive_file_id`) durante la finestra.
2. **Leggere il contenuto corrente** del file Drive: SHA-256 e size reali, non
   quelli del catalogo.
3. **Scegliere la riga canonica** (`id = drive_file_id`). Se non esiste,
   fermarsi: creare una riga canonica richiede il percorso di ingest, non un
   `UPDATE` manuale.
4. **Verificare che la riga canonica corrisponda ai byte correnti.** Se non
   corrisponde, il file è stato aggiornato senza re-ingest: eseguire il path di
   ingest canonico, che crea/aggiorna l'identità e il certificato.
5. **Marcare le righe legacy** con lo stato lifecycle non-live già ammesso dallo
   schema (`DELETED` è il valore usato dai reader per escluderle). Prima di
   scrivere, verificare che nessun artifact le referenzi:

   ```sql
   SELECT COUNT(*) FROM job_results WHERE payload::text LIKE '%' || $legacy_id || '%';
   ```

   La query è indicativa: adattarla alle tabelle di referenza reali. Se una riga
   è referenziata, non marcarla: va mantenuta come provenienza storica e il
   consumer deve continuare a scegliere la canonica.
6. **Commit transazionale** delle sole righe del locator, con `updated_at`
   esplicito e audit log.
7. **Verifica** che la query dell'audit restituisca zero righe per quel
   locator.
8. **Canary**: rifare il job che ha prodotto i due `409`, con
   `certify_video: true`, e verificare che il prewarm risponda `202` e che il
   lifecycle riporti un certificato nuovo.
9. **Rollback**: ripristinare lo `lifecycle_state` precedente; nessuna riga è
   stata cancellata.

## Esecuzione della riconciliazione (2026-12-10, 20:15–20:20 UTC)

Comando aggiunto: `admin reconcile-drive-identities` (dry-run di default;
`--apply` per la scrittura). Verifica i byte correnti con `GetFileMeta` +
download e SHA-256, sceglie la riga che corrisponde (canonica first) e in una
transazione per locator distacca le altre.

Risultato:

- 94 locator iniziali, ~925 MB verificati;
- 90 risolti: 89 con canonica + `1eSz…` senza canonica, winner
  `cliprender_3f9986…` (3.033.754 byte);
- 101 righe legacy distaccate: `drive_file_id=''` + metadata
  `superseded_drive_file_id`, `superseded_by_asset_id`, `superseded_at`,
  `superseded_reason=drive_identity_reconciliation`;
- lifecycle invariato (ACTIVE 9316, DELETED 13441, PUBLISHED 20921, STAGING 153);
  nessuna riga cancellata;
- verifica: 90/90 locator con esattamente 1 riga ancora bound, 0 winner
  distaccati;
- ambigui: 94 → 4.

Non è stato usato `DELETED`: le righe legacy possono essere referenziate da job
e artifact storici, e il lifecycle le nasconderebbe. Il distacco del locator
mantiene l'asset indirizzabile per ID e conserva `drive_link` come provenienza.

I 4 locator non risolvibili sono file Drive restituiti 404 (non cancellati dal
catalogo):

```text
14XGJtS35yzt_hPZUGVDmjqNM2xWfyED3  2 record
1RW4fgavpEVqd45FFz7K8o7aoKnyfofL_  3 record
1V6FC8wRmEshsjXIwZwNrmK_uAmQiQHyo  3 record
d58696…db76                       2 record
```

Sono lasciati intatti perché senza byte correnti non esiste un winner
verificabile. Richiedono ripristino/ingest del file o una quarantena esplicita.

Nota live: il Producer è stato riportato a `d6a65079d` dalla sessione
concorrente, quindi il binario attivo non contiene ancora il fix consumer di
`e3eed6f3c`; i 4 locator residui restano a rischio finché non viene
ridistribuito.

## Criterio di chiusura

- [ ] La query di audit non restituisce locator con più di un'identità.
- [ ] Nessun consumer seleziona una riga per posizione: `assets[0]` non esiste
      più nel percorso final job.
- [ ] Il canary con Drive ID, SHA e size aggiornati passa la certificazione
      anticipata.
- [ ] Il job Belén/Stefano non ripete il `409`.
- [ ] Il fix è nel binario distribuito (`/ready` con lo SHA atteso).

## Residuo noto

`internal/app/modules/script/remote_final_job_prewarm.go` (working tree della
sessione prewarm) costruisce ancora `byDrive` con last-wins. Va applicata la
stessa preferenza di `preferStockPoolAsset` prima del commit di quel lavoro.
