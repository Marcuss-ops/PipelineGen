# Intro a playback fisso: il preflight accetta una finestra più lunga della clip

**Status:** RESOLVED (2026-12-06)
**Priority:** P2 (spreca voce e arricchimento, muore prima del render)
**Area:** Preflight / `items[].intro` / playback fisso
**Observed:** 2026-12-06, job `job_1796563001763706539_cac2682a` (r1)
**Payload:** `ops/jobs/albano_romina_20261206/albano-romina-20261206-5scene-epilogo.generate.json`

## Errore

```text
generate job handler: durable run failed: run=run_694cbd83-… status=FAILED
stage=COMPILING_AUDIO code=COMPILING_AUDIO_FAILED
message=prepare original clip audio failed: scene scene-intro clip
1T7aSDrWLG7BKYhobe7EZfBDIup0jH7Cl fixed playback validation failed:
source window [0,9000]ms exceeds original audio duration 6486ms
```

Il preflight era verde e riportava lui stesso le durate:

```json
"assets": [
  {"clip_id": "1MgBtQhIcws5dz88DoCpAJztAiKxEzFUN", "ok": true, "duration_ms": 13930},
  {"clip_id": "10wcnEocuMZLhH5H_h6ZQRbVe8E5ar6I0", "ok": true, "duration_ms": 14314},
  {"clip_id": "1z9kvesOsVCAKDuqJ6HFyeTZSu7K9B0_m", "ok": true, "duration_ms": 9708},
  {"clip_id": "1rFBJwdESremCYyks_jjlNvFuAJLqpBga", "ok": true, "duration_ms": 12416},
  {"clip_id": "1T7aSDrWLG7BKYhobe7EZfBDIup0jH7Cl", "ok": true, "duration_ms": 6485}
]
```

## Perché è successo

`items[].intro` è una sezione fissa con **una sola** `playback` policy, e la
finestra `[source_in_ms, source_out_ms]` viene applicata a ogni clip della
sezione. Le cinque hook hanno durate molto diverse: la più corta (il ricordo di
Ylenia) misura 6.486 ms, quindi una finestra di 9.000 ms era impossibile da
soddisfare per quella clip — e il compositore lo scopre solo quando prepara
l'audio, dopo che script, arricchimento e TTS sono già stati pagati.

Il preflight risolve ogni clip e ne conosce la durata, ma la confronta solo con
le finestre degli scenari **narrati** (ticket 10, «preflight sui narrati»). Le
sezioni fisse intro/outro restano fuori da quel controllo: è lo stesso difetto
del ticket 10 su un'altra superficie.

## Impatto

- Un job da 6 scene e 2.844 parole di voce muore in `COMPILING_AUDIO` senza
  arrivare al render: la voce può essere già stata sintetizzata.
- L'operatore deve dedurre la finestra corretta dalle durate nel report, senza
  che il gate glielo dica.

## Criteri di accettazione

1. Il preflight rifiuta (422) una finestra fissa di `intro`/`outro` più lunga
   della clip più corta della sezione, citando la clip e la durata.
2. Il controllo copre `source_in_ms >= 0` e `source_out_ms > clip duration`.
3. Una finestra valida per tutte le clip della sezione resta verde.
4. Test di contratto sulla funzione pura, senza router né database.

## Implementazione

- `introFixedWindowErrors` in `internal/kernel/script/intro_window_validation.go`
  (funzione pura: sezione + durate note → errori).
- `handler_preflight.go` la applica alle durate che ha già risolto
  (`assetPreflightCheck.DurationMS`): gli errori confluiscono in `report.Errors`,
  quindi 422 sia in preflight sia su `/generate`.
- Test: `intro_window_validation_test.go` (finestra impossibile, clip senza
  durata misurata, sezione valida) e `handler_preflight_intro_window_test.go`
  (422 nominando la clip).
- Payload: la finestra dell'intro è scesa a 6.000 ms, valida per tutte e cinque
  le hook (la più corta è 6.485 ms). Il job r2
  (`job_1796563267645781886_d01a355c`) supera `COMPILING_AUDIO` e prosegue nel
  render.

## Note

Collegati: [`10-finestra-playback-65200-su-clip-60000.md`](10-finestra-playback-65200-su-clip-60000.md)
— stessa classe di errore sulla superficie «scene narrate». `items[].intro` non
ha mai avuto un controllo di durata: il ticket 10 non lo copriva.
