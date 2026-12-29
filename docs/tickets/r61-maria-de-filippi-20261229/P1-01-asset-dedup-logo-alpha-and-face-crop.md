# P1-01 — Deduplicazione foto, crop volti face-aware e canale alpha loghi

**Stato:** APERTO  
**Priorità:** P1  
**Repository:** `refactored/`, `BrainRust/`, `RenderingGen/`

**Aggiornamento 2026-12-29:** rotazione dei ritratti verificata e risolta in PipelineGen + BrainRust; crop face-aware e alpha del logo restano aperti.

---

## 1. Evidenza fattuale in R61 (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`)

- **Ripetizione ritratto Maria De Filippi (`entity-image-1216`):** usata **3 volte** nel video (`00:10` scena 1, `01:38` scena 2, `08:16` scena 6) — confermato in `image_bindings` del report R61 (`asset_ids: ["entity-image-1216"]` in tutte e 3 le occorrenze!). Anche `entity-image-3511` (Costanzo) è riusata 2 volte (`00:08` e `08:16`).
- **Foto di Maurizio Costanzo tagliata male (`03:20–03:28`, `06:30–06:34` e apertura):** inquadratura troppo stretta/zoomata che taglia fronte e lati del viso.
- **Logo «Amici» con rettangolo bianco opaco (`07:10–07:12`):** stacco netto del box `#FFFFFF` sopra lo sfondo crema/avorio.

---

## 2. Causa radice nel codice (file per file)

1. **`refactored/internal/capabilities/scripts/vidrush/media_resolver_entity_binding.go` (righe 86–95, 134–156)**  
   `usedCandidates` preferisce varianti diverse, ma **se** il pool filtrato contiene un solo asset (oppure se gli altri asset non passano la verifica o se il catalogo restituisce sempre il top-1 pubblicato), `findEntityImageCandidateFrom` ricade silenziosamente sullo stesso `entity-image-1216` in tutte le scene.

2. **`BrainRust/overlay-compiler/src/editorial_plan_v2/planner/media.rs` (`verified_entity_assets`, righe 362–375; `stamp_entity_image_viewport`, riga 89)**  
   `verified_entity_assets` restituisce sempre la prima lista di asset trovata per quell'entità senza ruotare varianti distinte tra scene né applicare un cooldown minimo di riutilizzo. Inoltre il viewport applicato ai ritratti non porta coordinate di punto focale / face bounding box.

3. **`RenderingGen/renderinggen/internal/processor/prescale_images.go` (righe 20–62, 236–245)**  
   `prescalePlanImages` ridimensiona l'immagine al max dimension `2048px` preservando il file originale senza rilevare `face_bbox` né verificare il rapporto tra crop (`fit: "cover"`) e posizione della testa/occhi. Un `cover` centrato geometricamente su un ritratto verticale o stretto taglia inevitabilmente la fronte.

4. **Loghi (`ORG`/`BRAND`/`WORK_OF_ART`):**  
   Non esiste un controllo alpha-channel / white-matte per asset usati come loghi su canvas chiaro non-bianco (`#F5F3EE` / crema). Il file PNG/JPG con sfondo `#FFFFFF` opaco viene compositato com'è.

---

## 3. Soluzione strutturale completa (codice)

