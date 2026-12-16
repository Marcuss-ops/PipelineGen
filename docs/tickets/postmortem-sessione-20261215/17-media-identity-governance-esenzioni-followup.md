# Ticket 17 — Governance del gate media-identity: esenzioni, vocabolario e follow-up Wave 1+2

**Stato:** APERTO — questioni di governo emerse chiudendo Wave 1+2 (baseline 164)
**Priorità:** P1 (le esenzioni a livello file possono nascondere nuove violazioni; il follow-up dei campi `json:"-"` non è tracciato)
**Area:** Governance Architetturale (`cmd/archcheck/scan/governance/percheck_media_identity_no_location_fields.go` e relativo test), contratti media esenti (`internal/kernel/script/finaljob/contract.go`, `internal/platform/remotejob/client_prewarm.go`, `cmd/velox/deliverables.go`, `internal/capabilities/finalization/types_*.go`)

---

## 1. Sintomo osservato ed evidenze

1. **Esenzioni per file intero.** `mediaIdentityNoLocationExemptFiles` contiene 5 path:
   - `internal/capabilities/finalization/types_asset_location.go`
   - `internal/capabilities/finalization/types_verified_artifact.go`
   - `cmd/velox/deliverables.go`
   - `internal/kernel/script/finaljob/contract.go`
   - `internal/platform/remotejob/client_prewarm.go`

   Indicando il file, qualunque struct aggiunta in futuro in quei file (anche una nuova identità con `local_path` o `drive_link`) viene saltata dal gate. Le motivazioni nei commenti sono legittime (proprietari canonici, wire del Master, prewarm), ma la granularità non è legittima: l'esenzione dovrebbe coprire le singole struct proprietarie, non tutta la superficie del file.

2. **Vocabolario incompleto.** `mediaIdentityLocationFields` banna solo `LocalPath`, `DriveFileID`, `DriveLink`, `DownloadLink`. `DriveFolderID` non è nel set e convive con `SHA256` in `renderqueue.RenderArtifact` (`internal/kernel/script/renderqueue/contract.go`, campo `DriveFolderID` accanto a `SHA256`/`DriveFileID`/`DriveLink`). Anche `StorageKey` e `URL` sono locatori, lasciati fuori per scelta documentata (riferimenti fetchable), ma nulla impedisce a un consumer di usarli come identità.

3. **Follow-up Wave 1+2 non tracciato.** Le Wave 1+2 hanno marcato **86 campi** location con `json:"-"` (31 + 55) su DTO in-process. Il gate ora li considera corretti e il contatore è sceso a 164, ma i campi esistono ancora in memoria. Solo `RenderArtifact.LocalPath` è stato rimosso dal tipo con un test di forward-prevention (`contract_localpath_test.go`); per gli altri 86 campi non c'è un inventario né un test che dimostri che non finiscano sul wire (il tag `json:"-"` lo garantisce a livello di `encoding/json`, ma non impedisce un uso improprio come fonte di verità).

4. **Test esistenti.** `cmd/archcheck/scan/governance/percheck_media_identity_no_location_fields_test.go` copre: crescita del ratchet, tutti i 4 campi bannati, quota = baseline silenziosa, calo con richiesta di abbassamento, forme legittime (identità senza location, location senza identità, `SourceURL`/`StorageURL`), `json:"-"` legale, untagged illegale, owner esente per file, test/out-of-scope esenti, `Hash` generico non identità. Non copre: esenzione per struct (non esiste nel codice), `DriveFolderID`, verifica che i 5 file esenti non nascondano altre struct.

## 2. Causa radice

Il gate è stato costruito con un'allowlist di file per non dover manutenere troppe eccezioni, e con un vocabolario chiuso sui quattro nomi emersi nel 2026-09. Le Wave 1+2 hanno usato il tag `json:"-"` che la regola stessa considera la forma corretta, ma questo ha reso invisibile il residuo in memoria: il numero scende senza una separazione strutturale. In più, la costante `mediaIdentityBaselineOffenses` è una variabile globale (per i test hermetici), quindi va protetta con attenzione nei test paralleli.

