# 10 — CLI senza env, GC bloccato e drift del poller

**Data:** 2026-12-11
**Priorità:** P1 (operazioni fallite tardi e disco al 97%)
**Area:** `cmd/admin`, `bin/velox gc`, `scripts/submit-and-poll.sh`,
`scripts/systemd/pipelinegen-scratch-gc.*`
**Stato:** `CHIUSO-CODICE/TEST` in `ec003941c` + `admin doctor` (2026-12-11);
GC live `APERTO`.

## Aggiornamento 2026-12-11 — cosa è cambiato

- `internal/platform/runtimeenv` carica `/etc/pipelinegen/pipelinegen.env` in
  `cmd/admin` e `cmd/velox` prima di aprire DB o servizi; test dedicati.
- Il workspace scrive `.active.json` con PID e heartbeat
  (`worker/workspace.go`, `StartHeartbeat`); il GC considera vivo un workspace
  solo se il marker è fresco e il PID esiste (`gc_workspace_marker.go`).
- `velox gc` supporta `--dry-run` e riporta il motivo per cui salta un
  workspace.
- `submit-and-poll.sh` rifiuta un payload senza `VELOX_REQUIRED_FIX`, quindi
  non può accidentalmente eseguire su un binario vecchio.
- Test verdi in `runtimeenv`, `jobs/worker`, `cmd/velox`.

Residuo: eseguire il GC reale e registrare lo spazio liberato; richiede host
condiviso e lock (ticket `consolidation-20261211/07`).

### `admin doctor` (2026-12-11)

- `cmd/admin/internal/doctor`: valida `storage.data_dir`, `storage.temp_dir`,
  `storage.media_dir`, il DB primario derivato, `security.admin_token`
  (`VELOX_ADMIN_TOKEN`) e `security.worker_token`, senza aprire il database e
  senza stampare i segreti.
- Elenca **tutti** i campi mancanti in una volta, con `--json` per i wrapper;
  esce 2 se almeno un prerequisito manca (exit 1 resta il fallimento comando).
- Test: `go test ./cmd/admin/internal/doctor/` (ambiente completo, campi
  multipli mancanti, placeholder, nessun leak, errore di config).

## 1. Sintomo

1. `bin/admin` senza `/etc/pipelinegen/pipelinegen.env` arrivava tardi a
   `canonical AssetCommitter is required`, dopo aver aperto il DB.
2. Il disco è arrivato al **97%** (4,7 GB liberi). Il GC era bloccato da una
   workspace del 9 dicembre ancora marcata attiva.
3. `scripts/submit-and-poll.sh` rifiutava il submit per revision drift
   quando il server live girava su un commit di un'altra sessione; il
   workaround era `--allow-server-revision`, che però non distingue un drift
   documentale da un binario pre-fix.
4. Il deploy concorrente ha prodotto `/ready=503` e `git_dirty` (ticket 09).

## 2. Evidenza verificata

- Disco attuale: `215G/319G`, **91G liberi, 71%**.
- `pipelinegen-scratch-gc.service` esegue
  `velox gc --older-than 24h --apply`, con retention 24h.
- `submit-and-poll.sh` ha `VELOX_ALLOW_SERVER_REVISION`,
  `drift_is_documentation_only` e il gate `/ready`.
- La sessione riporta una workspace del 9 dicembre marcata attiva che ha
  impedito il GC.

## 3. Causa

1. La CLI non carica l'env canonico e non valida i prerequisiti all'avvio.
2. Il marker "workspace attivo" non ha PID/heartbeat: un processo morto
   lascia la workspace protetta per sempre.
3. Il GC non ha una modalità di report/dry-run usata prima dei batch.
4. Il poller confronta il commit del server con HEAD, ma non sa se il
   binario è precedente ai fix richiesti dal payload.
5. Nessun guardrail di disco prima di una build o di un longform.

## 4. Procedura completa

### Passo 1 — Preflight della CLI

In `cmd/admin` (e in `bin/velox`):

1. se esiste `/etc/pipelinegen/pipelinegen.env`, caricarlo prima di
   costruire la config;
2. validare: `storage.temp_dir`, `storage.media_dir`, DB path, credenziali,
   `VELOX_ADMIN_TOKEN`;
3. se manca qualcosa, stampare **tutti** i campi mancanti e uscire 2, senza
   aprire il DB;
4. aggiungere `admin doctor` con lo stesso check e un output JSON.

Test: ambiente vuoto → errore immediato con elenco; env completo → comando
eseguito.

### Passo 2 — Workspace marker con heartbeat

- Ogni workspace di job scrive `.active` con:
  `{pid, started_at, heartbeat_at, job_id}`.
- Il GC considera attiva una workspace solo se:
  - il PID esiste **e** il `started_at` coincide (no PID reuse);
  - `heartbeat_at` è più recente di 5 minuti.
- Altrimenti la workspace è stantia e va raccolta.
- Aggiungere `velox gc --dry-run --json` con l'elenco di ciò che sarebbe
  rimosso.

### Passo 3 — Guardrail di disco

In `submit-and-poll.sh` (già presente) e nel deploy:

- warning a < 15% libero;
- blocco a < 5% o < 2 GiB;
- `velox gc --older-than 24h --dry-run` prima di ogni longform;
- il deploy rifiuta se il disco è sotto la soglia.

Eseguire il GC:

```bash
cd refactored
./bin/velox gc --older-than 24h --dry-run
./bin/velox gc --older-than 24h --apply
df -h .
```

### Passo 4 — Drift esplicito

`submit-and-poll.sh` deve distinguere:

| Caso | Azione |
|---|---|
| server == checkout | ok |
| drift solo documentale | warning, procede |
| server è un antenato e `/ready=200` | warning, procede |
| server è un altro branch/build | errore con SHA e comando di deploy |
| server manca di un fix richiesto | errore, non bypassabile |

Aggiungere al payload/report il campo `required_fix` (es.
`d177b02c1`) e verificare che il server lo contenga. `--allow-server-revision`
resta per le emergenze, ma non deve saltare il gate `/ready`.

### Passo 5 — Igiene periodica

- Timer GC ogni 6h, non solo giornaliero.
- Report settimanale: disco, workspace stantie, build tree, worktree.
- Allarme se il disco scende sotto il 15% per 2 letture consecutive.

## 5. Verifica

```bash
cd refactored
./bin/velox gc --older-than 24h --dry-run --json | jq '.candidates | length'
./bin/velox gc --older-than 24h --apply
df -h .
bash scripts/tests/submit-and-poll_test.sh
```

Live: un job con `required_fix=d177b02c1` su server `73329a0e0` deve essere
rifiutato con un messaggio che nomina lo SHA mancante.

## 6. Criteri di accettazione

- [ ] La CLI fallisce subito se l'env canonico manca.
- [ ] Una workspace con PID morto non blocca il GC.
- [ ] Il GC gira e il disco resta sotto il 75%.
- [ ] Il poller distingue drift documentale, antenato e fix mancante.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Il caricamento automatico dell'env non deve sovrascrivere variabili
  esplicite della shell: usare "solo se non impostata".
- Il GC non deve mai toccare la CAS delle immagini entità né i job attivi:
  `--include-cas` resta vietato.
- Un marker con heartbeat troppo aggressivo può cancellare una workspace
  lenta: la soglia minima è 5 minuti e il job deve aggiornarlo.
