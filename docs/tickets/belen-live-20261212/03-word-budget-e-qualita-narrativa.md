# 03 — Target 8.500 parole vs 5.600–6.200 reali: budget e qualità narrativa

**Data:** 2026-12-12
**Priorità:** P1
**Area:** `refactored/` payload
`ops/jobs/belen_stefano_20261211/01-...generate.json`,
`internal/capabilities/scripts/speech_profiles.json`,
`internal/capabilities/scripts/` (stima durata e validazione testo),
`internal/capabilities/scripts/runner_scene_text_generation.go`
**Stato:** APERTO — payload aggiornato (modello `glm-5.3:cloud`, tone
narrativo), misura live mancante
**Evidenza:** 5 video finali del 2026-12-11 (`076f8363`, `ff66ce2a`,
`df390773`, `0a8a154d`, `d935e35d`), 31–34 minuti, 5.613–6.203 parole su
`target_words: 8500`.

## 1. Sintomo

Il payload dichiara:

```json
"script_params": {
  "target_words": 8500,
  "min_words": 6500,
  "min_duration_ms": 1800000,
  "max_duration_ms": 3000000
}
```

Ma i cinque video definitivi hanno prodotto **5.613–6.203 parole**, cioè il
26–34% sotto il target, e sono comunque rientrati nei 31–34 minuti. Il modello
ha riempito il divario con frasi lunghe e ripetitive; gli overlay hanno
ereditato frasi da 15–29 parole, incompatibili con i template
`short-phrase-*`.

Esempio reale dall'apertura di `076f8363`:

> "Le indiscrezioni diffuse da RDS il 1 dicembre 2026 riguardo a Belén
> Rodríguez e Sanremo 2027, insieme alle voci sulle decisioni di Stefano De
> Martino, non hanno ricevuto commenti da parte dei due, restando dunque non
> confermate e senza dimostrare alcuna riconciliazione. La narrazione che segue
> si concentra sui fatti documentati, distanziandosi dalle speculazioni."

Tre problemi in due frasi: registro notarile, meta-commento ("la narrazione
che segue"), 45+ parole. Non è un problema del solo modello: è il contratto
del payload che chiede 8.500 parole a un modello piccolo su brief brevi.

## 2. Cosa è già cambiato (non rifare)

- Il payload 01 ora usa `model: glm-5.3:cloud`, non `gemma4:e4b`.
- `tone`: "documentario narrativo, sobrio, empatico e rigorosamente
  fattuale".
- `source.guidelines`: "Voce narrante naturale e colloquiale ma precisa; usa
  frasi con ritmo e lunghezze variate, evita formule notarili e ripetizioni".
- `tts_rate: "1.1x"`.
- `cross-repo-waste-audit` / `belen-stefano-postmortem-20261211/11` hanno già
  chiuso la stima WPM nel codice (`speech_profiles.json`), ma **non** la
  calibrazione live del target.

Quindi il ticket non è "riscrivere il prompt": è rendere il budget
**derivato dalla durata** e verificabile prima del TTS.

## 3. Procedura completa

### Passo A — Misurare il WPM reale dei 5 job

Per ogni job, prendere `script.json` (o il testo nel risultato) e la durata
audio finale:

```bash
cd refactored
for id in 076f8363 ff66ce2a df390773 0a8a154d d935e35d; do
  d="/var/tmp/pipelinegen/pipelinegen/jobs/job_*_$id/output"
  echo "--- $id"
  find $d -maxdepth 1 -type f \( -name 'script.json' -o -name 'final_audio.m4a' \) -print
done
```

Con `jq` e `ffprobe`:

```bash
words=$(jq '[.sections[].text | splits("\\s+") | length] | add' script.json)
dur=$(ffprobe -v error -show_entries format=duration -of csv=p=0 final_audio.m4a)
python3 -c "print($words / ($dur/60))"
```

Se i file non esistono più, usare i valori già misurati nel postmortem:
5.613–6.203 parole / 31–34 min ≈ **170–185 parole/minuto effettive** a 1.1x.
Confrontare con `speech_profiles.json`; se lo scarto è >5%, aggiornare il
profilo italiano e aggiungere il test.

### Passo B — Derivare `target_words` dalla durata

Regola unica, niente numeri magici:

```text
target_words = round(target_minutes * wpm * rate_multiplier)
             - words(intro) - words(outro)
```

Per un target di 36 minuti, 180 wpm, 1.1x: `36 * 180 * 1.1 ≈ 7.128` parole
totali, meno intro/coda. Il valore va calcolato nel builder o nel preflight,
non scritto a mano nel payload. Il payload può dichiarare solo
`target_duration_ms`; `target_words` diventa un valore derivato e loggato.

Se per compatibilità il campo resta, il preflight deve verificare:

- `target_words` è entro ±10% dal valore derivato;
- `min_words` ≤ `target_words`;
- la durata stimata (`target_words / wpm / rate`) è dentro
  `[min_duration_ms, max_duration_ms]`.

In caso contrario: `error` `WORD_BUDGET_INCONSISTENT`, non warning.

### Passo C — Impedire le frasi che rompono gli overlay

Nel validatore del testo generato (dopo la scena, prima del TTS):

1. `max_sentence_words: 22` (errore se una frase supera 28).
2. `banned_phrases`: "la narrazione che segue", "in conclusione", "è
   importante sottolineare", "va precisato che", "nel prosieguo".
3. `repeated_ngram_ratio`: se un 8-gramma compare più di 2 volte, warning.
4. `meta_commentary_ratio`: se più del 5% delle frasi parla del testo invece
   dei fatti, errore.

Queste soglie vanno nel payload o in `script_params`, con default nel codice,
così valgono per Totti/Tyson/Merkel senza regole per nome.

### Passo D — Allineare le guideline al registro narrativo

Sostituire le formule difensive con istruzioni positive:

- "Racconta i fatti come una scena: chi, cosa, quando, perché."
- "Attribuisci le indiscrezioni una volta, poi prosegui."
- "Vietato commentare la struttura del video."
- "Ogni scena deve contenere almeno un dettaglio concreto (data, luogo,
  dichiarazione, evento)."

