# VS-13 · Preflight transcript, sottotitoli e traduttori

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/scripts/mediapreflight/media_preflight.go`, `internal/app/wiring/buildbundle/build_bundles_texttracks.go`, `internal/app/wiring/localizedrender/localized_render_enqueuer.go`, `internal/capabilities/assets/texttracks/ensure_translated_subtitle.go`
**Evidenza:** Fredo 01, job terminato alle 11:41: 118 clip renderizzate, poi `texttracks.EnsureTranslatedSubtitleTrack: local Argos translator unavailable; clip subtitle translation is disabled` su una clip dell'intro. 26m 26s di GPU buttati. Altri tre fallimenti: `DURATION_SHORTFALL_AT_RUNTIME` (4m12s), `asset_not_registered` (4m01s), `TTS_DURATION_EXCEEDS_CLIP_SOURCE` (1m23s).

[Indice della wave](00-INDEX.md) · Correlati: [VS-14](VS-14-finestre-fisiche-e-durata.md), [VS-16](VS-16-gate-preflight-unico-fan-out.md), [JF-01](../job-failures-20261222/01-visual-source-duration-unverified.md)

## Problema ed evidenza verificata

`build_bundles_texttracks.go:225` gestisce l'assenza di Argos in modo deliberatamente fail-soft all'avvio:

```go
if argosErr != nil {
    log.Warn("local Argos translator unavailable; clip subtitle backfills will fail closed", ...)
}
...
materializerTranslator = unavailableTranslationPort{err: fmt.Errorf("local Argos translator unavailable; clip subtitle translation is disabled")}
```

Il servizio parte, il job passa il preflight iniziale, la GPU produce 118 clip, e solo a quel punto `EnsureTranslatedSubtitleTrack` scopre che la capability non c'è. La capacità richiesta è determinabile dal piano: lingua target != sorgente + nuovi sottotitoli => serve traduttore.

## Soluzione passo per passo

1. **Aggiungere una port `TranslationCapabilityProbe`** in `mediapreflight/media_preflight.go`:
   ```go
   type TranslationCapabilityProbe interface {
       ProbeTranslation(ctx context.Context, sourceLang, targetLang string) error
   }
   ```
   Il probe deve controllare: modello Argos installato per la coppia (o pivot disponibile), `unavailableTranslationPort` **non** in uso, directory/python bin raggiungibili, timeout configurato.
2. **Estendere `MediaPreflightInput`** con:
   - `TranslationProbe TranslationCapabilityProbe`;
   - `SubtitleLanguagePairs []{Source, Target, ClipID}` derivati dal piano;
   - `RequiresBackfill bool` (true quando il track target non è già READY).
   Il probe va eseguito solo per le coppie che servono davvero: non tutti i job traducono.
3. **Aggiungere in `RunMediaPreflight` una fase `probeTranslationCapabilities`** che deduplica le coppie (come fa già `uniqueClipProbeIDs` per i clip) e raccoglie tutti i fallimenti in parallelo. Il codice typed deve essere `SUBTITLE_TRANSLATOR_UNAVAILABLE`, con messaggio che includa coppia e clip, non un generico `VOICEOVER_FAILED` (JF-01 mostra perché l'euristica testuale è pericolosa).
4. **Collegare il probe nel wiring** (`build_bundles_texttracks.go`) esponendo lo stato reale del materializer: se `materializerTranslator` è `unavailableTranslationPort`, il probe deve rifiutare; non limitarsi al warn. Mantenere il fail-soft all'avvio del servizio (non bloccare boot per un modulo opzionale), ma il job deve fail-closed.
5. **Verificare i transcript prima del fan-out**:
   - per ogni clip con sottotitoli richiesti, richiedere `FindReady`/`ProbeClipSubtitle` con la lingua esatta (già presente: `ClipSubtitleProber`, `ClipWindowSubtitleProber`);
   - richiedere cue temporizzati dentro la finestra `SourceInMS/SourceOutMS` (già coperto da `ClipWindowSubtitleProber`);
   - rifiutare il track text-only senza timing (test esistente `ensure_translated_subtitle_test.go:48`).
6. **Aggiungere il controllo font**: se il piano dichiara un font non disponibile nel registry, il preflight deve rifiutare. Riutilizzare l'hash del font già usato nel fingerprint VS-01.
7. **Verificare compatibilità backend**: se il piano richiede un profilo/backend che il daemon non supporta, rifiutare in preflight. Non scoprirlo dopo 100 render.
8. **Condividere il preflight tra validazione iniziale e runner effettivo**: la funzione `RunMediaPreflight` deve essere chiamata sia da `/api/script/preflight` (che l'operatore usa prima del submit, vedi `submit-and-poll.sh`) sia dal runner all'inizio del job. Una sola implementazione, due chiamanti: VS-16 completa il collegamento.
9. **Aggiungere un gate di ripetizione dopo il ripristino**: se un job era stato rifiutato per capability mancante, il retry deve rieseguire il probe (JF-01 ha un test `RunnerRechecksUnavailableProviderOnResumeAfterPreflight` per un caso analogo).
10. **Replay dei cinque fallimenti di Fredo 01**: con il nuovo preflight, tutti devono terminare in `FAILED` prima del primo render, con codice typed distinto e `attempts<=1`.

## Test da aggiungere

- `media_preflight_translator_test.go`: materializer unavailable + coppia it→en richiesta → `SUBTITLE_TRANSLATOR_UNAVAILABLE`, zero probe clip, zero render.
- `media_preflight_same_language_test.go`: language target == source → nessun probe traduttore.
- `media_preflight_font_test.go`: font mancante rifiutato.
- `runner_preflight_before_render_test.go`: un piano con 185 placement e capability mancante produce zero enqueue.

```bash
cd refactored
go test ./internal/capabilities/scripts -run 'MediaPreflight|Translator|Subtitle' -count=1
go test ./internal/capabilities/assets/texttracks -run 'EnsureTranslated' -count=1
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh ops/jobs/goal_batch_20261221/payloads/boosie-fredo-01-verbatim-bgm5-1p1x-v4.generate.json goal
```

## Criteri di chiusura

- [ ] Il replay dei cinque fallimenti termina tutti prima del fan-out GPU.
- [ ] Codice `SUBTITLE_TRANSLATOR_UNAVAILABLE` classificato deterministico (no retry).
- [ ] Probe condiviso tra API preflight e runner.
- [ ] Test font/backend/coppia lingua verdi.
- [ ] Nessun warn isolato senza effetto sul job.

## Non fare

- Non "risolvere" installando Argos al volo durante il job: la capability va certificata prima.
- Non usare Ollama come fallback silenzioso: il commento in `build_bundles_texttracks.go` spiega che è stato escluso per riproducibilità.
- Non confondere con JF-01 (durata sorgente non certificata): quel fix resta, questo aggiunge la capability di traduzione.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Probe typed per transcript, traduttore, font e backend in `mediapreflight/media_preflight.go`; test in `capability_preflight_test.go`.

**Verifica eseguita:** `go test ./internal/capabilities/scripts/mediapreflight -count=1` → OK.

**Resta per la chiusura:** Replay di Fredo 01: `SUBTITLE_TRANSLATOR_UNAVAILABLE` emesso in <1s prima di qualunque TTS/GPU, senza `VOICEOVER_FAILED` generico.

## Pulizia duplicazioni — 22/12 15:25 UTC

I cinque codici deterministici ora vivono in `mediapreflight.StableCodes`; `deriveErrorCode` non ha più una lista duplicata.

**Verifica:** `go test ./internal/kernel/digest ./internal/capabilities/scripts/... ./internal/capabilities/finalization -count=1` → tutti i package OK.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Replay di Fredo 01: `SUBTITLE_TRANSLATOR_UNAVAILABLE` emesso in <1s prima di qualunque TTS/GPU, senza `VOICEOVER_FAILED` generico.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.

## Aggiornamento implementativo — 22/12

Il collegamento al wiring è stato completato nel commit `ac52a8923`:
`TranslatorUnavailable` viene passato sia al preflight HTTP sia a quello del
runner. Quando la traccia sorgente è utilizzabile ma la lingua target richiede
traduzione e Argos non è disponibile, il preflight restituisce
`SUBTITLE_TRANSLATOR_UNAVAILABLE`; per tracce già nella lingua target non
introduce un falso rifiuto.

**Verifiche eseguite:** `go test ./internal/app/modules/media ./internal/app/wiring`
→ OK; gate del commit → OK. Il fix è nel branch `main`.

**Stato:** codice e test completati; ticket ancora aperto per evidenza live.
Manca il replay di Fredo 01 e la misura che dimostri zero TTS/render prima del
rifiuto. Il test del wiring copre i due ingressi, ma non sostituisce il canary.
---

## Composizione VS pronta — 22/12 16:40 UTC

**Completato:** `internal/app/wiring/vscomposition` costruisce in un unico punto `renderdedupe` (piano + registry in-flight), `mediapreflight.Gate`, `LocalFinalizer`, `phasescheduler` e `editorialvariety`; i test del package verificano piano 2 placement → 1 render, gate legato allo SHA, corsia GPU singola, pubblicazione una sola volta e warning advisory. Nessun comportamento di rendering è stato cambiato.

**Resta per la chiusura:** adottare questi metodi nei siti di produzione (runner, preflight, finalizzazione) in un deploy pianificato, con job reale e metriche. Il package da solo non chiude il ticket.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
