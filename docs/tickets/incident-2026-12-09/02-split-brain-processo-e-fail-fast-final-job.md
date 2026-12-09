# 02 — Split-brain di processo: due `pipelinegen` su `:8000`, crash-loop systemd e falso `REMOTE_CAPABILITY_MISSING`

**Data:** 2026-12-09
**Priorità:** P0 (diagnosi impossibile, job reclamati dal processo sbagliato)
**Area:** `refactored` (`cmd/server`, `internal/app/wiring`, `scripts/systemd/pipelinegenctl`)
**Stato:** RISOLTO NEL WORKING TREE — flock sulla data dir, fail-fast del wiring final job, `/ready.final_job_handoff_wired`, preflight 422 `FINAL_JOB_HANDOFF_NOT_WIRED`; test verdi. Residuo: deploy + restart reale.
`pipelinegenctl` non è stato toccato
**Evidenza:** job `job_1796807398874630587_7b674811`,
`job_1796809436020311002_afd4e3a1`, `job_1796809844167981544_4919cea9`
morti in `MEDIA_PREFLIGHT` con `REMOTE_CAPABILITY_MISSING`; systemd in
crash-loop ogni ~12 s (PID 390818, 391113, 391324…) mentre il PID 359107
occupava `:8000` fuori cgroup.

---

## 1. Sintomo

- `/health` risponde 200, `/ready` risponde 200, ma ogni `final_job=true`
  muore tardi con `REMOTE_CAPABILITY_MISSING: remote capability preflight is
  not wired`.
- `pipelinegenctl restart` stampa
  `pipelinegen.service is inactive; skipping active-job query` e subito dopo
  `pipelinegen.service is active`, senza accorgersi del crash-loop.
- Un processo avviato a mano fuori systemd continua a reclamare job
  (`YOutube_359107_1/2`).
- I diagnosi concordano tra loro e non con la realtà: è la definizione di
  split-brain.

---

## 2. Causa nel codice

1. `refactored/internal/app/wiring/wire_script.go:526-541` (working tree):
   il wiring del final job remoto è ora fail-fast in `--mode all|worker`, ma
   la versione in `HEAD` logga solo un warning e restituisce `nil`: il server
   parte "zoppo", passa preflight e uccide ogni final job dopo TTS/overlay.
2. `refactored/scripts/systemd/pipelinegenctl:175-185`: se `is_active` è
   falso, `check_no_running_jobs` ritorna 0 senza interrogare `:8000`. Un
   processo fuori cgroup non viene mai visto.
3. `pipelinegenctl:101-111`: `wait_active` controlla solo che systemd risulti
   attivo; non verifica che `MainPID` coincida con il processo che risponde su
   `:8000`.
4. `HEAD` non contiene `internal/platform/proclock/` né
   `internal/platform/runtimefacts/`: i riferimenti in `wire_script.go` del
   working tree non compilano finché quei package non vengono committati.
5. Il commit `38a9a640f` ha inglobato 17 file e ha lasciato i test nuovi
   untracked: lo stato del repository non è riproducibile da un clone.

---

## 3. Soluzione completa, passo per passo

### Passo 1 — Committare il lock di processo (già scritto, non tracciato)

File: `refactored/internal/platform/proclock/lock.go`,
`refactored/cmd/server/main.go` (working tree).

1. Verificare che il lock sia acquisito **prima** di aprire listener HTTP e
   worker, subito dopo il caricamento della configurazione (è così nel diff).
2. Il percorso deve essere stabile e per-istanza:
   `VELOX_SERVER_LOCK_PATH`, default `<data_dir>/pipelinegen.lock`.
3. `flock` è advisory ma host-wide e viene rilasciato dal kernel alla morte
   del processo: nessun lock stantio da ripulire.
4. Aggiungere `O_CLOEXEC` all'apertura del file, così i figli (`ffmpeg`,
   `ffprobe`) non ereditano il descrittore.
5. Scrivere il PID nel file **dopo** l'acquisizione; su contesa restituire
   `ErrAlreadyRunning` con il PID holder e uscire con codice 1.
6. Test già presenti in `lock_test.go`: aggiungere il caso "secondo processo
   sulla stessa directory" con `exec.Command` del test binary.

Commit suggerito (senza `--no-verify`):

```bash
cd refactored
gofmt -w internal/platform/proclock cmd/server/main.go
go test ./internal/platform/proclock ./cmd/server -count=1
git add internal/platform/proclock cmd/server/main.go
git commit -m "fix(server): refuse a second process on the same data directory"
```

### Passo 2 — `pipelinegenctl`: vedere il processo che risponde davvero

File: `refactored/scripts/systemd/pipelinegenctl`

Aggiungere tre funzioni e usarle in `restart`/`restart-verify`.

```bash
health_json() {
    "$CURL_BIN" --silent --show-error --fail --max-time 3 "${BASE_URL}/health"
}

health_pid() {
    health_json | "$JQ_BIN" -r '.build.pid // empty'
}

main_pid() {
    "$SYSTEMCTL_BIN" show -p MainPID --value "$SERVICE" 2>/dev/null
}

listener_pids() {
    # PID che ascoltano su :8000, anche fuori cgroup
    command -v ss >/dev/null 2>&1 || return 0
    ss -ltnpH 'sport = :8000' 2>/dev/null |
        grep -o 'pid=[0-9]\+' | cut -d= -f2 | sort -u
}
```

