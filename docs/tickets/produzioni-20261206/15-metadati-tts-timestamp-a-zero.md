# Metadati TTS: `tts_started_at` e `tts_completed_at` restano a `0001-01-01` anche con voiceover presente

**Status:** RESOLVED — timestamp popolati e omessi quando assenti
**Priority:** P3 (osservabilità / audit)
**Area:** Script result / voiceover metadata
**Observed:** 2026-12-06, verifica finale delle quattro consegne
**Job:** `job_1796551367689501171_b283b420`,
`job_1796551421966115826_012a213c`,
`job_1796551421974188033_bd22ecc9`,
`job_1796551421982097826_6cd56637`

## Problema

Nei risultati dei job ogni scena riporta:

```json
"tts_started_at": "0001-01-01T00:00:00Z",
"tts_completed_at": "0001-01-01T00:00:00Z"
```

anche quando la stessa scena contiene un voiceover completo:

```json
"voiceover": {
  "it": {
    "id": "36ac2ea2835d5dc6eb6586d03900a48b",
    "file_path": ".../…_contesto-01_it.mp3",
    "duration": 9.432,
    "timing": {
      "provider": "edge-tts",
      "language": "it",
      "voice": "fr-FR-RemyMultilingualNeural",
      "duration_us": 9432000,
      "words": [ … ]
    }
  }
}
```

Conteggio delle quattro consegne: 35, 35, 37 e 38 voiceover, tutti con i due
timestamp a zero e nessuna scena con un valore popolato.

## Impatto

- Non si può ricostruire la latenza TTS dal risultato del job: resta solo la
  timeline degli eventi.
- Un audit della voce (`provider`, `voice`, `language`) funziona, ma la durata
  del passo TTS no.
- I campi a zero possono essere letti come "TTS non eseguito", che è falso.

## Correzione richiesta

1. Popolare `tts_started_at`/`tts_completed_at` alla sintesi del voiceover
   (per scena e per lingua).
2. Se il dato non è disponibile, omettere i campi o usare `null`, non il valore
   zero di `time.Time`.
3. Aggiungere un test che, dato un voiceover, verifichi i due timestamp
   valorizzati e `completed >= started`.

## Criteri di accettazione

- [x] Dopo una consegna, ogni scena con voiceover ha timestamp non nulli:
      `markSceneTTSWindow` popola le finestre per lingua nel path batch
      (`TestMarkSceneTTSWindowUnionsLanguageWindows`).
- [x] Nessun campo data a `0001-01-01` nel risultato: i campi usano `omitzero`,
      quindi uno zero viene omesso (`TestSceneTTSTimestampsAreOmittedWhenUnset`).
- [x] Test di regressione sul mapping del risultato: `scene_tts_window_test.go`.

## Correzione applicata

`markSceneTTSWindow` popola `tts_started_at`/`tts_completed_at` nel path batch;
i campi del contratto usano `omitzero` invece di `omitempty`, così uno zero non
viene più serializzato come `0001-01-01`. Test `scene_tts_window_test.go`.

Verifica runtime (2026-12-06): le tre scene del job
`job_1796559598165946832_97023ffa` riportano timestamp reali, con
`completed > started` e nessun `0001-01-01`.
