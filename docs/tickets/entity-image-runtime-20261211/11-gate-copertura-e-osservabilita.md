# 11 — Gate entity-image: copertura primaria, degrado opzionale e contatori per stadio

**Data:** 2026-12-11
**Priorità:** P0 per il gate (un falso PERSON uccide un video da 30 minuti); P1 per i contatori
**Area:** `internal/capabilities/scripts/overlayplan/overlay_audit_images.go`,
`internal/capabilities/scripts/contract/overlay_audit_images.go`,
`internal/capabilities/scripts/overlayplan/freeze.go`,
`internal/capabilities/scripts/runner/pre_tts_image_gate.go`
**Stato:** `APERTO — comportamento verificato; policy di copertura non applicata`
**Evidenza:** `EnforceEntityImageGate` (`overlay_audit_images.go:446-474`);
`ApplyRequestedEntityImageContract` (`:316-365`);
`buildOverlayAuditEntityImages` (`:120-190`); `OverlayAuditImagePipeline`
(`contract/overlay_audit_images.go:33-40`); `PreTTSImageGate`
(`runner/pre_tts_image_gate.go:35-62`).

## 1. Cosa fa il gate oggi (verificato)

`EnforceEntityImageGate`:

```go
if audit == nil || audit.EntityImages == nil || !audit.EntityImages.Required {
    return nil
}
info := audit.EntityImages
if info.Missing == 0 {
    return nil
}
return fmt.Errorf("%w: %d of %d planned entity-image promises have no bound image (%s); reasons: %s", ...)
```

Quindi:

1. fallisce se **anche una sola** promessa è missing;
2. passa se `Selected == 0` e `Missing == 0`, cioè se non c'è nessuna
   promessa;
3. `Required` è deciso da `VELOX_REQUIRE_ENTITY_IMAGES` o da
   `canvas.StrictEntityImageRequirement`
   (`freeze.go:173-181`), non da `entity_images.required` del payload;
4. le promesse sono costruite da `ApplyRequestedEntityImageContract`:
   tutte le identità dei tipi richiesti, ma solo se
   `SelectedForVideo || ImageStatus=="planned"`
   (`promised := imageRequired && (...)`).

Il risultato è troppo rigido in un punto e troppo permissivo in un altro:

| Caso | Comportamento attuale | Problema |
|---|---|---|
| 4 identità, 1 `SEARCH_EMPTY` su un programma TV | fallisce tutto | un falso NER uccide 30 minuti |
| 0 identità selezionate, `required=true` | passa | nessuno dimostra la copertura richiesta |
| 1 persona primaria senza foto, 3 secondarie coperte | fallisce tutto | non distingue obbligo da opzione |
| 1 sola foto su 40 minuti | passa | `Bound > 0` non è copertura |

La correzione del report ("fallire solo se `Bound == 0`") è troppo
permissiva: una foto non copre un documentario. Serve un contratto di
copertura esplicito.

## 2. Contratto proposto

Distinguere tre classi, non due:

| Classe | Definizione | Se manca |
|---|---|---|
| **Primary** | PERSON canonica selezionata per il video, o identità dichiarata `required` dal payload | errore |
| **Secondary** | PERSON/ORG/PLACE selezionata ma non primaria | degrado a card testo, con reason nell'audit |
| **Optional** | entità rilevata ma non selezionata dal planner | nessuna promessa, nessun errore |

La classificazione non è una blacklist: è il linking del ticket 07. Una
persona con `person:`/`wd:` è primary se il planner la seleziona; un
programma TV non è mai una promessa portrait.

### 2.1 Campi di audit (retrocompatibili)

Estendere `OverlayAuditEntityImages`:

```go
type OverlayAuditEntityImages struct {
    // ... campi esistenti ...
    Primary        int `json:"primary"`
    PrimaryBound   int `json:"primary_bound"`
    PrimaryMissing int `json:"primary_missing"`
    Optional       int `json:"optional"`
    OptionalMissing int `json:"optional_missing"`
    // Coverage is the explicit policy echo; zero values preserve the old
    // strict behavior.
    Coverage *OverlayAuditImageCoverage `json:"coverage,omitempty"`
}

type OverlayAuditImageCoverage struct {
    RequirePrimary        bool `json:"require_primary"`
    AllowOptionalTextOnly bool `json:"allow_optional_text_only"`
    MinBound              int  `json:"min_bound,omitempty"`
}
```

I campi nuovi sono additivi: i consumer che leggono `Selected/Bound/Missing`
continuano a funzionare. `Coverage` nil = comportamento storico.

### 2.2 Payload opzionale

Solo se serve il controllo editoriale fine, aggiungere a
`EntityImagePolicy`:

```go
Coverage *EntityImageCoverage `json:"coverage,omitempty"`

type EntityImageCoverage struct {
    RequirePrimary        bool `json:"require_primary_entities,omitempty"`
    AllowOptionalTextOnly bool `json:"allow_optional_text_only,omitempty"`
    MinBound              int  `json:"min_bound,omitempty"`
}
```

Default:

- `RequirePrimary=true` quando `entity_images.required=true`;
- `AllowOptionalTextOnly=true` (le secondarie possono degradare);
- `MinBound=0` (nessun minimo oltre primary).

Il blocco è una proposta del report, non un campo già accettato dall'API:
va aggiunto al contratto JSON, ai test di round-trip e alla documentazione
del payload prima di usarlo in produzione. Per il canary P0 non serve:
`required=false` e il gate strict spento.

## 3. Fix del gate, passo per passo

### 3.1 Calcolare primary/secondary nell'audit

File: `overlay_audit_images.go`, dentro
`buildOverlayAuditEntityImages`, dopo il loop sui gruppi:

```go
for _, key := range order {
    entity := bestAuditImageEntity(groups[key])
    info.Selected++
    reason := EntityImageOutcome(entity, verified)
    info.Reasons[reason]++
    primary := isPrimaryEntityImagePromise(entity)
    if primary {
        info.Primary++
    } else {
        info.Optional++
    }
    if reason == EntityImageReasonBound {
        info.Bound++
        if primary {
            info.PrimaryBound++
        }
        continue
    }
    info.Missing++
    if primary {
        info.PrimaryMissing++
    } else {
        info.OptionalMissing++
    }
    // ... MissingEntities ...
}
```

`isPrimaryEntityImagePromise`:

```go
func isPrimaryEntityImagePromise(entity contract.OverlayAuditEntity) bool {
    if !entity.ImageRequired {
        return false
    }
    // The canonical identity is the authority. A PERSON without a canonical
    // id is still a promise if the planner selected it for a person card;
    // a non-person is never a primary portrait.
    if id := strings.ToLower(strings.TrimSpace(entity.CanonicalEntityID)); id != "" {
        return strings.HasPrefix(id, "person:") ||
            strings.HasPrefix(id, "wd:")
    }
    return strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON")
}
```

Nota: `wd:` non prova da solo che l'entità sia umana; il ticket 07 deve
verificare il tipo. In questo ticket `wd:` è accettato solo perché il
resolver ha già classificato la superficie come PERSON.

### 3.2 Nuova regola di enforcement

