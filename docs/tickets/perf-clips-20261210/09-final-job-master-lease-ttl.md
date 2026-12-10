# 09 — Final job: lease TTL del Master scaduto, `REMOTE_JOB_STALE` e retry da 0

**Data:** 2026-12-10
**Priorità:** **P0** — blocca il deploy del binario e i test di accettazione 3–5
**Area:** `internal/platform/remotejob/client.go`,
`internal/capabilities/scripts/runner_retry.go`, lease di preparazione sul Master
**Stato:** **BLOCCATO** — la correzione vive nel Master (`VeloxEditiingg/DataServer`) e richiede rebuild/deploy del Master; vedi anche il ticket 13

---

## 1. Evidenza

Job: `job_1796899340484415182_27847593`
(`sauce-walka-factory-cases-20261210`, `final_job=true`).
Run: `run_c616beaa-9993-4b71-b4b9-8ba099c645a7`.

```text
2026-12-10T11:21:48Z  render 67/67
2026-12-10T11:21:50Z  voiceover completed
2026-12-10T11:27:27Z  render failed
2026-12-10T11:27:27Z  durable run status=FAILED stage=PUBLISHING_DOCUMENTS
                      attempt 1/3 code=REMOTE_JOB_STALE
                      message=remote final job: remote final job identity is
                      stale and must be replaced: remote job
                      job_234921ee2c890ebb is stale (status=RUNNING):
                      remote job identity is stale and cannot be finalized:
                      master preparation failed while runtime assets remain
                      pending: master-side lease TTL exceeded
                      retry_at=2026-12-10T11:27:32Z
2026-12-10T11:27:43Z  job retry activated
2026-12-10T11:27:43Z  job started
2026-12-10T11:27:43Z  job claimed by worker YOutube_930907_1
2026-12-10T11:29:23Z  progress 0
```

Il job locale aveva già completato **67/67 render localizzati** e il voiceover:
il fallimento non è nel render, è nell’identità remota del final job.

## 2. Causa

`internal/platform/remotejob/client.go::poll` classifica come
`StaleJobError` il caso:

```go
status == RUNNING
&& dispatch_status == "waiting_runtime_assets"
&& finalization_status == "WAITING_PREPARATION"
&& runtime_assets_pending
&& state.Error != ""
```

Il Master ha restituito esattamente questa combinazione con
`state.Error = "master-side lease TTL exceeded"`. Il lease di preparazione
lato Master è scaduto mentre i runtime asset erano ancora in preparazione;
il job remoto è rimasto `RUNNING` ma non può più essere finalizzato.

`internal/capabilities/scripts/runner_retry.go` mappa
`ErrFinalJobStaleReceipt` su `REMOTE_JOB_STALE` e schedula un retry con una
**nuova identità remota**. Non esiste, in `internal/platform/remotejob`, un
metodo di heartbeat/renew del lease remoto: l’unico `Touch` del repository è
`TouchExactOutput` in `internal/app/modules/script/memory.go`, che riguarda la
memoria locale, non il Master. Il producer quindi non tiene vivo il lease
remoto durante i ~17 minuti di preparazione dei 67 render.

Il retry riparte con `progress 0` e non mostra eventi di avanzamento: è da
verificare se riusa i 67 artefatti o se rifà la ladder. Il test
`TestCancelledRemotePreparationRecoversThroughTheFullLadder` dichiara il
riuso; la prova reale è il prossimo ciclo di eventi del job.

## 3. Procedura completa

### Passo 1 — Ispezionare il job remoto

Sul Master (endpoint usato dal client: `GET /api/v1/jobs/<id>`):

```bash
MASTER=http://<master>:<port>
JOB=job_234921ee2c890ebb
curl -sS "$MASTER/api/v1/jobs/$JOB" | jq '{
  status, dispatch_status, finalization_status,
  runtime_assets_pending, error, lease_expiry,
  updated_at, current_task
}'
```

Confermare `status=RUNNING`, `dispatch_status=waiting_runtime_assets`,
`finalization_status=WAITING_PREPARATION`, `error` che contiene
`master-side lease TTL exceeded`.

### Passo 2 — Reap della vecchia identità

Solo dopo aver verificato che non c’è un worker Master attivo su quel job:

```bash
curl -sS -X POST "$MASTER/api/v1/jobs/$JOB/cancel" \
  -H 'Content-Type: application/json' -d '{"reason":"stale lease exceeded"}'
```

Verificare che passi a `CANCELED` e che non resti `RUNNING` con asset pending.
Se l’endpoint di cancel non esiste, usare il comando di reaping del Master
(`<master-repo>/scripts/...`) e documentarlo qui.

### Passo 3 — Alzare il lease TTL di preparazione

Il lease deve coprire il caso peggiore osservato: **67 render localizzati in
~17 minuti** più voiceover e finalize. Impostare un TTL di **almeno 45 minuti**
(3× il caso osservato), non i 5–10 minuti attuali.

Individuare la configurazione sul Master (variabile o config del worker):

```bash
rg -n 'lease.*ttl|LEASE_TTL|lease_ttl' <master-repo>
```

Il valore va allineato al timeout del producer
(`VELOX_FINAL_JOB_WAIT`/`final job wait`) e documentato nel runbook del Master.

### Passo 4 — Heartbeat remoto dal producer

Aggiungere al client un metodo `Touch`/`Renew` verso il Master e chiamarlo ogni
`TTL/3` durante l’attesa del final job:

1. In `internal/platform/remotejob/client.go`, aggiungere
   `func (c *Client) Touch(ctx, jobID string) error` verso
   `POST /api/v1/jobs/{id}/touch` (o l’endpoint equivalente del Master).
