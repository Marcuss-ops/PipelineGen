# P1-02 — Preset distruttivi (`brush_cross_out`), ellissi fuori bordo, targhetta vuota ed evidenziatori disallineati

**Stato:** APERTO  
**Priorità:** P1 (alta visibilità — difetti grafici grossolani a schermo)  
**Repository:** `ChrononTemplate/`, `refactored/`, `RenderingGen/`

---

## 1. Evidenza fattuale in R61 (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`)

Ogni singolo difetto grafico della revisione mappa 1:1 a un motion ID preciso nel piano R61:

| Timestamp | Overlay ID in R61 | Motion ID | Difetto visibile |
|---|---|---|---|
| `03:04–03:06` | `brush-cross-out__scene-02-collaborazione-image-1__image__01` (`182624–187624 ms`) | **`brush_cross_out`** | Grande X nera (`#0F172A`, `stroke.width: 5`, `path_kind: "cross"`) sopra il volto di Costanzo |
| `04:44–04:48` | `brush-circle-focus__scene-03-la-relazione-image-1__image__01` (`283376–288376 ms`) | **`brush_circle_focus`** | Ellisse troppo grande (`path_kind: "ellipse"`, `sync_transform: true`) che esce dai confini della foto |
| `09:14–09:16` | `image-parallax-frame__scene-06-una-cronologia-image` (`552224–557224 ms`) | **`image_parallax_frame`** | Foto semitrasparente + targhetta scura **completamente vuota** + cornice sproporzionata |
| `00:14–00:20` | `doc-08-mixed-font-emphasis__il-dato-e-importante-p` (`14000–20216 ms`) | **`doc_08_mixed_font_emphasis`** | Evidenziatore arancione che attraversa parzialmente le parole |
| `10:08–10:10` | `doc-07-word-impact-reveal__la-televisione-ha-conse` (`606776–610845 ms`) | **`doc_07_word_impact_reveal`** | Evidenziatore non allineato ai confini reali delle parole |

---

## 2. Causa radice nel codice (file per file)