Modificare `check_no_running_jobs`:

1. Eseguire **sempre** la probe di `:8000/health`, anche quando systemd è
   inattivo.
2. Se systemd è inattivo ma `:8000` risponde → `fail 'port 8000 is served by
   a process outside pipelinegen.service (pid …); kill it or use --force'`.
3. Se systemd è attivo, confrontare `MainPID` con `health_pid`; se differiscono
   → rifiutare il restart (è lo split-brain).
4. Solo dopo, applicare il guard dei job `RUNNING` (invariato).

Modificare `wait_active` / `check_ready`:

1. Dopo che systemd è attivo, attendere che `/health` riporti
   `.build.pid == MainPID`.
2. Se `VELOX_EXPECT_FINAL_JOB_HANDOFF=1`, pretendere
   `final_job_handoff_wired == true` su `/ready` (campo aggiunto nel working
   tree). Senza questo, `restart-verify` può certificare un processo che non
   può erogare final job.
3. `restart-verify` deve fallire se una delle due condizioni non si avvera
   entro `READY_TIMEOUT`.

Test del comportamento (senza toccare la produzione):

```bash
bash -n scripts/systemd/pipelinegenctl
# harness con PATH finto per systemctl/ss/curl: 3 casi
#  (a) inattivo + :8000 occupato → exit != 0
#  (b) attivo ma MainPID != health.pid → exit != 0
#  (c) coerente + handoff wired → exit 0
```

### Passo 3 — Rifiutare il final job quando l'handoff non è cablato

File: `refactored/internal/app/wiring/wire_script.go` (già fail-fast),
`refactored/internal/capabilities/script/handler_preflight.go` (working tree,
solo informativo).

1. Tenere il fail-fast all'avvio in `--mode all|worker` (con escape hatch
   esplicito `VELOX_ALLOW_NO_FINAL_JOB=1`).
2. Nel preflight, quando `env.FinalJob == true` e
   `runtimefacts.FinalJobHandoffWired() == false`, aggiungere **errore**
   (non solo il campo informativo):
   `FINAL_JOB_HANDOFF_NOT_WIRED: questo processo non può dispatchare
   final_job=true; riavvia in --mode all con il media SSOT/Drive configurati
   oppure togli final_job`.
3. La fuga `VELOX_ALLOW_NO_FINAL_JOB=1` deve lasciare il campo informativo e
   un warning, mai un verde silenzioso.

Test:

```bash
cd refactored
go test ./internal/capabilities/script -run 'Preflight.*FinalJob|Handoff' -count=1
go test ./internal/app/wiring -run 'FinalJob' -count=1
```

### Passo 4 — Bonificare `38a9a640f` e il working tree

Il commit contiene 17 file; 14 sono di un'altra sessione secondo l'analisi.
Procedura sicura:

1. `git show --stat 38a9a640f` e `git show 38a9a640f -- <file>` per ogni file.
2. Classificare: (a) necessario al fix, (b) estraneo, (c) test del fix.
3. Per i file estranei già committati: **non** riscrivere la storia se il
   commit è già distribuito; aggiungere un commit di riallineamento che
   ripristina il comportamento precedente, oppure un commit che completa i
   test mancanti (se il codice è desiderato).
4. Committare i test oggi untracked:
   `final_job_artifact_first_test.go`, `remote_final_job_recovery_test.go`,
   `proclock/`, `runtimefacts/`, il documento artifact-first.
5. Gate finale:

```bash
cd refactored
git status --porcelain            # deve essere vuoto o solo file del task
go build ./...
go test ./internal/app/wiring ./internal/platform/proclock \
  ./internal/capabilities/scripts/jobs ./internal/app/modules/script -count=1
```

6. Vietato `git -c core.hooksPath=/dev/null` e `--no-verify`: se l'hook
   fallisce, il commit non è pronto.

---

## 4. Criteri di accettazione

- [ ] Un secondo `pipelinegen` sulla stessa data dir esce subito con il PID
      holder nel messaggio.
- [ ] `pipelinegenctl restart` rifiuta se `:8000` è servito da un processo
      fuori cgroup.
- [ ] `restart-verify` verifica `MainPID == /health.build.pid`.
- [ ] `final_job=true` su un processo senza handoff viene rifiutato al
      preflight (422), non dopo il TTS.
- [ ] `HEAD` compila da clone pulito e i test artifact-first sono tracciati.
- [ ] `git status` pulito dopo il commit di bonifica.

## 5. Rischi e rollback

- **Rischio:** il lock impedisce un restart legittimo se il vecchio processo
  è zombie. **Mitigazione:** `flock` si libera alla morte; il messaggio nomina
  il PID e `kill -TERM` è la procedura.
- **Rischio:** il fail-fast impedisce l'avvio in ambienti che servono solo
  payload non-final. **Mitigazione:** `VELOX_ALLOW_NO_FINAL_JOB=1`, esplicito
  e loggato.
- **Rollback:** rimuovere il lock path (`VELOX_SERVER_LOCK_PATH=/dev/null` non
  è supportato: usare una directory diversa) e ripristinare il binario
  precedente; `pipelinegenctl` è retrocompatibile.
