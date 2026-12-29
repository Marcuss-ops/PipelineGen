# P0-04 — Quality gate pre-render, layout validator e QA post-render

**Stato:** APERTO  
**Priorità:** P0 (critico — impedisce di certificare `SUCCEEDED 100%` un video da 4/10)  
**Repository:** `refactored/`, `RenderingGen/`

---

## 1. Evidenza fattuale in R61 (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`)

R61 ha **superato tutti i criteri** di `editorial_gate.v1` in modalità `strict` (`status: "pass"`) ed è stato marcato **`SUCCEEDED 100%`**, pur contenendo:
- 5 leak di istruzioni interne/editoriali;
- Pavia nelle Filippine e Roma che evidenzia l'intera Italia;
- watermark Alamy sul volto di Costanzo;
- X nera sopra il volto di Costanzo (`brush_cross_out`);
- ellisse fuori bordo (`brush_circle_focus`);
- targhetta vuota con cornice gigante (`image_parallax_frame` a `09:14`);
- due `entity_image` sovrapposte allo stesso millisecondo (`494953–497454 ms`);
- immagine sovrapposta a testo (`466760–471760` vs `467780–473519`);
- testo bianco su fondo chiaro (`02:22`, `07:48`).

---

## 2. Causa radice nel codice (file per file)

1. **`refactored/internal/capabilities/scripts/editorialgate/editorial_gate.go` (righe 172–350)**  
   Il gate pre-render oggi controlla solo: `coverage`, `max_gap`, `overlap` (solo tra `text_card`, non `entity_image`/`entity_image` né `image`/`text_phrase`!), `card_duration`, `category_population`, `alpha_contract`, `source_directives` (regex ristretta), `important_phrase_leaves`, `no_chapter_or_bullet_leaves`, `uniform_text_font`, `distinct_entity_image_digests`.
   **Mancano completamente** controlli su:
   - watermark / domini stock nei `asset_refs`;
   - leak meta-editoriali negli overlay text (non solo in `source_text`);
   - compatibilità `map_animation` vs `pin.Scope` (`city` ≠ `country`) e coerenza `country_code`;
   - collisioni `entity_image ↔ entity_image` e `image ↔ text_phrase`;
   - motion distruttive (`brush_cross_out`) in selezione automatica;
   - `short_phrase_*` assegnate a frasi lunghe (`word_count > 5`);
   - contrasto WCAG minimo tra `fill` e sfondo canvas;
   - date nude senza etichetta evento in `documentary.v1`;
   - logo senza canale alpha su sfondo non bianco;
   - upscaling eccessivo (`rendered_w / source_w > 1.5`).

2. **`RenderingGen/renderinggen/internal/overlay/`**  
   Il compilatore layout e `chronon3d_cli` verificano che il JSON sia sintatticamente valido e che il render finisca con exit code 0, ma **non** verificano:
   - che non esistano container/targhette con background visibile e testo vuoto (`caption == ""`);
   - che shape/ellipse decorative restino dentro il bounding box del target;
   - che l'opacità effettiva al plateau (frame centrale) di un'immagine/testo sia ≥ soglia leggibilità.

3. **Assenza di verifica post-render sui frame campionati**  
   Non esiste una passata leggera che controlli i frame del video finale (`result.mp4`) prima della marcatura `SUCCEEDED` / consegna.

---

## 3. Soluzione strutturale completa (codice)

### A. Nuovi criteri tipizzati in `editorial_gate.go` (pre-render, prima di spendere GPU)
Estendere `acceptanceProfileCriteria(ProfileDocumentaryV1, ...)` e la validazione di `Evaluate(cfg)` con criteri espliciti (ciascuno con `name`, `status`, `value`, `threshold`, `detail`):

| Criterio | Regola | Dipendenza |
|---|---|---|
| `no_meta_directives_in_overlays` | 0 match `FindEditorialDirectives` su `source_text` **e** su tutti i testi overlay | P0-01 |
| `no_generic_org_entities` | 0 `ORG` unlinked in blocklist (`società`, ecc.) | P0-01 |
| `map_scope_integrity` | 0 mappe `country`-animation con pin `scope="city"`, 0 salti `country_code` non autorizzati | P0-02 |
| `no_commercial_watermarks` | 0 `asset_refs` provenienti da domini stock o marcati watermark | P0-03 |
| `image_resolution_floor` | `upscale_factor <= 1.5` e `min(w,h)` sopra floor per ogni slot | P0-03 |
| `no_same_time_entity_images` | 0 coppie di `entity_image` con finestra sovrapposta nella stessa scena | P1-04 |
| `no_image_text_collision` | 0 `image` fullscreen/centrate sovrapposte a `text_phrase` | P1-04 |
| `no_destructive_auto_motions` | 0 `brush_cross_out` (e altri preset negativi) con `motion_origin=="auto"` | P1-02 |
| `phrase_lane_match` | 0 `short_phrase_*` su testi con `word_count > 5` | P1-03 |
| `text_wcag_contrast` | contrasto WCAG ≥ 4.5:1 (body) / ≥ 3.0:1 (large) rispetto a canvas/scrim | P1-03 |
| `date_has_event_label` | ogni `TIMELINE_DATE_CARD` ha `event_label` non vuoto | P1-04 |
| `logo_alpha_on_canvas` | ogni `logo` su sfondo non bianco ha canale alpha o scrim coerente | P1-01 |
| `no_excessive_image_reuse` | max 1 riuso per scena / rispetto cooldown quando pool ≥ 2 | P1-01 |

