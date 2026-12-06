# La durata pianificata non è la durata reale: 38–47 minuti dichiarati, 25–30 minuti consegnati

**Status:** RESOLVED (2026-12-06) — stima in preflight e range nel payload
**Priority:** P2 (consegna fuori specifica, scoperta dall'operatore dopo la pubblicazione)
**Area:** Script generation / stima durata / payload / verifica post-render
**Observed:** 2026-12-06, run `produzioni-20261206` (serie `v30`)
**Payload:** `ops/jobs/produzioni-20261206/*.v30-remy-it-20261206.generate.json`

## Problema

La serie `v30` dichiarava durate pianificate di **38,4–47,3 minuti**:

```text
contorno-inchiesta-2026            47.3 min
riina-jr-memoria-familiare         44.4 min
riina-jr-antimafia-potere          41.2 min
gratteri-saviano-racconto-mafie    40.8 min
gratteri-saviano-potere            38.4 min
```

I cinque file consegnati duravano invece **25–30 minuti**. Il requisito era
35–50 minuti: nessun controllo preflight o post-render ha segnalato lo scarto,
che è emerso solo perché l'operatore ha guardato i video.

## Causa

La stima sommava i `duration_ms` dei segmenti come se fossero tutti parlati
alla velocità dichiarata. I 22 estratti sommano davvero 17–22 minuti, ma i
contesti andavano a ~100 parole con finestre assegnate più lunghe, e
l'epilogo copriva solo 4–5 minuti: il calcolo non usava la durata effettiva
del testo (`parole / parole-per-secondo`) né quella reale dei clip.

## Impatto

- Cinque video pubblicati fuori dal range concordato.
- Rilavorazione completa: aggiunti 7–10 clip per video e portato l'epilogo a
  826–960 parole, con nuovo giro di render (63/63, 63/63, 67/67, 69/69).
- La correzione ha richiesto di ricostruire i payload a mano, non un parametro
  di piano.

## Correzione richiesta

1. Nel preflight, stimare la durata da: durata reale dei clip + durata del
   parlato (`words / rate` della voce e `tts_rate`) e confrontarla con un
   range dichiarato (`target_duration_min/max`) presente nel payload.
2. Rifiutare in preflight con un errore che riporti stima, range e segmenti che
   contribuiscono allo scarto.
3. Verificare la durata del file finale (`ffprobe`) prima di marcare la
   consegna come completata e registrarla nel risultato del job.
4. Non usare `duration_ms` pianificati come se fossero audio già sintetizzato.

## Criteri di accettazione

- [x] Un payload che pianifica 40 minuti e produce 27 viene bloccato prima del
      render: `RunMediaPreflight` rifiuta con categoria `duration` quando
      `EstimateRequestDuration` esce dal range
      (`TestPreflightRejectsDurationOutsideDeclaredRange`).
- [x] Il risultato del job espone la durata del file consegnato:
      `local_final_video.DurationUS` (e `final_audio.DurationUS`), misurati dal
      probe canonico, non dai `duration_ms` pianificati.
- [x] Il range richiesto è un campo del payload: `min_duration_ms`/
      `max_duration_ms` in `ScriptSpec`, propagati a `ResolvedGenerationPlan`.

## Note

Le quattro consegne finali misurate sono 35:45, 36:22, 37:07 e 38:41, dentro il
range. Collegato al ticket 06 per il dimensionamento dell'epilogo.

## Correzione applicata il 2026-12-06

- `ScriptSpec` accetta `min_duration_ms`/`max_duration_ms`.
- Nuovo `EstimateRequestDuration` (`capabilities/scripts/duration_estimate.go`):
  somma il parlato reale (testo verbatim, oppure `target_words` convertiti con
  `EstimateSpeechDurationMS` e il rate TTS) e le finestre reali di intro, outro
  e segmenti `no_voiceover`. I `duration_ms` pianificati non sono trattati come
  audio sintetizzato.
- `RunMediaPreflight` rifiuta con categoria `duration` quando la stima esce dal
  range, indicando stima, range e i tre blocchi che pesano di più.
- La durata reale era già registrata: `LocalFinalVideoArtifact.DurationUS` e
  `FinalAudioArtifact.DurationUS` sono misurati con il probe canonico.
- Verifica runtime (2026-12-06, job `job_1796559598165946832_97023ffa`):
  contratto 40–100 s, `canonical_timeline.duration_us` = 43.176.000, risultato
  `SUCCEEDED` con pubblicazione Drive.
- Test: `duration_estimate_test.go` e
  `TestPreflightRejectsDurationOutsideDeclaredRange` (PASS).

## Correzione 2026-12-06 (seconda parte): i narrati non usano la finestra

Il ramo `segment.DurationMS > 0` trattava la finestra editoriale di un segmento
narrato come audio: i contesti v30 (25 parole, 46–80 s) sommavano 38–47 minuti
contro i 25–30 realmente consegnati. Il codice contraddiceva il commento del
file, che prometteva di non fidarsi dei `duration_ms` pianificati.

- `EstimateRequestDuration`: i segmenti narrati usano sempre
  `SourceText`/`TargetWords` a `wordsPerMinute`; solo `NoVoiceover` usa la
  finestra reale. Intro/outro restano finestre fisse.
- `payloadcheck`: `DURATION_CONTRACT_MISSING` (warning al submit) quando un
  narrato dichiara `duration_ms` ma il payload non ha
  `min_duration_ms`/`max_duration_ms`; `DURATION_CONTRACT_INCOMPLETE` e
  `DURATION_CONTRACT_IMPOSSIBLE` sono errori al submit.
- Test: `TestEstimateRequestDurationIgnoresNarratedEditorialWindow`,
  `TestSemanticWarningsFlagsNarratedWindowWithoutDurationContract`,
  `TestSubmissionErrorsRejectsHalfDeclaredDurationContract`.
- Verifica sul payload reale: `payloadlint ops/jobs/produzioni-20261206`
  riporta `DURATION_CONTRACT_MISSING` su v25–v31.