Mantenere la distinzione fatti/indiscrezioni, ma una volta per video, non in
ogni scena.

### Passo E — Verifica pre-TTS

Il preflight deve stampare:

```text
duration_estimate_ms=...
target_words=...
wpm=...
rate=1.1x
word_budget_delta=...%
```

Se `duration_estimate_ms` è fuori `[min_duration_ms, max_duration_ms]`, il job
non parte. Questo evita il caso "52 minuti proiettati" già visto.

## 4. Test

1. `TestDerivedWordBudgetFromDuration`: 36 min, 180 wpm, 1.1x → 7.128 ± 1.
2. `TestPreflightRejectsWordBudgetOutsideDerivedRange`: target 8.500 con
   durata 30 min → `WORD_BUDGET_INCONSISTENT`.
3. `TestSentenceLengthValidator`: frase da 29 parole → errore con scena e
   offset.
4. `TestBannedMetaPhrases`: "la narrazione che segue" → errore.
5. `TestEstimatorHonorsRate`: già presente in
   `TestEstimateAppliesThePayloadRateMultiplier`; estendere a 1.1x e 1.2x.

## 5. Criteri di accettazione (canary 01)

- [ ] Durata finale 30–45 min.
- [ ] Parole entro ±10% dal target derivato.
- [ ] P95 lunghezza frase ≤ 22 parole; nessuna frase > 28.
- [ ] Zero occorrenze di "la narrazione che segue" e delle altre frasi vietate.
- [ ] Almeno un dettaglio concreto per scena (data/luogo/evento).
- [ ] Il preflight mostra `word_budget_delta` e la stima, e il job parte solo
      se è dentro i limiti.
- [ ] Output del preflight e del validatore incollati nel ticket.

## 6. Rollback

Se il nuovo validatore blocca un testo legittimo, la soglia si corregge nel
payload (non nel codice) e si registra il motivo. Non disattivare il
validatore con un flag globale: sarebbe la stessa classe di
`explicit_only` che ha spento le immagini.

## 7. Dipendenze

- Ticket 01 e 02: senza job non c'è misura.
- Ticket 05: le frasi lunghe sono anche la causa dei template
  `short-phrase-*` sbagliati.
- `belen-stefano-postmortem-20261211/11`: chiuso nel codice, questo è il
  seguito live.
