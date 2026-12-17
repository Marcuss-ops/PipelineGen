# 06 — [P1] Consegna e canarino `garlasco_only_06`

**Data:** 2026-12-16
**Stato al 17/12:** APERTO. Due reinvii post-deploy sono falliti su `cap-06` (16,0 s richiesti, 14,8 s disponibili) e `cap-08` (12,0 s richiesti, 11,6 s disponibili). Completare prima la verifica di tutte le scene nel [ticket 15](15-P0-finestra-video-insufficiente-dopo-tts.md).
**Payload:** `ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-06-garofano-modificato-pedali-stasi.generate.json`
**Project:** `garlasco_only_06_garofano_modificato_pedali_stasi`

## Evidenza

- v3 `job_1797410312630632930_8e3f217d`: `FAILED` 13:33Z dopo 33,4 s in `PUBLISHING_DOCUMENTS`:
  `prepare final_job segment "segment-0017" ... window_past_source`.
  Stessa classe del Bug A/B: `LOCAL_ENCODE_FORBIDDEN ... window_past_source`, chiuso dal commit `164648f30` (deploy 19:00Z).
- v1 e v2: `CANCELLED` (07:09/08:03) — non eseguono.
- Il ledger circuit breaker del submit ha registrato il fallimento deterministico per `project:episode_id`: **senza `--ack-previous-failure` il submit verrà rifiutato** (comportamento corretto).
- Anche `garlasco_only_08` v3 e `09` v3 hanno `FAILED` dopo il deploy? No: sono falliti prima del deploy (11:44 e 10:48). Il fix è live dal 19:00, nessun job è ancora passato dopo.

## Soluzione passo-passo

### Passo 1 — Verifica che il fix sia nel server live
```bash
cd refactored
git log --oneline -3
curl -sS http://127.0.0.1:8000/health | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('git_commit'), d.get('git_dirty'))"
test "$(curl -sS http://127.0.0.1:8000/health | python3 -c 'import sys,json; print(json.load(sys.stdin).get("git_commit"))')" != "" && echo ok
# il file col fix del publishing è nel checkout del server?
git show 164648f30 --stat | head -20
```
Atteso: server `164648f30`, `git_dirty=false`.

### Passo 2 — Preflight HTTP con riconoscimento del fix
```bash
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-06-garofano-modificato-pedali-stasi.generate.json \
  garlasco_only_06_garofano_modificato_pedali_stasi \
  garlasco-only-06-garofano-modificato-pedali-stasi-20261216-v4 0 \
  --ack-previous-failure "fix 164648f30: window_past_source nel final_job segment-0017" \
  --allow-server-revision
```
Controlla nel JSON di preflight: 0 violazioni, nessun warning bloccante, `required_fix` soddisfatto. Il motivo deve essere non vuoto (il guard lo pretende).

### Passo 3 — Submit (UNICO canary)
```bash
# coda vuota
sqlite3 -readonly data/jobs/jobs.db.sqlite \
  "select id,project,status from jobs where status in ('QUEUED','RUNNING','RETRY_WAIT');"
scripts/submit-and-poll.sh \
  ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-06-garofano-modificato-pedali-stasi.generate.json \
  garlasco_only_06_garofano_modificato_pedali_stasi \
  garlasco-only-06-garofano-modificato-pedali-stasi-20261216-v4 4200 \
  --ack-previous-failure "fix 164648f30: window_past_source nel final_job segment-0017" \
  --allow-server-revision | tee ops/jobs/garlasco_clips_only_serie10_20261215/logs/garlasco-only-06-garofano-modificato-pedali-stasi-v4.log
```
Non lanciare altri episodi della serie finché questo non è `SUCCEEDED` (regola canary, `docs/operations/canary-series-and-drain-deploy.md`).

### Passo 4 — Verifica
- `/full` del nuovo job: `SUCCEEDED`, `CERTIFIED_SUMMARY` in output, `delivery manifest` con `segment-0017` presente, nessun `window_past_source`.
- Se fallisce ancora con `window_past_source`: **non** reinviare; allega l'errore e il segmento a questo ticket → probabile finestra clip fuori durata sorgente nel payload (20/21 clip) da correggere nel payload, non nel codice.
- Se `SUCCEEDED`: questo è anche il primo dato reale post-deploy per il ticket 10 (latenze, cache hit, wall).

## Criteri di chiusura

- [ ] Job v4 `SUCCEEDED`, manifest/Drive verificati, zero `window_past_source`.
- [ ] `submitted_jobs.jsonl` aggiornato (v4).
- [ ] Esito riportato nel ticket 10.
