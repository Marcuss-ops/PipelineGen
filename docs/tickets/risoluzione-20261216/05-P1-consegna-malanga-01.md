# 05 — [P1] Consegna di `malanga_01` ancora da certificare

**Data:** 2026-12-16
**Stato al 17/12:** APERTO. Il reinvio del 16/12 alle 20:15 UTC è fallito su `cap-02` con richiesta di 12,0 s e copertura di 11,2 s. Completare prima la verifica del [ticket 15](15-P0-finestra-video-insufficiente-dopo-tts.md).
**Payload:** `ops/jobs/malanga_serie5_20261216/payloads/malanga-01-ti-stanno-controllando.generate.json`
**Project:** `malanga_01_ti_stanno_controllando`

## Evidenza

- Job `job_1797430332220007507_621beff9` (idempotency `malanga-01-ti-stanno-controllando-20261216-v2`): creato 14:12Z, partito 15:44Z dopo **92,1 min** di attesa, **CANCELLED 15:57–15:59Z** dopo 15 min di esecuzione. Nessun v3.
- Gli altri due episodi della serie Malanga (`02`, `03`) sono `SUCCEEDED`; `05` `SUCCEEDED`; `04` da verificare nel manifest. Resta solo `01` senza video finale.
- Nota: il 16/12 il binario live è `164648f30` (19:00Z), che contiene i fix wave (Bug A finestra audio, Bug B `window_past_source`, preflight parallelo). Il payload non è stato riallineato dopo i fix: va rifatto il preflight HTTP.

## Soluzione passo-passo

### Passo 1 — Controlli preliminari
```bash
cd refactored
# coda vuota e readiness
sqlite3 -readonly data/jobs/jobs.db.sqlite \
  "select id,project,status from jobs where status in ('QUEUED','RUNNING','RETRY_WAIT');"
curl -sS http://127.0.0.1:8000/ready -o /dev/null -w '%{http_code}\n'
curl -sS http://127.0.0.1:8000/health | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('git_commit') or d.get('release_sha'), d.get('git_dirty'))"
# payload valido e manifest coerente
python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/malanga_serie5_20261216 --validate-job
```
Atteso: server `164648f30`, `git_dirty=false`, `/ready` 200.

### Passo 2 — Preflight HTTP obbligatorio
```bash
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/malanga_serie5_20261216/payloads/malanga-01-ti-stanno-controllando.generate.json \
  malanga_01_ti_stanno_controllando \
  malanga-01-ti-stanno-controllando-20261216-v3 0 \
  --allow-server-revision
```
`--allow-server-revision` serve se il checkout locale contiene modifiche di altre sessioni non ancora committate; il gate `/ready` 200 resta comunque obbligatorio. Se il preflight segnala `CIRCUIT_BREAKER`, leggi il ledger `~/.local/state/pipelinegen/submit-circuit-breaker.json`: per la cancellazione non dovrebbe esserci riga; se c'è un errore deterministico risolvilo prima.

### Passo 3 — Submit e attesa
```bash
scripts/submit-and-poll.sh \
  ops/jobs/malanga_serie5_20261216/payloads/malanga-01-ti-stanno-controllando.generate.json \
  malanga_01_ti_stanno_controllando \
  malanga-01-ti-stanno-controllando-20261216-v3 4200 \
  --allow-server-revision | tee ops/jobs/malanga_serie5_20261216/logs/malanga-01-ti-stanno-controllando-v3.log
```
- Con lane longform a 1 (ticket 01 ancora aperto) l'attesa stimata è 35–50 min; con 2 lane 0–50 min a seconda della coda.
- Non avviare altri longform in parallelo su lane 1.

### Passo 4 — Verifica del risultato
```bash
JOB=$(sqlite3 -readonly data/jobs/jobs.db.sqlite \
  "select id from jobs where project='malanga_01_ti_stanno_controllando' and idempotency_key='malanga-01-ti-stanno-controllando-20261216-v3';")
./scripts/with-velox-auth curl -sS "http://127.0.0.1:8000/api/jobs/$JOB/full" \
  | python3 -c "import sys,json; d=json.load(sys.stdin); r=d.get('result') or d.get('job',{}); print(job if False else r.keys())"
```
Controlla in `/full`: `status=SUCCEEDED`, `manifest_sha256`, `final_mp4_sha256`, `drive` file ID, durata video ≈ durata audio, `ffprobe` senza errori, nessun `error.class`.
Aggiorna `ops/jobs/malanga_serie5_20261216/submitted_jobs.jsonl` (rientro del blocco v3) e `manifest.json` con lo stato.

## Problematiche da non ripetere

- Il job era stato annullato a metà: prima di annullare un job partito, verifica che nessun altro processo stia per riusarlo; con il fix `requeue` del 164648f30 le cancellazioni di coda non dovrebbero più colpire job già `RUNNING`.

## Criteri di chiusura

- [ ] Job v3 `SUCCEEDED` con manifest, Drive ID e `/full` verificati.
- [ ] Nessun `job_deferred` oltre 2 min (lane 2) o attesa registrata con motivo se lane 1.
- [ ] `submitted_jobs.jsonl` e `manifest.json` aggiornati.
