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
