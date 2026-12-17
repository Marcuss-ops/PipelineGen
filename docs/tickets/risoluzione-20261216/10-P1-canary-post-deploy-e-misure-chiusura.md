# 10 — [P1] Canary post-deploy e misure di chiusura

**Data:** 2026-12-16
**Stato:** APERTO — render parziali osservati il 17/12. Manca un canarino longform certificato end-to-end. Le misure del 16/12 restano la baseline pre-deploy.
**Scopo:** un solo protocollo di misura che chiude i ticket [01](01-P1-lane-longform-capacity-1.md), [02](02-P1-gpu-lanes-3-restart-parita.md), [04](04-P1-chronon-cache-per-pass-build-release.md), [08](08-P1-riesecuzioni-duplicate-guardrail.md), [09](09-P2-retention-db-e-dimensioni.md) e aggiorna l'audit.

## Stato verificato il 17/12, 09:09–09:11 UTC

| Voce | Prova osservata | Cosa resta |
|---|---|---|
| Corsie | `/ready` 200 in 1–2 ms a caldo con `lanes=3, slots=3, parity_ok=true`. Worker con 3 socket. `config.yaml` ha 2 lane longform e il DB mostra 2 longform contemporanei. | A/B sugli stessi payload e misure p50/p95 della coda, clip/min, episode wall e picco VRAM. Una lettura a 5.124 MiB su 16.376 MiB è solo istantanea. |
| Chronon | `chronon3d_cli --version` dà Release. I fix `fe1685172` e `87da34ae7` sul rilascio delle surface e sui contatori sono nel repository Chronon. Il binario installato ha hash `2c5624fe…`, quello del deploy di ieri. | Provare la parità dei nuovi fix su build Release e su render prolungato. Misurare il costo per pass sul piano identico e implementare le cache dei pass dominanti. |
| Canonico avcC | Allowlist attiva al boot. Nella finestra dopo le 08:38 ci sono 84 messaggi di completamento canonico, p50 317 ms e massimo 773 ms. | Attribuire remux/fallback, parametri e parità di bitstream al canarino completo. |
| Profilazione | YAML live e log di avvio del worker riportano `chronon.report: true`. | Usare la telemetria per il profilo controllato e ripristinare `report: false` al termine, verificando che le metriche minime restino disponibili. |
| Provenienza build | `/health` restituisce `version=dev` e `build.git_commit` vuoto sul server avviato alle 08:45. | Build e deploy drenato con commit attribuibile. Il gate `VELOX_REQUIRED_FIX` richiede un commit valido. |
| Render e consegna | 98 messaggi di render parziale nella stessa finestra, con mediana 73,2 ms/frame calcolata da elapsed/frames del worker. Due Garlasco 06 e un Malanga 01 sono falliti dopo il deploy. I 18 job falliti osservati dal 16/12 alle 19:00 hanno tutti la stessa classe di errore di finestra. | [Ticket 15](15-P0-finestra-video-insufficiente-dopo-tts.md), poi esito `SUCCEEDED`, certificazione A/V e misure per fase. Elapsed/frames del worker include l'overhead e va registrato separatamente da `mean_frame_ms` di Chronon. |

Al campionamento il DB mostrava 2 `script.generate` in esecuzione e 10 in
coda. La verifica è stata fatta in lettura con API, SQLite, journal,
configurazione del worker e `nvidia-smi`.

## Ordine di completamento aggiornato

1. Correggere copertura e finestra richiesta di Garlasco 06 (15), quindi
   mostrare su una release attribuibile un episodio certificato con la
   configurazione live **2 longform / 3 GPU**. Conservare queue, wall,
   per-pass, cache hit, remux/fallback, picco VRAM, audio, final job e
   verifica Drive nello stesso report. Verificare Malanga 01 come
   secondo episodio e misurare riuso su una coppia di piani comparabili.
2. Per la capacità, confrontare **1 vs 2 longform** a 3 GPU sullo
   stesso insieme di payload, mantenendo input, cache e revisione
   comparabili. Confrontare anche batch makespan, throughput, coda
   p50/p95 e tail audio/final job. Valutare una quarta corsia GPU
   soltanto se il test a tre corsie evidenzia un vantaggio plausibile,
   con margine VRAM, stabilità e controllo dell'I/O.
3. Aprire il profilo Release sul piano rappresentativo e completare
   [04 — cache Chronon per pass](04-P1-chronon-cache-per-pass-build-release.md)
   partendo dal pass dominante e verificando parità, frame time e uso
   memoria. In parallelo di priorità, completare
   [11 — audio e final job](11-P1-code-finali-audio-compile-remote-final-job.md),
   misurando separatamente mix, encode, coda remota, esecuzione, handoff,
   attesa di notifica e download. Gli obiettivi del ticket 11 sono
   `audio_render < 15 s` e `remote_final_job < 120 s` sullo stesso
   episodio con output equivalente.
4. Per il throughput d'ingestione completare
   [12 — estrazione, Drive e materialize](12-P2-estrazione-drive-materialize.md)
   dopo la certificazione del render. Completare i p95 residui della
   [parte B API](03-P1-ready-cache-ttl-15s-endpoint-lenti.md). Verificare
   poi la retention automatica e i guardrail di retry e dedup con prove
   tracciate nei rispettivi ticket.
5. Misurare sull'episodio completo l'overhead residuo di prepare, startup,
   post-lane e concat. Il
   [ticket architetturale 09](../perf-max-speed-audit-20261216/09-P2-render-episodio-unico-vs-clip-cache-decisione-architetturale.md)
   usa il 10% come soglia per valutare capitoli, mantenendo cache e
   parallelismo sulle clip riutilizzabili.

## Prerequisiti (tutti da verificare prima del canary)

1. Ticket 02 chiuso: `/ready` → `gpu_admission {lanes: 3, slots: 3, parity_ok: true}`; worker logga `gpu_lanes=3` e 3 socket.
2. Finestra di canarino con coda drenata e `/health` con commit
   esplicito, `git_dirty=false` e correzioni richieste verificate.
3. Configurazione longform e GPU registrate. Il primo canarino certifica
   la configurazione live e fornisce il riferimento per l'A/B del ticket 01.
4. Ticket 09: retention eseguita (le misure non si sporcano con DB gonfio).
5. Un solo owner del deploy; nessuna modifica in corso a `renderinggen.yaml`/drop-in.

## Canary consigliato

- **Primario:** `garlasco_only_06` con payload corretto nei ticket 06 e 15. Esercita il fix `window_past_source` + final_job + Drive + audio + render 3 corsie.
- **Secondo (per la cache cross-episodio):** l'episodio che condivide più clip con un episodio già `SUCCEEDED` (es. `garlasco_garofano` ep tutti sulla stessa base clip; oppure un Malanga della serie 5). Verifica prima il conteggio clip condivise.

## Protocollo di misura (dopo ogni canary)

### A. Esito e consegna
```bash
cd refactored
JOB=<job_id>
./scripts/with-velox-auth bash -c '
  curl -fsS -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
    "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/jobs/$1/full"
' _ "$JOB" > "/tmp/job-$JOB.json"
python3 - "/tmp/job-$JOB.json" <<'EOF'
import json
import sys
d=json.load(open(sys.argv[1]))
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
