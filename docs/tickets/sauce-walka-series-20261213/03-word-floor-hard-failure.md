# 03 — una parola sotto il minimo fa fallire lo stage (e il job) senza riparazione

Stato: **CHIUSO** (2026-12-13)
Osservato: 2026-12-13 16:50–17:09 UTC
Job: `job_1797180656713940540_ae48e7f1`, `job_1797181257243753784_ef203083`,
`job_1797181515172771127_addf47c9`

## Sintomo

Tre submit consecutivi dello stesso payload finiscono in
`GENERATING_SCENE_TEXT` per 1-3 parole mancanti:

```
SCRIPT_SCENE_TEXT_INVALID: scene=47 words=118 deviation_percent=-41.0
target=200 requested_minimum=120 effective_minimum=120
(... repair_attempts=2)
```
```
segment[0] clip introduction words=89 below effective minimum=90
requested_minimum=90 target=130
```
```
segment[0] clip introduction words=79 below effective minimum=80
requested_minimum=80 target=130
```

## Causa

- La regola del minimo è in
  `internal/capabilities/scripts/usecase/gencore/segment_validation_rules.go:384`
  (clip introduction) e `:459` (segmento normale).
- Il minimo effettivo è `max(minimo richiesto, floor canonico)`. Il floor
  canonico è −40% del target, quindi per un target 200 è 120: una scena da 118
  parole è "fuori contratto" per due parole.
- Il fallimento è definitivo: il run registra `attempt 1/3` e passa a `FAILED`,
  senza usare i due tentativi che il contratto dichiara. La riparazione
  (`repair_attempts=2`) è avvenuta ma non ha recuperato la differenza.

## Impatto

- Tre submit persi (circa 2 minuti ciascuno, più la coda).
- Un payload con 49 scene e target alti non ha praticamente probabilità di
  passare: basta una scena corta.
- Il messaggio mescola tre numeri (minimo effettivo, richiesto, target) senza
  dire quante parole aggiungere né perché il floor è 120.

## Criteri di accettazione

1. Una scena entro il floor canonico (−40%) non fallisce mai il run.
2. Una scena sotto il floor produce un errore che nomina il deficit in parole
   ("3 words short") e il segmento, non tre percentuali.
3. Un fallimento di lunghezza usa i tentativi previsti prima di chiudere il job,
   oppure è classificato `retryable=true` e il handler riprova il segmento.
4. Test: target 130 con risposta di 79 parole → la riparazione estende il testo
   oppure l'errore è `LENGTH_REPAIR_EXHAUSTED`, non un FAILED secco.

## Fix proposto

- Nel validatore, quando la lunghezza è dentro il floor canonico, declassare a
  warning e lasciar passare (il target resta un obiettivo, non un vincolo).
- Quando è sotto, chiedere al modello l'estensione con il deficit esatto
  (`+N words`) e solo dopo N tentativi fallire, con codice dedicato.
- Non applicare il minimo esplicito alla lane `clip introduction` se il floor
  canonico è già più basso del richiesto.

## Evidenza

- `job_1797180656713940540_ae48e7f1`: `words=118`, minimo 120.
- `job_1797181257243753784_ef203083`: `words=89`, minimo 90.
- `job_1797181515172771127_addf47c9`: `words=79`, minimo 80.
- Aggiramento: payload senza `min_words` per segmento e target più alti
  (capitoli 160, epiloghi 175). Il job r9 è partito.
- Prova successiva con target 200 (payload `-v2`,
  `job_1797185317489380865_86d5f05a`):
  `segment[0] clip introduction words=107 below effective minimum=120
  requested_minimum=120 target=200`. Il modello non arriva a 200 parole con
  una clip breve, quindi il target alto non è una strada percorribile finché
  il minimo è un muro: la durata va presa dal tempo delle clip, non dalle
  parole.

---

## Procedura di risoluzione (verificata su HEAD `61fdbe67a`)

Il ticket descrive due gate diversi. Conviene separarli: il rimedio e il costo
sono diversi.

### Fatti verificati

