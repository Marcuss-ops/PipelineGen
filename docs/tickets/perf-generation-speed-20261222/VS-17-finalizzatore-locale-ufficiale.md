# VS-17 · Finalizzatore locale ufficiale

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/finalization/` (già esistente: interfacce, tipi, lease, outbox), `internal/capabilities/scripts/finaljob/`, `internal/app/wiring/`, config `finalization.mode`, `scripts/watch_local_job.py` (fuori repo, in scratch)
**Evidenza:** la consegna di oggi passa da journalctl → ricostruzione asset → download MP4 → concat FFmpeg locale → QA → upload Drive manuale → cancel remoto → manifest manuale. Sauce 01: 3m51s tra ultimo render e chiusura, di cui 90 s di attesa artificiale.

[Indice della wave](00-INDEX.md) · Correlati: [VS-18](VS-18-piano-finale-strutturato.md), [VS-19](VS-19-consegna-drive-ricevuta.md), [VS-20](VS-20-attesa-90-secondi.md), [VS-23](VS-23-scheduler-longform-sovrapposizione.md)

## Problema ed evidenza verificata

Il flusso reale osservato:

```text
PipelineGen genera il piano
→ RenderingGen genera artefatti
→ PipelineGen avvia final job remoto
→ watcher aspetta 90 s
→ watcher legge journalctl
→ ricostruisce lista asset
→ cerca audio nella tmp dir
→ scarica MP4 da ObjectStore
→ concat FFmpeg locale
→ verifiche + controllo visivo
→ upload Drive manuale
→ cancel job remoto
→ manifest manuale
```

Funziona come recupero, ma tre difetti lo rendono inadatto alla produzione continuativa: (1) la selezione degli asset non è vincolata al run ID; (2) l'ordine dell'inventario non è l'ordine editoriale; (3) due responsabili della pubblicazione (assembler locale e final job remoto) possono consegnare lo stesso filmato.

Il package `internal/capabilities/finalization` contiene già le astrazioni necessarie: `types_finalization_request.go`, `types_verified_artifact.go`, `types_result_manifest.go`, `types_drive_delivery.go`, `types_lease.go`, `types_outbox_event.go`, `interfaces.go`. Manca un'implementazione ufficiale cablata e una modalità configurabile.

## Soluzione passo per passo

1. **Introdurre `finalization.mode` nella config** con valori `remote` (default, compatibile), `local` (nuovo), `auto` (solo dopo aver certificato entrambe). Non cambiare il default mentre i job sono in corso.
2. **Definire l'input del finalizzatore locale** come un struct, non come testi di log:
   - compiled plan immutabile e suo SHA (VS-18);
   - `run_id`, `revisione`, `attempt`;
   - timeline ordinata di segmenti con asset ID + SHA + frame in/out;
   - audio master certificato (path o asset ID + SHA);
   - destinazione Drive (folder ID, nome, policy);
   - regole di verifica (delta_ms, silenze, profilo, framerate, hash finali).
   Usare i tipi già presenti in `finalization/`; non creare un DTO parallelo con campi liberi.
3. **Implementare le fasi in `internal/capabilities/finalization/local/`**:
   1. `ResolveCertifiedAssets` — lookup per SHA, verifica byte, hydrate da ObjectStore;
   2. `Assemble` — concat nell'ordine del piano, non nell'ordine di arrivo;
   3. `Validate` — audio/video, profilo, frame count, silenze, SHA;
   4. `PublishDrive` — upload idempotente per SHA (VS-19);
   5. `VerifyRemote` — rileggi il file remoto e confronta dimensione/hash o checksum restituito dal provider;
   6. `PersistReceipt` — ricevuta con stato `SUCCEEDED` solo dopo 1–5.
   Ogni fase emette un evento outbox (`types_outbox_event.go`) con run ID.
4. **Responsabile unico della consegna**: con `mode=local`, il final job remoto non pubblica (disabilitare la sua azione Drive, non solo ignorarla); con `mode=remote`, il finalizzatore locale non carica. Aggiungere un test che due publish per lo stesso SHA non possano avvenire nello stesso run: usare `types_lease.go`.
5. **Sostituire il watcher con un consumer di eventi**: il processo locale aspetta `FINAL_PLAN_READY` (VS-18) e poi chiama il finalizzatore. Non legge journalctl. Tenere il vecchio script come fallback solo in `mode=remote`, con nome esplicito `legacy_watch_local_job.py` e warning all'avvio.
6. **Stato del job**: il finalizzatore aggiorna lo stato del job e il progresso tramite le API esistenti; non serve più il cancel manuale. Con `mode=local` il job remoto, se avviato, viene chiuso dal reconciler ufficiale (`final_job_cancel_reconcile.go`) con ricevuta, non da `curl` manuale.
7. **55 secondi di coda operativa**: con VS-18/20/21 la sequenza attuale (13:20:05 audio pronto → 13:21:32 cancel) deve diventare una fase unica con tempi misurati. Registrare il prima/dopo nel ticket.
8. **Rollout**: canary su un episodio non critico, poi Sauce 03 (ha lo stesso set di 33 clip, ideale per verificare che il finalizzatore legga il piano, non i log). Solo dopo `mode=auto`.

## Test da aggiungere

- `local_finalizer_test.go`: piano con 5 segmenti in ordine non cronologico di completamento → output assemblato nell'ordine del piano.
- `single_owner_test.go`: publish remoto + locale sullo stesso run → uno solo vince, l'altro è no-op con ricevuta.
- `receipt_test.go`: `SUCCEEDED` solo dopo verifica remota; errore di upload → `FAILED` con ricevuta.
- `event_driven_test.go`: nessun journalctl, nessuna tmp-dir scan; input solo struct.
- Integrazione canary: SHA video finale riproducibile-da-piano.

```bash
cd refactored
go test ./internal/capabilities/finalization/... -count=1
go test ./internal/capabilities/scripts/finaljob -run 'Cancel|Receipt|Plan' -count=1
```

## Criteri di chiusura

- [ ] `finalization.mode=local` configurabile e canary riuscito.
- [ ] Nessuna lettura journalctl nel percorso locale.
- [ ] Un solo publish per output, dimostrato da test e ricevuta.
- [ ] Tempo finale misurato e inferiore ai 3m51s di Sauce 01.
- [ ] Watcher legacy conservato ma non usato in produzione locale.

## Non fare

- Non eliminare il percorso remoto: resta per i casi che lo richiedono.
- Non far pubblicare il finalizzatore locale e il job remoto "per ridondanza": è la causa della consegna duplicata.
- Non spostare questa logica nel watcher Python: il proprietario della consegna deve essere un componente Go con test e ricevuta.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `LocalFinalizer` in `internal/capabilities/finalization/local_finalizer.go`: consumo del piano evento, prenotazione proprietario prima della pubblicazione, `ErrSecondPublisher`, ricevuta validata.

**Verifica eseguita:** `go test ./internal/capabilities/finalization -count=1` → OK.

**Resta per la chiusura:** Runner che usa il finalizzatore al posto del watcher `watch_local_job.py`; un solo publisher per output in un job reale.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Runner che usa il finalizzatore al posto del watcher `watch_local_job.py`; un solo publisher per output in un job reale.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
---

## Composizione VS pronta — 22/12 16:40 UTC

**Completato:** `internal/app/wiring/vscomposition` costruisce in un unico punto `renderdedupe` (piano + registry in-flight), `mediapreflight.Gate`, `LocalFinalizer`, `phasescheduler` e `editorialvariety`; i test del package verificano piano 2 placement → 1 render, gate legato allo SHA, corsia GPU singola, pubblicazione una sola volta e warning advisory. Nessun comportamento di rendering è stato cambiato.

**Resta per la chiusura:** adottare questi metodi nei siti di produzione (runner, preflight, finalizzazione) in un deploy pianificato, con job reale e metriche. Il package da solo non chiude il ticket.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
