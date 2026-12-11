# 11 — VeloxEditiingg: chiudere canary `VELOX_PROMOTE_MODE` / `VELOX_CHUNKED_DIRECT_ASSEMBLY=enforce` e rimuovere override `shadow`

**Data:** 2026-12-11  
**Priorità:** **P0** (elimina 4× I/O di copia su blob promotion e staging su Master 51 + chiude i 2 fix dirty fail-fast/cancel)  
**Wave:** Wave 2 — Eliminazione di I/O e ricodifiche (Master Checklist #15)  
**Repo & Revisione verificata:** `VeloxEditiingg` `branch=integration/20261211`, `HEAD=0f9c77c9c1`, `origin/main=64e75661c7`, **2 file dirty**  
**File esatti:**
- `VeloxEditiingg/DataServer/internal/config/config_runtime.go` (righe 89–96)
- `VeloxEditiingg/DataServer/internal/config/config.go` (righe 106–111)
- `VeloxEditiingg/deploy/openbao/scripts/resolve-master-env.sh` (righe 180, 295)
- `VeloxEditiingg/deploy/velox-server.env.example` (riga 93)
- `VeloxEditiingg/DataServer/internal/grpcserver/preparation_gate.go` (righe 574–589, dirty)
- `VeloxEditiingg/DataServer/internal/store/jobs_repository_transitions.go` (righe 238–243, 291–298, 324–355, dirty)
- `VeloxEditiingg/docs/tickets/2026-12-10-master-worker-remediation-todo.md` (righe 100–124)  
**Stato:** `PARZIALE` (canary `VELOX_PROMOTE_MODE=enforce` a **1/3** su Master 51; trappole `shadow` ancora presenti nel codice e negli script di deploy; 2 fix non committati)

---

## 1. Sintomo & spreco misurato

Anche se `config_runtime.go` su `integration/20261211` imposta `enforce` come default per `VELOX_PROMOTE_MODE` e `VELOX_CHUNKED_DIRECT_ASSEMBLY`:

1. **`Config.Validate()` (`config.go:106-111`) contraddice `config_runtime.go`** rimettendo `shadow` su campi vuoti.
2. **Lo script di deploy produzione `deploy/openbao/scripts/resolve-master-env.sh:180,295` forza `VELOX_PROMOTE_MODE="${VELOX_PROMOTE_MODE:-shadow}"`** nel file `.env` renderizzato su Master 51! Quindi un nuovo deploy con env pulito riattiverebbe silenziosamente `shadow` (riportando il 4× I/O di copia invece del `rename` atomico su stesso filesystem!).
3. Il canary su Master 51 è fermo a **1/3** job video reali (`job_babae28e131bc136`); mancano **2 job reali** per chiudere il canary `promote=enforce`, più il canary per `VELOX_CHUNKED_DIRECT_ASSEMBLY=enforce`.
4. I **2 file dirty** in `VeloxEditiingg` contengono due fix P0 critici non ancora committati:
   - `preparation_gate.go:574-589`: impedisce che un `rejectInvalidContract` senza `dbStore` o con errore DB degradi di nuovo a `PreparationWaiting` (loop infinito);
   - `jobs_repository_transitions.go`: `Cancel()` usa `CancelSourceOwner` e tutte e 3 le `UPDATE jobs` stampano finalmente `cancelled_at`.

---

## 2. Evidenza verificata nel codice

1. **`DataServer/internal/config/config_runtime.go:89-96`:**
   - `origin/main` (`64e75661c7`): entrambi default `"shadow"`.
   - `integration/20261211` (`4509c8be`): entrambi default `"enforce"`.
2. **`DataServer/internal/config/config.go:106-111` (`Config.Validate`):**
   - Ancora imposta `PromoteMode = "shadow"` e `DirectAssemblyMode = "shadow"` se vuoti!
3. **`deploy/openbao/scripts/resolve-master-env.sh:180,295` e `deploy/velox-server.env.example:93`:**
   - `VELOX_PROMOTE_MODE="${VELOX_PROMOTE_MODE:-shadow}"` esplicitamente scritto nel file env di produzione; `VELOX_CHUNKED_DIRECT_ASSEMBLY` non è nemmeno elencato.
4. **Canary live (`2026-12-10-master-worker-remediation-todo.md:100-124`):**
   - Master 51 attualmente su `dfd4016b…` (`8130cb57`) con `VELOX_PROMOTE_MODE=enforce` impostato manualmente; 1/3 job reali completati (`job_babae28e131bc136`).
   - 7 asset storici mancanti su disco locale rilevati da `assetreconcile` (`ready_local=8 sampled=8 missing=7`) ancora da classificare/bonificare.

---

## 3. Causa radice

Configurazione distribuita su 3 posti non sincronizzati (`config_runtime.go`, `config.go::Validate`, `deploy/openbao/scripts/resolve-master-env.sh`), combinata con il mancato completamento del canary 3/3 e del deploy del branch `integration/20261211` su Master 51.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Committare subito i 2 file dirty su `integration/20261211`

Verificare con i test mirati e creare un commit dedicato:
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg/DataServer
go test -race -count=1 -v ./internal/grpcserver/ -run 'TestPreparationGateRejects|TestFailPreparationRejected'
go test -race -count=1 -v ./internal/store/ -run 'TestCancelTerminalizes|TestCancelWithReason|TestCancelIdempotent'
```
Commit: `fix(dataserver): fail-closed rejectInvalidContract e timestamp cancelled_at su Cancel`.

### Passo 2 — Allineare `Config.Validate()` e gli script di deploy

1. **`VeloxEditiingg/DataServer/internal/config/config.go:106-111`**:
   - Aggiornare i default di `Validate()` da `"shadow"` a `"enforce"` per `PromoteMode` e `DirectAssemblyMode` (allineandoli a `config_runtime.go:89-96`, una sola verità).
   - Verificare con test unitario in `DataServer/internal/config/` che un `Config{}` vuoto validato risolva entrambi a `"enforce"` e rifiuti valori diversi da `off|shadow|enforce`.
2. **`VeloxEditiingg/deploy/openbao/scripts/resolve-master-env.sh:180,295` e `deploy/velox-server.env.example:93`**:
   - Dopo la chiusura del canary 3/3 (Passo 3), cambiare `VELOX_PROMOTE_MODE="${VELOX_PROMOTE_MODE:-enforce}"` e aggiungere `VELOX_CHUNKED_DIRECT_ASSEMBLY="${VELOX_CHUNKED_DIRECT_ASSEMBLY:-enforce}"` in entrambi i file (tenendo `shadow` come valore esplicito di rollback via env).
   - **Nota:** se si fa un deploy *prima* della chiusura del canary di `VELOX_CHUNKED_DIRECT_ASSEMBLY`, passare temporaneamente `VELOX_CHUNKED_DIRECT_ASSEMBLY=shadow` nell'env di Master 51 durante il canary e commutare a `enforce` appena il canary 3/3 passa.

### Passo 3 — Eseguire e chiudere il canary 3/3 su Master 51 (dopo accesso SSH / deploy [ticket 12](12-velox-master-worker-capacity-and-rollout.md))

1. Confermare su Master 51 che staging e blobstore risiedano sullo **stesso filesystem** (`stat -c '%d' <staging_dir> <blobstore_dir>` devono coincidere, altrimenti `rename` fallisce `EXDEV` e torna a copia!).
2. Completare i **2 job video reali mancanti** (portando il conteggio da `1/3` a `3/3`) con `VELOX_PROMOTE_MODE=enforce` e verificare nei log del Master:
   - presenza di `[BLOBSTORE] promote enforce rename=success` (`blobstore.go:211`);
   - **zero** `EXDEV`, **zero** errori di promote, **zero** mismatch SHA-256 sugli output scaricati.
3. Ripetere il canary **3/3** con `VELOX_CHUNKED_DIRECT_ASSEMBLY=enforce` (su upload chunked reali da Worker 57) verificando nei log:
   - hash master registrato senza doppia riscrittura staging;
   - verifica integrità byte-per-byte dei 3 output finali.
4. Bonificare i **7 asset storici mancanti** su Master 51 (`assetreconcile`: `ready_local=8 sampled=8 missing=7`): verificare se sono referenziati da job aperti; se orfani/storici, marcarli `MISSING`/evict tramite il reconciler canonico senza eliminare asset attivi.

### Passo 4 — Cosa NON fare

- **NON** impostare `VELOX_CHUNKED_DIRECT_ASSEMBLY=enforce` in produzione senza aver verificato almeno 3 artifact chunked reali + integrità SHA-256.
- **NON** eliminare il ramo `shadow` finché i canary 3/3 di entrambi i flag non sono registrati con job ID e log nel ticket.

---

## 5. Piano di test e comandi di verifica esatti

```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg/DataServer
go test -race -count=1 -v ./internal/config ./internal/artifacts ./internal/grpcserver ./internal/store \
  -run 'TestPromoteDurable|TestChunkedAssembly|TestPreparationGate|TestCancel|TestConfig'

cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg
make verify-fast BASE_REF=origin/main
```

Controlli live su Master 51 (via SSH, dopo deploy):
```bash
# Verifica stesso filesystem staging <-> blobstore
stat -c '%d %n' "$VELOX_STAGING_DIR" "$VELOX_BLOBSTORE_DIR"

# Verifica log enforce sui 3 job canary
journalctl -u velox-dataserver --since "2 hours ago" | grep -E '\[BLOBSTORE\] promote enforce|chunked.*direct'
```

---

## 6. Criteri di accettazione

- [ ] I 2 file dirty (`preparation_gate.go`, `jobs_repository_transitions.go`) sono committati e testati con `-race`.
- [ ] `config.go::Validate`, `config_runtime.go`, `resolve-master-env.sh` e `velox-server.env.example` concordano sui default `enforce` dopo canary 3/3.
- [ ] Canary 3/3 `VELOX_PROMOTE_MODE=enforce` completato con evidenza `[BLOBSTORE] promote enforce rename=success` e 0 errori.
- [ ] Canary 3/3 `VELOX_CHUNKED_DIRECT_ASSEMBLY=enforce` completato con 0 errori e verifica integrità output.
- [ ] I 7 asset mancanti di `assetreconcile` sono classificati e bonificati.

---

## 7. Rischi e rollback

- **Rischio:** directory staging e blobstore montate su volumi/mount diversi (`EXDEV`).  
  **Mitigazione:** check `stat -c '%d'` obbligatorio nel preflight di deploy prima di passare a `enforce`.
- **Rollback immediato (< 10 s):** impostare `VELOX_PROMOTE_MODE=shadow` e/o `VELOX_CHUNKED_DIRECT_ASSEMBLY=shadow` nell'env di Master 51 e riavviare `velox-dataserver` (zero rebuild richiesto).
