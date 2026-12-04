# TTS Remy: verifica lingua in 503 per `detect_language` su path

**Status:** FIXED in codice (`dda5ea95b`) — deploy post-consegna v2e
**Priority:** P1
**Area:** TTS / Edge bridge / voice language verification
**Observed:** 2026-12-04
**Jobs:** `job_1796392095911651231_22b9d459` (v2c), `job_1796392455690714702_94be8029` (v2d)

## Errore

Ogni sintesi con `fr-FR-RemyMultilingualNeural` per l'italiano restituisce:

```text
synthesize returned 503: voice language verification unavailable:
'str' object has no attribute 'dtype'
```

Il provider Go esaurisce i tentativi sulla voce primaria e ripiega su
`it-IT-DiegoNeural`, che completa correttamente. Il job prosegue, ma la voce
richiesta non viene usata e ogni scena paga tre sintesi fallite prima del
fallback.

## Causa

Il fast path introdotto in `c3c15a2de` chiama:

```python
model.detect_language(audio_path)
```

Alcune versioni di faster-whisper implementano `detect_language` su un array
decodificato, mentre `transcribe()` accetta un path. Il path stringa produce
`AttributeError: 'str' object has no attribute 'dtype'`; l'eccezione non era
nel `except (TypeError, ValueError)`, quindi usciva come 503.

## Correzione

`scripts/bridges/edge_tts_bridge/server.py` cattura anche `AttributeError` e
ricade sul percorso `model.transcribe(audio_path, beam_size=1)`, già usato
prima dell'ottimizzazione. Verificato con un modello finto che solleva
l'eccezione reale: il fallback restituisce `{"language": "it",
"probability": 0.91}`. La suite `gencore` e `go build ./...` restano verdi.

## Limite operativo

Il job v2d è in esecuzione sul processo bridge avviato prima del fix: continuerà
a usare il fallback Diego. Il fix diventa attivo al prossimo riavvio del
servizio, dopo la consegna del job, per non interrompere la sintesi in corso.
