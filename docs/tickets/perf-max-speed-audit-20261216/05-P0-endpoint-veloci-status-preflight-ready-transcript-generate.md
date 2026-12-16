# 05 — [P0] Massima velocità su TUTTI gli endpoint HTTP: `/status` + long-poll, `/script/preflight` (7,2s), `/script/generate` (3,1s), `/ready` (3,1s), `/clips/transcript` (2,9s)

**Data:** 2026-12-16
**Stato:** DEPLOYATO (2026-12-16): nuovo `pipelinegen` (commit `164648f30`, `/ready` ok `dirty=false`) include `GET /api/jobs/:id/status` long-poll, notifiche SQLite, `checkPreflightAssets` parallelo e cache `/ready` TTL 15s. Verifica live: rotta `/api/jobs/nonexistent/status` risponde 404 JSON autenticata (401 senza token), `/ready` risponde 200 `status=ready`. Migrati `scripts/submit-and-poll.sh`, `scripts/tclip.py`, `ops/tools/clips_wait.py`. Non fatto: singleflight/cache su `/api/clips/transcript`, `/api/clips/info`, `/api/assets/:id/assets`. **Aggiornamento 19:20Z:** `/ready` misura ancora 3,30–4,42 s su 6 chiamate (19:03–19:14Z) perché `readyCacheTTL` = 15 s (`internal/platform/httpserver/transport/health.go:40`) scade tra un poll e l'altro: portare il TTL a 60–120 s o servire stale-while-revalidate. Lo stato del job e il long-poll non sono stati ancora provati su un `script.generate` post-deploy.
**Priorità:** P0 — **>2,5 ore di tempo richiesta HTTP sprecate oggi** + forte contention SQLite che rallenta anche `/cancel` fino a 5,5 s
**Area:** `refactored/internal/capabilities/jobs/` (`impl.go`, `handler_get_full.go`), `refactored/internal/capabilities/script/` (`handler_preflight.go`, `handler_generate_handler.go`, `final_job_capability_probe.go`), `refactored/internal/capabilities/system/health/ready.go`, `refactored/internal/capabilities/assets/youtube/`, `refactored/scripts/submit-and-poll.sh`, `refactored/scripts/tclip.py`, `ops/tools/clips_wait.py`, `ops/tools/clips_verify.py`
**Verdetto rispetto a `perf-waste-20261216/07`:** Ticket 07 ha **100% ragione su `GET /api/jobs/:id/full`** (`22.661` req, `avg=344,5 ms`, `sum=7.806 s = 2,17 h`), **MA ha completamente ignorato altri 6 endpoint lentissimi** misurati nei log reali di oggi (`preflight` 7,2s, `generate` 3,1s, `/ready` 3,1s, `transcript` 2,9s, `assets` 682ms, `clips/info` 9,6s) e non ha notato che la tabella `api_requests` in `api_requests.db.sqlite` è completamente vuota (0 righe).

---

## 1. Fotografia completa di TUTTI gli endpoint oggi (2026-12-16, log live `pipelinegen`)

