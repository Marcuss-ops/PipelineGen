# VS-02 · Deduplicazione preventiva delle varianti render

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/scripts/runner_localized_render.go`, `runner_localized_render_coalesce.go`, `internal/capabilities/localization/fingerprint.go`, `render_reuse.go`, `internal/capabilities/scripts/renderunits/`
**Evidenza:** Sauce Walka 01: 112 render richiesti, 38 varianti uniche, 74 duplicati interni (17m 45s GPU). Sauce Walka 02: 58 render, 30 output distinti, 56 ripetuti. Sette video: 319 duplicati interni su 840.

[Indice della wave](00-INDEX.md) · Correlati: [VS-01](VS-01-fingerprint-framegate-identita-artefatto.md), [VS-03](VS-03-singleflight-render-equivalenti.md), [VS-04](VS-04-cache-persistente-cross-run.md)

## Problema ed evidenza verificata

Il piano editoriale richiede N placement; il runner ne fa derivare N richieste GPU. La ripetizione editoriale è lecita, ma il rendering della stessa variante visiva non lo è. L'audit mostra che su Sauce Walka 01 il 66% dei render produceva byte già ottenuti nello stesso episodio.

Esiste già un coalescer (`runner_localized_render_coalesce.go`) che unisce scene sulla stessa clip/lingua, ma con tre limiti precisi:

1. `localizedRenderCoalescable` richiede `Render.Subtitles == nil || !Enabled` (riga 405): i render con sottotitoli bruciati, che sono la maggioranza nei payload verbatim, **non** vengono coalesciati.
2. `localizedRenderCoalesceKey` include `RunID` (riga ~430): l'unione è solo intra-run.
3. L'unione avviene al momento dell'enqueue, non su un piano già compilato: non c'è una vista "tutte le varianti uniche del piano" prima del fan-out.

## Causa radice

Manca una fase di **compilazione delle varianti**: il fan-out è indicizzato per placement, mentre la GPU dovrebbe essere indicizzata per artefatto. La chiave di una richiesta GPU è l'identità visiva di VS-01 (fingerprint + digest ASS), non `(SceneID, PlacementIndex)`.

## Soluzione passo per passo

1. **Definire la chiave di variante canonica** in un unico punto, per esempio `renderunits.RenderVariantKey`:
   - `localization.Fingerprint(plan)` (già include ASS digest via `RenderReuseKey`, sorgente, finestre, stile, lingua, overlay, avcC e versione renderer);
   - `assSHA256` effettivo prodotto dalla compilazione sottotitoli;
   - `publication_lane` (ObjectStore vs Drive, `video_only`) quando cambia i byte o il contratto;
   - **escludere** `RunID`, `SceneID`, `PlacementIndex`, `JobID`.
   - Riutilizzare `RenderReuseKey(plan, ass)` invece di scrivere una quarta implementazione: il progetto soffre già di troppe chiavi parallele.
2. **Aggiungere una fase `planRenderVariants` prima di `dispatchPendingRenders`** in `scene_ready_coordinator.go`/`runner.go`:
   - attraversare tutti i placement già compilati (inclusi fixed-media e overlay window);
   - per ciascuno calcolare `RenderVariantKey`;
   - costruire `map[RenderVariantKey][]PlacementRef` dove `PlacementRef` conserva scena, indice, finestra richiesta, callback `OnRenderReady/OnRendered/OnFailed`.
   - Il risultato è un piano di rendering: `varianti uniche` e `richieste totali`.
3. **Sostituire l'enqueue per placement con l'enqueue per variante**:
   - una sola richiesta GPU per chiave;
   - tutti i `PlacementRef` della stessa chiave vengono legati come fan-out dell'unico risultato tramite `renderunits.BindLocalizedRenderResult` (già usato da `bindLocalizedRenderIdentity`);
   - se due placement chiedono finestre diverse ma compatibili (una inclusione), usare la finestra massima come fa già `localizedRenderCovers`; se le finestre si sovrappongono parzialmente senza inclusione, **non** unire: sono artefatti diversi.
4. **Estendere `localizedRenderCoalescable` ai render con sottotitoli**, ma solo a parità di ASS digest e stile: togliere il veto `Render.Subtitles.Enabled` dopo aver verificato che la chiave include `SubtitleSHA256` e `assSHA256`. Aggiungere test che due scene con lo stesso testo ma ASS diverso restino separate.
5. **Rimuovere `RunID` dalla chiave di coalescer** dopo VS-01: il run non è un fatto visivo. Mantenere però una dimensione di *scope* separata per le policy che cambiano i byte (profile, backend, avcC richiesto, `skip_drive_publication`).
6. **Preservare l'ordine editoriale**: il fan-out deve restituire l'artefatto a ogni placement con la propria identità (scena/indice/finestra), esattamente come fa oggi `localizedRenderForMember`. Non riordinare i segmenti del piano finale: VS-18 userà il piano compilato, non l'ordine di completamento GPU.
7. **Rendere la deduplicazione osservabile**: emettere un evento strutturato `RENDER_PLAN_COMPILED {run_id, placements, render_requests, unique_variants, dedup_savings}` e consumarlo in VS-06. È la prova che Sauce 01 passa da 112 a circa 38 richieste.
8. **Fail-closed sulla chiave incompleta**: se un campo visivo obbligatorio manca (per esempio `assSHA256` vuoto con burn-in attivo), non deduplicare: eseguire il render. Un falso hit è molto peggio di un render extra.

## Test da aggiungere

- `internal/capabilities/scripts/renderunits/render_variant_key_test.go`: due placement identici tranne scena/indice → stessa chiave; ASS diverso, lingua diversa, avcC diverso, finestra non inclusa → chiave diversa.
- `internal/capabilities/scripts/runner_localized_render_coalesce_test.go`: estendere `TestLocalizedRenderCoalescerKeepsBurnInSeparate` con due casi: burn-in con ASS identico (deve unirsi) e burn-in con ASS diverso (deve restare separato).
- Test di integrazione su un piano sintetico di 185 placement/38 varianti: asserire 38 enqueue, 185 callback di completion, timeline ordinata invariata.
- Replay dei tre payload Sauce Walka v4: asserire che le 33 clip condivise producano lo stesso numero di chiavi nei tre episodi.

```bash
cd refactored
go test ./internal/capabilities/scripts/... -run 'Coalesc|RenderVariant|Dedup' -count=1
go test ./internal/capabilities/localization -run 'RenderReuseKey|Fingerprint' -count=1
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh ops/jobs/goal_batch_20261221/payloads/sauce-walka-upd-01-verbatim-bgm1-1p1x-v4.generate.json goal
```

## Criteri di chiusura

- [ ] `RENDER_PLAN_COMPILED` emesso e salvato per un job reale.
- [ ] Su Sauce Walka 01 (replay) `render_requests` ≤ 40 con `placements=185`.
- [ ] Nessun placement perde il proprio callback o cambia posizione nella timeline.
- [ ] Test burn-in/ASS verdi.
- [ ] Canary live con riduzione misurata dei render GPU e SHA finali invariati.

## Rischi e rollback

Rischio principale: un falso hit che brucia sottotitoli vecchi. Mitigazione: chiave include digest ASS e verifica SHA del cached artifact; rollback == disattivare la fase `planRenderVariants` con un flag e tornare all'enqueue per placement. Non disattivare VS-01 insieme: senza fingerprint stabile il rollback non serve.

## Non fare

- Non deduplicare su chiavi approximate ("stessa clip, same lingua") senza ASS/avcC/finestra: il rischio è una sostituzione visiva.
- Non riordinare i placement per raggruppare le varianti: l'ordine editoriale è un invariante.
- Non unire finestre parzialmente sovrapposte: solo l'inclusione è sicura (`localizedRenderCovers`).

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Pacchetto `internal/capabilities/scripts/renderdedupe/` con `VariantKey`, `Compile`, inclusione finestre e fail-closed; `RunID` rimosso dalla chiave del coalescer in `runner_localized_render_coalesce.go`.

**Verifica eseguita:** `go test ./internal/capabilities/scripts/renderdedupe -count=1 -race` e `go test ./internal/capabilities/scripts -run LocalizedRenderCoalescer -count=1` → OK.

**Resta per la chiusura:** Emissione reale di `RENDER_PLAN_COMPILED` e replay Sauce 01 con `placements=185`, `render_requests≤40`, byte finali invariati.

## Pulizia duplicazioni — 22/12 15:25 UTC

`VariantKey.String` usa ora `digest.CanonicalJSONSHA256`; il vecchio `itoa` locale è stato eliminato in favore di `strconv.FormatInt`. Nessun cambiamento di byte: `CanonicalJSONSHA256(v) == SHA256Bytes(json.Marshal(v))`.

**Verifica:** `go test ./internal/kernel/digest ./internal/capabilities/scripts/... ./internal/capabilities/finalization -count=1` → tutti i package OK.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Emissione reale di `RENDER_PLAN_COMPILED` e replay Sauce 01 con `placements=185`, `render_requests≤40`, byte finali invariati.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
---

## Composizione VS pronta — 22/12 16:40 UTC

**Completato:** `internal/app/wiring/vscomposition` costruisce in un unico punto `renderdedupe` (piano + registry in-flight), `mediapreflight.Gate`, `LocalFinalizer`, `phasescheduler` e `editorialvariety`; i test del package verificano piano 2 placement → 1 render, gate legato allo SHA, corsia GPU singola, pubblicazione una sola volta e warning advisory. Nessun comportamento di rendering è stato cambiato.

**Resta per la chiusura:** adottare questi metodi nei siti di produzione (runner, preflight, finalizzazione) in un deploy pianificato, con job reale e metriche. Il package da solo non chiude il ticket.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
