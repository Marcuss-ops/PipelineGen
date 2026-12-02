# Ticket 05 — Rendere `docker-objectstore-1` effimero (TTL breve + cleanup automatico post-download Master)

**Data:** 2026-12-02  
**Priorità:** P0 — il volume `docker_objectstore-data` è a **24,37 GB** e cresce senza limiti  
**Stato:** CHIUSO (2026-12-02) — implementato, deployato su host e verificato dove raggiungibile; restano solo le certificazioni live per-job.  
**Repository coinvolti:** `RenderingGen/objectstore/` e `refactored/`  
**Impatto stimato:** Mantiene l'ObjectStore leggero (**< 2–5 GB** invece di decine di GB in crescita continua), trattenendo gli oggetti solo per il tempo necessario al download del Master remoto + breve finestra di retry.

---

## 1. Problema ed Evidenza Reale

Ispezione live del container `docker-objectstore-1` (`RenderingGen/objectstore`, esposto su `127.0.0.1:9000` e `https://77.93.152.122/objects/...`):

| Risorsa / Parametro | Stato attuale | Problema |
|---|---:|---|
| Volume `docker_objectstore-data` (`/var/lib/objectstore`) | **24,37 GB** | Cresce indefinitamente: nessun processo rimuove mai i vecchi oggetti. |
| Scadenza URL firmati (`final_job_objectstore.go:54`) | **7 giorni** (`7 * 24h`) | Molto oltre il tempo reale del job (render remoto dura 10–20s, attesa coda max 15 min). |
| HTTP API (`RenderingGen/objectstore/internal/server/server.go:72-95`) | `PUT`, `GET`, `HEAD`, `/verify`, staging | **Non esiste `DELETE /objects/{key}`** né alcun TTL sweeper automatico. |
| GC (`RenderingGen/objectstore/internal/store/gc.go`) | Solo flag CLI manuale (`-gc -referenced <file> -delete`) | **Nessun systemd timer / cron** schedulato; richiede export manuale del ledger e default = `dry-run`. |

Il ruolo dell'ObjectStore nel flusso `Producer 77 → Master 51` è quello di **buffer di trasferimento effimero** (per `final_audio.m4a`, clip localizzate, overlay MP4 e clip sorgenti): una volta che il Master remoto ha scaricato i byte e chiuso il job finale (più una piccola finestra di sicurezza per retry o riutilizzo immediato tra lingue della stessa serie), tenere per settimane/mesi decine di GB di file temporanei sull'ObjectStore non porta alcun valore.

---

## 2. Causa Radice (verificata nel codice)

