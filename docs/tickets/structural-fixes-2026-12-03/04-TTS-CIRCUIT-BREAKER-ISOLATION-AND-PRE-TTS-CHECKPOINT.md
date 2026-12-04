# Ticket 04 — Resilienza TTS & `scene_ready_wait`: isolamento Circuit Breaker, retry per-scena e checkpoint pre-TTS del testo Gemma

**Data:** 2026-12-03
**Priorità:** **P1** — elimina le tempeste di fallimenti TTS a cascata e la rigenerazione da zero dei 49 segmenti LLM
**Stato:** IMPLEMENTATO — unit test verdi; prova end-to-end 0 chiamate Gemma pendente (vedi [09-IMPLEMENTATION-STATUS-2026-12-03.md](./09-IMPLEMENTATION-STATUS-2026-12-03.md)) *(completa strutturalmente i fix tattici `06e0482f5` e `c4bacc674` del 2026-12-03)*
**Repository coinvolti:** `refactored/` (PipelineGen)
**Job affetti:** `job_1796297372537559921_10dc669b` (`v2`), `job_1796300947732803761_3ce017d8` (`v4`)

---

## 1. Problema ed Evidenza Misurata (2026-12-03)

Durante `v2` e `v4`, un problema TTS su 1–2 scene ha innescato una reazione a catena che ha bloccato `scene_ready_wait` per >10 minuti e ha costretto Gemma a **rigenerare da capo tutti i 49 segmenti testuali** (3 tentativi × ~6 minuti):

1. **Errore di payload non intercettato in preflight (`v1–v4`):** in `gratteri-de-gennaro-listenability-chromatic-aberration-v4.generate.json`, i segmenti `clip-originale-19..23` (`kind: "clip"`) omettevano `"no_voiceover": true` e `"target_words": 0`, ereditando `segment_words: 290` e generando 5 lunghi voiceover non voluti.
2. **Aperture spurie del Circuit Breaker globale TTS:** alle `12:55:45Z` (`v4`), `retryableTTSProvider` ha raggiunto `consecutive_failures: 5` e ha aperto il circuit breaker globale per `30s` (`voiceover TTS circuit breaker OPEN`).
3. **Uccisione immediata delle scene sane:** mentre il breaker era aperto (`remaining_ms: 29765`), le scene sane in coda (`epilogo-finale-1`, `epilogo-finale-3`, `clip-originale-22`, `clip-originale-23`) hanno tentato i loro 3 retry in `adapters_voiceover_scriptgen.go` con backoff `250ms → 500ms`, bruciando tutti i tentativi in **meno di 1 secondo** contro il breaker aperto e fallendo definitivamente.
4. **Perdita dell'intero copione generato:** in `runner_phase_script.go:99-107`, il fallimento di `scene_ready_wait` su una singola scena fa fallire l'intero stage `GENERATING_SCENE_TEXT`. Al retry della run, Gemma rigenera da zero `1/49` segmenti producendo frasi nuove, il che cambia tutti i `text_hash` e **azzera anche i cache hit TTS** delle 30+ scene che erano già state sintetizzate con successo al tentativo precedente!

---

## 2. Causa Radice (verificata nel codice)

1. **`internal/app/modules/voiceover/build_bundles_voiceover_rate_limits.go:163-193` (`retryableTTSProvider.Synthesize`):**
   - Qualsiasi `err != nil` incrementa `r.consecutiveFailures.Add(1)`, inclusi:
     - `context.Canceled` causati da `chunkedTTSProvider` (`chunked_voiceover_tts.go:88-92`), che cancella tutti i chunk fratelli appena un singolo chunk fallisce (quindi 1 errore su una scena da 5 chunk può sommare più fallimenti consecutivi!);
     - errori `HTTP 422` (`voice language mismatch after N synthesis attempts`), che dipendono dalla singola frase/pronuncia di Remy e **non** indicano che il sidecar TTS sia morto o irraggiungibile.
2. **`internal/app/modules/voiceover/chunked_voiceover_tts.go:115-125`:**
   - Quando un chunk fallisce (es. per timeout del `timedCtx` di `rateLimitedTTSProvider`), il fail-open chiama `p.inner.Synthesize(ctx, in)` sull'intera scena usando lo **stesso `ctx` già scaduto o quasi scaduto**, generando un ulteriore fallimento garantito sul contatore del circuit breaker.