| Metodo | Route | Richieste | Totale (s) | Avg (ms) | p50 (ms) | p95 (ms) | Max (ms) | Causa radice verificata |
|---|---|---:|---:|---:|---:|---:|---:|---|
| `GET` | `/api/jobs/:id/full` | **22.661** | **7.806,1** | **344,5** | 118,3 | **1.366,2** | **19.591,2** | Carica job+Payload+Result, **tutti** gli eventi (fino a 2.426!), `report_json` (unmarshal completo), `job_stage_status`, `script_run` snapshot + lock SQLite da Ticket 06 |
| `GET` | `/api/clips/transcript` | 174 | **510,6** | **2.934,7** | 19,6 | **10.173,1** | **12.864,6** | Sui miss esegue fetch esterno/yt-dlp sincrono nella richiesta HTTP senza coalescing |
| `POST` | `/api/script/preflight` | 60 | **432,8** | **7.214,0** | 6.328,3 | **11.735,6** | **16.763,4** | 20 check eseguiti **100% in serie** (`handler_preflight.go:518-554`): 83 asset probe + Drive folder API + stock + HTTP remoto `veloxmanager.duckdns.org` |
| `GET` | `/api/assets/:id/assets` | 199 | **135,7** | **681,9** | 649,1 | **978,6** | **1.606,4** | Query pesante / N+1 o scansione senza proiezione/indice |
| `POST` | `/api/script/generate` | 34 | **105,4** | **3.100,6** | 2.237,0 | **7.239,6** | **10.901,3** | Riesegue `stockSubmissionErrors` + `h.preflight.Validate` sincroni dopo che il client ha appena chiamato `/preflight` |
| `GET` | `/ready` | 24 | **74,9** | **3.119,7** | 3.067,5 | **4.041,4** | **4.198,1** | `ReadyChecker.runReadyChecks` (`ready.go:133-172`) esegue 17 probe live ogni volta (inclusi Drive canary + Drive root + yt-dlp + TTS + Ollama) senza cache TTL breve |
| `POST` | `/api/media/search` | 421 | 58,9 | 140,0 | 70,2 | 436,7 | 2.437,2 | Accettabile, ma p95 437 ms migliorabile con connection/embedding caching |
| `GET` | `/api/clips/info` | 5 | 48,0 | **9.603,3** | 9.766,5 | **12.177,5** | **12.177,5** | Invoca `yt-dlp --dump-json` sincrono senza cache URL |
| `POST` | `/api/jobs/:id/cancel` | 16 | 5,6 | 348,6 | 2,8 | **5.504,8** | **5.504,8** | Contention di scrittura SQLite (causata dai 17.500 claim/deferral e `JOB_CLAIMED` da 36 KB del Ticket 06) |
| `GET` | `/api/jobs/:id` | 1 | 0,0 | 4,0 | 4,0 | 4,0 | 4,0 | Esiste già ma chiama comunque `service.ListEvents` (`impl.go:219`) + carica `Payload`/`Result` completi |

---

## 2. Piano di risoluzione completo (per filo e per segno)

### Intervento A — `GET /api/jobs/:id/status` (p95 < 10 ms) + long-poll notificato + migrazione script
1. **Nuovo metodo di sola proiezione nel repository SQLite** (`refactored/internal/platform/sqlite/jobs/`):
   - Aggiungere `GetStatus(ctx context.Context, id string) (*job.JobStatusView, error)` che esegue **una singola `SELECT` leggera senza `payload` e senza `result`**:
     ```sql
     SELECT id, type, status, progress, error, retry_count, max_retries,
            deferred_until, revision, updated_at, started_at, completed_at
     FROM jobs WHERE id = ?
     ```
   - **Zero** `JOIN`, **zero** `job_events`, **zero** `job_steps`, **zero** `run_observability.report_json`, **zero** `json.Unmarshal`.
   - Aggiungere `current_step` (se presente come colonna o ultima riga con indice `(job_id, created_at DESC) LIMIT 1` solo se necessario; meglio mantenerlo denormalizzato su `jobs` o ometterlo in `/status` se non serve al poller).
