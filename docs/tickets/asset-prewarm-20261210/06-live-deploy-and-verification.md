# 06 — Deploy e verifica live

**Stato (2026-12-11):** il codice del prewarm è committato in `6738fb956`
(locale, non pushato). Lo split `PREPARE` è `on` di default nel codice, con
fallback seriale quando il Master non espone `overlay_projection_finalize`.
Restano il deploy e il canary; §7 descrive l'esito live del 2026-12-10.

## Ordine

1. **Master 51 / Worker 57**: devono girare su `origin/main` con il prewarm
   canonico. Questo lavoro non li modifica.
2. **Producer 77**: deploy del client/batcher e del worker pin.
3. **Canary** su un final job reale.
4. Solo dopo il canary: valutare l'attivazione dello split PREPARE.

## 1. Master 51

Verificare che la revisione deployata contenga `asset_prewarm.go` e che la
capability sia annunciata:

```bash
curl -fsS -H "Authorization: Bearer $VELOX_FINAL_JOB_M2M_SECRET" \
  https://<master>/api/v1/jobs/capabilities
# atteso, tra le altre:
#   asset.prewarm.v1
#   video_source_certification.v1
#   overlay_projection_finalize
```

Verificare che il worker 57 sia connesso e supporti `asset.prewarm.v1`:

```bash
journalctl -u velox-data-server -f | grep -E 'asset.prewarm.v1|AssetPrewarm'
```

Smoke diretto con un asset Drive noto (SHA e size reali):

```bash
curl -sS -o /tmp/prewarm.json -w '%{http_code}\n' \
  -H "Authorization: Bearer $VELOX_FINAL_JOB_M2M_SECRET" \
  -H 'Content-Type: application/json' \
  -d @- https://<master>/api/v1/assets/prewarm <<'JSON'
{
  "request_id": "smoke-prewarm-1",
  "worker_id": "host_57_129_132_133",
  "assets": [{
    "sha256": "<64-hex>",
    "drive_file_id": "<drive-id>",
    "size_bytes": 1887364,
    "kind": "video",
    "mime_type": "video/mp4",
    "certify_video": true
  }]
}
JSON
# atteso 202, mode=cache_only
cat /tmp/prewarm.json
```

Controllare che non sia nato un job:

```bash
sqlite3 <db> "select count(*) from jobs where id like '%prewarm%';"
# atteso 0
```

## 2. Worker 57

```bash
journalctl -u velox-worker -f | grep -E '\[PREWARM\]|speculative|promot'
# atteso:
#   [PREWARM] accepted request=... assets=N max_concurrent=...
#   [PREWARM] request=... asset=... verified and cached
#   [PREWARM] request=... asset=... verified, cached and source-certified
```

Verificare che non ci sia contesa col foreground:

- `download_ms` di un job reale non deve peggiorare durante il prewarm;
- il download manager deve mostrare coalescing/promozione per lo stesso SHA.

## 3. Producer 77

Il binario deve includere:

- `internal/platform/remotejob/client_prewarm.go`;
- `internal/app/modules/script/remote_final_job_prewarm.go`;
- `prewarm_batcher.go`;
- `overlay_prewarm_publisher.go`.

Configurazione minima:

```ini
[Service]
Environment="VELOX_FINAL_JOB_WORKER_ID=host_57_129_132_133"
Environment="VELOX_ASSET_PREWARM=on"
# opzionale: budget del pool stock (byte)
Environment="VELOX_ASSET_PREWARM_MAX_BYTES=2147483648"
# solo dopo il canary:
# Environment="VELOX_FINAL_JOB_SPLIT_PREPARE=on"
```

Verificare la configurazione effettiva, non solo il file:

```bash
systemctl show pipelinegen -p MainPID -p ActiveState -p SubState -p DropInPaths
systemctl show pipelinegen -p Environment | tr ' ' '\n' | grep -E 'PREWARM|WORKER_ID|SPLIT'
```

Restart controllato (fuori da produzioni attive):

```bash
systemctl restart pipelinegen
```

Log attesi all'avvio di un final job:

```bash
journalctl -u pipelinegen -f | grep -E 'asset prewarm'
# asset prewarm starting run_id=... worker=... assets=N
# asset prewarm accepted by Master run_id=... assets=N certifications=...
```

Se `VELOX_FINAL_JOB_WORKER_ID` è vuoto:

```text
asset prewarm skipped run_id=...: VELOX_FINAL_JOB_WORKER_ID is unset
```

Nessuna richiesta parte: è il comportamento previsto.

## 4. Canary end-to-end

Lanciare un final job con stock e intro/outro noti, poi misurare:

| Segnale | Dove | Atteso |
| --- | --- | --- |
| `asset prewarm starting` | log 77 | subito dopo `MEDIA_PREFLIGHT` |
| `asset prewarm accepted` | log 77 | pochi ms dopo l'invio |
| `[PREWARM] accepted` | log worker | prima di `generate()` |
| `[PREWARM] verified and cached` | log worker | durante LLM/TTS/overlay |
| `certifications_queued` | risposta 202 | > 0 per intro/stock obbligatori |
| `download_ms` | timing del job | inferiore alla baseline a cache fredda |
| `job_events` con `warm:` | DB | 0 (nessun job sintetico) |

Confrontare con la baseline `f94ffd7c` (7m50s, primo handoff a 6m31s). Non
considerare un successo un prewarm che scarica centinaia di MB di clip mai
usate: guardare anche i byte speculativi e il budget.

