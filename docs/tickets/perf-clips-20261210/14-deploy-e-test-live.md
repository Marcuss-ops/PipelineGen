# 14 — Deploy del candidato e test live 3–5

**Data:** 2026-12-10
**Priorità:** **P0 operativo** — i fix 11 e 12 sono nel codice ma non nel
binario live
**Area:** `pipelinegen.service`, Test 3/4/5 della suite di accettazione
**Stato:** **APERTO** — richiede rebuild, restart e job reali

---

## 1. Evidenza

Il processo live è partito alle **12:10:47Z** con il binario
`42fa109a…`; i commit dei fix sono successivi:

| Commit | Contenuto | Nel binario live? |
|---|---|---|
| `bcf329e9a` | set render certificato per identità | **no** |
| `52320b2ac` | pool da 4 per `texttracks.materialize` | **no** |

La coda è vuota (`running_jobs=0`) e i servizi sono attivi. Non c'è quindi un
motivo tecnico per rimandare il drain, ma il restart va fatto solo dopo aver
verificato che non ci siano job in volo.

## 2. Procedura di deploy

### Passo 1 — Preflight

```bash
cd refactored
curl -sS http://127.0.0.1:8000/ready | jq '{ok, running_jobs, queue_depth}'
systemctl is-active pipelinegen.service velox-whisper-daemon.service
git status --short          # deve essere pulito o solo artefatti noti
git log --oneline -3
```

Se `running_jobs != 0`, attendere il terminale; non riavviare con un job
`RUNNING`.

### Passo 2 — Build e hash

```bash
cd refactored
make build
sha256sum bin/pipelinegen
```

Annotare lo SHA-256: è l'identità del candidato da confrontare con
`systemctl show pipelinegen -p ExecStart` e con il log di startup. Il vecchio
candidato `42fa109a…` non contiene i fix e non va riusato.

### Passo 3 — Restart

```bash
sudo systemctl restart pipelinegen.service
sleep 5
systemctl is-active pipelinegen.service
curl -sS http://127.0.0.1:8000/ready | jq '{ok, running_jobs}'
journalctl -u pipelinegen --since '2 minutes ago' --no-pager | tail -40
```

Verificare nel log che il binario avviato sia quello nuovo (hash/versione) e
che non ci siano migrazioni fallite.

### Passo 4 — Test 4: delivery sottotitoli

Ripetere il job E2E da 20 clip usato per `890dc7de` (stessa sorgente, stessa
destinazione di test, `probe=false`, `register=true`). Misurare:

- ultimo clip tagliato → job `SUCCEEDED` (target **≤ 25 s**);
- `texttracks.materialize` batch: 20 asset, `delivered=2 failed=0`;
- `delivery.drive.failed=0`, `delivery.index.failed=0`,
  `delivery.terminal=true`;
- eventuale residuo di coda `asset.text.materialize` dopo il terminale.

Il fix `52320b2ac` deve ridurre il tail; se resta >25 s, il collo di bottiglia
non è più il ciclo seriale e va misurato con i timestamp per asset (ticket 12,
passo 1).

### Passo 5 — Test 3 a host idle

Con `running_jobs=0` e load medio < 8, rilanciare il probe da 20 clip con la
stessa matrice del ticket 10. Registrare:

- `pre / extract / post` in secondi;
- `segment_fanout` e i tempi per clip;
- `encoder_threads` e `concurrency` effettivi;
- load medio durante il run.

Target: **≤ 120 s**. Se resta sopra, eseguire la matrice
`encoder_threads` (2/3/4) × `concurrency` (5/6) senza altri job in coda.

### Passo 6 — Test 5: stock

Serve una cartella Drive **dedicata** al test (non la libreria di produzione).
Crearla, passarla nel payload stock e misurare:

- coda publish dopo l'ultimo cut: target **≤ 25–30 s**;
- `publish` completato per tutte le clip;
- nessun file scritto fuori dalla cartella di test.

Se la cartella non esiste, il test resta bloccato: non usare una cartella di
produzione per aggirarlo.

## 3. Criteri di accettazione

- [ ] `bin/pipelinegen` è costruito da `HEAD` che contiene `bcf329e9a` e
  `52320b2ac`.
- [ ] Il restart avviene con `running_jobs=0`; il servizio torna `active` e
  `/ready` è verde.
- [ ] Test 4: job `SUCCEEDED`, `Post/Delivery ≤ 25 s`, 20/20 sottotitoli
  consegnati, zero fallimenti Drive/indice.
- [ ] Test 3: 20/20 clip, wall time ≤ 120 s a host idle.
- [ ] Test 5: stock run completato in una cartella di test dedicata, coda
  publish ≤ 30 s.
- [ ] Il job r5 (ticket 11) viene riaccodato dopo il deploy e arriva a
  `SUCCEEDED` senza rifare i 67 render.

## 4. Rollback

Se il binario nuovo peggiora un test, ripristinare il pacchetto precedente
(`sudo systemctl stop`, sostituire `bin/pipelinegen`, `start`) e conservare i
log del run. I fix sono additivi: il rollback non richiede migrazioni inverse.

## 5. Nota

Questo ticket è operativo, non di codice. Non è stato eseguito in questa
sessione: il deploy cambia il servizio live e va fatto in una finestra con coda
vuota, con i test 3–5 pronti a partire subito dopo.