1. **`ChrononTemplate/catalog/motion_catalog.v1.json` (righe 912–965)**  
   `brush_cross_out` definisce `image_recipe.components[0]`: `type: "shape", path_kind: "cross", placement: "after_image", stroke: {color: "#0F172A", width: 5}`. È un effetto **semanticamente negativo** (cancellare/smentire un'affermazione), eppure è nel pool automatico di tutte le immagini generiche (`targets: ["image", "text", "shape"]`, `render_safe: true`)!

2. **`ChrononTemplate/catalog/motion_catalog.v1.json` (righe 748–805)**  
   `brush_circle_focus` definisce `path_kind: "ellipse"`, `sync_transform: true`, `placement: "after_image"` senza clip né adattamento all'aspect ratio / bounding box reale del layer immagine. Quando la foto non è quadrata o è più piccola della canvas virtuale, l'ellisse deborda.

3. **`ChrononTemplate/catalog/motion_catalog.v1.json` (righe 7646–7720)** e **`RenderingGen/renderinggen/internal/overlay/entity_card_layout.go` (righe 108–145)**  
   - `image_parallax_frame` usa `position_z: 15`, `rotation_y: ±2`, `rotation_x: ±1.5` con una cornice dimensionata sul box generico e non sull'immagine effettivamente escalata (`aspect_ratio` mismatch).
   - `ResolveEntityCardLayoutAtSize` ritorna `CaptionPreserved=false` quando `caption == ""`, ma il lowering del chrome scuro/targhetta in alcuni percorsi continua a disegnare il box di sfondo anche senza testo (targhetta vuota a `09:14`!) e l'animazione `opacity` lascia la foto semitrasparente durante la transizione/frame campionato.

4. **`refactored/internal/capabilities/animreg/animation_registry.v1.json` (righe 2238–2290)** + **lowering `doc_07_word_impact_reveal` / `doc_08_mixed_font_emphasis`**  
   I rettangoli di evidenziazione vengono posizionati senza calcolare il bounding box reale per parola da metriche glyph (ascent/descent/baseline + advance width dal font attivo `Inter`), causando barre che tagliano verticalmente i glifi o risultano traslate rispetto ai confini di parola.

---

## 3. Soluzione strutturale completa (codice)

### A. Rimuovere `brush_cross_out` dalla selezione automatica
- In `refactored/internal/capabilities/animreg/animation_registry.v1.json` (e `motion_catalog.v1.json`): marcare `brush_cross_out` come `selection_mode: "explicit_only"` (o `semantic_intent: "negation"`). Non deve **mai** essere scelto automaticamente su una foto neutra o su un volto umano.
- Aggiungere il relativo guard nel picker automatico e in `no_destructive_auto_motions` ([P0-04](P0-04-pre-render-and-post-render-qa-gates.md)).

### B. Clamp/clip di `brush_circle_focus` e shape decorative
- In `ChrononTemplate` / `RenderingGen` (lowering di `image_recipe`):
  - dimensionare `ellipse` e `stroke` in percentuale (`<= 0.88`) delle dimensioni **effettive post-fit** dell'immagine (`rendered_w`, `rendered_h`), non della cornice nominale;
  - applicare clip al bounding box del layer (con margine sicuro `stroke_width`) in modo che nessuna ellisse possa mai uscire dalla foto.
  - Per ritratti (`entity_image`), escludere `brush_circle_focus` salvo richiesta esplicita.

### C. Eliminare targhette vuote e foto semitrasparenti (`image_parallax_frame` + `entity_card_layout.go`)
- Nel lowering di `RenderingGen`: **se `strings.TrimSpace(caption) == ""` (`!layout.CaptionPreserved`), non emettere MAI il layer rettangolo/pill della targhetta**.
- La cornice (`frame`/`border`) deve avvolgere strettamente `layout.ImageBounds` post-`fit` (mai una cornice larga fissa attorno a una foto stretta).
- Verificare nel validator pre-GPU ([P0-04](P0-04-pre-render-and-post-render-qa-gates.md)) che il plateau dell'immagine raggiunga `opacity >= 0.95` (non resti semitrasparente a metà curva `fade`).

### D. Metriche reali per gli evidenziatori (`doc_07` / `doc_08`)
- Calcolare i rettangoli di highlight direttamente dai glyph bounds della parola (`x0 = word_start_x - pad_x`, `x1 = word_end_x + pad_x`, `y0 = baseline - ascent - pad_y`, `y1 = baseline + descent + pad_y`), usando lo stesso font (`Inter`) e la stessa `letter_spacing` usati dal renderer del testo.
- Rimuovere offset hard-coded dal template.
- Usare un solo colore highlight derivato dalla palette unica di [P1-03](P1-03-typography-contrast-and-art-direction-coherence.md).

---

## 4. Test richiesti (fail-before / pass-after)

1. `animation_registry_test.go`: la selezione automatica per `image` non restituisce mai `brush_cross_out`.
2. `RenderingGen` test lowering `brush_circle_focus` su foto `16:9` e `9:16`: i vertex/bounds dell'ellisse restano dentro `image_bounds`.
3. `RenderingGen` test lowering con `caption == ""`: zero layer `rect`/sfondo targhetta emessi.
4. Test golden/bounds su `doc_07_word_impact_reveal` e `doc_08_mixed_font_emphasis`: il rettangolo highlight copre interamente il bbox della parola target con margine simmetrico e non invade la riga sopra/sotto.

## 5. Criteri di accettazione

- Zero X nere sopra volti (`03:04`).
- Zero ellissi fuori dai bordi della foto (`04:44`).
- Zero targhette scure vuote e zero foto sbiadite/semitrasparenti (`09:14`, `06:16`).
- Evidenziatori perfettamente allineati alle parole (`00:14`, `10:08`).

## Sincronizzazione fixture con quarantine Vulkan

La registry runtime ha messo in quarantine `brush_chalk_reveal` e `brush_signature_sweep` perché abbassano `shape_repeater_0`, capability non supportata dal Vulkan corrente. Le fixture map-plan continuavano a inviare entrambi i preset, causando mismatch tra request golden, pool animazioni runtime e compiler fixture. Aggiornate le fixture canoniche tramite `UPDATE_OVERLAY_PLAN_FIXTURES=1 go test ./internal/capabilities/scripts -run '^TestRegenerateOverlayPlanFixturesFromRustCompiler$' -count=1`; il package `internal/capabilities/scripts/...` passa dopo la rigenerazione. La chiusura del ticket richiede che ogni motion dichiarato nella fixture sia ancora selezionabile nel registry attivo e supportato dal backend dichiarato.

## Evidenza runtime aggiuntiva R62 — `text_3d_camera_push`

Nel canary correttivo `run_9a242f1f-f204-5154-8d59-0b4c9448df89`, il render del mixed-chain `static__il-primo-passaggio-documentato-e-professionale__mixed-chain__01` è arrivato al frame 44 e il daemon Vulkan ha restituito:

```text
VulkanBackend::draw_node: no legacy-node fallback attached; node='shape' shape_type=2
```

Il piano lega il segmento frase a `text_3d_camera_push`. `ShapeType::RoundedRect` vale 2 (`Chronon3d/include/chronon3d/scene/model/shape/shape.hpp`); `Chronon3d/src/backends/vulkan/vulkan_native_shape_dispatch_rect.cpp` rifiuta i rounded-rect quando lo stato è proiettato oppure richiede un mask senza stroke, mentre il lane GPU stretto non ha fallback legacy. L’errore interrompe il mixed-chain anche dopo che il frame immagine tipizzato viene trasferito da `applyImageStyleToChainSegment` in `overlay_plan_finalize.go`.

Nel tentativo R64 (`run_421ece2d-da13-573a-9cbf-d4d2a4516793`) il planner ha selezionato `text_3d_roll_depth` e ha riprodotto lo stesso errore su `shape_type=2`. Nel tentativo R65 ha scelto `text_3d_orbit_lock` benché questi ID fossero in quarantine: `OverlayPlanCanvas` copiava `AnimationCandidates("phrase.long")` e i bucket short senza filtrare `VulkanMotionQuarantine`. Il difetto è quindi sia nella copertura dei preset sia nel punto di proiezione delle pool.

**Correzione strutturale:** quarantinare tutti i preset `text_3d_*` in `internal/capabilities/animreg/vulkan_capabilities.go` finché la combinazione `RoundedRect + projected/masked state` non è certificata; filtrare le pool short e long automatiche in `overlay_plan_v2_envelope.go`; verificare in `overlay_plan_v2_envelope_test.go` che nessuna motion quarantinata venga spedita al planner. La quarantine si rimuove solo dopo test Vulkan native che coprono i frame iniziale, intermedio e finale, rounded rect con mask, e fallback disabled.

## Evidenza runtime aggiuntiva R75 — `typewriter3d_iso_slide_long`

R75 ha passato il gate editoriale e ha congelato un piano con 2 SHA persona distinti; il render di una frase è poi fallito al frame 1 con `VulkanBackend::draw_node: no legacy-node fallback attached; node='shape' shape_type=1`. Il motion selezionato era `typewriter3d_iso_slide_long`, non ancora quarantinato nel commit in runtime. La nuova riga in `animreg.VulkanMotionQuarantine` lo esclude dalle pool automatiche filtrate finché Vulkan non supporta quel nodo. Il job è rimasto FAILED dopo il crash; la correzione deve essere deployata e provata su un nuovo render.
