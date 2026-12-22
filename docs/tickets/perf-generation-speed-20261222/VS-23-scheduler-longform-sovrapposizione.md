# VS-23 · Scheduler longform con sovrapposizione delle fasi

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P1
**Area:** `internal/capabilities/scripts/` (runner/scheduler), `internal/platform/jobs/`, config (concurrency pools), `refactored/scripts/submit-and-poll.sh`
**Evidenza:** oggi ogni video viene renderizzato, assemblato, verificato, caricato, cancellato e documentato prima che parta il successivo. Non c'è sovrapposizione programmata. Otto video consegnati con 256m29s totali, 216m41s di GPU.

[Indice della wave](00-INDEX.md) · Correlati: [VS-17](VS-17-finalizzatore-locale-ufficiale.md), [VS-02](VS-02-deduplicazione-preventiva-piano.md), [VS-18](VS-18-piano-finale-strutturato.md)

## Problema ed evidenza verificata

Sequenza attuale (Sauce 01): ultimo render 13:17:41 → cancel 13:21:32 → submit successivo 13:21:42. Il GPU resta libero per quasi 4 minuti mentre il primo video viene finalizzato. Il pattern si ripete per sette video: il costo della finalizzazione è serializzato con il rendering del video successivo.

Non basta lanciare dieci job: con il watcher attuale (VS-18) e una lane sola (VS-08) si aumenta la contesa e si rischia la contaminazione degli asset tra job.

## Soluzione passo per passo

1. **Modellare le fasi come risorse separate**, non come un unico job atomico:

   | Fase | Parallelismo iniziale |
   |---|---:|
   | Preflight | 3 job |
   | Preparazione testi | 2 job |
   | TTS | 1–2 job controllati |
   | Rendering GPU | 1 job principale con lane interne certificate (VS-07) |
   | Finalizzazione locale | 1–2 job |
   | Upload Drive | 2 job |
   | Verifica qualità | 1–2 job |

   I valori sono il punto di partenza dell'audit, non un benchmark: vanno misurati.
2. **Separare le code**: preflight/text/TTS/finalizzazione non devono contendere con la coda GPU. Riutilizzare i pool configurati in `config.yaml` (`nlp_concurrency`, `translation_concurrency`, `tts_concurrency`, `overlay_publication_workers`) e aggiungere solo le code mancanti con nomi espliciti.
3. **Permettere al video 02 di iniziare il rendering appena il video 01 ha rilasciato l'ultima lane**, mentre il video 01 è ancora in assemblea/upload. La condizione è `gpu lane free AND preflight(video02) OK`, non `video01 SUCCEEDED`.
4. **Vincolare ogni fase al run ID**: prima di attivare il parallelismo, completare VS-18: il piano finale di ogni job deve essere strutturato e separato. Divieto di usare la scansione globale della tmp dir per l'audio con più job attivi.
5. **Aggiungere un `job_phase_state` persistente** con transizioni `PREFLIGHT → TEXT → TTS → RENDER → FINALIZE → DELIVER → DONE`. Il scheduler legge lo stato dal DB, non dai log. Ogni transizione richiede precondizioni esplicite.
6. **Backpressure**: se il numero di job in `FINALIZE` supera 2, non avviare un nuovo `RENDER`; se l'upload è più lento del rendering, il GPU si ferma invece di accumulare MP4 non consegnati.
7. **Regole TTS**: il TTS è già veloce (9–22 s di intervallo); non aumentare la concorrenza oltre 2 senza misurare 429 e qualità. Il target è sovrapporre TTS del job 02 al rendering del job 01, non accelerare il TTS.
8. **Fairness per serie**: i tre episodi Sauce condividono 33 clip; con VS-02/VS-04 il secondo e il terzo dovrebbero essere quasi solo cache hit. Il scheduler deve favorire il completamento della serie (batch vicini) per massimizzare la cache calda, senza violare il budget di consegna.
9. **Canary a due job**, non di più: misurare video finiti/ora, contesa GPU, errori di associazione asset e hit di cache. Solo dopo certificare 3 job in volo.
10. **Aggiornare `submit-and-poll.sh`** con una modalità `submit-only`/`attach` che non blocchi su un singolo job: lo scheduler gestisce più job e il poll è per job ID.

## Test da aggiungere

- `scheduler_overlap_test.go`: job 01 in FINALIZE e job 02 in RENDER nello stesso istante; asserire GPU non idle.
- `scheduler_backpressure_test.go`: 3 job in FINALIZE → nuovo RENDER non avviato.
- `scheduler_run_isolation_test.go`: due job con lo stesso clip ma run diverso → piani finali distinti, nessuna contaminazione.
- `gpu_exclusive_test.go`: con `gpu_lanes=1`, un solo job alla volta in RENDER.

```bash
cd refactored
go test ./internal/capabilities/scripts ./internal/platform/jobs -run 'Scheduler|Phase|Overlap' -count=1
```

## Criteri di chiusura

- [ ] Canary a due job con sovrapposizione misurata e zero contaminazioni.
- [ ] `job_phase_state` persistente e usato dallo scheduler.
- [ ] Backpressure dimostrato da test.
- [ ] Video finiti/ora migliorato senza peggiorare p95 render.
- [ ] Nessun job lanciato in parallelo prima di VS-18.

## Non fare

- Non lanciare dieci longform in parallelo "perché la cache li rende veloci": con lane 1 e watcher non certificato aumenta solo il rischio.
- Non usare il completamento del job 01 come gate del job 02: è esattamente il serializzatore attuale.
- Non aumentare `tts_concurrency` in questo ticket.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `phasescheduler` con capacità per fase, backpressure su FINALIZE, gate PREFLIGHT obbligatorio e test di sovrapposizione RENDER/FINALIZE.

**Verifica eseguita:** `go test ./internal/capabilities/scripts/phasescheduler -count=1` → OK.

**Resta per la chiusura:** Due job reali: uno in RENDER e uno in FINALIZE contemporaneamente, con 1 sola lane GPU e zero superamenti di capacità.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Due job reali: uno in RENDER e uno in FINALIZE contemporaneamente, con 1 sola lane GPU e zero superamenti di capacità.

**Nota di verifica:** Il comando storico cita `internal/platform/jobs` (directory senza file Go). Usare `go test ./internal/capabilities/scripts/phasescheduler -count=1` → OK, verificato nella sessione di controllo.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
---

## Composizione VS pronta — 22/12 16:40 UTC

**Completato:** `internal/app/wiring/vscomposition` costruisce in un unico punto `renderdedupe` (piano + registry in-flight), `mediapreflight.Gate`, `LocalFinalizer`, `phasescheduler` e `editorialvariety`; i test del package verificano piano 2 placement → 1 render, gate legato allo SHA, corsia GPU singola, pubblicazione una sola volta e warning advisory. Nessun comportamento di rendering è stato cambiato.

**Resta per la chiusura:** adottare questi metodi nei siti di produzione (runner, preflight, finalizzazione) in un deploy pianificato, con job reale e metriche. Il package da solo non chiude il ticket.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
