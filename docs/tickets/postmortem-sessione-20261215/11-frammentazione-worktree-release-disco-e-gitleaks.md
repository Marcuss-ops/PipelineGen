# Ticket 11 — Frammentazione Git/Worktree, `dirty_build` (`/ready` 503), disco al 99%, test `overlayjoin` e falsi positivi `gitleaks`

**Stato:** PARZIALE — consolidati su `main` i commit di release (`48a965406`, `38df29026`, `cbb282270`), rimossi 3 worktree orfani, `overlayjoin` reso ermetico con stub `statfsAvailableBytes` (test `TestSegmentedInsufficientTempSpaceFailsClosed`), aggiunto `scripts/ops/clean-rebuildable-caches.sh` e isolamento `ci-no-secrets-audit.sh` per scratch `ops/jobs/*` (commit `e08fc27da`); restano i 2 worktree in uso da altri agenti (`PipelineGenRelease`, `/tmp/pipelinegen-garlasco-release`) e la certificazione build-release live.
**Priorità:** P1 (causa stalli ripetuti, build non attribuibili e perdita di ore nei cicli di deploy)
**Area:** Release Engineering / Ambiente Host / CI Locale (`scripts/build-release.sh`, `scripts/deploy/deploy-release.sh`, `internal/platform/media/overlayjoin`, `.gitleaks.toml`)

---

## 1. Sintomo osservato ed evidenze

Cinque problemi ambientali/di rilascio hanno rallentato o bloccato ripetutamente l'intera sessione (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`):

1. **Workspace Git frammentato in 7 worktree con codice diviso a metà:**
   Stato attuale rilevato da `git -C refactored worktree list`:
   - `VeloxEditing/refactored` → branch `main` a `ff9d63a7e` con **~80 file modificati + 28 file untracked** non committati (tra cui `313_scripts_episode_revision.sql`, `payloadcheck_overlap_authorization_test.go`, ecc.).
   - `/home/pierone/src/go-master/projects/Pyt/PipelineGenRelease` → branch `codex/garlasco-canary-release2` a **`0067bc223`** (contiene il commit pulito + Ticket 15 + fix `RenderArtifact.LocalPath`, ma NON è su `main` né in `refactored/`!).
   - Altri 5 worktree orfani sparsi sul disco: `/home/pierone/pg-push2`, `.cache/pipelinegen-subtitles-fix`, `/tmp/pipelinegen-admin-src-ff9d63a7`, `/tmp/pipelinegen-garlasco-release`, `/var/tmp/pipelinegen-clean-41769eb` (prunable).
   - **Conflitto col modello di branching del repo:** `scripts/hooks/pre-push` vieta il push da qualsiasi branch diverso da `main`, e `scripts/build-release.sh` fallisce se `HEAD != origin/main`; lavorare su un branch `codex/*` in un worktree esterno rende impossibile il rilascio diretto senza riportare i commit su `main`.
2. **`/ready` in `503 (ready_blocked_by: "dirty_build")` (riga 26371):** ricompilare `bin/pipelinegen` dal worktree sporco `refactored/` ha lasciato il server in produzione in stato `git_dirty: true`, bloccando la readiness.
3. **Filesystem `/` saturo al 99% (4,2 GB liberi, 4% < soglia 5%) (righe 10174, 21701, 80280–80327):**
   - `deploy-release.sh` si è bloccato ripetutamente per spazio libero `< 5%` (cache Go di 5,4 GB + scratch + worktree).
   - Il test unitario `internal/platform/media/overlayjoin` ha fallito `make verify-main` perché stima **5,37 GB** sul filesystem del worktree (`syscall.Statfs(workRoot, &fs)` in `overlayjoin/segmented.go:57-65`) e il disco root aveva solo 4,22 GB!
4. **Falsi positivi / file untracked in `gitleaks` (righe 41122, 77799):**
   - `make verify-agent` si è bloccato per un file operativo non tracciato già presente nel workspace (`ops/jobs/saggezza_carminati_stock_20261215/run_stock.sh`).
   - `gitleaks` ha segnalato come segreto una chiave di idempotenza letterale in un test/payload, obbligando ad aggiungere un'eccezione puntuale in `.gitleaks.toml`.
5. **Disallineamento binario `bin/admin` (riga 65078):** `bin/admin` nel checkout attivo era rimasto a una versione vecchia rispetto a `pipelinegen` in esecuzione, costringendo a compilazioni ad-hoc in `/tmp`.

---

## 2. Causa radice

1. **Assenza di un unico flusso atomico per agenti concorrenti sul checkout:** più agenti/sessioni modificano contemporaneamente `refactored/` (inclusa la cartella `ops/jobs/` non isolata dal repo codice), sporcando il worktree di `main` e costringendo a creare worktree esterni che poi restano orfani e divergono da `main`.
2. **Test unitario `overlayjoin` non ermetico:** `runSegmented` invoca direttamente `syscall.Statfs(workRoot, &fs)` senza dependency injection, accoppiando il risultato di un test unitario allo spazio libero reale dell'host su cui gira CI o `make verify-main`!
3. **Mancanza di igiene automatica pre-deploy/pre-test per cache ricostruibili:** la cache Go (`/home/pierone/.cache/go-build`) e i worktree temporanei in `/tmp` / `/var/tmp` crescono fino a saturare `/` senza un passo di housekeeping automatico.
4. **`ops/jobs/` dentro la stessa radice Git del codice Go:** script operativi ad-hoc con token/URL finiscono nello stesso albero scansionato da `gitleaks` e `git status`, sporcando il repo e bloccando i gate di codice.

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.**
Finché il codice viene spaccato tra worktree sporchi, i test unitari dipendono dal `df -h` dell'host e `ops/jobs/` vive dentro il repo di rilascio, ogni emergenza riprodurrà lo stesso caos.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Riallineamento immediato dello stato Git (da eseguire PRIMA del Ticket 01)
1. **Confrontare e salvare il delta reale** tra `refactored/` (working tree dirty su `ff9d63a7e`) e `PipelineGenRelease` (`0067bc223`):
   - Ispezionare i file presenti nel working tree di `refactored/` che NON sono ancora in `0067bc223` (in particolare i fix dei Ticket 13/14: `313_scripts_episode_revision.sql`, `payloadcheck_overlap_authorization_test.go`, `cmd/velox/episodes.go`, `cmd/velox/diagnose_asset.go`, `docs/tickets/garlasco-risoluzione-20261215/13-*.md` e `14-*.md`).
   - Portarli in commit atomici e ordinati su `main` (sopra `0067bc223` fast-forwardato su `main`), **tenendo separati** gli artefatti operativi non tracciati in `ops/jobs/saggezza_*`.