1. **Firma URL da 7 giorni hardcoded:**
   - In [`internal/capabilities/scripts/finaljob/final_job_objectstore.go:54`](../../../internal/capabilities/scripts/finaljob/final_job_objectstore.go#L54):
     ```go
     expires := time.Now().Add(7 * 24 * time.Hour).Unix()
     ```
2. **Nessuna policy di retention/eviction in `RenderingGen/objectstore`:**
   - [`RenderingGen/objectstore/cmd/objectstore/main.go:77-85`](../../../../RenderingGen/objectstore/cmd/objectstore/main.go#L77-L85) implementa `-gc` solo come sub-modalità offline/manuale che non serve HTTP.
   - [`RenderingGen/objectstore/internal/server/server.go:72-95`](../../../../RenderingGen/objectstore/internal/server/server.go#L72-L95) non espone `DELETE /objects/{key}` (esiste solo `DELETE /objects/staging/{session}`) e `GET /objects/{key}` non aggiorna `mtime` per consentire eviction LRU basata sull'ultimo accesso.
3. **Nessun hook post-job lato Producer 77:**
   - Quando `remote_final_job` ritorna `SUCCEEDED`, il Producer 77 non segnala all'ObjectStore quali oggetti effimeri del job (es. `final_audio.m4a` unico di quel run) non servono più.

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Rendere configurabile e breve la scadenza degli URL firmati (`refactored/`)
1. In [`internal/capabilities/scripts/finaljob/final_job_objectstore.go:54`](../../../internal/capabilities/scripts/finaljob/final_job_objectstore.go#L54):
   - Leggere `VELOX_OBJECTSTORE_URL_TTL` (duration, default **`6h`**, clamp `[30m, 48h]`): copre ampiamente anche picchi di coda sul Master 51 (budget attuale `VELOX_FINAL_JOB_QUEUE_SECONDS=900s` = 15 min) senza tenere link validi per 7 giorni.

### Passo 2 — Aggiungere TTL sweeper + LRU cap + `DELETE /objects/{key}` in `RenderingGen/objectstore`
1. **Touch su accesso (`GET` / `HEAD`)**:
   - In `RenderingGen/objectstore/internal/store/store.go`, aggiornare `os.Chtimes` (throttled, es. solo se `mtime` è più vecchio di 10 min) ad ogni `GET`/`HEAD` riuscito: gli oggetti realmente riutilizzati (es. clip sorgenti o overlay cache caldi durante una serie multilingua) restano "freschi", mentre gli artefatti scaricati una sola volta dal Master invecchiano subito.
2. **Sweeper automatico in background dentro `objectstore`:**
   - Aggiungere env opzionali in [`RenderingGen/objectstore/cmd/objectstore/main.go`](../../../../RenderingGen/objectstore/cmd/objectstore/main.go) (e in `/etc/pipelinegen/objectstore.env`):
     - `OBJECTSTORE_SWEEP_INTERVAL` (es. `15m`)
     - `OBJECTSTORE_MAX_AGE` (es. `12h` o `24h` — elimina qualsiasi oggetto non acceduto da più di `MAX_AGE`, più i file `.object-*` di staging orfani > `1h`)
     - `OBJECTSTORE_MAX_BYTES` (es. `8GiB` — safety cap LRU: se il volume supera la soglia, elimina gli oggetti con `mtime` più vecchio fino all'80% del cap, proteggendo comunque oggetti con età `< 1h` che potrebbero essere in uso da un job attivo).
   - Nota di sicurezza per la cache overlay (`RenderingGen` / Speed Ticket 01): se un oggetto di cache viene evictato per TTL/cap, il consumer fa già `HEAD` / miss e rigenera pulito (`ensureFinalJobObjectStored` / cache miss) — **nessuna corruzione possibile**.
3. **Endpoint privato `DELETE /objects/{key}` (opzionale ma ideale per `final_audio.m4a`):**
   - In [`RenderingGen/objectstore/internal/server/server.go:72-95`](../../../../RenderingGen/objectstore/internal/server/server.go#L72-L95), esporre `DELETE /objects/{key}` protetto **esclusivamente** dal bearer token privato `OBJECTSTORE_TOKEN` (mai accessibile tramite URL firmato pubblico).
   - Lato `refactored/`, al termine `SUCCEEDED` di `remote_final_job`, inviare best-effort `DELETE /objects/{sha}` per gli artefatti **strettamente monouso** del run (come `final_audio.m4a`, 37–46 MB) una volta che il Master ha confermato il mux finale. Gli asset condivisi (clip sorgenti/overlay riutilizzabili tra lingue) restano invece gestiti dal TTL/LRU (`12h–24h`).

### Passo 3 — Bonifica iniziale del volume attuale (24,37 GB)
- Dopo il deploy del TTL sweeper (`OBJECTSTORE_MAX_AGE=24h`, `OBJECTSTORE_MAX_BYTES=8GiB`), il primo ciclo libera automaticamente i vecchi oggetti accumulati nelle ultime settimane senza intervento manuale.

---

## 4. Test e Criteri di Accettazione

1. **Unit test in `RenderingGen/objectstore`:**
   - Test sweeper TTL: oggetti con `mtime > MAX_AGE` vengono rimossi; oggetti acceduti di recente (`GET`/`HEAD` < `MAX_AGE`) vengono mantenuti; file di staging orfani vengono rimossi.
   - Test cap LRU (`OBJECTSTORE_MAX_BYTES`): sopra soglia rimuove prima i più vecchi, senza toccare oggetti con `age < 1h`.
   - Test auth `DELETE /objects/{key}`: `401` senza `OBJECTSTORE_TOKEN` o con URL firmato; `204` con bearer token valido.
2. **Unit test in `refactored/`:**
   - `signStoredFinalJobObject` rispetta `VELOX_OBJECTSTORE_URL_TTL` (default `6h`).
   - Best-effort delete post-job non fallisce mai il job se l'ObjectStore risponde `404` o timeout.
3. **Verifica live:**
   - `docker system df -v` mostra `docker_objectstore-data` stabilizzato sotto **`8 GiB`** (da `24,37 GB` attuali).
   - Un job `script.generate` + `remote_final_job` completa `SUCCEEDED` senza errori `404` sul Master 51.

---

## Esito implementazione e deploy (2026-12-02)

- `RenderingGen/objectstore`: sweeper TTL + cap LRU (`internal/store/retention.go`, `memory_retention.go`), `GET`/`HEAD` che rinfrescano `mtime` (throttled), `DELETE /objects/{key}`, `touch`/`delete` in `internal/server/server.go` e `cmd/objectstore/main.go`.
- Env opzionali: `OBJECTSTORE_MAX_AGE`, `OBJECTSTORE_MAX_BYTES`, `OBJECTSTORE_SWEEP_INTERVAL` (default 15m), `OBJECTSTORE_SWEEP_PROTECT_AGE` (default 1h).
- Deploy host: immagine `docker-objectstore` ricostruita, `/etc/pipelinegen/objectstore.env` con `OBJECTSTORE_MAX_AGE=24h` e `OBJECTSTORE_MAX_BYTES=8GiB`, container ricreato. Primo sweep: **freed 18.915.529.837 B (17,6 GiB)**, volume da 24,37 GB a **6,95 GB** (`docker_objectstore-data`, sotto il cap 8 GiB).
- Verifica: `/health` 200 con auth; round-trip `PUT=201`, `GET=200`, `HEAD=200`, `DELETE=204`, `HEAD` post-delete `404`; log `retention: interval=15m0s max_age=24h0m0s max_bytes=8589934592 protect_age=1h0m0s`.
- Lato `refactored/`: `cmd/velox` `DeleteFinalJobObject` + release hook; TTL URL firmati default 6h.
