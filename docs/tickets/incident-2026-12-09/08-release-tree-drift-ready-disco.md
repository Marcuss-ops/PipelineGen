# 08 — Attrito operativo: drift del checkout, `/ready` 503 `dirty_build`, soglia disco 5%, riavvii concorrenti

**Data:** 2026-12-09
**Priorità:** P1 (ogni run richiede workaround manuali e rischia di uccidere job altrui)
**Area:** `refactored/scripts/submit-and-poll.sh`,
`internal/platform/httpserver/transport/health.go`,
`scripts/deploy/pipelinegen_deploy.sh`, systemd
**Stato:** RISOLTO NEL WORKING TREE — build da worktree pulito, cleanup automatico dei worktree stale, soglia disco proporzionale; residuo: deploy strict e verifica `/ready` in produzione.

> **Esito 2026-12-09.** Soglia disco: default `VELOX_MIN_FREE_PERCENT=2` con
> floor 2 GiB e `VELOX_REQUIRED_STAGING_BYTES` come fonte primaria
> (`submit-and-poll.sh`). Restart serializzati: `pipelinegenctl` acquisisce
> `flock` su `PIPELINEGEN_RESTART_LOCK` (default `/var/lock/pipelinegen-restart.lock`)
> per l'intera operazione, con fallback esplicito se `flock` manca. Nuovo
> `scripts/ci/clean-stale-builds.sh` (dry-run di default, `--apply`, retention
> 24 h, salta directory con file aperti). Restano aperti release tree separato
> e drain del deploy. Prove: `bash -n` dei tre script,
> `scripts/ci/clean-stale-builds.sh --dry-run`, `scripts/tests/submit-and-poll_test.sh`
> (PASS).
**Evidenza:**
preflight bloccato con `exit 3` per `drift commit server=df8b97df9
checkout=b2a3298f697e`; `/ready` permanentemente 503 `dirty_build`;
`MIN_FREE_PERCENT=5` (≈17 GB) ha costretto override su ogni comando;
6 cartelle `refactored-build-*` occupano il disco; agenti concorrenti hanno
riavviato il servizio durante job attivi.

---

## 1. Cause

1. **Un solo albero per due ruoli.** Il checkout di sviluppo è anche la
   directory di lavoro del servizio: ogni modifica non committata rende
   `/ready` 503 (`health.go:305-320`, `dirty_build`) e ogni commit sposta il
   binario rispetto al codice.
2. **Drift come blocco assoluto.** `submit-and-poll.sh:70-84` rifiuta se il
   commit del server non coincide con `HEAD`, anche quando il server è sano e
   il payload è indipendente dal codice locale.
3. **Soglia disco fissa.** `MIN_FREE_PERCENT=5` su un volume da 319 GB
   richiede ~17 GB anche per uno staging da 0,5 GB.
4. **Riavvii non coordinati.** `check_no_running_jobs` guarda i job RUNNING,
   ma non impedisce a due operatori/agenti di riavviare nello stesso momento
   né di avviare una build che sostituisce il binario in uso.
5. **Build non isolate.** Le directory `refactored-build-*` sono residui di
   build concorrenti, mai potate.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — Separare il release tree dal workspace di sviluppo

Obiettivo: il servizio esegue **solo** un albero costruito da un commit pulito;
lo sviluppatore può avere `refactored/` sporco senza toccare `/ready`.

1. Definire la radice di release: `/opt/pipelinegen/release` (configurabile
   con `VELOX_RELEASE_ROOT`).
2. `scripts/deploy/pipelinegen_deploy.sh` diventa l'unico scrittore:
   - verifica `git status --porcelain` vuoto sul commit da distribuire;
   - costruisce in una directory temporanea (`git archive HEAD | tar -x`);
   - `go build -trimpath -buildvcs=false -o release/pipelinegen ./cmd/server`;
   - installa con `install -m 0755` e atomically `mv` (symlink
     `current -> release/<sha>`);
   - scrive `release/BUILD-INFO` con commit, SHA-256, data, versione Go.
3. L'unit systemd usa `ExecStart=/opt/pipelinegen/release/current/pipelinegen`
   e `WorkingDirectory=/opt/pipelinegen` (data dir separata dal codice).
4. `/health.build.git_commit` e `git_dirty` leggono il `BUILD-INFO`, non
   `git status` del checkout: un albero di release non ha `.git`.
5. Il workspace `refactored/` resta per sviluppo e test; non è mai
   `WorkingDirectory` del servizio.

Verifica:

```bash
systemctl show -p ExecStart pipelinegen.service
curl -fsS localhost:8000/health | jq '.build'
# atteso: git_dirty=false, git_commit=<sha del BUILD-INFO>
```

### Passo 2 — Disaccoppiare il submit dal drift del checkout

File: `refactored/scripts/submit-and-poll.sh:64-108`