2. **Nuovo handler `GET /api/jobs/:id/status`** in `refactored/internal/capabilities/jobs/handler_status.go` (montato su `r.GET("/:id/status", h.GetStatus)` in `impl.go:70` e su M2M in `m2m_module.go`):
   - Risposta JSON minima (< 500 byte):
     ```json
     {"id":"...","type":"...","status":"RUNNING","progress":42,"error":"","retry_count":0,"deferred_until":null,"revision":17,"updated_at":"..."}
     ```
   - Header: `Cache-Control: no-store`, `ETag: "rev-<revision>"`.
   - Supporto **long-poll**: `GET /api/jobs/:id/status?wait=25s&since_revision=<N>`:
     - Se `wait` è presente (clamp `1s..30s`) e lo stato non è terminale (`QUEUED`, `RUNNING`, `RETRY_WAIT`) e `view.Revision <= since_revision`:
       - Iscriversi a un leggero `JobChangeHub` in-memory (mappa `jobID → []chan struct{}` notificata da `Complete`, `Fail`, `Cancel`, `Retry`, `Defer`, `UpdateProgress`, `UpdateStage` nello store — **zero** polling DB durante l'attesa!).
       - Attendere `select { case <-notifyCh: case <-timer.C: case <-ctx.Done(): }`.
       - Rileggere `GetStatus` e rispondere `200` (o `304 Not Modified` se la revision non è cambiata al timeout).
3. **Aggiornare `status_url` e tutti i client poller:**
   - `internal/capabilities/script/response.go:16` e `handler_generate_response.go:149,176`: restituire `status_url: /api/jobs/<id>/status` (e aggiungere `full_url: /api/jobs/<id>/full` per diagnostica).
   - Aggiornare `refactored/scripts/submit-and-poll.sh:451`, `refactored/scripts/tclip.py:315,395`, `ops/tools/clips_wait.py:51`, `ops/tools/clips_verify.py:72` in modo che:
     - durante il ciclo di attesa usino **`GET /api/jobs/$job_id/status?wait=25s&since_revision=$rev`** (riducendo le chiamate da 22.661/giorno a ~300–500/giorno, ciascuna da 345 ms a <10 ms!);
     - chiamino `GET /api/jobs/$job_id/full` **una sola volta alla fine** quando `status` diventa terminale (`SUCCEEDED` / `FAILED` / `CANCELLED`) per stampare il timing report!
4. **Ottimizzare anche `GET /api/jobs/:id/full` (per dashboard/debug):**
   - Limitare `ListEvents` a `?events_limit=200` (default 200 eventi più recenti invece di caricare 2.426+ `job_deferred`!).
   - Evitare di rieseguire `json.Unmarshal` dell'intero `RunReport` se si leggono solo i campi sommari (o salvare un `timing_summary_json` compatto in `run_observability`).

### Intervento B — `POST /api/script/preflight` da **7,21 s → < 500 ms** e `POST /api/script/generate` da **3,10 s → < 300 ms**
1. **Parallelizzare i check indipendenti in `handler_preflight.go:518-554`** (`buildPreflightReport`):
   - I check di rete/DB oggi girano **in serie uno dopo l'altro**:
     - `collectPreflightClipSemantics`
     - `collectPreflightBackground`
     - `collectPreflightAssets` (83 clip!)
     - `collectPreflightStock`
     - `collectPreflightPublishing`
     - `collectPreflightDriveFolders` (chiamate Google Drive API!)
     - `collectFinalJobCapabilities` (chiamata HTTP a `veloxmanager.duckdns.org`!)
     - `collectScriptOverlap`
   - Eseguirli in parallelo con `errgroup` / `sync.WaitGroup` scrivendo in slot locali e facendo merge ordinato alla fine (mantiene il determinismo al 100% dell'ordine di `report.Errors` e `report.Warnings`!).
2. **Batch SQL per `collectPreflightAssets` (eliminare N+1 sulle 83 clip!):**
   - Verificare `collectPreflightAssets` (`handler_preflight.go:802`): se fa `for _, req := range reqs { reader.Get(req.ClipID) }` (83 query/probe in serie!), sostituire con una singola `WHERE asset_id IN (...)` su PostgreSQL/SQLite + worker pool (concurrency 8) per eventuali `os.Stat` locali.
3. **Cache TTL breve su chiamate esterne lente in preflight:**
   - `collectFinalJobCapabilities` (`veloxmanager.duckdns.org/api/v1/jobs/capabilities`): cache in-memory con **TTL 60 s** + `singleflight` + stale-while-revalidate (vedi anche Ticket 08 per il fix del timeout!). Risparmia 1–5 s a ogni chiamata!
   - `collectPreflightDriveFolders`: cache in-memory `(folder_id, destination) → verified` con **TTL 60 s** + `singleflight` (Google Drive folder existence/permissions non cambiano ogni 4 secondi!).
   - `collectPreflightStock`: batch query invece di lookup 1-per-folder.
4. **Eliminare il doppio lavoro `/preflight` → `/generate`:**
   - Quando `POST /api/script/preflight` risponde `200 OK`, può emettere un `preflight_receipt` firmato HMAC (`sha256(normalized_payload) + expiry=60s`). Se `POST /api/script/generate` riceve quel receipt valido e l'hash payload combacia, evita di rifare le probe Drive/HTTP remote appena completate 1 secondo prima (mantenendo comunque la validazione schema e i check locali istantanei).
   - Anche senza receipt, grazie alla cache TTL 60 s su Drive/capabilities + batch SQL, `/generate` scende da **3.101 ms** a **< 250 ms**!

### Intervento C — `GET /ready` da **3,12 s → < 10 ms**
1. In `refactored/internal/capabilities/system/health/ready.go`:
   - I probe locali istantanei (`db` ping, `storage`, `wire`, `temp`, `gpu_admission`) restano live (< 2 ms).
   - I probe esterni/pesanti (`drive_canary`, `drive_root`, `drive_folder`, `tts`, `ollama`, `ytdlp`) vanno dietro un **`singleflight` + cache TTL di 15 s** (con refresh in background o on-demand scaduto il TTL, più `?fresh=true` per forzare la misura live durante un deploy/canarino!).
   - Risultato: `GET /ready` scende da **3.120 ms** a **< 10 ms** (300× più veloce!) senza perdere affidabilità sui canarini (che usano `?fresh=true` o aspettano al massimo 15 s).

### Intervento D — `GET /api/clips/transcript` (2,93 s), `GET /api/clips/info` (9,60 s) e `GET /api/assets/:id/assets` (682 ms)
1. **`GET /api/clips/transcript` e `GET /api/clips/info`:**
   - Avvolgere il fetch esterno per `video_id` in `golang.org/x/sync/singleflight` (evita N chiamate concorrenti a `yt-dlp` sullo stesso video).
   - Aggiungere cache su disco/DB con TTL (es. 24 h per metadata `/info`, permanente per transcript indicizzati) + `If-None-Match` / `ETag`.
2. **`GET /api/assets/:id/assets` (avg 682 ms, 199 chiamate):**
   - Eseguire `EXPLAIN ANALYZE` sulla query sottostante in PostgreSQL/SQLite; verificare indici mancanti su `(project_id, created_at)` / `(asset_id)` e rimuovere eventuali colonne JSON giganti non necessarie nella lista (`SELECT` mirata + paginazione default `limit=100`).
3. **Pulire `api_requests` (tabella vuota da 0 righe):**
   - Verificare in `refactored/internal/platform/httpserver/middleware/` perché `api_requests` ha 0 righe: se il middleware DB è stato sostituito dai log JSON + Prometheus, documentarlo e rimuovere la tabella morta/retention associata (oppure attivare metriche Prometheus per route `http_request_duration_seconds{route=...}` così le p50/p95 sono sempre leggibili senza greppare 112 MB di journald!).

---

## 3. Criteri di accettazione e verifica

- [ ] `GET /api/jobs/:id/status` implementato, test unitario con stub che fallisce se viene chiamata qualunque query oltre `GetStatus`, p95 **< 15 ms**.
- [ ] Long-poll `?wait=25s&since_revision=N` testato: si sblocca in <50 ms al cambio stato, libera goroutine su client cancel.
- [ ] `submit-and-poll.sh`, `tclip.py`, `clips_wait.py`, `clips_verify.py` migrati a `/status` + una sola `/full` finale.
- [ ] `POST /api/script/preflight` su payload Malanga (84 segmenti): scende da **6–16 s** a **< 800 ms**.
- [ ] `POST /api/script/generate`: scende da **3,1 s** a **< 400 ms**.
- [ ] `GET /ready`: scende da **3,1 s** a **< 20 ms** (e `?fresh=true` esegue i probe live).
- [ ] `GET /api/assets/:id/assets`: scende da **682 ms** a **< 100 ms**.

---

## 4. Rischi e rollback

- **Long-poll goroutine/connessioni:** tetto rigido `wait <= 30s`, rispetto rigoroso di `c.Request.Context().Done()`, HTTP `WriteTimeout` server coerente (> 35 s) o esclusione per la route long-poll.
- **Cache TTL su preflight/ready:** TTL brevi (15 s su `/ready`, 60 s su Drive/capabilities) + `?fresh=true` bypass per canarini.
- **Rollback:** `/api/jobs/:id/full` rimane intatto e retrocompatibile; gli script tornano a `/full` con un solo flag/revert; le cache TTL si spengono con `TTL=0`.
