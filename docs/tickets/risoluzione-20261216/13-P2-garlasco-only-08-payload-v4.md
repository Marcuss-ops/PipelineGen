# 13 — [P2] `garlasco_only_08` v4: payload modificato in working tree, job annullato dopo 60,9 min

**Data:** 2026-12-16
**Stato:** CHIUSO (20:10Z) — **Caso B**: il deliverable ufficiale resta v1 `SUCCEEDED`; nessun nuovo submit.
**Payload:** `ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-08-capo-ris-incastrato-stasi.generate.json`
**Project:** `garlasco_only_08_capo_ris_incastrato_stasi`

## Evidenza

- **v1 `SUCCEEDED`** 07:09–07:53Z (id `job_1797404984451191846_2d47d920`, idempotency `...-20261216-v1`): il video esiste già.
- v2 `CANCELLED` 08:03→08:37; v3 `FAILED` 11:24→11:44 (pre-deploy); **v4 `CANCELLED` 12:54** (creato 11:54, partito 12:54, attesa 60,9 min, 0 min di esecuzione) `job_1797422040935040746_322ffb2b`.
- Nel working tree (git diff non committato, di altra sessione):
  - `payloads/garlasco-only-08-capo-ris-incastrato-stasi.generate.json`: 2 righe cambiate, clip `yt_o7RqneY0p7Y_259_294_v1` → `yt_o7RqneY0p7Y_3374_3410_v1`;
  - `submitted_jobs.jsonl` modificato.
- La v4 non ha prodotto nulla (0 s di esecuzione); il video v1 esiste ma il payload modificato non è mai stato eseguito né validato.

## Soluzione passo-passo

### Passo 1 — Capire perché è stato cambiato il payload
```bash
cd refactored
git diff -- ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-08-capo-ris-incastrato-stasi.generate.json \
             ops/jobs/garlasco_clips_only_serie10_20261215/submitted_jobs.jsonl
```
Domande a cui rispondere prima di decidere:
1. La clip `yt_o7RqneY0p7Y_259_294_v1` è quella che ha causato un errore (es. `window_past_source`) o è fuori tema? Cerca nel log v3 (`logs/garlasco-only-08-...-v3.log`) e nel `/full` di v3 l'errore preciso.
2. La nuova finestra `yt_o7RqneY0p7Y_3374_3410_v1` esiste nel catalogo media, ha durata ≥ finestra e passa la validazione?
   ```bash
   python3 ops/tools/clips_payload_builder.py \
     --job-dir ops/jobs/garlasco_clips_only_serie10_20261215 \
     --validate-job --only garlasco-only-08-capo-ris-incastrato-stasi
   ```
   (se `--only` non è supportato, valida l'intero job-dir e controlla 0 violazioni).

### Passo 2 — Decisione (una delle due, in base al Passo 1)
**Caso A — il payload v4 è un fix necessario (es. clip errata/fuori tema):**
1. Verifica che v1 avesse lo stesso problema o che il video v1 sia da sostituire (controlla durata/argomento/ffprobe del file v1 su Drive).
2. Fai validare e committare la modifica payload (a cura di chi l'ha fatta; non da questa sessione).
3. Preflight e submit v5 con chiave nuova e riconoscimento del guard:
   ```bash
   VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
     ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-08-capo-ris-incastrato-stasi.generate.json \
     garlasco_only_08_capo_ris_incastrato_stasi \
     garlasco-only-08-capo-ris-incastrato-stasi-20261216-v5 0 \
     --ack-previous-failure "payload v4: sostituita clip yt_o7RqneY0p7Y_259_294_v1" \
     --allow-server-revision
   ```
   Con il guardrail del ticket 08 servirà anche `--ack-project-success "<motivo>"` (esiste già v1 SUCCEEDED).
4. Esegui e verifica `/full` + Drive; archivia il vecchio v1 in `_superseded/` sul Drive (non cancellare).

**Caso B — il payload v4 non serve (la clip era corretta o v1 va bene):**
1. Non inviare nessun nuovo job.
2. Ripristina i file non committati **solo se l'autore conferma**: `git checkout -- ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-08-capo-ris-incastrato-stasi.generate.json ops/jobs/garlasco_clips_only_serie10_20261215/submitted_jobs.jsonl` (rientro del blocco v4 in `submitted_jobs.jsonl`).
3. Documenta che v4 è `CANCELLED` e che v1 è il deliverable ufficiale.

### Passo 3 — Evitare il riciclo
- La cancellazione di v4 dopo 60,9 min di attesa è il sintomo del ticket 01 (lane seriale) e del ticket 08 (ri-esecuzione): con quei due chiusi, un nuovo tentativo non dovrebbe più nascere né restare in coda inutilmente.
- Se si sceglie il Caso A, pianificare il submit dopo il canary `garlasco_only_06` (ticket 06) e rispettare la coda.

## Rollback

Nessun cambiamento di codice; per il Caso A l'unico rollback è archiviare il nuovo output e ripristinare il v1 come deliverable.

## Criteri di chiusura

- [ ] Motivazione del cambio clip documentata (log v3/errore o analisi clip).
- [ ] Scelta A o B registrata in `manifest.json` e `submitted_jobs.jsonl`.
- [ ] Working tree senza modifiche pendenti su questi file (committate o ripristinate dall'autore).
- [ ] Se Caso A: nuovo job `SUCCEEDED` verificato su Drive; se Caso B: v1 confermato come consegna ufficiale.

## Esito 20:10Z — decisione Caso B

- `job_1797404984451191846_2d47d920` (v1): `SUCCEEDED` 07:09–07:53Z, `/full` → `drive_publication=published`, `drive_file_id=1bjN0iEGDQyqhMFif9P6Q7s4tro1y1z5f`, link Drive presente. È il video completo e consegnato.
- v3 `job_1797410316629625539_4c3d0a18`: `FAILED` con `LOCAL_ENCODE_FORBIDDEN ... segment "segment-0054" ... is not copyable (window_past_source)` in `PUBLISHING_DOCUMENTS` — stessa classe del Bug B chiuso dal commit `164648f30`; non riguarda la clip cambiata.
- v4 `job_1797422040935040746_322ffb2b`: `CANCELLED` senza esecuzione (attesa 60,9 min), mai eseguita.
- La modifica clip `yt_o7RqneY0p7Y_259_294_v1` → `yt_o7RqneY0p7Y_3374_3410_v1` (2 righe) non è più pendente in working tree: è stata committata in `0d265db21`; il payload attuale contiene `3374_3410` (2 occorrenze) e `python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/garlasco_clips_only_serie10_20261215 --validate-job` dà `0 violazioni`.
- Il guardrail del ticket 08 impedisce ora un nuovo submit su questo project senza `--ack-project-success`; v4 non va riproposta. Se in futuro si vuole un video con la clip nuova, serve decisione esplicita e un job v5.
