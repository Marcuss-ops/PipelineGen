# 08 — Budget di staging: il controllo che era uno stub

**Data:** 2026-12-09
**Priorità:** P1 (un disco pieno non deve diventare un errore di render)
**Copre:** audit §4.2 (staging RAM/NVMe, budget complessivo) e §13.2 (autorità
del server sullo spazio)
**Area:** `internal/capabilities/staging/service.go`,
`internal/platform/artifactstaging/`, `scripts/submit-and-poll.sh`
**Stato:** il controllo per-artifact e il floor di spazio sono **implementati**;
le prenotazioni per job restano aperte.

---

## 1. Il difetto trovato

`StoreService.Stage` (il servizio di staging istanziato dal composition root)
aveva il passo 5 documentato come **stub fail-open**:

```go
// Step 5: quota/disk check (forward-pointer stub). ... The stub is
// intentionally fail-OPEN: it returns nil so the pipeline can proceed
```

Conseguenza: un volume di staging pieno non veniva mai rifiutato al momento
della scrittura. Il file veniva scritto, la riga `artifact_stages` committata, e
il guasto emergeva più tardi come errore di render o di upload — cioè nel punto
in cui l'audit misura i 400 minuti di "FAILED".

Nota: `internal/platform/artifactstaging` (LocalStore) aveva già il controllo
completo (quota per artifact, quota workspace, `2×incoming_size`, rename
atomico). Il problema era il **secondo** percorso di staging, quello applicativo,
che era rimasto indietro.

## 2. Cosa è stato implementato

`internal/capabilities/staging/service.go`:

| Garanzia | Comportamento |
|---|---|
| cap per artifact | `written > maxArtifactBytes` → `artifact.ErrQuotaExceeded`, file rimosso, nessuna riga |
| floor di spazio **prima** della scrittura | `free < minFreeBytes` → `artifact.ErrDiskSpaceLow`, nessun file creato |
| floor di spazio **dopo** la scrittura | il write consuma il volume: se scende sotto il floor, file rimosso e stage rifiutato |
| misurazione impossibile | rifiuto (`measure free space`), non fail-open |
| default | 10 GiB per artifact, 1 GiB di floor (gli stessi di `artifactstaging`) |

La misura usa `syscall.Statfs` e **`Bavail`**, non `Bfree`: i blocchi riservati
a root non sono disponibili al servizio, contarli permetterebbe di riempire il
volume. Su piattaforme non unix il floor è un no-op documentato, mentre il cap
per artifact resta attivo.

Override per test e deploy con volumi piccoli:

```go
svc.SetDiskBudget(maxArtifactBytes, minFreeBytes) // 0 = mantiene il default
```

Test aggiunti:

| Test | Cosa pinna |
|---|---|
| `TestStoreService_Stage_RejectsWhenFreeSpaceIsBelowTheFloor` | `ErrDiskSpaceLow`, nessuna riga, nessun file |
| `TestStoreService_Stage_RejectsAnArtifactAboveThePerArtifactCap` | `ErrQuotaExceeded`, file rimosso |
| `TestStoreService_Stage_RefusesWhenFreeSpaceCannotBeMeasured` | nessun fail-open |

## 3. Cosa resta aperto (e perché)

### 3.1 Prenotazioni per job — **implementato**

Due job concorrenti possono superare **entrambi** il floor e poi saturare il
volume insieme. La formula corretta è quella dell'audit:

```text
spazio_richiesto = riserva_operativa
                 + staging_stimato_del_job
                 + staging_gia_prenotato
```

Implementazione (`internal/capabilities/staging`):

- `reservations.go`: `Reservation`, `ReservationRequest`, `ReservationLedger`,
  `MemoryReservationLedger`. Il ledger è **process-wide** perché il volume di
  staging è locale al processo e un solo PipelineGen possiede la data dir
  (`proclock`).
- Il claim è **additivo**: ogni artifact di un job aggiunge i propri byte alla
  stessa prenotazione (`Claim`), così un job con tre clip non azzera il claim
  della prima quando scrive la terza.
- `Consume` converte i byte scritti da stima a spazio fisico: si evita il
  doppio conteggio, ma il claim resta vivo fino al rilascio.
