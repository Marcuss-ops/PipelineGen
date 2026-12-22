# VS-16 · Validazione durata e requisiti prima del fan-out costoso

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/scripts/runner.go`, `scene_ready_coordinator.go`, `runner_localized_render.go`, `mediapreflight/media_preflight.go`, `internal/app/wiring/scriptpreflight/`, `internal/platform/httpserver/` (`/api/script/preflight`)
**Evidenza:** quattro fallimenti di Fredo 01 in 45 minuti, uno dei quali dopo 26m26s e 118 clip renderizzate. `submit-and-poll.sh` chiama già `/api/script/preflight`, ma il runner può ancora iniziare il fan-out con requisiti non certificati.

[Indice della wave](00-INDEX.md) · Correlati: [VS-13](VS-13-preflight-transcript-subtitle-translator.md), [VS-14](VS-14-finestre-fisiche-e-durata.md), [VS-15](VS-15-ammissione-asset-remoto.md), [JF-02](../job-failures-20261222/02-frozen-plan-changed.md)

## Problema ed evidenza verificata

Oggi esistono due mondi:

- `/api/script/preflight` valida il payload in ingresso (chiamato da `submit-and-poll.sh` con `VELOX_PREFLIGHT_ONLY=1`);
- il runner fa altri controlli distribuiti (`visual_source_preflight.go`, `sealFrameGateReceipt`, `preflightLocalizedRenderWave`, media preflight) in momenti diversi, alcuni dopo TTS, alcuni dopo l'inizio del fan-out.

Il risultato è che un requisito determinabile dal piano (traduttore, asset registrato, finestra fisica, font) può essere scoperto quando la GPU ha già lavorato per 26 minuti.

## Soluzione passo per passo

1. **Definire un unico `RunPreflight`** che restituisce un `PreflightReport` tipizzato e che sia chiamato da:
   - `/api/script/preflight` (modalità dry, senza effetti collaterali);
   - `Runner.Run` all'inizio, prima di `SceneTextReady`, TTS e fan-out.
   La funzione incapsula VS-13, VS-14, VS-15 e i controlli già esistenti senza duplicarli.
2. **Stabilire l'ordine di gate**:
   1. parsaggio payload e revisione (VS-24);
   2. finestre fisiche e durata (VS-14);
   3. transcript/cue/traduttore/font/backend (VS-13);
   4. asset remote admission e policy (VS-15);
   5. FrameGate wave preflight (`preflightLocalizedRenderWave`) su tutti i placement;
   6. solo ora `dispatchPendingRenders`.
   Ogni fase produce codici typed e non viene saltata se la precedente ha fallito: raccogliere tutti i fallimenti in un solo report.
3. **Rendere il report vincolante**: se `len(Failures)>0`, il runner deve terminare con `FAILED` e `attempts=1`, con zero render enqueuati. Aggiungere un test che conta gli enqueue, non solo lo stato finale.
4. **Congelare il piano certificato**: il report deve includere l'hash del piano a cui si riferisce (compiled plan). Se il piano cambia prima del fan-out (JF-02), il report non è più valido e va ricalcolato: non riutilizzare una certificazione di preflight su un piano mutato.
5. **Ricontrollo dopo il TTS**: appena le durate effettive sono disponibili, eseguire la seconda fase (copertura visiva, durata minima, allineamento finestre, scene dipendenti dall'audio) con la **stessa** funzione di validazione di VS-14. Non introdurre una seconda implementazione.
6. **Preflight "shape-only" per Faster feedback**: `submit-and-poll.sh` deve poter chiedere solo i controlli che non richiedono reti esterne, per dare risposta in <5 s all'operatore. I controlli remoti restano nel preflight completo lato runner.
7. **Esporre il report nel DB job**: `preflight_report` con `code`, `clip_id`, `scene_id`, `language`, `fase`; il watcher e VS-18 dovranno leggerlo, non ricostruirlo dai log.
8. **Replay dei cinque fallimenti del 22/12**: tempo totale previsto pochi secondi, zero GPU. Salvare il confronto prima/dopo (45 minuti → <1 minuto) nel ticket.
9. **Rollback**: un flag `strict_preflight=false` ripristina il comportamento precedente per un job di emergenza, ma deve emettere un warning strutturato e non essere usato nei batch automatici.

## Test da aggiungere

- `runner_preflight_gate_test.go`: piano con capability mancante → zero enqueue, zero TTS, codice typed.
- `script_preflight_parity_test.go`: lo stesso payload produce lo stesso `PreflightReport` via API e via runner.
- `frozen_plan_preflight_test.go`: piano mutato dopo il preflight → rifiuto `PLAN_CHANGED_AFTER_PREFLIGHT`.
- `post_tts_recheck_test.go`: durata reale più corta della finestra → rifiuto seconda fase con zero render.

```bash
cd refactored
go test ./internal/capabilities/scripts -run 'Preflight|Gate|Frozen' -count=1
go test ./internal/app/wiring/scriptpreflight ./internal/platform/httpserver -run 'Preflight' -count=1
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh ops/jobs/goal_batch_20261221/payloads/boosie-fredo-01-verbatim-bgm5-1p1x-v4.generate.json goal
```

## Criteri di chiusura

- [ ] `RunPreflight` unico, richiamato da API e runner.
- [ ] Invariante "zero render su preflight failure" dimostrato con test e replay.
- [ ]Report persistito nel job.
- [ ] Replay Fredo: 45 minuti → <1 minuto.
- [ ] Seconda fase post-TTS usa la stessa validazione di VS-14.

## Non fare

- Non creare un terzo preflight solo per il watcher: il watcher deve consumare il report (VS-18).
- Non trasformare il preflight in una goroutine "best effort": deve bloccare il job.
- Non rimuovere i controlli esistenti: VS-16 li compone, non li sostituisce.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Codici stabili in `runner_retry.go`/`failure_class.go`, `Gate.Blocks` e `Gate.ValidFor` in `mediapreflight/gate.go`; il gate è legato all’hash del piano congelato.

**Verifica eseguita:** `go test ./internal/capabilities/scripts/jobs ./internal/capabilities/scripts/mediapreflight -count=1` → OK.

**Resta per la chiusura:** Un job reale rifiutato dal gate con `enqueued=0` e report preflight persistito, anche in presenza di TTS già pronti.

## Pulizia duplicazioni — 22/12 15:25 UTC

`deriveErrorCode` e `classifyRunFailure` consumano entrambi `mediapreflight.StableCodeIn`: lo stesso messaggio non può più ricevere due classi diverse.

**Verifica:** `go test ./internal/kernel/digest ./internal/capabilities/scripts/... ./internal/capabilities/finalization -count=1` → tutti i package OK.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Un job reale rifiutato dal gate con `enqueued=0` e report preflight persistito, anche in presenza di TTS già pronti.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
---

## Composizione VS pronta — 22/12 16:40 UTC

**Completato:** `internal/app/wiring/vscomposition` costruisce in un unico punto `renderdedupe` (piano + registry in-flight), `mediapreflight.Gate`, `LocalFinalizer`, `phasescheduler` e `editorialvariety`; i test del package verificano piano 2 placement → 1 render, gate legato allo SHA, corsia GPU singola, pubblicazione una sola volta e warning advisory. Nessun comportamento di rendering è stato cambiato.

**Resta per la chiusura:** adottare questi metodi nei siti di produzione (runner, preflight, finalizzazione) in un deploy pianificato, con job reale e metriche. Il package da solo non chiude il ticket.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
