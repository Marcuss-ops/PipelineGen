# 10 — [P1] Canary post-deploy e misure di chiusura

**Data:** 2026-12-16
**Stato:** APERTO — nessun render `script.generate` è girato dopo il deploy `164648f30` (19:00Z), quindi tutti i numeri del 16/12 sono pre-deploy.
**Scopo:** un solo protocollo di misura che chiude i ticket [01](01-P1-lane-longform-capacity-1.md), [02](02-P1-gpu-lanes-3-restart-parita.md), [04](04-P1-chronon-cache-per-pass-build-release.md), [08](08-P1-riesecuzioni-duplicate-guardrail.md), [09](09-P2-retention-db-e-dimensioni.md) e aggiorna l'audit.

## Prerequisiti (tutti da verificare prima del canary)

1. Ticket 02 chiuso: `/ready` → `gpu_admission {lanes: 3, slots: 3, parity_ok: true}`; worker logga `gpu_lanes=3` e 3 socket.
2. Coda vuota, `/health` `git_dirty=false`, revisione `164648f30` o successiva.
3. Ticket 01: scelta lane (1 o 2) già applicata; se 2, A/B del ticket 01 già fatto.
4. Ticket 09: retention eseguita (le misure non si sporcano con DB gonfio).
5. Un solo owner del deploy; nessuna modifica in corso a `renderinggen.yaml`/drop-in.

## Canary consigliato

- **Primario:** `garlasco_only_06` v4 (ticket 06) — esercita il fix `window_past_source` + final_job + Drive + audio + render 3 corsie.
- **Secondo (per la cache cross-episodio):** l'episodio che condivide più clip con un episodio già `SUCCEEDED` (es. `garlasco_garofano` ep tutti sulla stessa base clip; oppure un Malanga della serie 5). Verifica prima il conteggio clip condivise.

## Protocollo di misura (dopo ogni canary)

### A. Esito e consegna
```bash
cd refactored
JOB=<job_id>
./scripts/with-velox-auth curl -sS "http://127.0.0.1:8000/api/jobs/$JOB/full" > /tmp/job-$JOB.json
python3 - <<'EOF'
import json
d=json.load(open('/tmp/job.json'))
print(d.get('status'), d.get('error'))
r=d.get('result') or d.get('job',{}).get('result') or {}
print('remote_final_job:', json.dumps(r.get('remote_final_job',{}).get('timing',{})))
print('waste:', json.dumps((r.get('performance') or r.get('waste') or {})))
EOF
```
Registra: `status`, `duration_video_s`, `duration_audio_s`, `manifest_sha256`, `final_mp4_sha256`, `drive` file ID, `remote_final_job.timing`, `render_cache_hits`.

### B. Tempi per stage (confronto con il 16/12 pre-deploy)
```bash
sqlite3 -readonly data/observability/api_requests.db.sqlite <<'SQL'
select s.name, sum(s.duration_ms)/1000.0 sec, s.attempts, s.cache_status
from run_stage_observations s join run_observability r on r.run_id=s.run_id
where r.job_id='<JOB_ID>'
group by s.name order by sec desc;
SQL
```
Confronta con la baseline Malanga 05 v2 (`job_1797437384822760420_30ad5425`): `voiceover` 2551 s su 2809 s di wall, 83 render, 49.032 frame, 90,6 ms/frame.

### C. Render GPU (3 corsie + cache per-pass se ticket 04 chiuso)
```bash
sqlite3 -readonly data/observability/api_requests.db.sqlite <<'SQL'
select operation, count(*) n, round(avg(duration_ms)) avg_ms, round(max(duration_ms)) max_ms,
       sum(items) items, sum(cache_hit) hits, round(sum(duration_ms)/1000.0) tot_s
from run_operation_observations o join run_observability r on r.run_id=o.run_id
where r.job_id='<JOB_ID>' and (stage like '%VOICEOVER%' or operation like '%render%' or component like '%chronon%')
group by operation order by tot_s desc;
SQL
```
Criteri attesi: render distribuito su 3 daemon; `mean_frame_ms` non peggiore del pre-deploy (90,6 ms) e in calo se ticket 04 è attivo; `canonical`/x264 quasi azzerato (pre-deploy 443–552 s per episodio; atteso < 10 s totali di remux).

### D. Cache cross-episodio
- Su un secondo episodio della stessa serie, `render_cache_hits > 0` (o `cache_status=hit` nelle osservazioni) per le clip condivise; numero di miss in calo rispetto al primo.
- Se zero hit: apri il dettaglio su ticket 04 (chiave cache non allineata all'epoch `chronon-textrun-frame-cache-20261104`).

### E. Deferral e coda
```bash
sqlite3 -readonly data/jobs/jobs.db.sqlite <<'SQL'
select type, count(*) from job_events
where job_id='<JOB_ID>' and created_at >= '<JOB_CREATED_AT>'
  and type in ('job_deferred','job_requeued','job_retry') group by type;
select queued_at, started_at, (julianday(started_at)-julianday(queued_at))*1440.0 wait_min
from jobs where id='<JOB_ID>';
SQL
```
Attesi: `job_deferred` 0 se lane libera; attesa < 2 min con lane 2; nessun `requeue` dopo RUNNING.

### F. `/ready`
```bash
for i in 1 2 3; do curl -sS -o /dev/null -w '%{http_code} %{time_total}s\n' http://127.0.0.1:8000/ready; sleep 40; done
```
Atteso dopo ticket 03: 200; solo la prima chiamata lenta.

### G. Controlli finali
- `nvidia-smi` picco VRAM durante il job; nessun OOM nel journal.
- `/full` senza `error`, `remote_final_job.status=SUCCEEDED`; durata video ≈ audio; `ffprobe` ok su file Drive.
- Log: nessun `window_past_source`, `LOCAL_ENCODE_FORBIDDEN`, `COMPILING_AUDIO` errore.

## Aggiornamenti da riportare

| Dove | Cosa scrivere |
|---|---|
| `perf-max-speed-audit-20261216/00-INDEX.md` | tabella "post-deploy" con misure A–F |
| ticket 01–09 dell'audit e di questa wave | stato + numeri + data |
| `docs/tickets/00-INDEX.md` | blocco aggiornamento con esito canary |

## Criteri di chiusura

- [ ] Canary `garlasco_only_06` `SUCCEEDED` con misure A–G registrate.
- [ ] Secondo episodio (cache cross-episodio) misurato.
- [ ] Tutti i numeri pre/post sono su questo ticket o nell'audit; nessun ticket chiuso "per ispezione" senza misura.
