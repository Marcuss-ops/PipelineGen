# VS-03 · Singleflight dei render equivalenti in volo

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/scripts/runner_localized_render_coalesce.go`, `internal/capabilities/localization/render_reuse.go`, `internal/platform/renderinggen/`, worker RenderingGen
**Evidenza:** durante Sauce 02, 56 dei primi 58 render completati avevano già prodotto gli stessi byte; la lane era occupata al 99,6% della finestra su Sauce 01, quindi anche due richieste in volo "di poco" costano tempo reale.

[Indice della wave](00-INDEX.md) · Correlati: [VS-02](VS-02-deduplicazione-preventiva-piano.md), [VS-04](VS-04-cache-persistente-cross-run.md), [VS-06](VS-06-telemetria-cache-miss.md)

## Problema ed evidenza verificata

VS-02 elimina i duplicati noti *prima* dell'invio. Restano i duplicati che nascono mentre una richiesta equivalente è già in volo:

- due scene diverse arrivano a distanza di pochi secondi con la stessa variante;
- due tentativi (retry/resume) parlano con lo stesso worker;
- due job della stessa serie partono vicini (VS-23) e chiedono la stessa clip.

Oggi il coalescer locale (`localizedRenderCoalescer`) copre solo il caso intra-run e solo senza burn-in; la cache persistente copre i casi già certificati, non quelli in volo.

## Soluzione passo per passo

1. **Definire tre stati per chiave di variante** (`RenderVariantKey` di VS-02):
   - `IN_FLIGHT`: una richiesta già accettata, non ancora certificata;
   - `CERTIFIED`: artefatto con SHA/avcC/finestra verificati (VS-04);
   - `MISS`: da inviare a RenderingGen.
   L'ordine di lookup è `CERTIFIED → IN_FLIGHT → MISS`: un hit certificato vince sempre su una richiesta in corso.
2. **Realizzare il registro in volo nel producer**, non nel worker:
   - `map[RenderVariantKey]*inflightEntry` con mutex o `sync.Map`;
   - `inflightEntry` contiene `done chan struct{}`, `artifact *contract.LocalizedRenderResult`, `err error`, `refs int`, `runIDs map[string]struct{}` e `deadline`;
   - usare `golang.org/x/sync/singleflight` solo se si accetta che l'API non dia visibilità sul conteggio ref: per la telemetria VS-06 serve un contatore esplicito, quindi preferire il registro custom.
3. **Implementare `acquire(ctx, key)`**:
   - ritorna `owner=true` se crea l'entry e deve renderizzare;
   - ritorna `owner=false` se esiste già un entry: incrementa `refs`, attendi `done` con `select` su `ctx.Done()`;
   - alla fine ritorna l'artefatto dell'owner, non una copia non verificata;
   - se il contesto dell'attendente scade, decrementa `refs` senza cancellare il render dell'owner.
4. **Legare l'artefatto condiviso a ogni placement** con `renderunits.BindLocalizedRenderResult` / `BindLocalizedRenderFailure`: ogni scena conserva il proprio `SceneID`, `PlacementIndex` e finestra. È lo stesso contratto già usato dal coalescer; non creare un binding diverso per il singleflight.
5. **Propagare errori in modo deterministico**: se l'owner fallisce, tutti gli attendenti ricevono lo stesso errore typed e non fanno un secondo render "di ripiego" finché la causa non è stata classificata (JF wave). Un errore di capability (per esempio Argos assente, VS-13) deve fermare l'intero gruppo, non generare N tentativi.
6. **Coprire il caso cross-process**: il registro in volo è per processes. Per due Producer/worker diversi, aggiungere una prenotazione nell'ObjectStore con chiave `inflight/<key>` e lease breve: chi trova la prenotazione attende il certificato con polling a backoff, con timeout ≤ budget della lane. Non trasformare la prenotazione in un lock distribuito permanente: se muore il proprietario, la lease scade e il MISS prosegue.
7. **Aggiungere limiti**:
   - massimo attendenti per entry (per evitare un fan-out infinito);
   - `deadline` derivata dal budget del job;
   - metrica `localized_render_inflight_wait_seconds` con istogramma: se la attesa supera il costo di un render fresco, il singleflight è controproducente e va disattivato per quella chiave.
8. **Registrare l'esito in VS-06**: `result=hit_inflight`, `wait_ms`, `owner_run_id`.

## Test da aggiungere

- `runner_localized_render_inflight_test.go`: tre richieste concorrenti con stessa chiave → una sola chiamata all'enqueuer, tre callback con identità di scena diversa.
- `..._cancel_test.go`: l'attendente viene cancellato; l'owner continua e certifica; `refs` torna a 0.
- `..._failure_test.go`: errore typed dell'owner propagato a tutti; zero retry automatici.
- `..._window_test.go`: chiavi uguali ma finestre non incluse → due owner.
- Test di lease ObjectStore: due processi simulati, uno muore, la lease scade e il secondo renderizza.

```bash
cd refactored
go test ./internal/capabilities/scripts/... -run 'Inflight|Singleflight' -race -count=1
go test ./internal/capabilities/localization -run 'RenderReuse' -count=1
```

## Criteri di chiusura

- [ ] Con 10 richieste concorrenti della stessa variante, il worker riceve 1 solo render.
- [ ] Ogni richiesta riceve l'artefatto con la propria identità editoriale.
- [ ] Nessun attendente può bloccare oltre il budget; nessun owner può essere cancellato da un attendente.
- [ ] Canary Sauce Walka 02: `hit_inflight > 0` nella telemetria e tempo GPU per clip in calo.

## Non fare

- Non usare un lock globale per chiave che serializzi anche i MISS diversi: la chiave è già la variante visiva, quindi solo i realmente equivalenti devono attendere.
- Non spostare il singleflight dentro RenderingGen senza un'identità condivisa: il worker non conosce il fingerprint del produttore e rischierebbe di unire render con ASS diverso.
- Non considerare "in volo" un render il cui artefatto non è ancora stato verificato: finché non c'è SHA/avcC, è solo una promessa.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Registro in volo in `internal/capabilities/scripts/renderdedupe/inflight.go`: un solo owner per chiave, waiter cancellabili, errori typed su failure/timeout.

**Verifica eseguita:** `go test ./internal/capabilities/scripts/renderdedupe -count=1 -race` → OK.

**Resta per la chiusura:** Collegare il registro al runner in un deploy pianificato e mostrare un fan-out reale con un solo worker GPU per variante.

## Pulizia duplicazioni — 22/12 15:25 UTC

`localizedRenderCoalesceKey` usa la stessa primitiva `digest.CanonicalJSONSHA256` di `VariantKey`: chiavi cross-run restano identiche, ma la serializzazione non ha più due implementazioni.

**Verifica:** `go test ./internal/kernel/digest ./internal/capabilities/scripts/... ./internal/capabilities/finalization -count=1` → tutti i package OK.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Collegare il registro al runner in un deploy pianificato e mostrare un fan-out reale con un solo worker GPU per variante.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
---

## Composizione VS pronta — 22/12 16:40 UTC

**Completato:** `internal/app/wiring/vscomposition` costruisce in un unico punto `renderdedupe` (piano + registry in-flight), `mediapreflight.Gate`, `LocalFinalizer`, `phasescheduler` e `editorialvariety`; i test del package verificano piano 2 placement → 1 render, gate legato allo SHA, corsia GPU singola, pubblicazione una sola volta e warning advisory. Nessun comportamento di rendering è stato cambiato.

**Resta per la chiusura:** adottare questi metodi nei siti di produzione (runner, preflight, finalizzazione) in un deploy pianificato, con job reale e metriche. Il package da solo non chiude il ticket.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
