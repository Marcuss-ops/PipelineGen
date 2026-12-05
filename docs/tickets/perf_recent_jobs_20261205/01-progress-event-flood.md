# Eventi di progress duplicati nel fan-out render

**Status:** CLOSED (2026-12-05, verifica rieseguita)
**Priority:** P3 (rumore operativo + scritture inutili, nessun impatto sul risultato)
**Area:** Script generation / proiezione di stage sul job
**Observed:** 2026-12-04
**Job:** `job_1796412624023136280_cf48e287` (contorno v10), `job_1796411968558849177_aea3a68d` (v9)

## Evidenza

`/api/jobs/{id}/full` del v10, fra le 19:37:43 e le 19:37:46:

```
19:37:43  render 32/38   × 8
19:37:44  render 33/38   × 7
19:37:44  render 34/38   × 2
19:37:45  render 36/38
19:37:45  render 37/38
19:37:46  render 38/38
19:37:48  render 38/38
```

16 eventi identici `render 38/38` (e 15 `32/38`) per **una sola** avanzata del
fan-out. Il job ha 105 eventi totali: circa un sesto è rumore prodotto dal
render.

## Causa

`writeJobStageProgress` (in `runner_stage_heartbeat.go`) è la proiezione
per-unità dello stage render. Il fan-out localizzato certifica molte unità
quasi insieme (cache hit: 21/38 nel Saviano, 76/159 nel v10) e **ogni**
certificazione scriveva un upsert su `job_stage_status` più un evento di
progress con lo stesso `(completed, total)`: la vista del parent è in ritardo
rispetto al fan-out, quindi arriva lo stesso campione più volte.

## Fix

`jobStageState.stageUnitAdvanced(stage, completed, total)` è l'unico punto di
deduplica, sotto `progressMu`: se la coppia è identica all'ultima pubblicata per
QUEL stage la scrittura viene saltata. Non è una perdita di informazione:

- un avanzamento reale cambia la coppia e viene pubblicato;
- un retry riapre lo stage con il contatore ripartito da 0, quindi la coppia
  cambia e viene pubblicato;
- gli stage sono dedupe indipendenti (un campione voiceover non viene soppresso
  perché il render ha la stessa coppia).

## Verifica

`TestWriteJobStageProgressSuppressesRepeatedFanOutSample`
(`runner_stage_progress_test.go`): 16 campioni identici → 1 riga e 1 evento;
avanzata reale → 2; stage riaperto → 3; secondo stage con la stessa coppia → 4.
Con la deduplica disattivata il test fallisce con
`stage rows after 16 identical samples = 16, want 1`, cioè riproduce esattamente
il difetto osservato in produzione.

`go test ./internal/capabilities/scripts/ -run 'TestWriteJobStage|TestJobStage'`:
ok.

## Impatto misurato

- v10: ~31 eventi di progress in meno su 105 (−30%); ogni evento soppresso è
  anche un upsert su `job_stage_status` non eseguito.
- Nessun cambio di semantica: `monotoneProgress` resta l'unico owner della
  monotonia, gli heartbeat continuano a passare da `writeJobProgress`.

## Esito della chiusura (2026-12-05)

**Verifica rieseguita sul worktree corrente.**

```text
$ go test ./internal/capabilities/scripts/ -run TestWriteJobStageProgressSuppressesRepeatedFanOutSample -count=1 -v
--- PASS: TestWriteJobStageProgressSuppressesRepeatedFanOutSample (0.00s)
ok  github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts
```

**Controfattuale eseguito** (non solo il test verde): con `stageUnitAdvanced`
forzato a `return true` — cioè deduplica disattivata — lo stesso test
fallisce esattamente come dichiarato nel ticket:

```text
--- FAIL: TestWriteJobStageProgressSuppressesRepeatedFanOutSample
    runner_stage_progress_test.go:65: stage rows after 16 identical samples = 16, want 1
```

Il file è stato ripristinato byte per byte dopo la prova e il test torna verde:
il test è un oracolo reale del difetto, non una tautologia.
