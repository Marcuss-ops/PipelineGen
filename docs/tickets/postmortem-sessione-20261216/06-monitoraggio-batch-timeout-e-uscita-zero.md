# Ticket 06 — Monitoraggio batch: timeout fisso 540 s e uscita 0 con job ancora in esecuzione

**Stato:** RISOLTO (2026-12-16)
**Priorità:** P2
**Area:** script di polling job clip (`ops/jobs/*/wait_all.py`, `wait_job.py`), osservabilità job
**Data:** 2026-12-16

---

## 1. Sintomo osservato ed evidenze

Per i 3 job Bugalalla è stato creato `ops/jobs/bugalalla_garlasco_20261216/wait_all.py` con `WAIT_MAX_S` di default `540`. Output reale:

```text
t=0s bugalalla-SEe2YzbubDQ status=RUNNING ...
t=0s bugalalla-GNxDNM72Hk4 status=RUNNING ...
t=0s bugalalla-KY2REyCqGBI status=RUNNING ...
t=377s bugalalla-SEe2YzbubDQ status=SUCCEEDED drive={'uploaded': 16, ...} index={'indexed': 16, ...} terminal=True
t=526s bugalalla-GNxDNM72Hk4 status=SUCCEEDED drive={'uploaded': 19, ...} index={'indexed': 19, ...} terminal=True
TIMEOUT; done: ['bugalalla-GNxDNM72Hk4', 'bugalalla-SEe2YzbubDQ']
```

Il comando è comunque terminato con **exit code 0** (verificato dal tool: `exitCode: 0`), nonostante `bugalalla-KY2REyCqGBI` (30 segmenti) fosse ancora `RUNNING`. Solo un secondo comando manuale:

```bash
python3 wait_job.py job_1797410804500434420_dd5f3ba6 360
# t=183s status=SUCCEEDED drive={'uploaded': 30, ...} index={'indexed': 30, ...} terminal=True
# DONE SUCCEEDED elapsed 183
```

