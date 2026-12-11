# 23 — Test Argos concorrente flaky: la telemetria viene scritta dopo la risposta

**Data:** 2026-12-11
**Priorità:** **P1 operativo** (fa fallire `make verify-main` in modo intermittente e blocca i push)
**Repo:** `PipelineGen` (`refactored/`)
**File:** `internal/capabilities/translation/argos_server_translator_test.go`
**Stato:** **RISOLTO** il 2026-12-11 (test-only, 25 esecuzioni verdi).

---

## 1. Sintomo

`make verify-main` è fallito con:

```
--- FAIL: TestArgosServerTranslator_TranslatesConcurrently (1.23s)
    argos_server_translator_test.go:384: peak concurrent in-flight translate
    requests = 0, want >= 2 (fan-out is serialised)
FAIL github.com/Marcuss-ops/PipelineGen/internal/capabilities/translation 9.401s
```

Eseguendo il solo test, passava 3/3 volte. Il fallimento compariva solo nella
suite completa, cioè quando la macchina è sotto carico.

## 2. Causa

Lo stub Python (`stubArgosTelemetryBody`) registrava la riga di telemetria nel
blocco `finally`, **dopo** aver inviato la risposta HTTP:

```python
try:
    ...
    self._json(200, {...})       # il client Go riceve la risposta qui
finally:
    _record("translate %d" % current)   # la riga viene scritta dopo
```

Il test Go fa `wg.Wait()` e legge subito il file. Sotto carico il thread Python
non ha ancora eseguito `_record`, quindi il file non contiene alcuna riga
`translate N`: `peak` resta `0` e il test accusa erroneamente una serializzazione
del fan-out.

Non è un bug del traduttore: il contatore `current` era già corretto all'ingresso
della richiesta. È un race tra la risposta HTTP e la scrittura della telemetria.

## 3. Procedura di risoluzione (applicata)

In `stubArgosTelemetryBody`, dentro `do_POST`:

1. Incrementare `_inflight` e calcolare `current` come prima.
2. Chiamare `_record("translate %d" % current)` **prima** di `self._json(...)`,
   così quando il client riceve la risposta la riga è già stata scritta e
   chiusa (la funzione apre/chiude il file a ogni record).
3. Lasciare nel `finally` solo il decremento di `_inflight`; il decremento deve
   avvenire anche se la risposta fallisce.

Forma corretta:

```python
with _lock:
    _inflight += 1
    current = _inflight
_record("translate %d" % current)
try:
    ...
    self._json(200, {...})
finally:
    with _lock:
        _inflight -= 1
```

Nessuna modifica al codice di produzione: l'adapter e il semaforo di
concorrenza restano invariati.

## 4. Verifica eseguita

```bash
cd refactored
go test -count=20 ./internal/capabilities/translation/ \
  -run 'TestArgosServerTranslator_(TranslatesConcurrently|NoHealthProbePerCall)'
# ok  .../translation  70.446s

go test -race -count=5 ./internal/capabilities/translation/ \
  -run 'TestArgosServerTranslator_(TranslatesConcurrently|NoHealthProbePerCall)'
# ok  .../translation  19.207s
```

```
$ make verify-main
✅ Architecture verification passed
verify-clean-build: OK (tracked archive builds)
batch verify: 1 ledger(s) OK
✅ verify-main passed
EXIT=0
```

Eseguito su un clone pulito al commit `44e894a64` (che contiene il fix
`5ee1cf06e`).

## 5. Criteri di accettazione

- [x] La telemetria è scritta prima della risposta HTTP.
- [x] Il decremento di `_inflight` resta nel `finally`.
- [x] 20 esecuzioni normali + 5 con `-race` verdi.
- [x] `make verify-main` verde su un albero pulito (`44e894a64`, `EXIT=0`).

## 6. Cosa NON fare

- **NON** aumentare il timeout o il numero di richieste per "stabilizzare" il
  test: nasconderebbe il race invece di eliminarlo.
- **NON** sostituire il barrier di concorrenza con un `sleep` fisso: il barrier
  è già la parte deterministica del test.
- **NON** toccare `ArgosServerTranslator` o il semaforo: il fan-out era
  corretto; era la misura a essere scritta in ordine sbagliato.