### B. Validator geometrico in `RenderingGen` (pre-GPU)
Nel punto di compilazione `overlay` prima dell'invio al daemon Chronon:
- Fail closed se esiste un layer caption/badge/targhetta visibile (`opacity > 0` + `fill` non trasparente) associato a `text == ""`.
- Fail closed se una shape decorativa (`ellipse`, `ring`, `highlight_bar`) esce di oltre `tolerance` dal bounding box dell'immagine/parola target (salvo opt-in esplicito).
- Fail closed se un layer `image`/`text` non raggiunge `opacity >= 0.85` durante il proprio hold centrale.

### C. Verifica post-render automatica leggera (solo campionamento chiave)
Dopo il join finale (prima di `SUCCEEDED` su `documentary.v1`):
- Estrarre 1 frame al centro di ogni overlay pianificato (dal `result.mp4` + timestamp esatti del piano — ~40 frame totali, non 317 a tappeto).
- Controllare:
  - contrasto effettivo nel bounding box di ogni `text_phrase`/data;
  - assenza di rettangoli scuri vuoti nel bbox di ogni `entity_image`/caption;
  - assenza di crop severo volto (se sono presenti metadata bbox volto);
  - opzionale: passata VLM watermark sui frame contenenti `entity_image` / `image`.
- Scrivere il report strutturato in `pipelinegen-overlay-status/<run_id>.json` (campo `post_render_qa`).

---

## 4. Test richiesti (fail-before / pass-after)

1. Fixture JSON del piano R61 reale (`run_76b998ae...`) passata a `editorialgate.Evaluate`: **oggi** restituisce `pass`; **dopo il fix** deve restituire `fail` elencando esattamente i difetti presenti (`no_meta_directives_in_overlays`, `no_same_time_entity_images`, `no_image_text_collision`, `no_destructive_auto_motions`, `phrase_lane_match`, `map_scope_integrity`, `date_has_event_label`).
2. Test `RenderingGen` pre-GPU: item `entity_image` con `caption=""` e targhetta scura → errore tipizzato; ellipse fuori bounds → errore tipizzato.
3. Test post-render QA su frame sintetico bianco-su-bianco → fallimento `text_wcag_contrast`.

## 5. Criteri di accettazione

- Riproducendo il piano R61 contro il nuovo gate, viene bloccato **prima** di lanciare GPU/TTS costosi.
- Ogni criterio della checklist §5 della revisione R61 ha un `Criterion` automatico misurabile nel report di run.

## Evidenza aggiuntiva R62 — frame perso nelle image-chain

Il R62 di correzione, dopo aver superato il gate editoriale, è stato fermato da RenderingGen con `DOCUMENT_FAILED` su `static__il-primo-passaggio-documentato-e-professionale__mixed-chain__01:seg0`: `frame requires border, shadow, shadows, stroke, or clip_radius_px`. È un errore deterministico di contratto, non un crash Vulkan.

### Causa e modifica file per file

- `refactored/internal/capabilities/scripts/overlayplan/overlay_plan_finalize.go:440-452`: `applyImageStyleToChainSegment` crea un `OverlayItem` probe, chiama `ApplyImageStyle` e copia solo `probe.Params`; `ApplyImageStyle` scrive anche il frame tipizzato in `probe.Frame`. Il valore viene perso qui.
- `refactored/internal/capabilities/overlays/model/chain_coalesce.go:61-85`: `ChainSegment` ha già il campo `Frame *OverlayItemFrame`; il wire contract può trasportare il trattamento senza inventare un nuovo formato.
- `RenderingGen/renderinggen/internal/overlay/semantic_frame.go:68-78`: `validateFrameDeclaration` rifiuta correttamente un semantic frame vuoto. Non allentare questo controllo per far passare il job.
- `refactored/internal/capabilities/scripts/overlayplan/overlay_plan_finalize_test.go`: aggiungere una regressione che applica radius/border run-level a un segmento image, verifica che il frame raggiunga il segmento e che i trattamenti preesistenti non vengano cancellati.

### Fix e dimostrazione

La proiezione deve fondere `probe.Frame` nel frame già presente sulla `ChainSegment` campo per campo: il run-level override sostituisce solo i campi che dichiara, mentre gli altri trattamenti authored restano. Il test deve fallire prima perché il frame run-level manca, e passare dopo. Il renderer resta fail-closed.

La regressione è stata corretta localmente in `overlay_plan_finalize.go` e coperta da `TestApplyPayloadOverlayStyleProjectsImageFrameOntoChainSegment`; `go test ./internal/capabilities/scripts/overlayplan -count=1` è passato. Rimangono necessari rebuild/deploy e un render R62 completato per chiudere il difetto runtime.
