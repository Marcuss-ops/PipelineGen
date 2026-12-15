# Identità di placement e artifact di render

**Stato** — APERTO — la stessa clip sorgente con finestre diverse può collidere su un solo render/asset
**Priorità** — P0
**Collegati** — [01 · Intro e outro con clip di durate diverse](../garlasco-longform-20261214/01-intro-multiclip.md), [02 · Audio originale senza asset nel piano canonico](../garlasco-longform-20261214/02-binding-audio-clip.md)

## Sintomo

Nel report il finalizzatore associa allo stesso `clip_id` un artifact da 672 frame mentre un altro placement richiede una finestra più lunga. L'agente aggira il problema usando 38 clip tutte differenti. Questo è un workaround, non una correzione.

## Cosa è già nel codice

- `internal/capabilities/scripts/renderunits/render_units.go`: `SceneRenderUnit` contiene `Scene`, `ClipIndex`, `Clip`; `RenderUnitsForScene` produce una unità per clip nelle fixed media. Ma `RenderUnitKey(sceneID, clipID)` (riga 524) è solo `sceneID + "/" + clipID`: **non include `ClipIndex` né la finestra**. Due placement della stessa clip nella stessa scena collassano sulla stessa chiave (progress, dedup, osservazioni).
- `internal/capabilities/localization/plan.go`: `LocalizedClipPlan` contiene `SceneID`, `ClipID`, `SourceAssetID`, `DurationMS`, ma **non contiene source-in/source-out**. `internal/capabilities/localization/compiler.go:131` imposta `SourceInUS: 0`: un render localizzato parte sempre dall'inizio della sorgente.
- `internal/capabilities/localization/fingerprint.go`: `Fingerprint` include `duration-ms`, non l'inizio della finestra. Due finestre della stessa durata con inizio diverso hanno lo stesso fingerprint/revision.
- `internal/capabilities/scripts/finaljob/final_job_clip_assets.go`: `CertifiedLocalizedRenderForClip(result, SceneID, clipID, language)` restituisce il **primo** render certificato che corrisponde a scena+clip+lingua, senza indice placement né finestra. `resolveFinalJobFixedMediaAsset` usa quello.
- `internal/capabilities/scripts/contract/ports_execution.go`: `LocalizedRenderResult` ha `SceneID`, `SceneIndex`, `Language`, `ClipID`, `RenderJobID`, `AssetID`, `SHA256`, durate; non ha placement index né finestra sorgente.

Quindi la sorgente è già distinta dal render (`SourceAssetID` vs `AssetID`), ma l'identità della **variante** (placement + finestra) non è completa.

## Modello di identità corretto

```
source_asset_id        (la clip nel catalogo, es. yt_xxx)
  ≠ render_artifact_id (i byte prodotti per una variante: asset_id/SHA del render)
  ≠ timeline_placement_id (la posizione nella timeline: scena, indice, finestra)
```

La stessa sorgente può avere due placement con finestre, audio, sottotitoli o effetti diversi. Ognuno deve avere la propria variante renderizzata. Se due placement chiedono la stessa variante (stessa finestra, stessi effetti, stessa lingua), il riuso dello stesso artifact è corretto.

## Correzione completa

1. **Estendere l'identità della unità di render.** In `renderunits/render_units.go` aggiungere un campo alla unità o un parametro a `RenderUnitKey` che includa `ClipIndex` e la finestra (`SourceInUS`/`SourceOutUS` o `SourceInMS`/`DurationMS`). Esempio: `scene/<scene>/clip/<clip>/index/<i>/in/<ms>/out/<ms>`. Aggiornare tutti i chiamanti (fanout, progress, metriche, recovery). Per le unità storiche con indice 0 e clip intera mantenere una forma retrocompatibile solo in lettura, non per le nuove chiavi.
2. **Rappresentare la finestra nel piano di localizzazione.** Aggiungere a `LocalizedClipPlan` (e a `SourceInput`) i campi della finestra sorgente: `SourceInMS`/`SourceOutMS` oppure `SourceInUS`/`DurationUS`. In `LocalizedClipPlan.Validate` verificare che inizio ≥ 0, fine ≤ durata sorgente, fine > inizio. In `localization/compiler.go` passare `SourceInUS` reale alla timeline e al render (non più 0). In `Fingerprint` includere inizio e fine della finestra, così la revisione (`localizedRevision`) cambia quando cambia la finestra. In `planbuilder.go` passare la finestra dalla scena/binding al piano.
3. **Estendere il risultato del render.** In `LocalizedRenderResult` aggiungere `PlacementIndex` (o `PlacementID`), `SourceInUS`, `SourceOutUS` e `VariantKey` (la chiave della unità). Popolarli in ogni punto in cui si aggiunge un render a `result.LocalizedRenders` (`runner_localized_render.go`, `runner_phase_script.go`, `final_job_subtitles.go`). Aggiornare `dedupeLocalizedRenders` e la pubblicazione/checkpoint per usare `VariantKey` + SHA, non solo scena+clip+lingua.
4. **Risolvere per placement nel final job.** In `finaljob/final_job_clip_assets.go`:
   - sostituire `CertifiedLocalizedRenderForClip(result, SceneID, clipID, language)` con una ricerca che richieda `(SceneID, PlacementIndex/ClipIndex, ClipID, Language, SourceInUS, SourceOutUS)`; in assenza di match, errore esplicito, non fallback al primo render;
   - far passare il placement (indice e finestra) da `appendFixedSegment` a `resolveFinalJobFixedMediaAsset`;
   - verificare che la durata del render richiesto corrisponda alla finestra del placement (la tolleranza di 50 ms resta sul contenitore, non sulla scelta della variante);
   - nel piano compilato il segmento video deve referenziare l'**asset ID del render** (con il suo SHA), mentre la finestra di timeline resta sul placement. Se due placement condividono lo stesso render, l'asset può essere lo stesso; se differiscono, devono essere due asset distinti.
