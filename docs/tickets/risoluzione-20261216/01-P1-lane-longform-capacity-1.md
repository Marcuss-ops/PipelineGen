# 01 — [P1] Coda longform seriale: `script_longform_max_concurrent` resta 1

**Data:** 2026-12-16
**Stato:** APERTO
**Area:** `config.yaml` (`jobs:`), `internal/platform/config/jobs.go:233-244`, `internal/capabilities/scripts/jobs/longform_lane.go`, `generation_handler.go:66-130`, `internal/app/wiring/wire_script_usecases.go:189-203`, `internal/platform/sqlite/jobs/lifecycle_aggregation.go`

## Evidenza misurata (16/12, pre-deploy)

- 34 job `script.generate` Garlasco/Malanga: 15 `SUCCEEDED`, 6 `FAILED`, 13 `CANCELLED`.
- Attesa prima dell'avvio sui 15 riusciti: **546,8 min (9,1 h)**; esecuzione: **362,9 min (6,05 h)** → **60% del tempo end-to-end è attesa lane**.
- Esempi: `garlasco_only_07` v3 attesa 93,7 min; `garlasco_only_06` v3 attesa 294,0 min; `malanga_02` 49,2 min; `malanga_05` v2 34,3 min con **342 eventi `job_deferred`** (vecchio codice, cadenza 5 s).
- Causa nel codice: `ScriptLongformMaxConcurrent` (`internal/platform/config/jobs.go:236`) ha `default:"1"` e `config.yaml` **non** imposta la chiave (ha solo `script_longform_retry_seconds: 60` alla riga 353). Tutti gli episodi Garlasco/Malanga hanno 70–90 scene (soglia `script_longform_min_scenes: 20`), quindi passano tutti dalla lane unica.

## Attenzione: c'è un incidente misurato contro il valore 3

`longform_lane.go` documenta il 2026-12-09: **tre job da 90 scene in parallelo** hanno saturato Ollama, GPU e canale handoff (20–25 min/episodio invece di 9–12, un lease scaduto). Quindi non si alza "a sentimento": **2 è il candidato da A/B misurato**, 3 solo se i numeri reggono.

## Soluzione passo-passo

### Passo 1 — Verifica lo stato
```bash
cd refactored
grep -n "script_longform" config.yaml
grep -n "ScriptLongform" internal/platform/config/jobs.go
sqlite3 -readonly data/jobs/jobs.db.sqlite \
  "select count(*), sum(duration_ms)/60000.0 from job_steps where step_name='worker.execution' and status='COMPLETED' and created_at>='2026-12-16T00';"
```

### Passo 2 — Imposta 2 lane
Aggiungi in `config.yaml` sotto `jobs:` (subito dopo `script_longform_retry_seconds: 60`):
```yaml
  script_longform_max_concurrent: 2
```
In alternativa (stesso effetto, nessuna modifica al file):
```bash
sudo install -m 0644 /dev/stdin /etc/systemd/system/pipelinegen.service.d/61-longform-lanes.conf <<'EOF'
[Service]
Environment=VELOX_SCRIPT_LONGFORM_MAX_CONCURRENT=2
EOF
```
Il valore è letto in `wire_script_usecases.go:189` (`genJobHandler.SetLongformLane(cfg.Jobs.ScriptLongformMaxConcurrent, ...)`).

### Passo 3 — Test
```bash
go test ./internal/capabilities/scripts/jobs/ -run TestLongform -count=1
```
Aggiungi in `longform_lane_test.go` un test che con `NewLongformLane(2)` ammette 2 `TryAcquire()` e rifiuta il terzo; i test esistenti con `NewLongformLane(1)` restano invariati.

### Passo 4 — Deploy a coda vuota
```bash
# coda vuota: nessun job QUEUED/RUNNING/RETRY_WAIT
sqlite3 -readonly data/jobs/jobs.db.sqlite \
  "select status, count(*) from jobs where status in ('QUEUED','RUNNING','RETRY_WAIT') group by status;"
scripts/systemd/pipelinegenctl restart-verify   # sudo -n systemctl restart pipelinegen.service + /ready
```
Verifica log di avvio: nessun warning su `script_longform_max_concurrent`; `/ready` 200.

### Passo 5 — Prova reale A/B (obbligatoria)
1. Metti in coda **2 episodi** Malanga (es. `malanga_01` e un episodio Garlasco) e osserva:
   - `job_events`: `script_longform_deferred` = 0 per il secondo job;
   - `run_stage_observations`: due `voiceover` con intervalli **sovrapposti**;
   - `script_longform_retry_seconds: 60` + `RequeueDeferredLongform` svegliano subito lo slot quando il primo finisce.
2. Confronta con la baseline pre-deploy (un episodio Malanga da 83 clip: 43–47 min di esecuzione):
   - **criterio di accettazione:** wall per episodio ≤ **1,15×** la baseline single-lane e throughput del lotto (2 episodi) ≥ **1,5×**;
   - nessun 429 TTS (`max_concurrent_tts: 8`), nessun `SQLITE_BUSY` non ritentato, nessun lease scaduto;
   - cache cross-episodio: il secondo episodio deve riusare le clip condivise (vedi ticket 08/10).
3. Se il criterio non regge: riporta `script_longform_max_concurrent: 1`, restart, e chiudi il ticket indicando "lane 1 confermata dai numeri"; il problema dell'attesa si affronta allora con priorità/ordinamento della coda (prima gli episodi con più cache hit), non con più lane.

### Passo 6 — Rollback
Rimuovi la chiave (o il drop-in), `sudo systemctl daemon-reload && sudo -n systemctl restart pipelinegen.service`. I job già in volo non vengono interrotti.

## Criteri di chiusura

- [ ] Due `script.generate` longform eseguono `VOICEOVER` sovrapposti (prova in `run_stage_observations`).
- [ ] Attesa `created_at → started_at` del secondo job < 2 min (era 34–107 min).
- [ ] Wall per episodio entro 1,15× la baseline; nessun 429/OOM/lease scaduto.
- [ ] Scelta finale (1 o 2) registrata con numeri sul ticket.
