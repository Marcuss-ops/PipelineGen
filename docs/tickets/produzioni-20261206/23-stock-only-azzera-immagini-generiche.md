# 23 — `stock_only` azzera le immagini senza entità anche quando il payload le chiede

**Data:** 2026-12-06
**Area:** `internal/kernel/script/media_requirements.go`, `internal/app/modules/script/media_cert.go`
**Impatto:** medio — `overlay_categories.images=enabled` e
`max_image_overlays>0` producono solo ritratti di entità; le immagini generiche
non compaiono e nessun warning lo dice
**Stato:** risolto (2026-12-06)

## Sintomo

Payload `albano-romina-20261206-5scene-epilogo-images.generate.json`:

```json
"media_mode": "stock_only",
"overlay_categories": {"images": "enabled"},
"max_image_overlays": 12,
"media_plan": {"provider_policy": {"internet_images": "enabled"},
               "planner": {"max_images_per_scene": 0}}
```

Il piano risultante (`job_1796572773696900716_ee779767`) contiene 10 overlay
immagine, **tutti** `entity_image` (Al Bano, Romina Power, Tyrone Power, Linda
Christian, Ylenia, Riccardo Fogli, Romina Jr., Papa Giovanni Paolo II) e
**zero** immagini senza entità, pur essendo il budget 12.

## Causa

`ResolveMediaRequirements` azzera la lane delle immagini di scena quando il
modo non è né `stock_only` né `clip_only`… al contrario:

```go
sceneImages := generateSceneImages != ToggleDisabled &&
    imagesPerScene > 0 &&
    mediaMode != MediaModeStockOnly && mediaMode != MediaModeClipOnly
...
fanout := 0
if sceneImages { fanout = imagesPerScene }
```

Con `media_mode=stock_only`, `ImageFanout` è **sempre 0**, quindi il producer
non acquisisce candidati generici (`ImagesPerSegment = ImageFanout` in
`BuildRuntimeMediaCertSpec`) e il compilatore degli overlay non ha immagini da
distribuire. Il payload non riceve alcun avviso: `images: enabled` sembra
attivo perché le entity image funzionano (sono una lane separata, guidata dal
catalogo persone).

## Fix proposto

Scegliere una delle due e dichiararla nel payload:

1. **Consentire le immagini di scena in `stock_only` come overlay** (non come
   sostituto del visuale stock): `sceneImages` vero anche in `stock_only`,
   lasciando `StockBound: true` alle scene perché il visuale resta lo stock —
   l'immagine è un overlay, non una sostituzione.
2. **Rifiutare la combinazione**: se `overlay_categories.images=enabled` e
   `media_mode=stock_only`, errore `IMAGES_UNAVAILABLE_IN_STOCK_ONLY` che
   spieghi che solo le entity image sono disponibili.

In entrambi i casi il comportamento deve essere visibile: oggi il piano
sembra soddisfare la richiesta e non la soddisfa.

## Verifica

- Piano r5: `overlay_plan.items` → `entity_image` 4, `image_chain` 2 (6
  segmenti, tutti `entity_image`), nessun item `image` generico.
- Nessun `problem`/`warning` nel preflight API su questa configurazione
  (`ok: true`).

## Correzione applicata (2026-12-06)

Scelta l'opzione 2 nella forma che non spegne una lane reale: l'esito
entity-only è dichiarato, e una richiesta esplicita di immagini generiche è
rifiutata.

- `payloadcheck.SemanticWarnings`: `IMAGES_ENTITY_ONLY_IN_MEDIA_MODE` quando
  `media_mode` è `stock_only`/`clip_only` e il payload abilita la categoria
  immagini o un budget (`max_image_overlays`/`images_per_scene`). Il job Albano
  resta inviabile e l'operatore sa che vedrà solo ritratti di entità.
- `payloadcheck.SubmissionErrors`:
  `IMAGES_UNAVAILABLE_IN_MEDIA_MODE` quando
  `output.generate_scene_images=enabled` **e** `script_params.images_per_scene>0`
  in quei modi: la richiesta non è realizzabile e fallisce al submit.
- `ResolveMediaRequirements` resta invariato: il visuale stock/clip resta
  l'unico visuale di scena; l'immagine sarebbe un overlay, non una sostituzione.

Test: `TestSemanticWarningsFlagsEntityOnlyImagesInStockOnly`,
`TestSemanticWarningsAcceptsImageCategoryDisabledInStockOnly`,
`TestSubmissionErrorsFailsClosedOnExplicitSceneImagesInStockOnly`.