2. **Eliminare i 5 worktree orfani** dopo aver verificato che nessuno contenga commit non presenti su `main`:
   ```bash
   git -C refactored worktree prune
   git -C refactored worktree remove /tmp/pipelinegen-admin-src-ff9d63a7
   git -C refactored worktree remove /tmp/pipelinegen-garlasco-release
   git -C refactored worktree remove /home/pierone/src/go-master/projects/Pyt/PipelineGenRelease
   # verificare prima /home/pierone/pg-push2 e .cache/pipelinegen-subtitles-fix
   ```
3. **Regola ferrea per `bin/pipelinegen` e `bin/admin`:** non compilare mai in-place `bin/pipelinegen` su un checkout dirty mentre `pipelinegen.service` punta a quel path; il servizio deve puntare esclusivamente al symlink atomico `/opt/pipelinegen/current/{pipelinegen,admin}` gestito da `scripts/build-release.sh` + `scripts/deploy/deploy-release.sh` (entrambi i binari sempre dalla stessa SHA immutabile!).

### Fase B — Rendere ermetico il test `overlayjoin` (eliminare dipendenza dal disco host)
1. In `internal/platform/media/overlayjoin/segmented.go`:
   - Estrarre il controllo spazio disco in una funzione di package sostituibile nei test:
     ```go
     var statfsAvailableBytes = func(path string) (uint64, error) {
         var fs syscall.Statfs_t
         if err := syscall.Statfs(path, &fs); err != nil {
             return 0, err
         }
         return uint64(fs.Bavail) * uint64(fs.Bsize), nil
     }
     ```
   - Nei test unitari che simulano render lunghi (es. 45 minuti, 5,37 GB stimati) con `fakeFFmpeg` (che non scrive realmente 5 GB su disco!), iniettare uno stub deterministico `statfsAvailableBytes` (es. 100 GB per il caso happy-path, e 1 GB per il test che verifica l'errore `insufficient temp space`).
   - Così il controllo di produzione su host reale resta **100% attivo e invariato**, mentre i test unitari diventano completamente ermetici e non falliscono mai per la capienza temporanea di `/`!

### Fase C — Housekeeping automatico spazio disco prima di build/deploy
1. Aggiungere uno script idempotente `scripts/ops/clean-rebuildable-caches.sh` (chiamabile anche in `--dry-run`) che:
   - segnala e pulisce solo dati **ricostruibili e sicuri**: cache Go (`go clean -cache` se > 2 GB), worktree prunable, scratch Velox `--older-than 24h` (mai CAS, mai log di produzione, mai database, mai volumi Docker);
   - verifica il risultato rispetto alla soglia minima (es. ≥ 10% o ≥ 15 GB liberi) prima di avviare `scripts/build-release.sh` / `scripts/deploy/deploy-release.sh`.

### Fase D — Isolamento `ops/jobs` e igiene `gitleaks`
1. **Regola segreti:** nessuno script in `ops/jobs/**` deve mai contenere token, DSN o credenziali letterali; ogni comando operativo deve passare da `refactored/scripts/with-velox-auth`.
2. **Separazione `ops/jobs/` dal repo codice (o `.gitignore` mirato per run temporanei):** spostare le directory temporanee di esecuzione (`ops/jobs/<serie>_<data>/`) fuori dal working tree git (es. in `data/ops-runs/` o `/var/lib/velox/jobs-specs/`), tenendo nel repository Git solo i template/fixture verificati.
3. **Pattern `gitleaks` per idempotency key:** definire una convenzione di prefisso chiara per le chiavi di idempotenza nei test (`idem-test-...`, non stringhe esadecimali ad alta entropia che mimano API key) evitando di accumulare allowlist ad-hoc in `.gitleaks.toml`.

---

## 5. Criteri di accettazione e prove di chiusura

- [ ] Un solo checkout pulito di `main` in `refactored/` contiene tutti i commit (incluso `0067bc223` + eventuali delta di 13/14); `git worktree list` mostra solo `refactored/`. — commit consolidati; restano 2 worktree in uso da altri agenti (`PipelineGenRelease`, `/tmp/pipelinegen-garlasco-release`)
- [x] `go test ./internal/platform/media/overlayjoin/...` passa anche con 1 GB libero su `/` grazie all'iniezione di `statfsAvailableBytes` nei test con `fakeFFmpeg`, mantenendo un test esplicito sul caso `insufficient temp space`.
- [ ] `scripts/build-release.sh` produce sempre insieme `pipelinegen` e `admin` con la stessa SHA embeddata in `/opt/pipelinegen/releases/<sha>/` e `/ready` risponde `200` con `git_dirty: false`.
- [x] `make verify-agent` e `gitleaks` non vengono bloccati da file operativi temporanei in `ops/jobs/` (gitleaks 0 leaks in `verify-main`).