3. **`internal/app/modules/voiceover/adapters_voiceover_scriptgen.go:68-71`:**
   - `voiceoverTTSMaxAttempts = 3`, `voiceoverTTSInitialBackoff = 250ms`, `voiceoverTTSMaxBackoff = 2s`, mentre `cbCooldown = 30s`: un retry che non attende la riapertura `half-open` del breaker è matematicamente inutile.
4. **`internal/capabilities/scripts/runner_phase_script.go:75-110`:**
   - Nella modalità streaming, `scene_ready_wait` (traduzione + TTS) è annidato dentro `StageGeneratingSceneText` **prima** che i testi generati dalle scene siano salvati in un checkpoint durabile riutilizzabile dal tentativo successivo della stessa run.

---

## 3. Piano di Risoluzione Strutturale Completo

### Passo 1 — Classificazione rigorosa degli errori nel Circuit Breaker TTS
In `internal/app/modules/voiceover/build_bundles_voiceover_rate_limits.go`:
1. Incrementare `consecutiveFailures` (e aprire il breaker globale) **solo** su veri errori infrastrutturali/di trasporto del provider (`ErrWorkerUnavailable`, connessione rifiutata, crash sidecar, `5xx` / `503` prolungato, rate-limit `429` globale).
2. **Non incrementare mai** `consecutiveFailures` su:
   - `errors.Is(err, context.Canceled)` (cancellazione di chunk fratelli o shutdown job);
   - errori `HTTP 400` / `HTTP 422` (`voice language mismatch`), che vanno marcati come errori di contenuto/voce per-chunk e non di salute del servizio.
3. In `chunked_voiceover_tts.go:115-125`, eseguire il fallback whole-scene **solo** se `ctx.Err() == nil` e il budget residuo sul deadline è sufficiente (es. `≥ 30s`), evitando chiamate suicide a contesto scaduto.

### Passo 2 — Backoff consapevole del Circuit Breaker (`RetryAfter`)
1. Arricchire `ErrTTSCircuitBreakerOpen` con la durata residua del cooldown (`Remaining time.Duration`).
2. In `adapters_voiceover_scriptgen.go`, se l'errore è `ErrTTSCircuitBreakerOpen`, attendere `min(Remaining + jitter, ctx.Deadline)` prima del tentativo successivo anziché sparare 3 retry in `750ms`.

### Passo 3 — Checkpoint durabile dei testi scena prima di `scene_ready_wait`
In `internal/capabilities/scripts/runner_phase_script.go`:
1. Appena il generatore LLM ha emesso e validato i testi delle `N` scene (prima o all'ingresso della barriera finale `scene_ready_wait`), persistere lo snapshot dei testi validati nel checkpoint della `run_id`.
2. Se `scene_ready_wait` fallisce per un errore transitorio TTS/traduzione su 1 scena (es. `contesto-18`), il retry `attempt 2/3` della run **ricarica i testi già validati dal checkpoint** senza richiamare Ollama/Gemma:
   - le 30 scene il cui voiceover era già stato generato colpiscono al **100% la voiceover cache** in pochi millisecondi;
   - viene risintetizzata **solo** la scena effettivamente fallita (con un piccolo jitter/variazione prosodica ammessa dal bridge su Remy in caso di language mismatch).

### Passo 4 — Guardia preflight sui segmenti `kind: "clip"`
In `internal/capabilities/scripts/payloadcheck/payloadcheck.go` (e/o `generation_validator.go`):
- Emettere un errore/warning esplicito in `/api/script/preflight` quando un segmento dichiara `kind: "clip"` con `clip_ids` ma omette sia `no_voiceover: true` sia un `target_words` / `source_text` esplicito, prevenendo la generazione accidentale di narrazioni da `segment_words` su clip che dovevano restare con audio originale.

---

## 4. Test e Criteri di Accettazione

1. **Unit Test (`internal/app/modules/voiceover/`):**
   - 10 errori `context.Canceled` o `HTTP 422 voice language mismatch` consecutivi **non** aprono il circuit breaker globale (`openedAt == 0`).
   - 5 errori `503` / connection refused aprono il breaker, e `ScriptVoiceoverGenerator` attende la finestra `half-open` prima di consumare il retry.
2. **Integration Test (`internal/capabilities/scripts/`):**
   - Simulando un fallimento TTS transitorio sulla scena 18/49 all'attempt 1, l'attempt 2 della run esegue **0 chiamate a Ollama/Gemma**, riusa dalla cache le 48 scene già pronte e sintetizza unicamente la scena 18.
   - Un payload con `kind: "clip"` senza `no_voiceover` né `target_words` viene segnalato da `/api/script/preflight` prima dell'esecuzione.