ha confermato il completamento (tempo totale ~709 s dall'invio).

Problemi:

1. **Timeout arbitrario e non proporzionale** al numero di segmenti / lunghezza sorgenti / coda (3 job YouTube lunghi, 65 segmenti totali).
2. **Exit code 0 su timeout**: un wrapper o automazione potrebbe credere che tutti i job siano finiti.
3. **Nessuna indicazione operativa** su cosa fare dopo il timeout (job ID pendenti, comando di ripresa); lo stato “done” viene confuso con “terminal”.
4. **Polling duplicato**: `wait_all.py` e `wait_job.py` hanno logiche simili ma non condivise; il timeout del primo ha richiesto un secondo script.

---

## 2. Causa radice

Lo script batch è stato scritto con una deadline fissa (`WAIT_MAX_S=540`) scelta a occhio e con un `break` che esce dal loop senza `sys.exit(2)`; il controllo finale considera “done” solo i job terminali ma non trasforma il timeout in errore. Non esiste un calcolo del tempo atteso basato sul carico (numero segmenti, durata video, concorrenza degli extractor YouTube, eventuale coda). Inoltre la durata reale per 30 segmenti è stata 709 s totali (183 s dopo il timeout), quindi il margine era insufficiente.

---

## 3. Serve un cambiamento strutturale?

**SÌ (leggero).** Serve un solo script/monitor canonico per job clip con timeout configurabile e proporzionale, exit code semantico, output JSON e comando di ripresa. `wait_all.py`/`wait_job.py` per-job non devono essere copiati.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Un monitor canonico `ops/tools/clips_wait.py`

1. Creare `refactored/ops/tools/clips_wait.py` che prenda in input:
   ```bash
   ./scripts/with-velox-auth python3 ops/tools/clips_wait.py \
     --jobs-json ops/jobs/bugalalla_garlasco_20261216/jobs.json \
     --payload-dir ops/jobs/bugalalla_garlasco_20261216/payloads \
     --timeout-s 1800 --poll-s 15 --json-out wait-result.json
   ```
   (oppure `--job-id <id>` ripetibile per job singoli).
2. Calcolo del timeout consigliato:
   - leggere i payload/segmenti attesi per ogni job;
   - stimare `expected = queue_wait + max_job_segments * 15 s` con margine 2×; minimo 600 s; per 65 segmenti su 3 job impostare default dinamico ≥ 1800 s;
   - permettere override esplicito `--timeout-s`; documentare che il valore è un limite di sicurezza, non un tempo atteso.
3. Loop di polling su `GET /api/jobs/<id>/full` (endpoint già usato) con timeout HTTP per richiesta e gestione errori transitori (non uscire al primo errore di rete).
4. stato per job:
   - `done` solo se `status in {SUCCEEDED, FAILED, CANCELLED}` o `result.delivery.terminal == true`;
   - stampare su cambio stato: job, status, `drive.uploaded/pending/failed`, `index.indexed/pending/failed`, error;
   - a scadenza timeout:
     - stampare riepilogo `TIMEOUT` con elenco job ancora pendenti e stato corrente;
     - scrivere `wait-result.json` con `status:"TIMEOUT"`, `done:[...]`, `pending:[...]`, `elapsed_s`;
     - uscire con **exit code 2** (distinto da 1 = errore di rete/argomenti, 0 = tutti terminali). Se almeno un job è `FAILED/CANCELLED`, uscire con 1 anche se tutti terminali.
5. Aggiungere modalità `--resume` che rilegge `wait-result.json` e continua a monitorare solo i job `pending`, senza reinviare nulla.

### Fase B — Integrare con submit

1. Documentare in `docs/operations/media-clip-discovery-and-review.md` (o README del batch) la sequenza:
   ```bash
   submit.sh ...
   python3 ops/tools/clips_wait.py --jobs-json jobs.json --payload-dir payloads --resume
   ```
2. Se `clips_wait.py` esce 2, l'operatore/automazione deve riprendere con `--resume`, non risottomettere i job.
3. Per più job sullo stesso video (Yaya append, ticket 04) prevedere anche verifica aggregata post-wait (ticket 08).

### Fase C — Test

1. Test unitari con API mockata:
   - 3 job, 2 terminali entro 500 s, il terzo terminale a 709 s con timeout 540 → exit 2, `pending:[KY2...]`, file JSON corretto; con `--resume` e timeout 300 → exit 0;
   - job `FAILED` terminale → exit 1 e riepilogo errori;
   - errore HTTP temporaneo su un poll → continua e non marca done.
2. Test sul batch reale (senza reinviare): usare job già `SUCCEEDED` e verificare exit 0 e output JSON con `uploaded==indexed==expected`.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Monitor unico condiviso; nessuna copia `wait_all.py`/`wait_job.py` specifica di job (o wrapper minimo).
- [x] Timeout dinamico/documentato; per il batch Bugalalla (65 segmenti) il default non scade a 540 s.
- [x] Su timeout: exit code 2, elenco `pending`, file `wait-result.json`, comando `--resume` funzionante.
- [x] Su job fallito: exit code 1 con dettaglio; su tutti riusciti: exit 0.
- [x] Test automatici verdi con API mockata.
- [x] Documentazione aggiornata sul comportamento in caso di timeout (non risottomettere).

---

## Esito risoluzione (2026-12-16)

Strumenti canonici creati in `ops/tools/` con test in `ops/tools/tests/`; le copie per-job sono state sostituite da wrapper minimi. Dettaglio operativo e comandi in `docs/operations/media-clip-discovery-and-review.md` §5. Verifica finale: `ops/tools/tests` verde e `clips_verify.py --drive` verde su entrambi i batch (181/181 segmenti `clips_20261216`, 65/65 `bugalalla_garlasco_20261216`, 0 issue).
