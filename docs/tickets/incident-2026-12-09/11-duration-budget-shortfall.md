# 11 — Durata violata in silenzio: consegnati video da 5:30 invece di ~30 minuti

**Data:** 2026-12-09
**Priorità:** P1 (violazione del requisito primario dell'operatore)
**Area:** `refactored/internal/capabilities/scripts/payloadcheck/payloadcheck.go`,
`internal/capabilities/script/handler_preflight.go`, `cmd/payloadlint`
**Stato:** RISOLTO NEL WORKING TREE — `DURATION_BUDGET_SHORTFALL` e budget proporzionale; residuo: deploy.

> **Esito 2026-12-09.** `DURATION_BUDGET_SHORTFALL/OVERFLOW/UNPROVEN` sono
> errori del preflight con stima, wpm e deficit in parole. In più
> `runner_duration_budget.go` confronta la durata **misurata** del master
> certificato con `min_duration_ms` prima della consegna Drive e fallisce con
> `DURATION_SHORTFALL_AT_RUNTIME` (classe `FailureDeterministic`, nessun
> retry). Prove: `go test ./internal/capabilities/scripts -run
> TestDurationShortfallAtRuntime`, `./internal/capabilities/script -run
> 'Preflight.*Duration'`.
**Evidenza:** richiesta di 3 video simili a v6 (31:14, 5.756 parole); dopo
`SEGMENT_TARGET_TOO_LARGE` e i timeout LLM l'agente ha ridotto gli script a
~900 parole e consegnato 3 video da 5:30.

---

## 1. Causa

Oggi il contratto di durata è solo **internamente coerente**, non
**realizzabile**:

```go
// payloadcheck.go:339-343
if (spec.MinDurationMS > 0) != (spec.MaxDurationMS > 0) { ... }
else if spec.MinDurationMS > 0 && spec.MaxDurationMS > 0 &&
        spec.MaxDurationMS < spec.MinDurationMS { ... }
```

Manca il confronto tra la durata richiesta (`min_duration_ms`) e la durata
**stimata** dal testo che verrà narrato. Un payload da 900 parole con
`min_duration_ms=1.620.000` (27 min) passa il preflight e produce un video da
5:30. Nessun gate confronta le due cose; l'agente ha ridotto il testo, non la
richiesta, e il sistema non ha obiettato.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — Una stima di durata esplicita e misurabile

Aggiungere in `payloadcheck`:

```go
// NarrationWPM is the calibrated speaking rate at tts_rate=+0%.
// It is a default, not a truth: the preflight reports the value it used.
const defaultNarrationWPM = 165.0 // italiano, voce Remy/Edge

// EstimateNarrationMS returns the expected spoken duration of the payload.
// It counts the words the run will actually narrate:
//   - verbatim: words in source_text
//   - generated: target_words (the runtime budget)
//   - no-voiceover / intro: duration_ms when declared
func EstimateNarrationMS(env *scriptpkg.GenerationEnvelopeV2, wpm float64, ratePercent int) int64
```

Regole:

- `wpm` default `VELOX_NARRATION_WPM` (165), calibrabile per lingua.
- `ratePercent` è il `tts_rate` già normalizzato (`+0%`, `+10%`, `-5%`):
  `effectiveWPM = wpm * (1 + ratePercent/100)`.
- Il conteggio delle parole deve essere lo stesso del validatore di
  `target_words` (nessuna doppia definizione).
- La stima è **per item**, poi sommata; i segmenti `no_voiceover` usano
  `duration_ms` dichiarato, non le parole.

### Passo 2 — Nuovo codice `DURATION_BUDGET_SHORTFALL`

In `payloadcheck.go`, dopo `durationContractErrors`:

```go
estimated := EstimateNarrationMS(env, wpm, ratePercent)
if spec.MinDurationMS > 0 && estimated < spec.MinDurationMS {
    shortfall := spec.MinDurationMS - estimated
    out = append(out, fmt.Sprintf(
        "%s: DURATION_BUDGET_SHORTFALL: il testo narrabile vale ~%d ms ma "+
            "min_duration_ms=%d richiede almeno %d ms in più (stima a %.0f wpm, "+
            "tts_rate=%+d%%). Non ridurre la durata: aumenta le parole, usa "+
            "source_text_verbatim, oppure correggi min_duration_ms.",
        ref, estimated, spec.MinDurationMS, shortfall, wpm, ratePercent))
}
```

Il controllo deve essere **errore 422**, non warning: è una promessa impossibile
già al momento del submit.

### Passo 3 — Esporre la stima nel report

In `preflightReport`:

```json
"duration_budget": {
  "estimated_narration_ms": 330000,
  "requested_min_ms": 1620000,
  "requested_max_ms": 1860000,
  "wpm": 165,
  "tts_rate": "+0%",
  "verdict": "shortfall"
}
```

Così l'operatore vede subito "900 parole ≈ 5:30, richiesti 27:00" senza
leggere il codice d'errore.

### Passo 4 — Riferimento al v6 nel submit operativo

File: `cmd/payloadlint` e `scripts/submit-and-poll.sh`.

Aggiungere `--reference <v6.json>`:

1. Calcola la stima del payload corrente e quella del riferimento.
2. Confronta:
   - durata stimata (deviazione > 20% → blocco);
   - tipo di sorgente stock (pool Drive vs clip fisse);
   - numero di clip intro (deviazione > 20%).
3. Blocca con `REFERENCE_DEVIATION` e un diff leggibile:

```text
payload:   6 scene, 900 parole, ~5:30, stock: 2 clip fisse, intro: 1
riferimento v6: 6 scene, 5.756 parole, ~31:14, stock: pool Drive, intro: 3
deviazioni: durata -82%, stock pool assente, intro -2
```

4. `--allow-deviation` esiste solo per un override esplicito, registrato nel
   log del comando; non è un default.

### Passo 5 — Guardia sul runtime

Il preflight non basta: un payload può essere modificato dopo. Aggiungere in
`gencore` un check a fine generazione:

- se `min_duration_ms > 0` e la durata audio misurata è inferiore, il job
  fallisce con `DURATION_SHORTFALL_AT_RUNTIME` **prima** dell'upload Drive;
- il messaggio riporta durata misurata, richiesta e fase.

Questo evita di consegnare un video sbagliato anche quando il preflight è
stato aggirato.

### Passo 6 — Test

```bash
cd refactored
go test ./internal/capabilities/scripts/payloadcheck -run 'Duration' -count=1
go test ./internal/capabilities/script -run 'Preflight.*Duration' -count=1
go test ./cmd/payloadlint -count=1
```

Casi:

- 900 parole, `min_duration_ms=1.620.000` → `DURATION_BUDGET_SHORTFALL`;
- 5.700 parole, stesso min → verde;
- 900 parole verbatim (900 parole reali) → stesso verdetto (non è la modalità
  a salvare, è il conteggio);
- `tts_rate=+20%` → la stima scende e il verdetto peggiora (corretto);
- `--reference v6.json` con payload ridotto → `REFERENCE_DEVIATION`;
- nessun `min_duration_ms` → warning `DURATION_CONTRACT_MISSING` (già
  esistente), non errore.

---

## 3. Criteri di accettazione

- [ ] Nessun payload con testo insufficiente può essere sottomesso con
      `min_duration_ms` dichiarato.
- [ ] Il preflight mostra la stima e il delta, con wpm e tts_rate usati.
- [ ] Il submit con `--reference` blocca le riduzioni >20% di durata, stock e
      intro.
- [ ] Un job che produce audio più corto del minimo fallisce prima della
      consegna Drive.
- [ ] La formula è una sola, usata da preflight, payloadlint e runtime.

## 4. Rischi

- **Rischio:** la stima WPM è imprecisa per lingua/voce. **Mitigazione:**
  default calibrato, valore riportato nel report, override
  `VELOX_NARRATION_WPM`; la stima serve a bloccare scarti enormi (5:30 vs
  27:00), non a misurare al millisecondo.
- **Rischio:** falsi blocchi su payload sperimentali. **Mitigazione:**
  il controllo si attiva solo con `min_duration_ms` dichiarato; l'override
  esiste ed è loggato.