1. Il controllo di default resta severo ma **solo** su ciò che conta:
   - `/health` raggiungibile;
   - `/ready` 200 (quindi `git_dirty=false` e handoff final job coerente);
   - il commit del server è un antenato di `HEAD` **oppure** `HEAD` è un
     antenato del server (deploy più recente del checkout), senza richiedere
     uguaglianza.
2. Aggiungere `VELOX_ALLOW_SERVER_REVISION=1` (o `--allow-server-revision`):
   salta il confronto dei commit, ma **non** i controlli di `/ready`, disco e
   handoff. È la modalità operativa quando il server è un release tree.
3. Il messaggio di errore deve dire quale dei tre controlli è fallito e il
   comando per rimediare (`make deploy-status`,
   `scripts/deploy/pipelinegen_deploy.sh`), non solo i due SHA.

### Passo 3 — Soglia disco proporzionata allo staging

File: `refactored/scripts/submit-and-poll.sh:18-23`

Sostituire il 5% fisso con:

```bash
required = max(2 GiB, VELOX_REQUIRED_STAGING_BYTES, 2% del volume)
```

- `VELOX_REQUIRED_STAGING_BYTES` è già supportato: usarlo come fonte primaria
  (input + output + cache del job).
- Il 2% resta come protezione per volumi grandi, non come requisito.
- Aggiungere `--clean-stale-builds`: rimuove `refactored-build-*` e
  `refactored-r4al-build*` più vecchie di 24 h **e** non referenziate da un
  processo vivo (`lsof +D` o pid file), con `--dry-run` di default.
- Il preflight deve stampare i tre numeri (free, required, motivo) come già
  fa, così l'override non è mai "a naso".

### Passo 4 — Coordinare build e riavvii

1. **Build lock:** `scripts/build-isolated.sh` acquisisce
   `flock /var/lock/velox-build.lock` e costruisce in
   `/var/tmp/velox-build-<sha>-<pid>`, mai nel checkout del servizio.
2. **Restart guard:** `pipelinegenctl` acquisisce
   `flock <data_dir>/restart.lock` per l'intera operazione; due restart
   concorrenti diventano serializzati, non simultanei.
3. **Deploy finestra:** `pipelinegen_deploy.sh` rifiuta se esiste un job
   `RUNNING` da meno di `VELOX_DEPLOY_DRAIN_GRACE` (default 10 min) e chiede
   `--force` esplicito per interromperlo.
4. **Job start vs restart:** `check_no_running_jobs` resta la prima barriera;
   il lock è la seconda. Insieme eliminano il caso "Connection refused" a
   metà job.

### Passo 5 — Bonifica una tantum

```bash
cd refactored
du -sh ../refactored-build-* ../refactored-r4al-build* 2>/dev/null
# verificare che nessun processo li usi
scripts/ci/clean-stale-builds.sh --dry-run
scripts/ci/clean-stale-builds.sh --apply
df -h .
```

Annotare lo spazio recuperato nel ticket; se una directory è referenziata da
un job attivo, **non** cancellarla.

### Passo 6 — Test

```bash
cd refactored
bash -n scripts/submit-and-poll.sh
go test ./internal/platform/httpserver/transport -run 'Ready|Dirty' -count=1
```

Casi:

- `/ready` 503 `dirty_build` → submit rifiutato con messaggio che nomina il
  release tree;
- `/ready` 200 e commit diverso ma antenato → submit accettato (nuova
  politica);
- disco con 3 GB liberi e staging 1 GB → preflight verde (prima falliva per
  il 5%);
- due restart concorrenti → il secondo attende il lock, non uccide il primo;
- deploy con job RUNNING → rifiuto finché non scade la grace o `--force`.

---

## 3. Criteri di accettazione

- [ ] Un checkout di sviluppo sporco non rende mai 503 il servizio.
- [ ] Il servizio esegue solo binari da release tree pulito, con
      `BUILD-INFO` verificabile.
- [ ] Il submit operativo non richiede uguaglianza di commit quando il server
      è un release tree sano.
- [ ] La soglia disco è `max(2 GiB, staging, 2%)`, non il 5% fisso.
- [ ] Due restart concorrenti non si sovrappongono.
- [ ] Le directory di build stale sono rimosse con un comando, non a mano.

## 4. Rischi e rollback

- **Rischio:** il release tree introduce un passaggio di deploy in più.
  **Mitigazione:** `pipelinegen_deploy.sh` è già il percorso canonico; il
  ticket lo rende l'unico.
- **Rischio:** `VELOX_ALLOW_SERVER_REVISION=1` nasconde un deploy vecchio.
  **Mitigazione:** resta obbligatorio `/ready` 200 e il commit del server è
  stampato in ogni preflight.
- **Rollback:** puntare `current` al release precedente (symlink atomico), che
  è la ragione per cui il release tree usa symlink e non copie in place.
