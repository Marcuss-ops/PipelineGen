# 03 — Il DB media non è raggiungibile dalla shell dell'agente

**Data:** 2026-12-11
**Priorità:** P0 per la chiusura di T03/T01
**Area:** `cmd/admin reconcile-drive-identities`, PostgreSQL `pipelinegen_media`
**Stato:** `BLOCCATO`

## 1. Sintomo

```text
$ go run ./cmd/admin reconcile-drive-identities -report /tmp/report.json
...
{"msg":"POSTGRES-MEDIA-CUTOVER: media PostgreSQL unavailable ..."}
Error: media PostgreSQL SSOT is required (root.MediaPostgres is nil)
```

Il comando parte, carica l'env canonico e la configurazione, ma non riesce a
costruire il repository media. Non è un errore di query: è assenza di
connessione.

## 2. Evidenza

- `ps` mostra `postgres: pipelinegen pipelinegen_media 172.18.0.1` — il DB è
  raggiunto dal **container** del Producer, non dall'host shell.
- `PIPELINEGEN_MEDIA_POSTGRES_ENABLED/DSN` sono nel file
  `/etc/pipelinegen/pipelinegen.env` (letto da `runtimeenv.Load`).
- Nel container il DSN usa un host di rete Docker; fuori dal container quel nome
  non risolve.
- Stessa classe del ticket `perf-audit-20261210/34` (SSH): il dato esiste, ma il
  contesto di esecuzione non lo raggiunge.

## 3. Conseguenze

Senza DB media non si possono chiudere:

- i 4 locator ambigui residui (T03);
- il backfill `video_probe` dei 6.965 asset (T01);
- la verifica che la cache del Master sia keyed su SHA;
- la prova che `handoff_resolve_ms < 5 s` su un job reale.

## 4. Procedura completa

### Opzione A (preferita) — eseguire dentro il container

```bash
docker ps --format '{{.Names}}' | grep -i pipelinegen
docker exec -it <container> sh -lc '
  cd /app   # WorkingDirectory del servizio
  ./bin/admin reconcile-drive-identities -report /tmp/reconcile.json
'
docker cp <container>:/tmp/reconcile.json ./reconcile.json
```

Se il binario non è nel container, copiarlo dall'host con `docker cp` e usare la
stessa env del servizio.

### Opzione B — tunnel verso il DB

```bash
# sulla macchina che vede il DB (host Docker)
ssh -L 15432:127.0.0.1:5432 <host>
# sull'host dell'agente
PIPELINEGEN_MEDIA_POSTGRES_DSN='postgres://...@127.0.0.1:15432/pipelinegen_media' \
  go run ./cmd/admin reconcile-drive-identities
```

Non scrivere il DSN nel ticket né nei log.

### Passo 2 — Audit

```bash
go run ./cmd/admin reconcile-drive-identities -report /tmp/reconcile.json
python3 - <<'PY'
import json
d=json.load(open('/tmp/reconcile.json'))
print(len(d.get('results') or []), d.get('applied'))
PY
```

Atteso: 0 locator ambigui. Se restano i 4 noti:

- 3 file Drive in 404: verificare se esistono ancora; se no, marcare
  `lifecycle_state='DELETED'` solo dopo aver verificato che nessun artifact li
  referenzia;
- `d58696…`: non è un Drive ID; correggere la riga con `index-drive-clip` dal
  file reale, non inventare un ID.

### Passo 3 — Backfill selettivo

Solo dopo l'audit, in blocchi da 200, fuori dalle finestre di render:

```bash
go run ./cmd/admin ingest-stock-folder --folder-id <folder> --dry-run
```

## 5. Criteri di accettazione

- [ ] Il report è stato prodotto dal contesto che vede il DB.
- [ ] 0 locator ambigui (o 4 quarantinati con prova).
- [ ] Il conteggio `video_probe` cresce del numero atteso.
- [ ] `check-asset-identity.sh --all` esce 0.
- [ ] La prova è incollata qui.

## 6. Rollback

Ogni `--apply` del reconciler è transazionale per locator; il report JSON è la
prova per ripristinare. Non eseguire UPDATE manuali di SHA/size.
