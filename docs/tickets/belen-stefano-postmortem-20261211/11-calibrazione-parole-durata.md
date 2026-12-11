# 11 — Parole ↔ durata audio non calibrate prima del TTS

**Data:** 2026-12-11
**Priorità:** P1 (run proiettati a 52 minuti e rifatti più volte)
**Area:** `internal/capabilities/scripts` (pianificazione durata),
`payloadcheck` (budget parole), TTS rate
**Stato:** `CHIUSO-CODICE` in `ec003941c`; accuratezza live `APERTA`.

## Aggiornamento 2026-12-11 — cosa è cambiato

- `scripts/calibrate-speech-rate.py` ha misurato **250 run reali** dal DB del
  Producer: `it = 159.65 wpm (n=236)`, `en = 188.25 wpm (n=14)`.
- I profili sono embedded (`speech_profiles.json`), non una formula 150 wpm.
- `EstimateRequestDurationForLanguage` stima prima del TTS e il submit
  confronta `min/target`; la soglia è `> 0.70`.
- `parseTTSRate` applica `"1.1x"` (vedi ticket
  `consolidation-20261211/09`).
- Test verdi su profili, parsing e budget parole.

Residuo: confronto stima vs durata reale su 10 run (ticket
`consolidation-20261211/07`).

## 1. Sintomo

La sessione ha prodotto export da **18:34, 29:31, 30:38, 24:43** e un
tentativo fermato a metà perché proiettato a **52 minuti**. Il target era
un video di ~33–37 minuti. La velocità `1.1×` e le lingue diverse cambiano
il rapporto parole/secondo, ma il payload non aveva una stima.

Inoltre il vincolo `min_words <= 70% target` non era applicato in modo
uniforme: la gate di submission rifiuta `min/target > 0.75` (e `> 0.70` solo
sopra 120 parole), quindi alcuni payload “larghi” passavano e poi
shortfallavano.

## 2. Evidenza verificata

- `segmentBudgetFindings` (`payloadcheck.go:191-235`):
  - archive: `ratio >= 0.80`, oppure `>= 0.70` sopra 120 parole;
  - submission: `ratio > 0.75` o finestra < 25 parole.
- `durationContractErrors` verifica la coerenza dei campi, non la durata
  audio attesa.
- La sessione ha misurato il problema solo dopo il TTS; non c'è una tabella
  WPS per lingua/voce/rate nel repository.
- DB: i job rifatti hanno `tts_ms` da 167 s a 484 s, con proiezioni molto
  diverse a parità di target.

## 3. Causa

1. Nessun modello parole→durata per lingua, voce e `rate`.
2. Il payload dichiara `duration_ms` e `target_words` senza verificarne la
   compatibilità.
3. Il gate `min/target` è una proxy, non una stima della durata.
4. Il batch planner non calcola la durata totale prima di accodare.
5. Le correzioni sono state fatte a mano dopo il TTS, pagando il costo intero.

## 4. Procedura completa

### Passo 1 — Tabella WPS calibrata

Creare `internal/capabilities/scripts/duration_estimate.go` con:

```go
type SpeechProfile struct {
    Language string
    Voice    string
    Rate     float64
    WPS      float64 // parole al secondo a rate 1.0
    PauseMS  int     // pausa media per frase
}
```

Calibrazione:

1. raccogliere 20 run reali per lingua (EN/IT/ES/FR/DE/PL/RU/TR/ID/pt-BR);
2. misurare `audio_ms` e `word_count` da `job_results`;
3. calcolare `WPS = words / (audio_ms/1000)` a rate 1.0;
4. memorizzare mediana e p10/p90 per lingua e voce;
5. committare la tabella con la data e il campione.

### Passo 2 — Stima nel preflight

Per ogni segmento:

```text
audio_ms ≈ (words / WPS / rate) * 1000 + pauses
```

Regole:

- `audio_ms` stimato > `duration_ms * 1.15` → errore
  `SEGMENT_DURATION_OVERFLOW` con segmento, parole, stima e target;
- `audio_ms` stimato < `min_words / WPS` → warning
  `SEGMENT_DURATION_SHORTFALL`;
- somma per item > `output.duration_ms * 1.10` → errore
  `ITEM_DURATION_OVERFLOW`;
- il preflight HTTP deve restituire la stima, non solo il verdetto.

### Passo 3 — Vincolo min/target

- Portare la soglia di submission a `min/target > 0.70` per tutti i segmenti
  con target ≥ 60, non solo sopra 120 parole.
- Lasciare l'eccezione per intro autoriale e `no_voiceover`.
- Il messaggio deve dire quale margine manca:
  `SEGMENT_BOUNDS_TOO_TIGHT ... min=65 target=70 (93%); usa min <= 49 (70%)`.

Test: i payload Contorno v4–v7 (70/65/80) devono essere rifiutati al submit.

### Passo 4 — Planner del batch

Prima di accodare N job:

1. sommare le stime per ogni item;
2. se la somma > `max_batch_minutes`, ridurre il batch o cambiare payload;
3. scrivere la proiezione nel README del job:
   `projected=34m, target=35m, margin=+1m`.
4. Dopo il run, confrontare `projected` con `actual` e aggiornare la tabella
   WPS.

### Passo 5 — Correzione automatica controllata

Se la stima è fuori banda:

- **overflow**: ridurre `target_words` o aumentare `duration_ms`, non
  tagliare il testo a metà frase;
- **shortfall**: aggiungere beats, non allungare le pause oltre il limite
  contrattuale;
- ogni modifica automatica deve essere registrata nel payload report.

## 5. Verifica

```bash
cd refactored
go test ./internal/capabilities/scripts/ -run 'Duration|Word|Budget' -count=1
go test ./internal/capabilities/scripts/payloadcheck/ -run 'WordBudget|Bounds' -count=1
```

Confronto su 10 run storiche:

```text
errore medio |stima - actual| / actual < 10%
p90 < 15%
```

Live: un payload con 52 minuti stimati deve essere rifiutato al preflight,
non dopo il TTS.

## 6. Criteri di accettazione

- [ ] Esiste una tabella WPS per lingua/voce/rate, con data e campione.
- [ ] Il preflight rifiuta overflow e shortfall prima del TTS.
- [ ] `min/target > 0.70` è un errore al submit.
- [ ] Il batch planner scrive la proiezione nel README.
- [ ] L'errore medio della stima è < 10% su 10 run.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Una tabella WPS sbagliata può rifiutare payload validi: partire in
  `warn`, poi `enforce` dopo la calibrazione.
- Non usare la stima per riscrivere il testo: è un gate, non un generatore.
- Le lingue con voci multilingua (Remy) hanno WPS diverse: non usare un
  unico valore globale.
