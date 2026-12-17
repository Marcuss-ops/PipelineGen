# 09 — [P2] `clips_wait --resume` può restituire codice 0 dopo un batch fallito

**Data:** 2026-12-17  
**Stato:** RISOLTO (2026-12-17)
**Area:** [`clips_wait.py`](../../../ops/tools/clips_wait.py), contratto di ripresa della CLI

## Riproduzione locale

Passare a `main` un `--job-id` di fixture e il percorso di questo report
temporaneo. Il test usa un valore dummy fornito in memoria per il parametro
`--token` e non effettua chiamate HTTP.

```json
{
  "status": "FAILED",
  "exit_code": 1,
  "done": [{"name": "a", "job_id": "job-a", "status": "FAILED"}],
  "pending": []
}
```

Risultato osservato: messaggio `resume: nessun job pending` e codice 0.
La CLI controlla `pending` prima di leggere e valutare `done`. Un operatore
o uno script che ripete il comando può quindi scambiare il fallimento
precedente per un esito positivo. Il batch Garlasco aveva tutti i job
riusciti. Questa riproduzione riguarda la fixture locale.

## Soluzione passo-passo

1. Validare il report di ripresa prima di creare il client: tipi di
   `done` e `pending`, name/job ID non vuoti, identità uniche e
   disgiunte, stati coerenti con la posizione. Scartare un report
   corrotto o privo di job con exit 1 e una diagnostica leggibile.
2. Calcolare l'esito cumulativo con una regola condivisa tra la fine del
   polling e il ramo resume senza job pending. Se restano job a timeout,
   restituire 2. Una volta conclusi tutti i job, restituire 1 se almeno
   uno è `FAILED` o `CANCELLED`. Restituire 0 quando tutti sono
   `SUCCEEDED`. Controllare le eventuali incongruenze tra righe,
   `status` e `exit_code` salvati.
3. Quando il checkpoint è completo, stampare il riepilogo con l'esito
   cumulativo e terminare senza chiamate HTTP. Se ci sono pending,
   continuare a interrogarli riusando `done` per il risultato finale.
   Caricare il checkpoint prima di tentare `jobs.json`, così un
   checkpoint integro contiene già gli ID necessari alla ripresa.
4. Documentare i tre exit code di `--resume` nel runbook §5 e
   mantenere il report leggibile da una seconda invocazione della CLI.

## Verifica che chiude il ticket

Eseguire `python3 -m pytest ops/tools/tests/test_clips_wait.py -q` con
test che invocano `main`. Un report completo con `SUCCEEDED` deve
restituire 0 e uno con `FAILED` o `CANCELLED` deve restituire 1,
senza richieste di rete. Un checkpoint `TIMEOUT` con job residui
interroga solo quei job e conserva l'esito dei terminali precedenti.
Coprire anche checkpoint non valido e ripresa da un report completo
in assenza di `jobs.json`.

## Chiusura (2026-12-17) — RISOLTO

Commit: `90890c8cf`.

- `ops/tools/clips_wait.py`: `_outcome` distingue `SUCCEEDED` da
  `FAILED/CANCELLED`; `_validate_checkpoint` verifica identità job/payload e
  stato del checkpoint prima di riprendere; `--resume` non può restituire 0
  dopo un batch fallito o un checkpoint incoerente.
- Test: `ops/tools/tests/test_clips_wait.py` (10 test, inclusi subprocess e
  checkpoint manomesso/fallito).

Verifica:

```text
$ python3 -m pytest ops/tools/tests/test_clips_wait.py -q
10 passed
```
