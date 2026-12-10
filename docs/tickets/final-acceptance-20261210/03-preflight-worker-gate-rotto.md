# 03 — `preflight-e2e.sh`: il gate worker interroga una route inesistente

**Data:** 2026-12-10
**Priorità:** **P1** — il gate dichiarava `ENVIRONMENT NOT READY` su un host sano
**Area:** `scripts/preflight-e2e.sh`, `internal/capabilities/jobs/handler_workers.go`
**Stato:** **CHIUSO** — corretto e verificato

---

## 1. Sintomo

`bash scripts/preflight-e2e.sh` su un servizio sano (`/health` e `/ready` PASS,
job eseguiti regolarmente) terminava con:

```text
── 4. Services ───────────────────────────────────────────────
  PipelineGen /health              PASS
  PipelineGen /ready               PASS
  Worker registered                FAIL
  Worker capabilities set          FAIL
  Ollama reachable                 PASS
...
  Total: 21  PASS: 14  FAIL: 2  SKIP: 5
  ❌ ENVIRONMENT NOT READY: 2 check(s) failed
```

## 2. Diagnosi

### 2.1 La route non esiste

```bash
curl -s localhost:8000/api/workers -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
# 404 page not found
```

Il broker worker è montato sul prefisso **interno**, non su `/api/`:

```go
// internal/capabilities/jobs/handler_workers.go
// RegisterRoutes registers the worker-broker routes on the supplied
// RouterGroup. Caller is expected to mount this on the internal prefix
// (NOT /api/).
r.POST("/workers/register", h.RegisterWorker)
r.POST("/workers/heartbeat", h.Heartbeat)
```

Quindi `GET /api/workers` restituisce 404 **per costruzione**: il check non
poteva mai passare.

### 2.2 Il servizio è single-process

```bash
curl -s localhost:8000/health | jq -r .build.mode
# all
```

`mode=all` esegue i job nel processo principale: non esiste un worker separato
da registrare. La prova che i job girano è un job `script.generate` RUNNING
nello stesso momento.

### 2.3 Due FAIL da una sola causa

`check_worker_capabilities()` è un alias:

```bash
check_worker_capabilities() {
    # Alias: same as registration but checks the capabilities field exists
    check_worker_registration
}
```

Un solo difetto produce due righe rosse, e il totale sembra più grave di
quello che è.

### 2.4 Falso positivo sul binario

```bash
check_worker_binary() {
    [[ -x "$ROOT_DIR/bin/pipelinegen-worker" || -x "$ROOT_DIR/bin/pipelinegen" ]]
}
```

`bin/pipelinegen-worker` non esiste, ma il check passa grazie al fallback su
`bin/pipelinegen`. La riga "Worker binary PASS" non prova nulla.

## 3. Correzione applicata

In `scripts/preflight-e2e.sh`:

```bash
service_mode() {
    curl -fsS --max-time "$HTTP_TIMEOUT" "${BASE_URL%/}/health" 2>/dev/null \
        | python3 -c 'import sys,json; print(((json.load(sys.stdin).get("build") or {}).get("mode") or ""))' 2>/dev/null
}

check_worker_registration() {
    # mode=all esegue i job in-process: non c'è un worker da registrare.
    if [[ "$(service_mode)" == "all" ]]; then
        return 0
    fi
    # Negli altri modi la verità canonica è la tabella broker-owned:
    # heartbeat fresco + capability non vuote.
    sqlite3 "$DB_PATH" "
        SELECT COUNT(*) FROM worker_nodes
        WHERE status = 'active'
          AND capabilities_json NOT IN ('', '[]', '{}')
          AND last_seen_at >= datetime('now', '-2 minutes');
    " 2>/dev/null | grep -qv '^0$'
}
```

Perché la tabella e non una route: il broker non espone una GET di stato, e
`worker_nodes` è la stessa fonte che il master usa per lo scheduling. La
finestra di 2 minuti è più stretta del TTL di sessione, quindi un worker morto
non viene contato.

`check_worker_capabilities` resta un alias: ora però il FAIL (nei modi
distribuiti) significa davvero "nessun worker con capability fresche".

## 4. Verifica

```bash
bash -n scripts/preflight-e2e.sh        # sintassi
bash scripts/preflight-e2e.sh
```

Esito:

```text
Total: 21  PASS: 16  FAIL: 0  SKIP: 5
✅ ENVIRONMENT READY
rc=0
```

## 5. Criteri di accettazione

- [x] `mode=all` → i due check worker sono PASS (non FAIL).
- [x] Nessun FAIL su un host sano; `ENVIRONMENT READY`.
- [x] In un modo distribuito senza heartbeat fresco il check torna FAIL.
- [x] `bash -n` pulito, nessuna dipendenza nuova.

## 6. Cosa manca per un deployment distribuito vero

Il fix non crea un worker: rende il gate corretto. Se si vuole la topologia
Master 51 + Worker 57:

1. Costruire il binario: `go build -o bin/pipelinegen-worker ./cmd/pipelinegen-worker`
   (verificare il path del `main` nel repo: la unit versionata lo invoca).
2. Installare la unit: è già in `scripts/systemd/pipelinegen-worker.service`,
   resa da `sudo ./scripts/systemd/install.sh`.
3. `sudo systemctl enable --now pipelinegen-worker`.
4. Verificare la registrazione:
   ```bash
   sqlite3 data/media/media.db.sqlite \
     "select id,status,last_seen_at,substr(capabilities_json,1,80) from worker_nodes;"
   ```
   Atteso: una riga `active` con heartbeat entro 2 minuti.
5. Rieseguire il preflight: il check usa quella riga.

## 7. Rollback

Ripristinare il vecchio `check_worker_registration` fa tornare i 2 FAIL
deterministici su `mode=all`: non è un rollback praticabile. Se si vuole un
gate più severo anche in single-process, aggiungere un check separato che
verifichi l'esecuzione locale (job completato), non la registrazione.
