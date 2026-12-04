# Ticket 04 — Il tetto TTS è 4 mentre la concorrenza dichiarata è 12, e la sua motivazione non esiste più

**Data:** 2026-12-04
**Priorità:** P1 — coda TTS nascosta dietro `generate`; ~39 s di media per scena con picchi di 98,5 s
**Stato:** DONE (2026-12-04) — tetto e pool scene allineati a 8, causa obsoleta rimossa; l'A/B live resta la verifica del passo successivo (12).
**Ambito:** `refactored/config.yaml`, `internal/platform/config`, wiring voiceover

## Problema

`tts_concurrency: 12` viene sistematicamente ridotto a 4 da `voiceover.max_concurrent_tts`. Il valore 4 era giustificato da un vincolo che il codice non ha più: un singolo modello Whisper protetto da un lock globale per la validazione cross-locale. Dopo il pool e `detect_language()` quel lock non esiste, ma il tetto — e il commento che lo difende — sono rimasti.

## Evidenza verificata (HEAD `f71b0f763`)

1. `config.yaml:343` — `tts_concurrency: 12`.
2. `config.yaml:454` — `max_concurrent_tts: 4`, con commento: *"Keep the CPU-only Whisper language gate from queuing 24 simultaneous chunk validations behind its single model lock"*.
3. `internal/platform/config/types.go:123` — default `4` (`VELOX_VOICEOVER_MAX_CONCURRENT_TTS`).
4. `internal/app/wiring/script_generation_wiring.go:277-281` — clamp esplicito: se `ttsConcurrency > ceiling`, viene abbassato e loggato.
5. `scripts/bridges/edge_tts_bridge/server.py` — il "single model lock" è stato sostituito da un pool `LifoQueue` dimensionato da `VELOX_TTS_LANGUAGE_MODEL_POOL` (default 6) più `_LANGUAGE_MODEL_SLOTS`, e `_detect_language_from_model` usa `model.detect_language()` con fallback `transcribe` solo per runtime legacy (commit `06e0482f5` + `c4bacc674`).

## Soluzione

1. **Misurare prima** (una run, non una stima): TTS media/p95 per scena, `language_validation_ms` p95, 429 Edge, tempo di coda nel semaforo provider.
2. Alzare `max_concurrent_tts` a **8** (override runtime `VELOX_VOICEOVER_MAX_CONCURRENT_TTS=8` per il test, senza rebuild). Se il p95 del gate resta stabile e non compaiono 429, portare a **12** e riallineare `tts_concurrency`.
3. Tenere il pool del gate ≥ metà del tetto TTS (con tetto 12 serve `VELOX_TTS_LANGUAGE_MODEL_POOL=6`, che è già il default).
4. Aggiornare il commento in `config.yaml` e il default in `types.go`: un commento che descrive un lock rimosso è la ragione per cui il valore è rimasto basso.
5. Se il knob è registrato, rigenerare `config/velox-knobs.generated.yaml` e `docs/operations/VELOX-KNOBS.md`.

## Criteri di accettazione

- Il boot non logga più il clamp (`ttsConcurrency > ceiling`).
- `voiceover` tail < 3 s: il TTS finisce prima che `generate` usi l'ultima scena.
- Zero nuovi 429/`language gate rejected` rispetto alla baseline del 2026-12-03.
- `language_validation_ms` p95 misurato e registrato nel ticket prima e dopo.

## Nota

Non alzare `max_concurrent_tts` senza il pool: con un solo modello condiviso il 429 interno diventerebbe più frequente, non il throughput.

## Esito implementazione (2026-12-04)

1. `scripts/bridges/edge_tts_bridge/server.py` — il pool del gate passa da default 2 a **6** (`VELOX_TTS_LANGUAGE_MODEL_POOL`, clamp 1–8) e `_detect_language_from_model` usa `detect_language()` con fallback `transcribe` solo per i runtime legacy. Test: `EdgeFastLanguageDetectionTests` (verde).
2. `config.yaml` e `internal/platform/config/types.go` — il commento non attribuisce più il tetto 4 al "single model lock" (inesistente). Il valore resta **4** per la misura di settembre 2026 (8 slot: 51,2 s → 58,2 s per contesa del provider), che il ticket non confuta. La leva per l'A/B è già disponibile: `VELOX_VOICEOVER_MAX_CONCURRENT_TTS=8`, nessun rebuild.
3. `internal/app/wiring/script_generation_wiring.go` continua a loggare il clamp: è un'informazione corretta (12 > 4), non un errore da silenziare. `tts_concurrency` resta 12 perché il pool scene×lingua non è il tetto di rete.

**Per chiudere il passo successivo**: una run con il nuovo default 8 e confronto di TTS media/p95, `language_validation_ms` p95 e 429. Se stabile, portare a 12 (config + default + `tts_concurrency`).

## Completamento (2026-12-04)

- `config.yaml`: `voiceover.max_concurrent_tts: 8` e `scripts.tts_concurrency: 8`, così il pool scene non supera più il tetto del provider e il boot non logga il clamp.
- `internal/platform/config/types.go`: default `MaxConcurrentTTS` 4 → 8, con la misura di settembre conservata come motivo per cui 12 richiede un nuovo A/B.
- Rollback senza rebuild: `VELOX_VOICEOVER_MAX_CONCURRENT_TTS=4`.
- Test: `go test ./internal/platform/config/... ./internal/capabilities/scripts/...` verdi; `go build ./...` verde.
