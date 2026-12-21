# SG-43 · `Permission denied` su `/var/lock/*.lock` anche sotto `sudo` durante i restart

**Stato:** Aperto  
**Priorità:** P1  
**Area:** `scripts/systemd/pipelinegenctl`, `scripts/lib/production-lock.sh`  
**Correlati:** SG-15 (release isolata), SG-45 (deploy/drain guard)

## Problema ed evidenza verificata

Durante il deploy del commit `132d52976` (righe 46647–46679 di `codex-session-01a29378-35e1-7f11-9e14-56f18d9c063b.md`), **anche invocando `sudo`** (`uid=0(root)`), il restart è fallito sui lock operativi:

```text
scripts/systemd/pipelinegenctl: line 279: /var/lock/pipelinegen-restart.lock: Permission denied
scripts/systemd/../lib/production-lock.sh: line 61: /var/lock/velox-production.lock: Permission denied
[production-lock] WARNING: cannot write /var/lock/velox-production.lock; using /tmp/velox-production.lock
```

Per procedere è stato necessario passare manualmente:

```bash
PIPELINEGEN_RESTART_LOCK=/tmp/pipelinegen-restart.lock \
VELOX_PRODUCTION_LOCK=/tmp/velox-production.lock \
scripts/systemd/pipelinegenctl restart
```

## Causa radice

1. Su Linux con `fs.protected_regular=1`/`2` (default su Ubuntu/Debian moderni), aprire in scrittura con `O_CREAT` un file esistente dentro una directory *sticky* (`/var/lock` -> `/run/lock`, permessi `1777`) posseduto da un altro utente fallisce con `EACCES` (`Permission denied`) **anche per `root`**, quando `O_NOFOLLOW` non è usato o il file è stato creato da un utente non-root (`pierone` vs `root`).
2. `scripts/systemd/pipelinegenctl` (riga 36) punta di default a `/var/lock/pipelinegen-restart.lock`, mentre `scripts/lib/production-lock.sh` (riga 23) punta a `/var/lock/velox-production.lock`.
3. **Problema aggiuntivo (split-brain):**
   - `production-lock.sh` ha un fallback su `/tmp/velox-production.lock` (riga 62).
   - `pipelinegenctl` (righe 274–282) **non fallisce closed** se non riesce ad aprire `$RESTART_LOCK`: stampa solo `restart is NOT serialized` e **prosegue** comunque!
   - Se un operatore/servizio usa `/var/lock/...` e un altro cade su `/tmp/...`, la mutua esclusione tra restart concorrenti si rompe silenziosamente.

## Soluzione passo per passo

1. **Verificare i permessi e `fs.protected_regular` sull'host**:
   - Controllare `ls -ld /var/lock /run/lock`, `ls -l /var/lock/pipelinegen-restart.lock /var/lock/velox-production.lock` e `sysctl fs.protected_regular`.
   - Verificare chi possiede i due file attuali (tipicamente `pierone` vs `root`).
2. **Spostare entrambi i lock fuori da una directory world-writable sticky (`/var/lock`)** verso una directory dedicata con proprietario e gruppo espliciti, es. `/run/velox-locks/` (gestita da `systemd-tmpfiles`, es. `d /run/velox-locks 0770 root pierone -`, oppure `/var/lib/velox/locks` con permessi `0770` e gruppo del servizio):
   - Con una directory *non* sticky (senza bit `+t`), `fs.protected_regular` non blocca l'apertura da parte di `root` o dei membri del gruppo.
   - Impostare `RESTART_LOCK` (`scripts/systemd/pipelinegenctl:36`) e `VELOX_PRODUCTION_LOCK` (`scripts/lib/production-lock.sh:23`) alla stessa directory canonica.
3. **Fail-closed in `pipelinegenctl` e niente fallback silenzioso a un path diverso**:
   - Se un lock operativo non è apribile, **interrompere** l'operazione con errore diagnostico chiaro (`exit 75`) che indica path, owner, permessi e `fs.protected_regular` — invece di stampare `restart is NOT serialized` e procedere.
   - Rimuovere o rendere *opt-in esplicito* il fallback automatico su `/tmp/` in `production-lock.sh` così due processi non possano mai acquisire lock diversi credendo di essere mutualmente esclusivi.
4. **Rimuovere i lock file residui in `/var/lock/` e `/tmp/`** creati durante la sessione del 20 dicembre, solo dopo aver verificato che nessun processo li detenga (`lslocks`).

## Test da aggiungere

1. Estendere `scripts/tests/production_lock_test.sh`:
   - Verificare che due processi concorrenti sullo stesso lock siano serializzati.
   - Verificare che su path non scrivibile lo script restituisca `exit 75` invece di passare silenziosamente a un secondo file.
2. Aggiungere test per `pipelinegenctl`:
   - Verificare che se `PIPELINEGEN_RESTART_LOCK` non è apribile il comando esca con codice non-zero e **non** invochi `systemctl restart`.

## Criteri di chiusura

- [ ] Entrambi i lock (`pipelinegen-restart.lock` e `velox-production.lock`) risiedono in una directory dedicata non-sticky gestita da tmpfiles/config con owner/gruppo coerenti.
- [ ] `pipelinegenctl restart-verify` eseguito sia da `root` (`sudo`) sia dall'utente previsto non restituisce più `Permission denied` né warning di fallback.
- [ ] Nessuno split-brain: path non scrivibile produce errore fail-closed (mai esecuzione non serializzata).
- [ ] `scripts/tests/production_lock_test.sh` verde.
