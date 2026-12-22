# CP-12 · Heartbeat del wait e report generati dai risultati

**Stato:** APERTO · P2 · proposto il 2026-12-22
**Area:** `ops/tools/clips_wait.py`, `ops/tools/clips_batch.py`, job dir `REPORT.md`
**Evidenza:** `clips_wait.py` stampa cambi di stato ma non un heartbeat periodico indipendente; i report dei sei batch sono stati preparati a mano.

[Indice della wave](00-INDEX.md) · Correlati: [CP-11](11-P1-orchestratore-unico-resume.md)

## Problema

Durante batch lunghi (Malanga 3.960 s, Garlasco wave2 3.071 s) un `clips_wait.py`
rediretto su file può sembrare fermo quando nessun job cambia stato. Inoltre i
report vengono scritti a mano: i numeri possono derivare da fonti diverse e non
sono riproducibili.

## Causa radice

Il polling stampa solo sui cambi di stato (`clips_wait.py:213`). Non esiste un
heartbeat a intervallo fisso che dica “sto ancora lavorando”. Il report finale è
un documento umano, non una proiezione dei JSON verificati.

## Soluzione passo per passo

### 1. Heartbeat ogni 60 secondi

In `wait_jobs`, aggiungere un `last_heartbeat` monotonic clock:

```python
if elapsed - last_heartbeat >= 60:
    print_fn(
        f"[{now_iso()}] heartbeat batch={len(all_specs)} "
        f"done={len(done)} running={len(running)} deferred={len(deferred)}"
    )
    last_heartbeat = elapsed
```

Il messaggio va emesso anche se non ci sono cambi di stato. Non deve contenere
token né URL firmati.

### 2. Separare retry, deferral e recupero consegna

Nel log e in `wait-result.json`, usare tre contatori distinti:

| Contatore | Significato |
|---|---|
| `retry_count` | Tentativi di job spesi |
| `deferred_count` | Rientri da `job_deferred`, zero retry spesi |
| `delivery_reconciled` | Snapshot Drive/indice riusciti |

Oggi questi concetti sono mescolati nei messaggi `RETRY_WAIT`. La separazione
è necessaria per capire se i 225 deferral sono sani.

### 3. Progresso selettivo da `/full`

Il client ha già un metodo `full` (`clips_wait.py:141`). Usarlo solo per job in
`RUNNING` e solo ogni N poll per non caricare l'API. Leggere l'ultimo evento
`progress` e mostrare la fase, senza stampare payload.

### 4. Formato di monitoraggio target

```text
[09:20:00] Batch Malanga
Jobs       11 total | 4 done | 6 running | 1 deferred
Segments   216/428  | 50.5%
Drive      198/428
Index      194/428
Receipts   216/216 verified
Failures   0
Last event Extracting clips 18/40
```

Ogni numero deve venire da `sources.json`, job result, `finalize-result.json` o
`verify-result.json`. Se un dato non è disponibile, stampare `n/d` invece di
indovinare.

### 5. Generatore di report

Aggiungere `clips_report.py` invocato da CP-11 fase 12:

```text
python3 ops/tools/clips_report.py \
  --job-dir <dir> --output REPORT.md
```

Sezioni generate: scope, conteggi, policy, esecuzione, verifica finale,
provenance delle ricevute, anomalie residue. Nessun link firmato.

### 6. Non cambiare i report storici

I `REPORT.md` dei sei batch restano come sono. Il generatore vale solo per i
nuovi batch e produce un `REPORT.generated.md` affiancato, da confrontare.

## Test obbligatori

`ops/tools/tests/test_clips_wait_heartbeat.py`:

1. Con `sleep_fn` e `clock_fn` fake, heartbeat emesso ogni 60 s.
2. Nessun heartbeat duplicato nello stesso tick.
3. Contatori retry/deferred/distinti.
4. `/full` chiamato solo per job RUNNING.
5. Report generato con conteggi identici ai JSON sorgente.

```bash
python3 -m pytest ops/tools/tests/test_clips_wait_heartbeat.py -q
```

## Criteri di chiusura

- [ ] Heartbeat verificabile in un batch reale.
- [ ] retry/deferred/delivery separati.
- [ ] Report generato senza numeri manuali.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Il heartbeat va osservato in un batch
reale.

- `ops/tools/clips_wait.py` emette ogni 60s
  `t=...s heartbeat jobs=... done=... running=...` e separa retry, deferral e
  recupero consegna; il result include `deferred_count`.
- `ops/tools/clips_report.py` genera `REPORT.generated.md` solo dagli
  artifact JSON, senza numeri manuali.
- Verifica: `python3 -m pytest ops/tools/tests/test_clips_batch_and_observability.py -q`
  → **passed**.

**Rimane da fare:** confermare il heartbeat in un wait reale e confrontare il
report generato con i report storici (che non vanno riscritti).

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** APERTO · P2 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Il heartbeat va osservato in un batch reale.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
