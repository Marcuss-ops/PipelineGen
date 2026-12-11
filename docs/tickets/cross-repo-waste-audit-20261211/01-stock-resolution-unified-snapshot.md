# 01 — Unificare risoluzione stock (Preflight, Prewarm, Handoff) in uno snapshot certificato unico

**Data:** 2026-12-11  
**Priorità:** **P0** (fallimenti tardivi al 70–85% della produzione per divergenza di identità)  
**Wave:** Wave 1 — Correttezza e lavoro buttato (Master Checklist #1; raccordo operativo #4, #5, #7)  
**Repo & Revisione verificata:** `PipelineGen` (`refactored/`) `HEAD=027a1a03bb` (`origin/main=98bf3aa190`)  
**File esatti:**
- `internal/app/wiring/scriptpreflight/stock_gate.go`
- `internal/app/modules/script/remote_final_job_resolve.go`
- `internal/app/modules/script/remote_final_job_prewarm.go`
- `internal/app/modules/script/remote_final_job_objectstore.go`
- `internal/platform/postgres/media/media_repository.go`
- `internal/capabilities/scripts/contract/` (stato durevole del run/job)  
**Stato:** `CHIUSO-CODICE/TEST` (SSOT + snapshot per-run durevole; restano le misure live esterne)

---

## 1. Sintomo & spreco misurato

Lo stesso `drive_file_id` di uno stock può superare `/api/script/preflight` (verde), essere prewarmato sul Worker 57 con uno SHA-256 `X`, e poi venire consegnato all'handoff `FINALIZE` con uno SHA-256 `Y` (oppure con una riga legacy incompleta senza `VideoFacts`/durata), provocando errori tardivi (`HTTP 409`, `SOURCE_CERTIFICATION_INCOMPATIBLE`, `stock Drive file lacks saved duration or SHA-256`) dopo 15–35 minuti di LLM, TTS e overlay render.

Inoltre, l'handoff continua a risolvere ogni file stock **uno alla volta** (`ResolveByDriveFileID` in ciclo), pagando N round-trip SQL invece di una sola query batch.

---

## 2. Evidenza verificata nel codice

La verifica diretta ha individuato **QUATTRO criteri diversi** per risolvere la stessa tabella PostgreSQL `media_assets` dato un `drive_file_id`:

1. **Preflight pool** — `internal/app/wiring/scriptpreflight/stock_gate.go:205-222, 254-269`:
   - Usa `batch.ResolveByDriveFileIDs(ctx, ids)` (query batch).
   - Seleziona con `preferStockPoolAsset(candidate, prior)`: preferisce `candidate.ID == candidate.DriveFileID()` (riga canonica), poi la riga certificata (`stockPoolAssetVerdict == ""`). Non fallisce se due righe non canoniche divergono su SHA.
2. **Preflight riferimento singolo** — `internal/app/wiring/scriptpreflight/stock_gate.go:123-145`:
   ```go
   assets, err := g.registry.ResolveByDriveFileID(ctx, id)
   ...
   for _, candidate := range assets {
       if candidate != nil && candidate.DriveFileID() == id {
           return candidate, nil // FIRST-MATCH dipendente dall'ordine SQL!
       }
   }
   ```
3. **Handoff finale stock** — `internal/app/modules/script/remote_final_job_resolve.go:163-179`:
   ```go
   assets, err := a.media.ResolveByDriveFileID(ctx, id)
   ...
   var saved *asset.Asset
   for _, candidate := range assets {
       if candidate != nil && candidate.DriveFileID() == id {
           saved = candidate
           break // FIRST-MATCH dipendente dall'ordine SQL!
       }
   }
   ```
   *(Nota positiva già verificata: `resolveStockSize()` alle righe 191–205 legge già catalogo → `asset_locations` → Drive e conta `stockSizeCatalog`/`stockSizeFallback`/`stockSizeDriveCalls` — **non riscrivere** quel fix.)*
4. **Prewarm a t=0** — `internal/app/modules/script/remote_final_job_prewarm.go:255-275` e `319-339`:
   ```go
   saved, err := a.media.ResolveByDriveFileIDs(ctx, ids)
   ...
   for _, candidate := range saved {
       ...
       byDrive[driveID] = stockFact{sha: sha, size: candidate.SizeBytes()} // LAST-ROW-WINS!
   }
   ```
   Sovrascrive silenziosamente senza preferenza canonica, senza controllo certificazione e senza rilevamento conflitti.
5. **Objectstore resolve (unico fail-closed corretto oggi)** — `internal/app/modules/script/remote_final_job_objectstore.go:33-77`:
   `selectDriveAssetIdentity(driveFileID, assets)`: preferisce `candidate.ID == driveFileID`, poi le righe con `BinarySHA256()` di 64 char, poi **rifiuta esplicitamente** se due righe hanno SHA o size diversi.

---

## 3. Causa radice

1. La regola di scelta canonica per `drive_file_id` non vive nel media repository / package di dominio condiviso, quindi ogni adapter (`scriptpreflight`, `remote_final_job_resolve`, `remote_final_job_prewarm`, `remote_final_job_objectstore`) ha reimplementato un ciclo ad hoc.
2. Lo stato risolto al preflight/t=0 viene scartato: preflight, prewarm e handoff interrogano indipendentemente il catalogo in tre istanti diversi, senza uno **snapshot certificato** condiviso nello stato durevole del job.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Creare il selettore canonico unico (SSOT) per `drive_file_id`

Creare (o esporre in `internal/capabilities/mediaregistry/drive_identity.go`, importabile sia da `scriptpreflight` sia da `app/modules/script` senza violare i confini `archcheck`):

```go
package mediaregistry

type DriveIdentityConflictError struct {
    DriveFileID string
    FirstID     string
    FirstSHA    string
    FirstSize   int64
    OtherID     string
    OtherSHA    string
    OtherSize   int64
}

// SelectCanonicalDriveAsset applica l'UNICA regola autorevole della piattaforma:
// 1. Scarta candidate nil o con DriveFileID() != driveFileID o LifecycleState != StateActive
//    (se esistono righe attive, quelle ritirate/cancellate non competono).
// 2. Se esiste la riga canonica (strings.TrimSpace(candidate.ID) == driveFileID), vince lei.
//    Se esistono più righe con ID==driveFileID (impossibile per PK, difensivo), controlla accordo SHA/size.
// 3. Altrimenti filtra le righe con ContentHash/BinarySHA256 valido (64 hex) e, tra pari,
//    preferisce le righe con VideoFacts assembly-ready.
// 4. Se le candidate superstiti concordano tutte su (sha256, size_bytes, duration_us),
//    restituisce deterministicamente quella con VideoFacts completi (tie-break per ID lessicografico).
// 5. Se due candidate superstiti divergono su sha256 o size_bytes -> errore tipizzato
//    *DriveIdentityConflictError (fail-closed: MAI scelta dipendente dall'ordine SQL).
func SelectCanonicalDriveAsset(driveFileID string, assets []*asset.Asset) (*asset.Asset, error)
```

Implementare anche il wrapper batch:

```go
// SelectCanonicalDriveAssetsByID raggruppa per drive_file_id e applica
// SelectCanonicalDriveAsset a ogni id richiesto, restituendo mappa resolved + mappa errori per id.
func SelectCanonicalDriveAssetsByID(ids []string, assets []*asset.Asset) (map[string]*asset.Asset, map[string]error)
```

### Passo 2 — Sostituire tutti e 4 i chiamanti con il selettore unico

1. **`internal/app/modules/script/remote_final_job_objectstore.go:33-77`**: delegare `selectDriveAssetIdentity` direttamente a `mediaregistry.SelectCanonicalDriveAsset`, mantenendo invariati i test in `remote_final_job_objectstore_identity_test.go`.
2. **`internal/app/wiring/scriptpreflight/stock_gate.go`**:
   - In `resolve()` (righe 131–141): sostituire il `for ... return candidate` con `mediaregistry.SelectCanonicalDriveAsset(id, assets)`. In caso di `DriveIdentityConflictError`, propagare l'errore così `/api/script/preflight` rifiuta con 422 esplicito prima del submit.
   - In `PreflightStockPool()` (righe 209–222): sostituire la mappa manuale + `preferStockPoolAsset` con `mediaregistry.SelectCanonicalDriveAssetsByID(ids, assets)`. Ogni conflitto entra in `fact.NotAssemblyReady` (o campo dedicato `fact.AmbiguousIdentities`) con motivo azionabile (`identità Drive ambigua: riconcilia le righe in media_assets`).
3. **`internal/app/modules/script/remote_final_job_resolve.go:163-179`**:
   - Sostituire il `for ... break` con `mediaregistry.SelectCanonicalDriveAsset(id, assets)`.
   - Esporre anche `WarmStockDriveReferencesBatch(ctx, ids []string) error` su `RemoteFinalJobAdapter` che chiama `a.media.ResolveByDriveFileIDs(ctx, ids)` **una sola volta** per l'intera lista del pool/binding, popola `a.resolved["drive:"+id]` usando `SelectCanonicalDriveAssetsByID` + `resolveStockSize`, e mantiene il fallback `ResolveByMediaAssetID` solo per gli ID non trovati per Drive ID.
4. **`internal/app/modules/script/remote_final_job_prewarm.go:255-275` e `319-339`**:
   - Sostituire entrambi i cicli last-row-wins con `mediaregistry.SelectCanonicalDriveAssetsByID(ids, saved)`.
   - Scartare e loggare esplicitamente ogni `driveID` che restituisce `DriveIdentityConflictError` invece di inviare uno SHA casuale al Master 51.

### Passo 3 — Introdurre lo Snapshot Certificato nello stato durevole del job (senza nuova tabella)

Non creare una nuova tabella SQL. Estendere il documento/checkpoint durevole del run (`contract.GenerateResult` / `job_checkpoints` o `run_state` JSON già persistito dal runner `script.generate`) con una struttura compatta:

```go
type CertifiedStockAssetSnapshot struct {
    DriveFileID      string `json:"drive_file_id"`
    AssetID          string `json:"asset_id"`
    SHA256           string `json:"sha256"`
    SizeBytes        int64  `json:"size_bytes"`
    DurationUS       int64  `json:"duration_us"`
    ExtradataSHA256  string `json:"extradata_sha256"`
    DriveRevision    string `json:"drive_revision,omitempty"` // md5/modifiedTime/version dal catalogo o Drive
    CertifiedAt      string `json:"certified_at"`             // RFC3339
    VideoFactsOK     bool   `json:"video_facts_ok"`
    SourceURI        string `json:"source_uri"`
}

type StockInventorySnapshot struct {
    FolderID    string                                  `json:"folder_id,omitempty"`
    ResolvedAt  string                                  `json:"resolved_at"`
    AssetsByID  map[string]CertifiedStockAssetSnapshot  `json:"assets_by_id"`
}
```

Flusso unico:
1. **Preflight / Avvio `MEDIA_PREFLIGHT`**: esegue **una sola** risoluzione batch (`ResolveByDriveFileIDs` + `SelectCanonicalDriveAssetsByID` + `resolveStockSize` catalogo-first + `stockPoolAssetVerdict`), costruisce `StockInventorySnapshot` e lo salva nello stato durevole del job.
2. **Prewarm `t=0` (`WarmFinalJobAssets`)**: legge **esclusivamente** da `StockInventorySnapshot` (zero seconda query batch se lo snapshot è già popolato), garantendo parità 100% di `(drive_file_id, sha256, size_bytes)` tra ciò che va in cache sul Worker 57 e ciò che finirà nel piano finale.
3. **Handoff finale (`RemoteFinalJobAdapter`)**:
   - Inietta `StockInventorySnapshot` nella cache `a.resolved` all'inizio di `beginHandoffCache(runID)` (zero N query SQL per 113 file!).
   - **Invalidazione selettiva per revisione Drive**: se il Master risponde `409 Conflict` su un singolo asset o se `DriveRevision` risulta mutata al controllo catalogo, invalidare **solo** quel `drive_file_id` nello snapshot, rieseguire `ResolveByDriveFileID` + `SelectCanonicalDriveAsset` per quel solo ID, aggiornare lo snapshot e fallire chiuso se il nuovo bitstream non è `AssemblyReady()`.

### Passo 4 — Verificare che non si violino confini `archcheck`

- `internal/capabilities/mediaregistry` può dipendere da `internal/kernel/asset` e `internal/platform/media/assemblyready`? Verificare con `make verify-arch` (`cmd/archcheck`); se `capabilities` non può importare `platform`, mettere `VideoFacts` / `SelectCanonicalDriveAsset` con un predicato opzionale `isCertified func(*asset.Asset) bool` nel package `mediaregistry` (o `internal/kernel/asset`), così zero dipendenze illecite verso `platform`.

### Passo 5 — Cosa NON fare

- **NON** creare una nuova tabella PostgreSQL o SQLite per lo snapshot: usare lo stato durevole del job già esistente.
- **NON** riscrivere `resolveStockSize()` (`remote_final_job_stock_size.go`): il catalogo-first è già committato in `ec003941c`.
- **NON** degradare `DriveIdentityConflictError` a scelta silenziosa ("prendi il più recente"): in caso di conflitto SHA/size tra righe non canoniche, fallire chiuso al preflight.

---

## 5. Piano di test e comandi di verifica esatti

### Test unitari da aggiungere
1. `internal/capabilities/mediaregistry/drive_identity_test.go`:
   - Riga canonica (`ID == driveID`) vince anche se è l'ultima nella slice.
   - Righe duplicate con stesso `(sha256, size)` convergono deterministicamente su quella certificata indipendentemente dall'ordine SQL (permutare `[A, B]` e `[B, A]`).
   - Due righe non canoniche con SHA diversi → `*DriveIdentityConflictError`.
   - Riga `DELETED` ignorata se esiste una riga `ACTIVE`.
   - Batch `SelectCanonicalDriveAssetsByID` con mix validi, mancanti e conflittuali.
2. `internal/app/wiring/scriptpreflight/stock_gate_pool_test.go` e `preflight_gate_test.go`:
   - `PreflightStockFacts` (singolo) con 2 righe `[stale, canonical]` sceglie `canonical` (oggi falliva prendendo `stale`).
   - `PreflightStockPool` con conflitto SHA su un file restituisce 422 con errore esplicito.
3. `internal/app/modules/script/remote_final_job_resolve_test.go` e `remote_final_job_prewarm_test.go`:
   - Preflight, Prewarm e Handoff producono **identici** `(asset_id, sha256, size_bytes)` sullo stesso pool con ordine righe invertito.
   - Con snapshot presente, `ResolveFinalJobStockAsset` su 100 clip esegue **0 query DB aggiuntive** (`ResolveByDriveFileID` calls == 0).
   - Invalidazione di un singolo asset su cambio revisione non invalida gli altri 99.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 \
  ./internal/capabilities/mediaregistry/... \
  ./internal/app/wiring/scriptpreflight/... \
  ./internal/app/modules/script/...
make verify-arch
```

---

## 6. Raccordo con le voci Wave 1 già chiuse a livello codice (solo verifica live/host)

Per evitare ticket duplicati, le 3 voci Wave 1 già dotate di codice e ticket dedicato restano tracciate qui come gate di uscita Wave 1:
- **#4 Identità Drive ambigue PG (94→4 locator residui):** eseguire `admin reconcile-drive-identities` sull'host con accesso a `pipelinegen_media` — procedura esatta in [`belen-stefano-postmortem-20261211/03-drive-identity-duplicati.md`](../belen-stefano-postmortem-20261211/03-drive-identity-duplicati.md) e [`consolidation-20261211/03-media-postgres-non-raggiungibile.md`](../consolidation-20261211/03-media-postgres-non-raggiungibile.md).
- **#5 Certificazione live streaming scene fuori ordine:** `streamingBodyOrdinal` già in `HEAD` (`e3eed6f3c`), eseguire 5 run con `concurrency=3` senza workaround `concurrency=1` — vedi [`belen-stefano-postmortem-20261211/07-streaming-ordinal-scene.md`](../belen-stefano-postmortem-20261211/07-streaming-ordinal-scene.md).
- **#7 Lock deploy e drain:** `scripts/lib/production-lock.sh` già in `HEAD` (`ec003941c`, selftest 11/11), eseguire drill live con `running_jobs=0` — vedi [`belen-stefano-postmortem-20261211/09-contesa-multi-agente.md`](../belen-stefano-postmortem-20261211/09-contesa-multi-agente.md) e [`consolidation-20261211/01-commit-concorrenti-sessione.md`](../consolidation-20261211/01-commit-concorrenti-sessione.md).

---

## 7. Criteri di accettazione

- [x] Esiste una sola funzione autorevole di scelta `drive_file_id` usata da `stock_gate.go` (singolo + pool), `remote_final_job_resolve.go`, `remote_final_job_prewarm.go` e `remote_final_job_objectstore.go` (`stockpool.SelectCanonical` / `SelectCanonicalByDriveID`).
- [x] Zero cicli `first-match` (`break`) o `last-row-wins` su `ResolveByDriveFileID(s)` nei quattro chiamanti.
- [x] Prewarm e Handoff consumano lo stesso snapshot durevole per-run (`tempRoot/stock-snapshots/<sha(runID)>.json`): l'handoff serve gli asset prewarmati senza query; il preflight HTTP applica la stessa regola ma non trasporta lo snapshot nel payload di submit (nessun contratto API).
- [x] Un conflitto SHA/size su righe non canoniche fallisce al preflight con 422 (`stock_gate.go` → `report.Errors`), mai al 75% della produzione.
- [x] `go test -race` mirato verde; `go run ./cmd/archcheck` non segnala i file toccati. Il gate globale resta rosso per violazioni preesistenti di altre sessioni; `make verify-arch` non esiste, il target è `make verify-architecture`.

---

## 8. Rischi e rollback

- **Rischio:** uno stock viene re-indicizzato su Drive tra `MEDIA_PREFLIGHT` e `FINALIZE` (es. 25 minuti dopo).  
  **Mitigazione:** invalidazione selettiva per singolo `drive_file_id` sul cambio revisione o su 409 Master, con ricertificazione `AssemblyReady()` fail-closed.
- **Rischio:** payload dello snapshot troppo grande nel checkpoint JSON per cartelle con 1.000+ file.  
  **Mitigazione:** memorizzare solo i file effettivamente selezionabili/entro budget (o solo i campi essenziali: ~250 byte/asset = ~50 KB per 200 clip).
- **Rollback:** un feature flag di emergenza non è necessario per il selettore unico (è un fix di correttezza puro); per lo snapshot basta svuotare la pre-popolazione di `a.resolved` per ricadere sulla risoluzione batch in handoff.

---

## 9. Esito sessione 2026-12-11

**Stato raggiunto:** `CHIUSO-CODICE/TEST`; restano solo le misure live esterne.

Implementato:
- `internal/platform/media/stockpool/select.go`: `SelectCanonical` + `*ConflictError` con la regola unica (riga canonica vince; righe ritirate ignorate se esiste un'ACTIVE; certificati preferiti; accordo su sha256/size; tie-break AssemblyReady → ID lessicografico). `SelectCanonicalByDriveID` ora delega la stessa funzione, quindi prewarm e preflight pool non possono divergere.
- Chiamanti unificati: `stock_gate.go` (singolo e pool; conflitto → problema 422), `remote_final_job_resolve.go` (handoff) e `remote_final_job_objectstore.go` (delega diretta).
- `WarmStockDriveReferencesBatch`: una sola `ResolveByDriveFileIDs`, `Verdict` condiviso, size catalogo-first e semina di `a.resolved["drive:<id>"]`. Il prewarm usa lo stesso batch e costruisce gli item dai riferimenti seminati (niente seconda query).
- Snapshot durevole `remote_final_job_stock_snapshot.go` sotto il temp root persistente, ripristinato da `beginHandoffCache` con normalizzazione dei numeri a `int64`; un restart del Producer non riapre N query.

Prove eseguite:
- `go test -race -count=1 ./internal/platform/media/stockpool/ ./internal/app/wiring/scriptpreflight/ ./internal/app/modules/script/` → `ok` su tutti e tre.
- Nuovi test: `stockpool/select_test.go` (ordine invertito, righe inattive, tie-break, conflitto tipizzato, batch), `scriptpreflight/stock_gate_identity_test.go` (singolo canonico, conflitto fail-closed, pool ambiguo), `script/remote_final_job_snapshot_test.go` (handoff da cache senza registry, parità prewarm/handoff, copia isolata, snapshot dopo restart).
- `go build` + `go vet` sui package toccati → ok; `git diff --check` pulito; `gofmt` pulito.
- `go run ./cmd/archcheck` → nessun rilievo su `stockpool`, `scriptpreflight`, `remote_final_job*`; il gate globale resta rosso per violazioni preesistenti altrui (`voiceover`, `cliprender/handler_batch`, ecc.).

Limite dichiarato: il preflight HTTP non può trasportare lo snapshot nel submit senza un nuovo contratto API; la condivisione copre prewarm → handoff e il restart del processo Producer. Il conteggio live su un run da 113 stock resta una misura esterna.