5. **Runtime asset e handoff.** Verificare che `finalJobRuntimeAssetsFromValues` / `appendFinalJobRuntimeAssetTyped` deduplichino per `(asset_id, sha256)` e non per `clip_id`; che `RuntimeAssetV1` usi l'asset ID del render; che il manifest di consegna riporti per ogni placement `placement_id`, `source_asset_id`, `render_artifact_id` (asset ID + SHA), scena, finestra, lingua.
6. **Togliere il divieto implicito delle clip ripetute.** Rimuovere l'assunzione operativa "usare 38 clip differenti": con identità di variante corretta la stessa sorgente può comparire più volte. Se esiste un controllo di payload che lo impedisce, rimuoverlo o limitarlo ai soli casi di vera duplicazione editoriale (stesso episodio, stessa clip, stessa finestra).
7. **Test.**
   - `renderunits`: due unità della stessa clip in una scena con indici 0/1 e finestre diverse → chiavi diverse; stessa finestra e stesso indice → stessa chiave.
   - `localization`: due piani con stessa sorgente e durata ma `SourceInMS` diverso → fingerprint e revision diversi; il compilatore produce una timeline che parte dall'inizio corretto.
   - `finaljob`: fixture con una sorgente usata in due placement (28 s e 45 s) → due render distinti, durate corrette, nessun riuso del primo; fixture con due placement identici → un solo artifact riusato.
   - **Caso reale del report**: stessa clip, placement A raccordo 28 s, placement B clip integrale 45 s: entrambi presenti nel piano e nel video, con l'audio/effetti corretti per ciascuno.
8. **Canarino.** Inserire il riuso della stessa sorgente con due finestre diverse nel canarino del ticket 09.

## Prova di chiusura

Test unitari verdi su renderunits, localization e finaljob. Canarino con una stessa clip in due placement di durata diversa: il video contiene entrambi, con finestre e audio corretti, e il manifest mostra due `render_artifact_id` distinti collegati alla stessa `source_asset_id`. Nessun obbligo di usare clip tutte differenti.

## Esito implementazione (15 dicembre 2026)

- `renderunits`: `SceneRenderUnit`/`RenderUnitKeyWithWindow`/`RenderUnitKeyForUnit` includono indice clip e finestra (`source_in/out_ms`); `RecordRenderStageProgress` usa il `VariantKey`.
- `localization`: `LocalizedClipPlan` ha `SourceInMS`/`SourceOutMS`/`PlacementIndex`, validati; `Fingerprint` e `localizedRevision` includono la finestra; il compiler imposta `Video.SourceInUS` reale e il manifest frame count dell'asset sorgente intero.
- `LocalizedRenderResult` ha `PlacementIndex`, `SourceInUS`, `SourceOutUS`, `VariantKey`; `LocalizedRenderInput` propaga la finestra; tutti i fan-out (fixed, script, voiceover, streaming) la popolano.
- `finaljob`: `CertifiedLocalizedRenderForPlacement` e `resolveFinalJobFixedMediaAssetForPlacement` risolvono per placement+finestra senza fallback al primo render; il builder fixed usa indice e finestra del placement.
- Test: `renderunits/render_units_window_test.go`, `localization/window_identity_test.go`, `finaljob/final_job_placement_resolution_test.go` (verdi).
- Dedupe runtime asset in `finaljob/final_job_handoff.go` ora per `(role, asset_id, sha256)` con fallback SHA di `final_audio_sha256`; test `finaljob/final_job_runtime_asset_dedupe_test.go`.
- Manifest di consegna per-placement (`contract/delivery_manifest.go`) con `placement_id`, `render_job_id`, `render_artifact_id`, `render_sha256` e SHA master/video finale; allegato ai metadata di `script_json` e `final_video` in `artifacts_persistence.go`; test `contract/delivery_manifest_test.go` e `artifacts_persistence_delivery_manifest_test.go` (verdi).
- Residuo: verifica sul job reale che il manifest allegato corrisponda ai byte scaricati del video finale (canary ticket 09).
