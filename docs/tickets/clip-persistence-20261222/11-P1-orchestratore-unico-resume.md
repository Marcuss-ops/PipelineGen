# CP-11 · Orchestratore unico `clips_batch.py` con resume

**Stato:** APERTO · P1 · proposto il 2026-12-22
**Area:** `ops/tools/clips_batch.py` (nuovo), tool CP-07/08/09/10, `ops/tools/clips_wait.py`
**Evidenza:** sei batch con helper Go one-off, manifest e generatori copiati; `clips_wait.py` ha già `--resume`.

[Indice della wave](00-INDEX.md) · Correlati: [CP-02](02-P0-resume-consegna-senza-riestrazione.md), [CP-07](07-P0-finalizzatore-automatico.md), [CP-08](08-P1-generatore-editoriale-configurabile.md), [CP-12](12-P2-heartbeat-report.md)

## Problema

Ogni batch è una sequenza di comandi manuali: discovery, transcript, editorial,
payload, submit, wait, repair, verify, report. Se il processo si interrompe, non
c'è un modo unico per ripartire dalla fase corretta; il rischio è risottomettere
job o applicare due volte una riparazione.

## Causa radice

Gli strumenti esistono già, ma non c'è un orchestratore che persista la fase e
chiami ciascun tool con gli argomenti giusti. `clips_wait.py --resume` copre solo
l'attesa, non l'intero batch.

## Comando target

```bash
scripts/with-velox-auth \
  python3 ops/tools/clips_batch.py run \
  --job-dir ops/jobs/malanga_interviste_20261222
```

```bash
python3 ops/tools/clips_batch.py resume \
  --job-dir ops/jobs/malanga_interviste_20261222
```

```bash
scripts/with-velox-auth \
  python3 ops/tools/clips_batch.py verify \
  --job-dir ops/jobs/malanga_interviste_20261222
```

## Fasi coordinate

| # | Fase | Tool |
|---:|---|---|
| 01 | Config validation | `batch.json` schema (CP-08) |
| 02 | Discovery | `clips_discover.py` (CP-09) |
| 03 | Transcript preflight | `clips_preflight.py` (CP-09) |
| 04 | Editorial generation | `clips_generate.py` (CP-08) |
| 05 | Destination validation | `validate-clips-destination.sh` |
| 06 | Payload validation | `clips_payload_builder.py --validate-job` |
| 07 | Submission | `clips_submit.py` (CP-08) |
| 08 | Monitoring | `clips_wait.py` (CP-12) |
| 09 | Delivery reconciliation | `clips_finalize.py` (CP-07) |
| 10 | Certification | verifier Go (CP-04) + finalizzatore |
| 11 | Strict verification | `clips_verify.py --inventory-scope batch_subset` |
| 12 | Report generation | da risultati verificati (CP-12) |

## Soluzione passo per passo

### 1. Stato di fase persistente

Creare `ops/jobs/<batch>/batch-state.json`:

```json
{
  "schema_version": 1,
  "batch_id": "...",
  "config_sha256": "...",
  "phases": {
    "02_discovery": {"status": "done", "output": "sources.json", "sha256": "..."},
    "07_submission": {"status": "done", "output": "jobs.json", "idempotency_prefix": "..."},
    "08_wait": {"status": "running", "checkpoint": "wait-result.json"}
  },
  "updated_at": "2026-12-22T..."
}
```

Ogni fase scrive il proprio output e aggiorna lo stato in modo atomico
(write temp + rename). Una fase non può essere marcata `done` se il suo output
non esiste o non è valido.

### 2. Regole di resume

- Fase `done` con output SHA valido → skip.
- Fase `running` → riprendi con il checkpoint specifico del tool; non
  risottomettere.
- Fase `failed` → ripeti al massimo il numero di tentativi dichiarato.
- Cambio `config_sha256` → invalida le fasi successive alla configurazione.
- Non esiste un comando “force restart” che cancelli lo stato senza `--reset`
  esplicito e log motivato.

### 3. Divieto di risubmit

Prima della fase 07, l'orchestratore verifica `jobs.json` e le chiavi di
idempotenza. Se esiste già un job con la stessa chiave, non ne crea un altro:
passa direttamente alla fase 08 con gli ID esistenti.

### 4. Delegare, non reimplementare

`clips_batch.py` non deve contenere logica editoriale, di verifica o di patch.
Invoca i tool con `subprocess` e cattura exit code + JSON output. Ogni invocazione
viene registrata in `batch-state.json` con comando (senza token) e hash output.

### 5. Modalità `verify`

Esegue solo fasi 09–12 e non scrive `batch-state.json` se non per aggiungere il
verdetto. Serve per i batch storici, senza toccare job chiusi.

### 6. Report unico

Il `REPORT.md` finale è generato da:

- conteggi di `sources.json`;
- payload validati;
- result dei job;
- `finalize-result.json`;
- `verify-result.json`.

Nessun conteggio scritto a mano.

## Test obbligatori

`ops/tools/tests/test_clips_batch.py`:

1. Run completo su fixture → 12 fasi `done`.
2. Interruzione alla fase 08 → resume riparte da 08, zero risubmit.
3. Config cambiata → fasi 02+ invalidate.
4. `jobs.json` già presente → nessuna nuova sottomissione.
5. `verify` non modifica payload o job.
6. Report generato con numeri coerenti con i JSON.

```bash
python3 -m pytest ops/tools/tests/test_clips_batch.py -q
```

## Criteri di chiusura

- [ ] `run`, `resume`, `verify` funzionanti.
- [ ] Nessun risubmit dopo interrupt.
- [ ] Report generato automaticamente.
- [ ] Nessun batch storico modificato.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Serve la prova operativa `run`/
`resume`/`verify`.

- `ops/tools/clips_batch.py` coordina 12 fasi con `batch-state.json`,
  `config_sha256` e output hash.
- Il resume salta le fasi `done`; un cambio di `batch.json` invalida lo stato;
  nessun risubmit automatico; delega ai tool CP-07/08/09/12.
- Dry-run di default, `--apply` esplicito.
- Verifica: `python3 -m pytest ops/tools/tests/test_clips_batch_and_observability.py -q`
  → **passed**.

**Rimane da fare:** eseguire un ciclo reale interrotto e ripreso, con report
unico generato e nessun job duplicato.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** APERTO · P1 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Serve la prova operativa `run`/ `resume`/`verify`.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