- **Scadenza obbligatoria** (`DefaultReservationTTL = 6h`): un claim senza TTL
  è un leak per costruzione e viene rifiutato con `ErrReservationInvalid`; un
  claim scaduto non conta più e viene purgato alla lettura.
- `StoreService.ReserveStaging` fa `free - prenotato < floor + richiesto`
  **sotto lo stesso mutex** della misura, quindi due claim concorrenti non
  possono leggere lo stesso spazio libero e passare entrambi.
- `StoreService.Stage` prenota la dimensione **dichiarata** dal reader
  (`Len()`/`Stat()`) prima della scrittura, e la consuma dopo; uno stream di
  dimensione ignota resta coperto dal floor pre-write più il floor post-write.
- Il rilascio è agganciato a `artifact_finalize`: `Finalize` chiama
  `ReleaseStaging(jobID)` quando ogni artifact del job è PUBLISHED (hook
  `SetStagingReleaser`, wiring in `BuildArtifactFinalizeBundle`). Un errore di
  rilascio è un warning, non un fallimento: l'artifact è già pubblicato e il
  TTL limita il leak.

Test: `TestReserveStagingSerializesConcurrentJobsOnTheSameVolume`,
`TestStageClaimsTheDeclaredSizeAndConsumesIt`,
`TestAvailableStagingBytesSubtractsLiveClaims`, i test del ledger
(accumulo/consumo/scadenza/rilascio) e
`TestFinalizerService_Finalize_ReleasesStagingClaimAfterPublish`.

Residuo dichiarato: il ledger non è persistito. Un restart perde i claim, cosa
che nel verso sicuro riapre il volume (il prossimo write rimisura il disco);
non esiste invece il caso opposto di un claim fantasma dopo il riavvio.

### 3.2 RAM vs NVMe

La scelta deve restare nel resolver dello storage, non in `if size > X` sparsi
negli executor:

| Supporto | Cosa ci va |
|---|---|
| tmpfs / `/dev/shm` | intermedi piccoli, con prenotazione e budget |
| NVMe | MP4 longform, artifact finali, file di recupero |

`/dev/shm` non va eliminato: va usato per ciò per cui è utile. Un artifact
recuperabile non deve mai stare su un tmpfs che un GC può svuotare.

### 3.3 Autorità del client

`scripts/submit-and-poll.sh` oggi legge `/health.temp_dir` e applica
`max(floor, 2% del volume, staging dichiarato)`. È già meglio del 5% fisso del
2026-12-09, ma resta una **seconda** politica. L'obiettivo è che il client
riporti il verdetto di `/api/script/preflight` (che conosce prenotazioni e
capability) e non duplichi la formula.

## 4. Criteri di accettazione

- [x] Nessun percorso di staging accetta una scrittura senza cap per artifact.
- [x] Nessun percorso accetta una scrittura sotto il floor di spazio.
- [x] Misurazione impossibile = rifiuto, non fail-open.
- [x] Test dei tre casi (floor, cap, misurazione).
- [x] Prenotazione per job con scadenza e rilascio su consegna.
- [x] `free - prenotato < floor` sul server (`StoreService.ensureBudget`).
- [ ] Il client smette di ricalcolare lo spazio e riporta il verdetto di
      `/api/script/preflight` (autorità unica, vedi §3.3).
- [ ] Policy tmpfs/NVMe nel resolver, con prova che un MP4 longform non finisce
      su tmpfs.

## 5. Verifica

```bash
cd refactored
export GOCACHE=$(pwd)/.gocache-verify
go test ./internal/capabilities/staging ./internal/platform/artifactstaging -count=1
go build ./...
```

## 6. Rischi

- **Floor troppo alto**: un volume da 2 GiB con floor 1 GiB rifiuta staging
  legittimi. Il floor è configurabile (`SetDiskBudget`), ma il default va
  misurato sull'host prima del deploy.
- **Prenotazioni senza scadenza**: un job morto blocca il volume per sempre.
  La scadenza è obbligatoria, come per i lease.
- **Doppia politica**: finché il client calcola lo spazio per conto suo, due
  job possono passare entrambi. Va spostata l'autorità, non aggiunto un terzo
  controllo.
