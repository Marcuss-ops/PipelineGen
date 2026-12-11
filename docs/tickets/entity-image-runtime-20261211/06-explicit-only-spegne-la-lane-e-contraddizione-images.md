# 06 — `explicit_only` spegne la lane identità, e `images: disabled` contraddice il payload

**Data:** 2026-12-11
**Priorità:** P0 (i cinque payload `belen_stefano_20261211` non possono produrre ritratti)
**Area:** `internal/capabilities/scripts/vidrush/media_resolver_image_stage.go`,
`internal/capabilities/scripts/vidrush/processor_internet_images_policy.go`,
`internal/capabilities/scripts/vidrush/processor_vidrush_materialization.go`,
`internal/capabilities/scripts/payloadcheck/required_entity_images.go`,
`internal/capabilities/scripts/finaljob/final_job_image_preflight.go`,
`ops/jobs/belen_stefano_20261211/*.generate.json`
**Stato:** `APERTO — diagnosi verificata sul codice, fix non applicato`
**Evidenza:** HEAD `63eff86500`; `jq` sui cinque payload del 2026-12-11;
`entityImageSurfaceEnabled` (`media_resolver_image_stage.go:18-27`);
`entityImageLaneEnabled` (`media_resolver_image_segments.go:28-34`);
`internetImageOptions` (`processor_internet_images_policy.go:10-15`);
`processor_vidrush_materialization.go:206`; `final_job_image_preflight.go:286-303`.

## 1. Sintomo

I cinque payload della wave `belen_stefano_20261211` chiedono immagini:

```json
"overlay_categories": { "images": "disabled" },
"media_plan": {
  "provider_policy": { "internet_images": "enabled" },
  "extraction": {
    "image_search_mode": "explicit_only",
    "entity_images": {
      "enabled": true, "required": false,
      "entity_types": ["PERSON"], "max_per_entity": 5,
      "scope": "per_scene", "upload_to_drive": false
    }
  },
  "planner": { "max_images_per_scene": 2 }
},
"overlay_images": [ 2 pin manuali ]
```

Risultato osservato: nessun ritratto entity-image nel piano; le card persona
restano testo. Il report del 2026-12-11 attribuisce lo zero a
`overlay_categories.images="disabled"`. **La verifica del codice dice che il
colpevole principale è un altro:** `image_search_mode="explicit_only"`.

## 2. Causa principale (verificata): `explicit_only` azzera la superficie

La catena reale è questa:

1. `MediaResolverImageStage` costruisce le opzioni con
   `internetImageOptions(plan)`.
2. `internetImageOptions` passa
   `entityImagesEnabled: entityImageSurfaceEnabled(plan)`
   (`processor_internet_images_policy.go:10-15`).
3. `entityImageSurfaceEnabled` richiede che il modo **non** sia
   `explicit_only` e **non** sia `disabled`
   (`media_resolver_image_stage.go:18-27`). Con `explicit_only` restituisce
   **false**.
4. `processInternetImageSegmentsPhase` fa
   `entityImagesEnabled := entityImageLaneEnabled(options.entityImagesEnabled, imageSearchMode)`
   (`media_resolver_image_segments.go:46`). Con `requested=false` il risultato è
   **false**, anche se `entityImageLaneEnabled` esiste proprio per tenere
   accesa la lane identità in `explicit_only`.
5. Da lì in poi la lane è spenta in **13 punti** che leggono
   `entityImageSurfaceEnabled(plan)`:
   - fan-out: `vidrush_fanout_plan.go:124,133`;
   - materializzazione: `processor_visual_planning.go:330,348`,
     `processor_vidrush_materialization.go:206`;
   - selezione: `processor_vidrush_image_selection.go:53,244,273`;
   - fallback provider: `vidrush_internet_image_candidates.go:60,206`;
   - resolver: `entity_image_resolver.go:161,175`;
   - opzioni del media resolver: `processor_internet_images_policy.go:13`.
6. In particolare `processor_vidrush_materialization.go:206` imposta
   `entityImagePolicy.Enabled = entityImageSurfaceEnabled(plan)`. Con
   `false`, `projectEntityImageBindings` esce subito
   (`media_resolver_entity_binding.go:42-45`) e **nessuna** card persona può
   ricevere un'immagine, anche se i candidati esistessero.

Questo contraddice il contratto scritto nello stesso repository:

- `payloadcheck.go:280-292` dice esplicitamente che `explicit_only` **non**
  spegne la lane identità: restringe solo le query contestuali inferite;
- `entityImageLaneEnabled` (`media_resolver_image_segments.go:28-34`) è stato
  introdotto con lo stesso commento;