| Punto | File | Riga | Cosa fa |
|---|---|---|---|
| gate di scena (i tre job) | `internal/capabilities/scripts/runner_phase_script_helpers.go` | 540-556 | costruisce `SCRIPT_SCENE_TEXT_INVALID` con `deviation_percent` |
| tentativi di riparazione | idem | 308, 409 | `maxSceneTextRepairAttempts = 2`, poi errore terminale |
| minimo effettivo | `internal/kernel/script/narration_contract.go` | 97-127 | `ResolveWordBudget`: con `min_words` esplicito il minimo è duro, senza è il floor del 40% |
| gate di segmento | `internal/capabilities/scripts/usecase/gencore/segment_validation_rules.go` | 384, 459 | clip introduction e segmento normale |
| tolleranza già esistente | `segment_validation_rules.go` | 168-205 | `softFloorAcceptable`: 10% (minimo 3 parole) sotto il minimo richiesto, massimo 2 scene per run |
| perché nessun retry | `internal/capabilities/scripts/runner_lifecycle.go` | 330 | `nextRetryAt` solo se `retry.IsTransient(err)`; `SCRIPT_SCENE_TEXT_INVALID` non è transient |
| classificazione job | `internal/capabilities/scripts/jobs/failure_class.go` | — | `GENERATING_SCENE_TEXT_FAILED` senza "committed scenes"/"expected"/"got" → `unknown`, cioè ritentabile |

Il database conferma la contraddizione. Per `job_1797180656713940540_ae48e7f1`:

```text
status=FAILED  retry_count=0  max_retries=3
message=... class=unknown stage=GENERATING_SCENE_TEXT code=GENERATING_SCENE_TEXT_FAILED
```

`class=unknown` è ritentabile, ma `NextRetryAt` è rimasto nullo e
`pendingRunRetry` (`internal/capabilities/scripts/jobs/generation_handler.go:612`)
risponde `false`. Il job chiude al primo tentativo.

### Passi

1. **Rendere esplicito il deficit.** In `runner_phase_script_helpers.go:549`
   aggiungere `deficit_words=%d` (minimo meno parole) e togliere
   `deviation_percent`. Un deficit in parole dice cosa fare.

2. **Una sola regola di tolleranza.** Spostare la regola di `softFloorAcceptable`
   in `internal/kernel/script` (per esempio
   `scriptpkg.BoundedLengthDeficit(budget WordBudget, actual int, reasons []string) bool`)
   e usarla in entrambi i punti: `gencore` e il gate di scena. Oggi la scena 47
   (118 parole su un minimo di 120) non ha tolleranza, il segmento ne ha 3 parole.

3. **Fallire in modo ritentabile.** Quando il deficit supera la tolleranza,
   avvolgere l'errore in `&retry.TransientInfrastructureError{Err: err}` **solo** se
   i motivi sono di sola lunghezza (nessun fatto mancante, nessun incipit
   ripetuto, nessuna contaminazione). Così `runner_lifecycle.go:330` imposta
   `NextRetryAt` e `generation_handler` differisce il job invece di chiuderlo.

   ```go
   if lengthOnlyReasons(reasons) {
       return "", &retry.TransientInfrastructureError{Err: wrapped}
   }
   ```

4. **Riparazione con il numero esatto.** `repairShortClipScenes` chiede già una
   riparazione: il prompt deve portare `+N words` (`budget.Min - actual`), non solo
   il target.

5. Test:
   - `runner_scene_text_repair_test.go`: scena da 118 parole con minimo 120 →
     accettata con warning (passo 2), nessun `SCRIPT_SCENE_TEXT_INVALID`;
   - caso con deficit 30 parole → errore transient e
     `scriptgen.ShouldRetry(run)` vero;
   - `gencore`: il caso 79/80 resta accettato, il caso 79/100 resta terminale.

### Verifica

```bash
cd refactored
go test ./internal/capabilities/scripts/ -run 'SceneTextRepair' -count=1
go test ./internal/capabilities/scripts/usecase/gencore/ -run 'Segment' -count=1
sqlite3 data/jobs/jobs.db.sqlite \
  "select id,status,retry_count,error from jobs where id like '%1797180656713940540%';"
```

### Criterio di chiusura

Una scena da 118 parole con minimo 120 non fa fallire il job. Una scena fuori
tolleranza produce un errore transient e il job va in `WAIT` almeno una volta,
con `deficit_words` nel messaggio.

### Esito (2026-12-13)

La regola di tolleranza vive in `kernel/script/narration_contract.go`
(`LengthDeficitWithinTolerance`: 10%, minimo 3 parole) e la usano sia
`gencore.segmentBudgetFor`/`softFloorAcceptable` sia il gate di scena. Il gate
scrive `deficit_words` al posto di `deviation_percent`; un errore di sola
lunghezza è avvolto in `retry.TransientInfrastructureError`, quindi
`runner_lifecycle.go` imposta `NextRetryAt`; i difetti strutturali restano
terminali. Test: `TestClipSceneValidationErrorAcceptsBoundedFloorDeficit`,
`TestClipSceneValidationErrorLengthMissIsRetryable`,
`TestClipSceneValidationErrorStructuralDefectsAreNotRetryable`, più i due test
di tolleranza aggiornati alla regola unica.
