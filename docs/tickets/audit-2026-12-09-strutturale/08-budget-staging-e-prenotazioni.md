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

### 3.1 Prenotazioni per job

Due job concorrenti possono superare **entrambi** il floor e poi saturare il
volume insieme. La formula corretta è quella dell'audit:

```text
spazio_richiesto = riserva_operativa
                 + staging_stimato_del_job
                 + staging_gia_prenotato
```

Il posto giusto non è un nuovo servizio: `preparation_claim_snapshots` ha già
`speculative_work_ms`, `queue_wait_ms` e `queue_position_at_plan`. Serve una
colonna/riga di prenotazione per job (bytes riservati, scadenza, owner) e:

1. il claim riserva i byte stimati dal payload (`duration_ms`, numero clip);
2. il rilascio avviene su consegna o cleanup, non a fine scrittura;
3. un artifact recuperabile resta protetto fino alla pubblicazione;
4. il floor di `StoreService` diventa `free - prenotato < floor`.

Costo: una migrazione e un punto di claim. **Non** un nuovo orchestratore.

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
- [ ] Prenotazione per job con scadenza e rilascio su consegna.
- [ ] `free - prenotato < floor` come unico verdetto, condiviso con il client.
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