- `EntityImagePolicy.PerScene()` riguarda la collocazione dell'overlay, non il
  permesso di cercare.

Quindi non è una scelta editoriale: è un errore di cablaggio. La funzione
`entityImageSurfaceEnabled` risponde a una domanda contestuale ("posso
cercare immagini di scena automatiche?") ma viene usata come se rispondesse a
una domanda identitaria ("l'operatore ha chiesto ritratti?").

## 3. Causa secondaria (verificata): la contraddizione non viene rifiutata

`requiredEntityImageSurfaceErrors` esce subito quando `required=false`:

```go
entity := item.MediaPlan.Extraction.EntityImages
if !entity.Required {        // required_entity_images.go:25-27
    return nil
}
```

Quindi un payload con `entity_images.enabled=true` e
`overlay_categories.images="disabled"` passa il preflight. Le verifiche
successive (enabled, search mode, overlay, stock-only) non vengono mai
eseguite. Il contratto implicito è sbagliato: la coerenza del payload non
dipende da `required`. `required` decide **se il job fallisce quando manca
un'immagine**, non **se il payload è coerente**.

C'è anche un terzo effetto, minore ma reale: `FinalJobImageRequested`
(`final_job_image_preflight.go:286-303`) legge prima
`overlay_categories.images` e, se è `disabled`, restituisce `false` **prima**
di guardare `entity_images`. Di conseguenza
`canvas.RequireEntityImages` e `canvas.StrictEntityImageRequirement` sono
falsi (`runner_overlay_plan_branch.go:157-159`): l'audit non viene costruito
e il gate strict non è armato, anche se la lane identità è accesa.

## 4. Cosa è vero e cosa no nel report

| Affermazione del report | Verdetto |
|---|---|
| `overlay_categories.images="disabled"` ha fatto scartare i ritratti al planner | **Non dimostrato**: il codice Go separa le due lane (`kernel/script/media_requirements.go:51-62`) e `stockBoundImageOverlaysEnabled` legge direttamente `entity_images` (`processor_vidrush_materialization.go:372-383`). Lo zero è spiegato prima, da `explicit_only`. |
| Il payload è contraddittorio e va rifiutato | **Confermato**: `required_entity_images.go:25-27` salta ogni controllo con `required=false`. |
| Il gate/audit va armato anche con `required=false` | **Confermato**: `FinalJobImageRequested` esce prima di guardare la superficie entità. |
| Basta mettere `images: "enabled"` nei cinque payload | **Necessario ma non sufficiente**: con `explicit_only` la lane resta spenta finché non si corregge `entityImageSurfaceEnabled`. |
| Le immagini sono state "emesse" ma il planner le ha scartate | **Da verificare sull'artefatto**: nel codice attuale, con `entityImagePolicy.Enabled=false`, il binder non produce alcuna immagine. La prova va rifatta dopo il fix. |

## 5. Fix completo, passo per passo

### 5.1 Rendere `entityImageSurfaceEnabled` coerente con il contratto

File: `internal/capabilities/scripts/vidrush/media_resolver_image_stage.go`.

Prima:

```go
func entityImageSurfaceEnabled(plan *scriptpkg.ResolvedGenerationPlan) bool {
    if plan == nil || !plan.MediaPlan.Extraction.EntityImageSurfaceEnabled() {
        return false
    }
    mode := strings.TrimSpace(plan.MediaPlan.Extraction.ImageSearchMode)
    return mode != mediadomain.ImageSearchModeExplicitOnly &&
        mode != mediadomain.ImageSearchModeDisabled
}
```

Dopo:

```go
// entityImageSurfaceEnabled answers the IDENTITY question: did the operator
// ask for named-entity portraits? explicit_only restricts inferred CONTEXTUAL
// queries; it does not revoke an explicit entity_images.enabled request. Only
// disabled turns both lanes off. Contextual discovery has its own guard in
// planInternetImageDiscovery/automaticImageSearch, so it must not be encoded
// here.
func entityImageSurfaceEnabled(plan *scriptpkg.ResolvedGenerationPlan) bool {
    if plan == nil || !plan.MediaPlan.Extraction.EntityImageSurfaceEnabled() {
        return false
    }
    return strings.TrimSpace(plan.MediaPlan.Extraction.ImageSearchMode) !=
        mediadomain.ImageSearchModeDisabled
}
```

Questa singola modifica corregge i 13 call site. `entityImageLaneEnabled`
resta come guardia ridondante e documentata; non va rimossa in questo ticket.

### 5.2 Test di regressione della funzione

File: `internal/capabilities/scripts/vidrush/entity_image_lane_policy_test.go`.

Aggiungere una tabella:

```go
func TestEntityImageSurfaceEnabledKeepsExplicitOnlyIdentityLane(t *testing.T) {
    cases := []struct {
        name     string
        enabled  bool
        include  []string
        mode     string
        want     bool
    }{
        {"explicit_only + entity_images", true, nil,
            mediadomain.ImageSearchModeExplicitOnly, true},
        {"explicit_only + include entities", false, []string{"entities"},
            mediadomain.ImageSearchModeExplicitOnly, true},
        {"disabled + entity_images", true, nil,
            mediadomain.ImageSearchModeDisabled, false},
        {"no surface", false, nil,
            mediadomain.ImageSearchModeAutomatic, false},
        {"automatic + entity_images", true, nil,
            mediadomain.ImageSearchModeAutomatic, true},
    }
    // build plan, assert entityImageSurfaceEnabled(plan) == want
}
```

Il test deve fallire sul codice attuale per i primi due casi: è la prova che
la regressione è reale.

### 5.3 Rifiutare la contraddizione a prescindere da `required`

File: `internal/capabilities/scripts/payloadcheck/required_entity_images.go`.

Dividere il controllo in due funzioni:

```go
// entityImageSurfaceErrors covers coherence findings that are visible in the
// payload and do not depend on the strict `required` mode.
func entityImageSurfaceErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
    if item == nil {
        return nil
    }
    extraction := item.MediaPlan.Extraction
    entity := extraction.EntityImages
    if !entity.Enabled && !extraction.EntityImageSurfaceEnabled() {
        return nil
    }
    var out []string
    if toggle, ok := item.OverlayCategories[scriptpkg.OverlayCategoryImages]; ok &&
        toggle == scriptpkg.ToggleDisabled {
        code := "ENTITY_IMAGES_WITH_IMAGES_DISABLED"
        if entity.Required {
            code = "REQUIRED_ENTITY_IMAGES_WITHOUT_OVERLAY"
        }
        out = append(out, fmt.Sprintf(
            "%s: %s: entity images are requested but overlay_categories.images=disabled; enable the images category or disable entity_images",
            ref, code))
    }
    return out
}
```

`requiredEntityImageSurfaceErrors` mantiene solo i controlli stretti:

- `!entity.Enabled` → `REQUIRED_ENTITY_IMAGES_DISABLED`;
- `image_search_mode=disabled` → `REQUIRED_ENTITY_IMAGES_WITHOUT_SEARCH`;
- `stock_only` senza `upload_to_drive` né `entity_types` →
  `REQUIRED_ENTITY_IMAGES_IN_STOCK_ONLY`.

Rimuovere da questa funzione il blocco `REQUIRED_ENTITY_IMAGES_WITHOUT_OVERLAY`
(ora vive in `entityImageSurfaceErrors`, che emette il codice required quando
`entity.Required`).

In `payloadcheck.SubmissionErrors` (`payloadcheck.go`, dopo
`requiredEntityImageSurfaceErrors`):

```go
out = append(out, entityImageSurfaceErrors(item, ref)...)
out = append(out, requiredEntityImageSurfaceErrors(item, ref)...)
```

Nota: `itemErrors` già emette `IMAGE_SEARCH_DISABLED_WITH_ENTITY_IMAGES` per
`entity_images.enabled`; non duplicare quel codice in
`entityImageSurfaceErrors`. Il caso `include: ["entities"]` senza
`entity_images.enabled` resta coperto dal controllo overlay e dal gate
pre-TTS.

### 5.4 Armare l'audit anche quando la categoria immagini è disabilitata

File: `internal/capabilities/scripts/finaljob/final_job_image_preflight.go`.

Spostare il controllo della superficie entità **prima** del toggle di
categoria:

```go
func FinalJobImageRequested(req contract.GenerateRequest) bool {
    if limit, ok := req.OverlayGroupLimits[OverlayGroupImages]; ok && limit == 0 {
        return false
    }
    // The entity-image surface is an independent contract. A stale or
    // contradictory images category must not disarm the audit; the payload
    // checker rejects the contradiction before submission.
    if req.MediaPlan.Extraction.EntityImages.Enabled ||
        req.MediaPlan.Extraction.EntityImageSurfaceEnabled() {
        return true
    }
    toggle, hasCategory := req.OverlayCategories[scriptpkg.OverlayCategoryImages]
    if hasCategory && toggle == scriptpkg.ToggleDisabled {
        return false
    }
    if !req.MediaPlan.ProviderPolicy.InternetImages.AsBool() {
        return false
    }
    if req.MaxImageOverlays > 0 || req.GenerateSceneImages == scriptpkg.ToggleEnabled {
        return true
    }
    return hasCategory && toggle != scriptpkg.ToggleDisabled
}
```

Aggiungere il test:

```go
func TestFinalJobImageRequestedEntitySurfaceWinsOverDisabledCategory(t *testing.T) {
    req := entitySurfaceOnlyRequest()
    req.OverlayCategories[scriptpkg.OverlayCategoryImages] = scriptpkg.ToggleDisabled
    if !finalJobImageRequested(req) {
        t.Fatal("entity_images must arm the audit even when the generic images category is disabled")
    }
}
```

Il payload contraddittorio resta rifiutato da 5.3; questo test difende solo
l'audit da un payload che aggira il preflight.

### 5.5 Correggere i cinque payload

File: `ops/jobs/belen_stefano_20261211/01..05-*.generate.json`.

```bash
cd refactored
for f in ops/jobs/belen_stefano_20261211/*.generate.json; do
  jq '
    .items[0].overlay_categories.images = "enabled"
    | .items[0].media_plan.extraction.entity_images.required = false
    | .items[0].media_plan.extraction.entity_images.scope = "per_scene"
  ' "$f" > "$f.tmp" && mv "$f.tmp" "$f"
done
```

`explicit_only` può restare: con 5.1 la lane identità funziona, e i 2
`overlay_images` manuali restano l'unico pin contestuale. Se si vuole
verificare anche la lane contestuale automatica, usare un payload separato
con `image_search_mode: "automatic"` (ticket 10), non cambiare questo canary.

Validazione:

```bash
for f in ops/jobs/belen_stefano_20261211/*.generate.json; do
  jq -e '
    .items[0].overlay_categories.images == "enabled"
    and .items[0].media_plan.extraction.entity_images.enabled == true
    and .items[0].media_plan.extraction.entity_images.scope == "per_scene"
    and .items[0].media_plan.extraction.entity_images.max_per_entity == 5
  ' "$f" >/dev/null || echo "NON VALIDO: $f"
done
```

### 5.6 Verificare che il binder non esca più

Dopo il fix, il test che oggi deve fallire è:

```go
func TestExplicitOnlyEntityImagesReachBinding(t *testing.T) {
    plan := planWithEntityImages(mediadomain.ImageSearchModeExplicitOnly)
    if !entityImageSurfaceEnabled(plan) {
        t.Fatal("identity lane disabled in explicit_only")
    }
    policy := plan.MediaPlan.Extraction.EntityImages
    policy.Enabled = entityImageSurfaceEnabled(plan)
    if !policy.Enabled {
        t.Fatal("projectEntityImageBindings would early-return")
    }
}
```

Il test end-to-end con un segmento e un candidato verificato deve produrre
`entity.Image.Status == "resolved"`.

## 6. Criteri di accettazione

1. `entityImageSurfaceEnabled` restituisce `true` con
   `explicit_only` + `entity_images.enabled`, e `false` con `disabled`
   (test di 5.2).
2. Il preflight rifiuta `entity_images.enabled=true` +
   `overlay_categories.images=disabled` anche con `required=false`, con il
   codice `ENTITY_IMAGES_WITH_IMAGES_DISABLED` (test di 5.3).
3. `FinalJobImageRequested` resta `true` con superficie entità e categoria
   disabilitata (test di 5.4).
4. Su un run con i payload 5.5, `overlay_audit.entity_images.pipeline.retrieved > 0`
   e almeno una card persona ha `entity.Image.Status == "resolved"`.
5. Il job non produce più `IMAGE_OVERLAY: 0` con 9 card persona; il numero di
   overlay immagine è nel risultato e nel ticket.

## 7. Rischi e rollback

- Il fix 5.1 riaccende la lane identità in `explicit_only`: aumenta le query
  provider e i download. È voluto, ma va misurato sul canary (ticket 12).
- Il fix 5.4 può armare il gate strict su payload che prima lo disarmavano:
  se `VELOX_REQUIRE_ENTITY_IMAGES=1` e manca un'immagine, il job fallisce. È
  il comportamento richiesto; per il canary lasciare `required=false` e il
  gate strict spento.
- Rollback: ripristinare `entityImageSurfaceEnabled` con l'esclusione di
  `explicit_only` e rimuovere le due chiamate a `entityImageSurfaceErrors`.
  I payload restano file: il rollback è un `git diff` inverso.

## 8. Dipendenze

- **07**: senza il filtro di identità, riaccendere la lane può reintrodurre
  query come `Domenica In portrait`. I due fix vanno insieme.
- **08**: il pool e il riuso devono essere caldi, altrimenti la lane
  riaccesa scarica da zero a ogni scena.
- **11**: il gate deve distinguere primary e optional; con `required=false`
  il canary non deve fallire per una entità secondaria.
- **12**: canary con i payload corretti e senza job stock concorrenti.