## 3. Risoluzione passo per passo

### A. Restringere le esenzioni da file a struct

1. In `percheck_media_identity_no_location_fields.go` sostituire:
   ```go
   var mediaIdentityNoLocationExemptFiles = map[string]bool{ ... }
   ```
   con una mappa per file → nomi struct esentati:
   ```go
   var mediaIdentityNoLocationExemptStructs = map[string]map[string]bool{
       "internal/capabilities/finalization/types_asset_location.go":    {"AssetLocation": true},
       "internal/capabilities/finalization/types_verified_artifact.go": {"VerifiedArtifact": true},
       "cmd/velox/deliverables.go":                                     {"deliverable": true},
       "internal/kernel/script/finaljob/contract.go":                   {"OverlayAssetV1": true, "OverlayRowV1": true},
       "internal/platform/remotejob/client_prewarm.go":                 {"AssetPrewarmItem": true},
   }
   ```
   I nomi sono quelli letti oggi nei file esenti. Prima di applicare, verificare struct per struct che sia davvero quella che ospita i campi location e che non nasconda altre coppie identità+location; `AssetLocation` e `VerifiedArtifact` potrebbero non avere alcun content address (in tal caso l'esenzione per loro è superflua e si può eliminare). In `ScanMediaIdentityNoLocationFields` togliere il salto del file e filtrare le struct emesse da `scanMediaIdentityFile`: una struct è esente solo se `(relSlash, structName)` compare nella mappa; tutte le altre struct dello stesso file restano sorvegliate. Rinominare la variabile (e i commenti) da `ExemptFiles` a `ExemptStructs`.
2. Verificare che le struct esenti siano davvero proprietarie: devono contenere solo fatti di location (o il wire che li possiede) e nessuna decisione che derivi l'identità dalla location. Le strutture di location pure non hanno content address e quindi già non sarebbero offense; l'esenzione serve solo per i wire che portano `SHA256`+`DriveFileID` (finaljob, prewarm, deliverables).
3. Test da aggiungere in `percheck_media_identity_no_location_fields_test.go`:
   - `TestScanMediaIdentity_ExemptionIsPerStructNotPerFile`: fixture con un file esente contenente la struct esentata (pulita) **e** una seconda struct `Bad` con `AssetID`+`LocalPath`; il gate deve segnalare solo `Bad`.
   - `TestScanMediaIdentity_RealExemptFilesDoNotHideNewOffenses`: test (o verifica in CI) che la mappa reale contenga solo i nomi dichiarati e che lo scanner reale non salti file interi.
   - Aggiornare `TestScanMediaIdentity_OwnersExempt` per usare la coppia file+struct.

### B. Estendere il vocabolario con criterio

1. Censimento preliminare: `code_search` di `DriveFolderID`, `DriveID`, `FolderID`, `LocalFile`, `FilePath`, `StorageKey` nei file che hanno un content address. Distinguere:
   - **location del contenuto** (dove stanno i byte, es. `DriveFileID`, `LocalPath`, `DownloadLink`, `DriveFolderID` quando identifica la cartella di pubblicazione dell'artefatto) → candidati al set;
   - **configurazione di destinazione** (cartella scelta da un piano prima della pubblicazione) → non è una proprietà dell'identità; va spostata fuori dallo struct di identità (`RuntimeLocation`/config), non aggiunta al set.
2. `DriveFolderID`: oggi compare con `SHA256` in `RenderArtifact` (`renderqueue/contract.go`). Non aggiungerlo subito al set: il conteggio passerebbe da 164 a 165 e il ratchet crescerebbe. Procedura:
   - nella Wave 3 del [Ticket 14](14-media-identity-residuo-164-indice-e-piano.md), spostare `DriveFolderID` (insieme a `DriveFileID`/`DriveLink`) in `Location`/configurazione di consegna;
   - nello stesso commit aggiungere `"DriveFolderID": true` a `mediaIdentityLocationFields` e abbassare la baseline al valore misurato (nessun aumento);
   - aggiungere il caso `DriveFolderID` a `TestScanMediaIdentity_EveryBannedFieldIsCaught`.
3. `StorageKey`/`URL` restano legittimi come riferimenti fetchable (scelta documentata nel commento del gate). Aggiungere però un test/regola che chiarisca: non sono identità, non si confrontano per decidere se due artefatti sono uguali; l'identità è `(AssetID, SHA256, SizeBytes)`.
4. Se il censimento trova altri nomi location (es. `DriveFolderID` in altri struct), decidere caso per caso e aggiornare il commento del set: il set può crescere solo se il conteggio non cresce o se prima si bonifica.

### C. Follow-up dei campi `json:"-"` delle Wave 1+2

1. Inventariare gli 86 campi marcati `json:"-"` (31 Wave 1 + 55 Wave 2) in un file/appendice del ticket 14 o in una lista dedicata: file, struct, campo, consumatore.
2. Per ogni tipo di confine (wire, checkpoint, risultato di render/publish) aggiungere un test di forward-prevention come `contract_localpath_test.go`: serializzare lo struct e verificare che il campo location non compaia; verificare via reflection che il campo sia documentato come process-local.
3. Migrare a `Located[T]`/`RuntimeLocation` o rimuovere i campi dove possibile. I campi `json:"-"` già non contano nel ratchet, quindi questa fase non cambia `mediaIdentityBaselineOffenses`; il criterio di chiusura è l'assenza di location in memoria nelle struct che attraversano un confine esterno e un commento esplicito per le eccezioni.
4. Convenzione da inserire nella documentazione (ticket 07 o commento del gate): nessun nuovo `json:"-"` su campi location senza commento sul campo e test di non serializzazione.

### D. Protezione della variabile di baseline nei test

1. `mediaIdentityBaselineOffenses` è una variabile globale modificata da `withMediaIdentityBaseline`. I test che la toccano non devono usare `t.Parallel()`; aggiungere una nota nel test o un helper che fallisce se il test è parallelo. Non è un difetto attuale (i test non sono paralleli), ma va evitato quando si estende la suite.

## 4. Comandi di verifica

```bash
go test ./cmd/archcheck/scan/governance/...
go run ./cmd/archcheck
bash scripts/ci/check-tickets.sh docs/tickets/postmortem-sessione-20261215 docs/tickets/00-INDEX.md
go build ./...
```

`go run ./cmd/archcheck` deve uscire 0 con `has_hard_gate_hits=false` e il conteggio della baseline corrente.

## 5. Criteri di accettazione

- [ ] `mediaIdentityNoLocationExemptStructs` esenta solo struct nominate (non file interi); test dedicato verde; nessuna nuova struct nei 5 file sfugge al gate.
- [ ] `DriveFolderID` è nel vocabolario del gate e non genera crescita del ratchet; il caso è coperto da test; `StorageKey`/`URL` hanno una regola scritta che li esclude dall'identità.
- [ ] Esiste l'inventario degli 86 campi `json:"-"` delle Wave 1+2 con test di non serializzazione per i tipi di confine; piano di rimozione/migrazione tracciato.
- [ ] Test del percheck estesi e verdi; `go run ./cmd/archcheck` verde; `check-tickets.sh` verde.

## 6. Collegamenti

- [Ticket 07](07-media-identity-vs-location-debito-architetturale.md) — gate e pattern identità/location.
- [Ticket 14](14-media-identity-residuo-164-indice-e-piano.md) — piano wave e conteggi (164 → 0).
- [Ticket 15](15-media-identity-wire-json-91.md) — 91 campi JSON.
- [Ticket 16](16-media-identity-runtime-untagged-73.md) — 73 campi untagged.