### A. Deduplicazione e rotazione varianti (`media_resolver_entity_binding.go` + `media.rs`)
- Quando `scope == "per_scene"` e `max_per_entity > 1`, `media_resolver_entity_binding.go` deve passare al planner **tutte** le varianti verificate disponibili (non un solo `asset_id` ripetuto per ogni scena).
- In `BrainRust` (`media.rs`), mantenere una mappa `used_asset_digest_last_scene_us` e:
  - scegliere per prima la variante verificata non ancora usata nel run;
  - se tutte le varianti sono già state usate, applicare un cooldown minimo (es. non mostrare lo stesso `sha256` a meno di 90–120 s di distanza **oppure** saltare la ripetizione non necessaria e tenere la sola prima/ultima apparizione quando l'entità ha 1 sola foto).

### B. Crop face-aware e protezione portrait (`prescale_images.go` + `stamp_entity_image_viewport`)
- Per ogni `entity_image` di tipo `PERSON`:
  - Default **`fit: "contain"`** con cornice/ombra leggera e dimensioni proporzionate all'aspect ratio sorgente (mai forzare `cover` cieco su un volto).
  - Quando è richiesto `cover`, calcolare `focal_point` dal face detector (o fallback `y = 0.25` upper-third rule per ritratti verticali invece di `y = 0.50`) e verificare che `face_bbox` + margine superiore 15% resti interamente dentro il viewport.
  - Se `source_width < 0.67 * rendered_width` (upscale > 1.5x), ridurre il viewport alla dimensione nativa sicura oppure scartare l'asset (collegato a [P0-03](P0-03-asset-watermark-quality-and-semantic-gate.md)).

### C. Gestione alpha/sfondo dei loghi
- In fase di verifica asset per `kind == "logo"` o query contenenti `"logo"`:
  - ispezionare se il file ha canale alpha (`has_alpha`) o se i bordi sono uniformemente `#FFFFFF`/`#FEFEFE` opachi;
  - se il logo ha sfondo bianco opaco su un canvas non bianco:
    1. preferire candidati PNG/WebP con alpha trasparente in fase di ranking;
    2. in alternativa, applicare key/despill solo se background uniforme (o renderizzare il logo con `mix_blend_mode: multiply` su sfondo chiaro — **zero** rettangolo bianco visibile);
    3. come ultima risorsa, fallire closed in `logo_alpha_on_canvas` ([P0-04](P0-04-pre-render-and-post-render-qa-gates.md)).

---

## 4. Test richiesti (fail-before / pass-after)

1. `media_resolver_entity_binding_test.go`: entità con 3 varianti verificate su 3 scene → assegna 3 `sha256` distinti, non 3× la stessa foto.
2. `BrainRust` test in `media_tests.rs`: entità con 1 solo ritratto su 2 occorrenze distanti < cooldown → seconda occorrenza soppressa o distanziata secondo policy.
3. Test `prescale` / `entity_card_layout`: ritratto verticale con `face_bbox` in alto → `contain` / anchor superiore non taglia la fronte.
4. Test logo opaco `#FFFFFF` su canvas `#F5F3EE` → segnalato da `logo_alpha_on_canvas` o reso con `multiply`/alpha senza bordo visibile.

## 5. Criteri di accettazione

- Nessun ritratto identico ripetuto a raffica se esistono varianti verificate nel pool.
- Zero fronti o lati del viso tagliati sui ritratti di Costanzo e Maria.
- Zero rettangoli bianchi visibili attorno al logo *Amici* (`07:10`).

## 6. Evidenza implementazione e runtime R90

La perdita delle varianti tra il binding Go e il planner Rust è stata corretta nei commit `c3c2c3812` (PipelineGen) e `f1185650` (BrainRust): `VerifiedEntityAsset` porta ora `scene_id`; Go non deduplica più asset di occorrenze in scene diverse; Rust sceglie prima l'asset con `scene_id` esatto e mantiene il fallback globale per i vecchi payload.

- Test Go mirati: `TestAugiasCrossSceneEntityKeepsOneStableIdentity` e `TestOverlayPlanMediaKeepsDifferentPortraitsForSamePersonByScene` PASS.
- Suite `cargo test -p overlay-compiler`: 323 unit test, 5 editorial contract test e 34 overlay contract test PASS.
- R90 (`run_0e7723b2-e676-5414-b73c-732e215bdea7`): 6 digest distinti nel piano sigillato, 6 overlay immagine in 6 scene, `entity_concordance.mismatched=0`; gate editoriale PASS.
- Il render locale di tutti i 14 item R90 è completato. Il job finale è poi fallito nella consegna remota per il problema di asset bridge descritto in [LF-03](../lean-audit-20261224/LF-03-publishing-final-fragment-not-found.md), quindi questo risultato verifica la rotazione nel piano e non costituisce prova del crop nel video consegnato.

Restano da implementare e verificare i punti B e C sopra: il crop dei ritratti e la rimozione/gestione del matte bianco del logo *Amici*.
