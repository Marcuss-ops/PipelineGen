# 07 — [P3] `clips_wait.py` non emette progresso live se stdout è rediretto su file

**Data:** 2026-12-17
**Stato:** RISOLTO (2026-12-17)
**Area:** `ops/tools/clips_wait.py` (print polling loop)

## Evidenza misurata

Monitor del batch lanciato in background come da skill `long-jobs`:

```bash
nohup ./scripts/with-velox-auth python3 ops/tools/clips_wait.py \
  --job-dir ops/jobs/garlasco_youtube_new_20261217 \
  > ops/jobs/garlasco_youtube_new_20261217/wait.log 2>&1 &
```

Per tutti i ~10 minuti di esecuzione `wait.log` è rimasto **0 byte**:

```text
$ wc -c ops/jobs/garlasco_youtube_new_20261217/wait.log
0 ops/jobs/garlasco_youtube_new_20261217/wait.log     # durante il run (08:30–08:40)

$ # a fine run, tutto in blocco:
3341 ops/jobs/garlasco_youtube_new_20261217/wait.log
t=627s garlasco-hgT-uhf1iNM status=SUCCEEDED ...
ALL DONE elapsed 627.8s; jobs=10
```

I print delle righe `t=... status=...` non hanno `flush=True` (o
`python3 -u`): con stdout su file (non TTY) Python bufferizza a blocchi
(~8 KB), quindi il file resta vuoto fino alla chiusura. Il file
`wait-result.json` usa la directory corrente quando `--json-out` è
omesso. Il report va quindi cercato lì, anche se il log è rediretto
nella directory del job.

## Impatto

- Impossibile monitorare un batch lungo dal log mentre gira (si deve pollare
  a mano `/api/jobs/<id>/status`).
- Il file di log può sembrare vuoto anche se il processo sta lavorando.

## Soluzione passo-passo

1. In [`clips_wait.py`](../../../ops/tools/clips_wait.py) usare una stampa
   con flush immediato nel punto comune in cui la CLI affida l'output
   a `wait_jobs`. Conservare la funzione iniettabile `print_fn` così
   che i test possano raccogliere le righe con lo stesso contratto.
   Applicarlo al primo stato, ai cambi successivi, al primo errore di
   polling e al riepilogo di uscita.
2. Mantenere la stampa in base ai cambi di stato. Un intervallo senza
   righe dopo il primo stato significa che lo stato osservato è
   invariato. Documentare nel runbook §5 l'avvio in background e il
   percorso esplicito del report JSON. Il default è `wait-result.json`
   relativo alla directory corrente. Oggi il report viene scritto al
   termine o al timeout.
3. Fino alla correzione è possibile usare `python3 -u` passando anche
   `--json-out` per tenere log e report nella stessa directory del job.

## Verifica che chiude il ticket

- Eseguire `python3 -m pytest ops/tools/tests/test_clips_wait.py -q`.
  Aggiungere una regressione CLI in subprocess con stdout rediretto,
  senza `-u` e senza `PYTHONUNBUFFERED`. Usare un server HTTP locale
  controllato che restituisce `RUNNING`, lascia il processo in attesa
  e poi restituisce `SUCCEEDED`. Verificare che il file contenga già
  `status=RUNNING` mentre il processo è vivo. Dopo l'uscita controllare
  riepilogo, codice 0 e report.
- Ripetere il test per timeout e guasto di polling, verificando che la
  prima diagnostica sia tempestiva. Il caso di ripresa con report
  terminale ha una regressione separata nel [ticket 09](09-P2-clips-wait-resume-falso-verde.md).

## Chiusura (2026-12-17) — RISOLTO

Commit: `90890c8cf`.

- `ops/tools/clips_wait.py`: `flushed_print` con flush esplicito a ogni riga e
  gestione degli stati non terminali/falliti centralizzata; il progresso è
  visibile anche con stdout rediretto su file.
- Test: `ops/tools/tests/test_clips_wait.py` (10 test, inclusi due subprocess
  con stub HTTP).

Verifica:

```text
$ python3 -m pytest ops/tools/tests/test_clips_wait.py -q
10 passed
```
