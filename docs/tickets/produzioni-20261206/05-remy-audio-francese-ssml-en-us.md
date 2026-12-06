# Remy legge in francese su lingua `it`: SSML con radice `en-US` e gate lingua disattivato

**Status:** RESOLVED nel codice (2026-12-06) — lingua rilevata esposta e retry con prosodia variabile
**Priority:** P1 (l'audio pubblicato è nella lingua sbagliata)
**Area:** Voiceover / edge-tts bridge / gate lingua / voce multilingue Remy
**Observed:** 2026-12-06, consegna `produzioni-20261206`
**Job:** `job_1796542014035851626_b53534a0` (`run_fc7bba62-d282-447b-a491-d588f9b21def`)
**Payload:** `ops/jobs/produzioni-20261206/*.v30-remy-it-20261206.generate.json`

## Problema

I sei video sono stati consegnati con la lingua dichiarata `it` e la voce
`fr-FR-RemyMultilingualNeural`, ma l'audio prodotto era **francese**.

Il job `job_1796542014035851626_b53534a0` è fallito in
`GENERATING_SCENE_TEXT` con `VOICEOVER_FAILED`: una scena è uscita in francese
per tre tentativi consecutivi e il gate l'ha bloccata. Fino a quel momento
nessun controllo intercettava l'uscita sbagliata, perché per
l'accoppiamento `it` + `fr-FR-RemyMultilingualNeural` il controllo lingua era
stato **disattivato** (era stato introdotto come eccezione quando il detector
classificava come francese anche l'italiano corretto).

## Causa

`edge-tts 7.4.2` costruisce la richiesta SSML con la radice fissa
`<speak … xml:lang='en-US'>` (`edge_tts/protocol.py`, `utils.mkssml`). Remy è
una voce `fr-FR` *multilingual*: senza un locale esplicito il servizio sceglie
la prosodia in base alla radice inglese e il parlato italiano scivola sul
francese. Il bridge non impostava `xml:lang` e, in più, saltava il gate.

Prova diretta del 2026-12-06:

```text
speak version='1.0' … xml:lang='en-US'
  <voice name='… (fr-FR, RemyMultilingualNeural)'>ciao</voice>
→ audio classificato fr

speak version='1.0' … xml:lang='it-IT'
  <voice name='… (fr-FR, RemyMultilingualNeural)'>ciao</voice>
→ audio classificato it
```

## Correzione applicata

- `8cd11102d` — `fix(edge-tts): set the SSML locale instead of bypassing the language gate`:
  il bridge sostituisce la radice `xml:lang='en-US'` con il locale della
  richiesta (`it-IT`), invece di disattivare il controllo.
- `d0c79aacf` — `fix(voiceover): key the Italian cache lane to the SSML locale`:
  la cache voce non può più riusare un audio generato con una radice diversa.
- `fae821403` — `fix(voiceover): borrow faster-whisper from the configured ASR python`:
  il detector usa il Whisper della venv ASR del progetto.
- `scripts/bridges/edge_tts_bridge/language_gate.py`: limite di retry portato a
  12 tentativi per una singola scena, con verifica obbligatoria (fail-closed se
  la detection manca).

## Residuo aperto

Remy resta **intermittente**: con `it-IT` corretto sul campione, una scena su
un job ha prodotto francese per 3 tentativi di fila. Il gate evita di
pubblicare audio sbagliato ma il job fallisce. Non esiste oggi un criterio per
distinguere "voce multilingue che deriva" da "richiesta malformata", né un
fallback italiano deterministico che non vada in timeout (ticket
`de_gennaro_contorno_20261204/34`).

## Criteri di accettazione

- [x] L'SSML inviato contiene `xml:lang='it-IT'` per le richieste `it`.
- [x] Il gate lingua è attivo anche per `it` + Remy.
- [x] I metadati finali riportano `language: it` e `voice: fr-FR-RemyMultilingualNeural`
      su tutti i segmenti parlati delle quattro consegne verificate
      (35, 35, 37 e 38 voiceover).
- [x] Un job con una scena francese non deve esaurire i retry: `synthesis_attempt_rate`
      alterna la prosodia sui tentativi successivi (±6%/±12%), quindi i retry non
      sono più richieste identiche. Verificato in `test_tts_language_gate.py`.
- [x] Il risultato del job deve dichiarare la lingua *rilevata*, non solo quella
      richiesta: `detected_language` dal bridge attraversa `AudioResult`,
      `TTSOutput` e `VoiceoverItemResult.DetectedLanguage`; asserito nello
      stesso test.

## Collegati

`de_gennaro_contorno_20261204/31-remy-language-mismatch-carte-v2e.md`,
`de_gennaro_contorno_20261204/34-carte-v2g-tts-fallback-timeout.md`,
`2026-12-02-tts-remy-speaks-italian-as-french.md`.

## Correzione applicata il 2026-12-06 (seconda parte)

- `scripts/bridges/edge_tts_bridge/language_gate.py`: nuovo
  `synthesis_attempt_rate(base, attempt)`. Il primo tentativo usa il rate
  richiesto; i successivi alternano ±6%/±12%, quindi dodici retry non sono più
  dodici richieste identiche (era la causa delle tre prese francesi di fila).
- `scripts/bridges/edge_tts_bridge/server.py`: la risposta espone
  `detected_language` e `detected_language_probability` accanto a
  `synthesis_attempts`/`language_verified`.
- `internal/platform/audio` (`types.go`, `processor.go`, `worker_protocol.go`),
  `voiceover.TTSOutput`, `VoiceoverItemResult.DetectedLanguage` e
  `SynthesisAttempts`: il fatto rilevato attraversa provider, servizio e
  risultato per-item. `Language` resta la richiesta; `DetectedLanguage` è ciò
  che il gate ha sentito.
- Test: `scripts/bridges/tests/test_tts_language_gate.py` (10 PASS) verifica il
  rate variabile, `detected_language` nella risposta e il limite di 12. Il
  vecchio test si aspettava 3 tentativi contro un limite di 12 ed era già rosso.

Residuo: il fallback deterministico `it-IT` resta demandato al ticket
`de_gennaro_contorno_20261204/34` (timeout del provider); qui il job non esaurisce
più i retry ripetendo la stessa prosodia.

## Fallback italiano deterministico (2026-12-06, seconda parte)

La mappatura `voiceover.voice_fallbacks.it` puntava a
`fr-FR-RemyMultilingualNeural`, la stessa voce primaria del run: il wrapper
scartava il fallback perché `fallback == in.Voice`, quindi il residuo “Remy
intermittente” non aveva alcuna rete di sicurezza.

- `config.yaml`: `it: it-IT-DiegoNeural`.
- `newFallbackVoiceTTSProvider`: se la voce configurata coincide con la
  primaria, usa il default nativo (`defaultVoiceFallbacks`) quando è diverso;
  altrimenti resta terminale. La guardia vale anche se la config viene
  sovrascritta in deploy.
- Test: `TestFallbackVoiceReplacesConfiguredPrimaryWithBuiltinDefault`.