```go
func EnforceEntityImageGate(audit *contract.OverlayAudit) error {
    if audit == nil || audit.EntityImages == nil || !audit.EntityImages.Required {
        return nil
    }
    info := audit.EntityImages
    coverage := info.Coverage
    if coverage == nil {
        coverage = &contract.OverlayAuditImageCoverage{
            RequirePrimary:        true,
            AllowOptionalTextOnly: false,
        }
    }
    if info.Selected == 0 {
        return fmt.Errorf("%w: required=true but zero entity-image promises were selected; the payload asked for images but the plan has no eligible identity", ErrEntityImageGate)
    }
    if coverage.RequirePrimary && info.PrimaryMissing > 0 {
        return fmt.Errorf("%w: %d of %d primary entity-image promises have no bound image (%s); reasons: %s",
            ErrEntityImageGate, info.PrimaryMissing, info.Primary,
            strings.Join(names, ", "), strings.Join(reasons, ", "))
    }
    if info.Missing > 0 && !coverage.AllowOptionalTextOnly {
        return fmt.Errorf("%w: %d of %d entity-image promises have no bound image (%s); reasons: %s",
            ErrEntityImageGate, info.Missing, info.Selected,
            strings.Join(names, ", "), strings.Join(reasons, ", "))
    }
    if coverage.MinBound > 0 && info.Bound < coverage.MinBound {
        return fmt.Errorf("%w: bound=%d below the requested min_bound=%d", ErrEntityImageGate, info.Bound, coverage.MinBound)
    }
    return nil
}
```

Effetti:

- un `SEARCH_EMPTY` su `Domenica In` non è più una promessa (ticket 07);
  se lo fosse, è `Optional` e con `AllowOptionalTextOnly=true` non uccide il
  job;
- una persona primaria senza foto fallisce comunque;
- `Selected=0` con `required=true` fallisce;
- `MinBound` impedisce il caso "una foto su 40 minuti".

### 3.3 Fail-fast pre-TTS e per scena

`PreTTSImageGate` già rifiuta `required=true` con zero occorrenze entity
(`runner/pre_tts_image_gate.go:62`). Aggiungere, dopo il binding della
scena, un controllo che non aspetta il freeze:

```go
func SceneEntityImageGate(scene contract.SceneSpec, audit *contract.OverlayAudit) error {
    // only primary promises; optional degrade
}
```

Dove va chiamato: nel coordinatore incrementale, subito dopo
`projectEntityImageBindings` e prima di `render_audio_plan`, così un
primary missing non brucia il render audio. Non creare un secondo
coordinatore: usare lo stesso checkpoint/`incremental_coordinator_stages.go`.
Per il canary P0 è sufficiente il gate al freeze + `PreTTSImageGate`; il
per-scena è P1.

### 3.4 Contatori per stadio (la parte che sblocca la diagnosi)

Estendere `OverlayAuditImagePipeline`:

```go
type OverlayAuditImagePipeline struct {
    Detected     int `json:"detected"`
    Linked       int `json:"linked"`
    CatalogPool  int `json:"catalog_pool"`
    FanoutNew    int `json:"fanout_new"`
    Retrieved    int `json:"retrieved"`
    Verified     int `json:"verified"`
    Selected     int `json:"selected"`
    Materialized int `json:"materialized"`
    Bound        int `json:"bound"`
    Rendered     int `json:"rendered"`
    Skipped      int `json:"skipped"`
}
```

Popolamento:

| Campo | Fonte |
|---|---|
| `Detected` | `audit.DetectedEntities` (tutte) |
| `Linked` | entità con `CanonicalEntityID` non vuoto |
| `CatalogPool` | `segments[].cache.entity_image_catalog.usable` (già emesso dal catalogo; se assente, 0) |
| `FanoutNew` | candidati `internet_images` con `Query` identity e `AssetID` non già visto nel run |
| `Retrieved` | come oggi: candidate id/asset/status presenti |
| `Verified` | `HasVerifiedImage` o SHA |
| `Selected/Bound` | come oggi |
| `Materialized` | Drive file id |
| `Rendered` | item del piano con `Kind` image/entity_image e `AssetRefs` non vuoti (proiezione del piano, non del renderer) |

Aggiungere un blocco per scena:

```go
type OverlayAuditSceneImageTrace struct {
    SceneID          string         `json:"scene_id"`
    Detected         int            `json:"detected"`
    Linked           int            `json:"linked"`
    CatalogAvailable int            `json:"catalog_available"`
    FanoutNew        int            `json:"fanout_new"`
    Verified         int            `json:"verified"`
    Bound            int            `json:"bound"`
    Planned          int            `json:"planned"`
    Reasons          map[string]int `json:"reasons,omitempty"`
}
```

`SceneImageCandidates` già logga `segment_candidates/ready/excluded_by_hash`
(`overlay_scene_images.go:76-80`); il blocco audit rende quegli stessi numeri
leggibili nel risultato, senza journalctl.

### 3.5 Offline replay delle 13 scene

Aggiungere un test/CLI che prende un risultato salvato (le 13 scene del job
`aa87ed16` o il fixture equivalente), esegue il resolver con un provider
finto e produce il blocco `entity_image_trace` per scena. Non richiede GPU,
rete o DB media. Criterio: il test deve dire, per ogni scena, se lo zero è
`NO_QUERY`, `PROVIDER_EMPTY`, `NEGATIVE_CACHE`, `DEDUPED`, `UNVERIFIED` o
`BUDGET_EXHAUSTED`.

## 4. Test

File: `internal/capabilities/scripts/overlayplan/overlay_audit_images_test.go`.

| Test | Setup | Atteso |
|---|---|---|
| `TestGateFailsOnZeroSelectedWhenRequired` | `Required=true`, `Selected=0`, 3 detected | errore `zero ... selected` |
| `TestGateFailsOnPrimaryMissing` | 1 primary missing, 3 optional bound | errore primary |
| `TestGateAllowsOptionalDegradation` | 1 primary bound, 1 optional missing, `AllowOptionalTextOnly=true` | nil, audit `OptionalMissing=1` |
| `TestGateRejectsSinglePhotoCoverage` | 1 bound, `MinBound=3` | errore `min_bound` |
| `TestGateKeepsStrictDefault` | coverage nil, 1 missing | errore (comportamento storico) |
| `TestGateIgnoresUnlinkedNonPerson` | `Domenica In` non-person, primary bound | nil |

Test contatori:

```go
func TestEntityImagePipelineCountsEveryStage(t *testing.T)
func TestSceneImageTraceExplainsZero(t *testing.T)
```

## 5. Criteri di accettazione

1. `required=true` + zero promesse selezionate → job rifiutato prima del
   render.
2. Una primary PERSON senza foto → job rifiutato; una secondary/optional
   senza foto → degrado registrato, job non rifiutato (con
   `AllowOptionalTextOnly=true`).
3. `MinBound` rispettato.
4. Il risultato del canary contiene `entity_image_trace` per tutte le 13
   scene, con i motivi dello zero.
5. Il gate non fallisce per `Domenica In`/`L'ambiente di Amici` dopo il fix
   07.

## 6. Rischi e rollback

- La nuova regola `Selected=0` può fallire payload che prima passavano: è
  voluto, ma va annunciata nel payload schema. Per il canary
  `required=false`, quindi il gate strict non è armato.
- `AllowOptionalTextOnly=true` di default cambia il comportamento strict:
  documentarlo. Per ripristinare il vecchio comportamento, coverage nil.
- I contatori aggiungono campi al risultato: i consumer JSON devono ignorare
  i campi nuovi (additivi). Aggiornare i golden che confrontano l'intero
  oggetto.
- Rollback: rimuovere `Coverage` e tornare a `Missing == 0`. I contatori
  possono restare, sono additivi.

## 7. Dipendenze

- **06**: senza la lane accesa, `Selected=0` è la norma e il gate fallisce
  sempre.
- **07**: la classificazione primary dipende dal linking; un falso PERSON
  rende il gate troppo severo.
- **08**: i contatori spiegano le scene 4–13; senza pool non c'è copertura.
- **12**: il canary usa `required=false`; il gate strict si prova in un test
  dedicato, non sul primo video.