2. Nel loop di attesa (`internal/app/modules/script/remote_final_job.go`),
   avviare un ticker con `TTL/3`; fermarlo a stato terminale.
3. Se il `Touch` fallisce con 404/409, classificare subito `StaleJobError`
   invece di aspettare la scadenza.
4. Test: fake Master che scade il lease dopo 3 tick; il producer deve
   rinnovarlo e il job deve completare.

Se il Master non espone un endpoint di touch, va aggiunto lì: un GET di poll
non rinnova il lease per contratto.

### Passo 5 — Preflight prima del render

Prima di entrare in `PUBLISHING_DOCUMENTS`, leggere il lease residuo del job
remoto. Se `lease_expiry - now < expected_render_time`, fallire subito con un
codice distinto (`REMOTE_LEASE_TOO_SHORT`) invece di scoprirlo dopo 17 minuti.

### Passo 6 — Ripresa senza rifare i 67 render

Su `REMOTE_JOB_STALE`:

- conservare gli artefatti localizzati già certificati;
- ripartire da `PUBLISHING_DOCUMENTS` con la nuova identità remota;
- verificare nei log che **non** compaiano nuovi eventi
  `GENERATING_SCENE_TEXT` / `localized_render_fanout`;
- se il retry riparte da 0, correggere la condizione di resume del run: il
  test `TestCancelledRemotePreparationRecoversThroughTheFullLadder` è il
  guardiano, ma il worker reale deve seguire lo stesso percorso.

### Passo 7 — Verifica finale

```bash
# job locale
curl -sS "$BASE/api/jobs/job_1796899340484415182_27847593/full" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq '{
    status, progress, error_code, current_stage
  }'
# job remoto
curl -sS "$MASTER/api/v1/jobs/<new-id>" | jq '{
  status, lease_expiry, runtime_assets_pending
}'
```

## 4. Criteri di accettazione

- [ ] Il vecchio job `job_234921ee2c890ebb` è `CANCELED`, non più `RUNNING`.
- [ ] Il lease di preparazione del Master è ≥ 45 min e copre 67 render.
- [ ] Il producer rinnova il lease remoto ogni `TTL/3`; un fake Master lo
  dimostra.
- [ ] Il retry dopo `REMOTE_JOB_STALE` non rigenera i 67 render e riparte da
  `PUBLISHING_DOCUMENTS`.
- [ ] Il job locale arriva a `SUCCEEDED`; il job remoto è `SUCCEEDED`.
- [ ] Il deploy del candidato `42fa109a…` può avvenire con zero job RUNNING.
- [ ] I test 3–5 della suite di accettazione possono girare sul binario nuovo.

## 4-bis. Aggiornamento tecnico (2026-12-10)

L'analisi sul codice del Master chiarisce che il TTL scaduto **non è** quello
dei runtime asset. Sono due clock distinti:

| Clock | Costante | Dove | Effetto |
|---|---|---|---|
| Preparazione runtime asset | `DefaultRuntimeAssetsPrepareTTL = 45m` | `DataServer/internal/taskgraph/lifecycle.go` | fallisce i job con `runtime_assets_pending` mai finalizzati |
| Lease del task | `defaultTaskLeaseTTL = 30m` | `DataServer/internal/store/sqlite_task_lease_claim.go` | scrive `LEASE_EXPIRED` / `master-side lease TTL exceeded` in `sqlite_task_lease_expire.go` |

Il messaggio osservato (`master-side lease TTL exceeded`) è prodotto solo dal
secondo clock: `ExpireTaskLeaseAtomic` chiude l'attempt con
`error_code=LEASE_EXPIRED`. Quindi il job è arrivato a FINALIZE quando il task
era già `LEASED`/`RUNNING` da oltre 30 minuti, oppure il worker che lo teneva
non ha rinnovato la lease gRPC (`TaskLeaseRenewal`) in tempo.

Il fix del TTL a 45 minuti è già in `origin/main` del Master (commit
`bfa794c5`, `fix(taskgraph): allow long worker preparation graphs`), ma vale
solo per i runtime asset: **non estende la lease del task**. Il live Master non
esegue su questo host e non è stato interrogato; non è quindi possibile
distinguere ancora tra:

1. task lease scaduta mentre il worker era vivo ma non rinnovava;
2. task lease scaduta perché il task era stato reclamato e lasciato in attesa
   degli asset runtime;
3. orologio/DB del Master con `lease_expires_at` già scaduto al momento del
   claim.

Sul producer non esiste alcun `Touch`/`Renew` remoto: `remotejob.Client`
espone solo `PrepareJob`, `Finalize`, `Poll`, `Attach`, `Cancel`. Un `Cancel`
automatico su `StaleJobError` non è sicuro: potrebbe correre contro un worker
Master ancora attivo. Il ticket 13 contiene la procedura completa per il
renew e per la diagnosi dei tre casi.

## 5. Impatto sul deploy

Il candidato `42fa109aabc1e3e685aa6dd7773f505c6653ea5f9926c63391d66a7edb41523d`
è costruito e verificato, ma il drain non è mai arrivato a zero: il job
fallisce, riparte e tiene la corsia longform occupata. **Non riavviare**
`pipelinegen.service` finché questo ticket non è chiuso o il job non è
terminale.

## 6. Rollback

Nessuna modifica al bitstream. Se il fix del lease peggiora la latenza, si può
disattivare l’heartbeat con un flag e mantenere il TTL alto lato Master; il
retry continua a funzionare, ma resta lento.