## 5. Split PREPARE

Solo dopo che il prewarm è stabile:

```ini
Environment="VELOX_FINAL_JOB_SPLIT_PREPARE=on"
```

Verificare:

- il Master annuncia `overlay_projection_finalize`;
- il job invia PREPARE dopo `final_audio`, non prima;
- nessun retry o job duplicato;
- il FINALIZE trova gli overlay già prewarmati.

Rollback: rimuovere la variabile o impostarla a `off`.

## 6. Rollback completo

| Componente | Azione |
| --- | --- |
| Producer | `VELOX_ASSET_PREWARM=off` + restart |
| Split | `VELOX_FINAL_JOB_SPLIT_PREPARE=off` + restart |
| Worker | nessuna azione: il prewarm è best-effort |
| Master | nessuna azione: nessun job creato |

Non ci sono migrazioni. I blob già materializzati sono asset
content-addressed validi e verranno riusati dal percorso normale.

## 7. Esito live 2026-12-10

### Producer 77

Il server è stato costruito da un worktree pulito sul branch locale
`deploy/prewarm-20261210-r2`, commit **`73329a0e0`**, e installato su
`bin/pipelinegen` con backup `bin/pipelinegen.bak-before-r2-20261210`. Un primo
deploy pulito (`cf26d5618`) era stato sostituito alle 20:41:20 da un deploy
esterno **dirty** (`16b1ea406aa7`, `/ready` 503); il rebuild `73329a0e0` riporta
il binario attribuibile e verde.

```text
/health  git_commit=73329a0e0  git_dirty=false
/ready   HTTP 200  status=ready  running_jobs=0
env      VELOX_FINAL_JOB_WORKER_ID=host_57_129_132_133
         VELOX_ASSET_PREWARM=on
         VELOX_ASSET_PREWARM_MAX_BYTES=2147483648
split    VELOX_FINAL_JOB_SPLIT_PREPARE=false
```

### Smoke prewarm diretto

Asset Drive `e7ca83ed7187290f944745b4c16afba6c36b8cc6bff1eba16025429e4cc0c90f`
(1.012.476 byte, `certify_video=true`) su
`POST /api/v1/assets/prewarm`:

```json
HTTP 202
{"certifications_queued":1,"mode":"cache_only","ok":true,
 "queued_assets":1,"request_id":"smoke-prewarm-20261210-1",
 "worker_id":"host_57_129_132_133"}
```

La risposta è cache-only: nessun job creato.

### Canary final job

Job `job_1796934857901103142_11a0685f`, correlation
`canary-prewarm-20261210-2`, inviato alle 20:34:18 UTC con
`certify_video` sulle 8 intro. Log Producer:

```text
20:34:19 asset prewarm stock pool folder=1hqb3MC… truncating 255 files to 200
20:34:19 asset prewarm starting run_id=run_de157160-… worker=host_57_129_132_133 assets=8
20:34:19 asset prewarm accepted by Master run_id=run_de157160-…
         request=run_de157160-…-prewarm-1 worker=host_57_129_132_133
         assets=8 certifications=8 refreshed=0 wall_ms=122
```

Nota: `GET /api/v1/jobs/capabilities` elenca solo
`video_source_certification.v1` e `overlay_projection_finalize`, **non**
`asset.prewarm.v1`; l'endpoint `/api/v1/assets/prewarm` risponde comunque 202 e
accoda le certificazioni. È un gap dell'elenco capability, non del contratto.

### Canary interrotto da un restart esterno

Il canary `job_1796934857901103142_11a0685f` è stato deferito dalla lane
longform (occupata dal retry esterno `…retry21`), poi è ripartito alle 20:52:45.
Alle 20:52:48–20:53:02 i contesti TTS/overlay sono stati cancellati
(`context canceled`) e il job è fallito a `COMPILING_AUDIO` con
`ENQUEUE_FAILED` sull'overlay `date-typewriter-range-type__2015…`; nello stesso
intervallo il servizio girava con il PID di un deploy esterno. Non è il
`CANCELLED` remoto di P0-1 e non è una prova contro il prewarm: il prewarm era
già stato accettato alle 20:34:19. Dopo il rebuild `73329a0e0` lo smoke diretto
ha risposto di nuovo **202** (`mode=cache_only`, `queued_assets=1`;
`certifications_queued=0` perché la stessa `request_id` era già stata accettata).

### Cosa resta da provare

- `[PREWARM] accepted/verified and cached` nei log del Worker 57: richiede
  l'accesso SSH del ticket [34](../perf-audit-20261210/34-master51-worker57-deploy-ssh.md).
- Certificato `certify_video` nel registry: non esposto da un endpoint M2M
  verificato in questo host.
- `download_ms` del canary contro la baseline a cache fredda: si misura quando
  il job arriva al render.
- Zero job sintetici: il prewarm è `cache_only` e non crea righe `jobs`; il
  conteggio locale non è cambiato per effetto del prewarm.

## 8. Criterio di chiusura

- `asset.prewarm.v1` visibile nelle capability del Master.
- Almeno un prewarm accettato e completato su Worker 57.
- Almeno un certificato `certify_video` nel registry.
- `download_ms` del job canary inferiore alla baseline a cache fredda.
- Zero job creati dal prewarm.
- Nessuna regressione di latenza foreground.
