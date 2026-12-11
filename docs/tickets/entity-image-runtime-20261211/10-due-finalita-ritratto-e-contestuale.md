# 10 — Due finalità, una pipeline: ritratto e immagine contestuale non devono sovrascriversi

**Data:** 2026-12-11
**Priorità:** P1 (blocca la copertura contestuale e può contaminare le scene stock)
**Area:** `internal/capabilities/scripts/vidrush/media_resolver_image_stage.go`,
`internal/capabilities/scripts/vidrush/media_resolver_image_segments.go`,
`internal/capabilities/scripts/vidrush/vidrush_fanout_plan.go`,
`internal/capabilities/scripts/overlayplan/overlay_scene_images.go`,
`internal/capabilities/scripts/vidrush/processor_vidrush_materialization.go`
**Stato:** `APERTO — comportamento verificato; design tipizzato non applicato`
**Evidenza:** `planInternetImageDiscovery` (`media_resolver_image_stage.go:246-271`);
`base = identity` (`:265`); fan-out final guard
(`vidrush_fanout_plan.go:115-140`); `SceneImageCandidates`
(`overlayplan/overlay_scene_images.go:133`); `clearStockBoundSceneImages`
(`processor_vidrush_materialization.go:361-370`).

## 1. Sintomo

Con `entity_images.enabled=true` (o `include: ["entities"]`) il media stage
sostituisce le query contestuali con le query di identità:

```go
base := imageQueryList(contextual)
if entityMode {
    if identity := imageQueryList(entity); len(identity) > 0 {
        base = identity
    }
}
```

(`media_resolver_image_stage.go:265`)

Il fan-out ha la stessa regola in `vidrush_fanout_plan.go:115-140`. Quindi una
scena che chiede sia il ritratto di Belén sia una foto del matrimonio del
2013 cerca **solo** `Belén Rodríguez portrait`. Le immagini contestuali
(`Totti matrimonio`, `Amici 2012`, `Domenica In studio`) non vengono mai
cercate, a meno che non siano pin manuali in `overlay_images`.

La scelta è intenzionale per la sicurezza del ritratto: una foto di scena non
deve finire su una card persona. Ma il prezzo è che la lane contestuale
scompare. Il report propone due finalità tipizzate e una sola pipeline: è la
direzione corretta, e va implementata senza un secondo job type, una seconda
tabella o un secondo servizio.

## 2. Secondo problema verificato: le scene stock possono promuovere un ritratto a immagine di scena

`materializeStockBoundEntityImages` chiama `clearStockBoundSceneImages`,
che azzera `SecondaryImages` e `GeneratedImages` ma **lascia**
`Assets.Candidates` "for annotation binding"
(`processor_vidrush_materialization.go:361-370`).

`SceneImageCandidates` (`overlayplan/overlay_scene_images.go:133`) legge
entrambe le liste:

```go
candidates := append(append([]scriptpkg.SegmentAssetCandidate(nil),
    segment.Assets.SecondaryImages...), segment.Assets.Candidates...)
```

Quindi un candidato entity rimasto in `Candidates` può diventare
un'immagine di scena, anche su una scena `stock_only`. Il filtro
`excludedHashes` esclude solo gli hash già bindati alle card persona; le
varianti extra (non bindate) restano eleggibili. Il commento
"they never become scene media" non è vero nel codice attuale.

Questo è esattamente il punto 5.6 del report: bisogna distinguere
"immagine principale della scena" da "overlay sopra lo stock". Non basta
svuotare `SecondaryImages`.

## 3. Contratto: due finalità, un motore

| Finalità | Chi la usa | Query | Selezione | Vincolo |
|---|---|---|---|---|
| `portrait` | entity card PERSON | nome canonico + `portrait` | solo entity card | non può riempire una scena |
| `contextual` | overlay immagine di scena | evento/luogo/periodo | solo overlay scena | non può bindare una card persona |
| `manual` | pin `overlay_images` | SHA verificato | overlay scena | resta prioritario, non viene deduplicato per contenuto |

Un solo motore: discovery, download, verifica, deduplica, CAS, catalogo.
La finalità è un campo dell'intento, non una seconda pipeline.

## 4. Fix completo, passo per passo

### 4.1 Aggiungere la finalità al candidato

File: `internal/kernel/script/` (dove vive `SegmentAssetCandidate`).

```go
type ImagePurpose string

const (
    ImagePurposeUnknown    ImagePurpose = ""
    ImagePurposePortrait   ImagePurpose = "portrait"
    ImagePurposeContextual ImagePurpose = "contextual"
    ImagePurposeManual     ImagePurpose = "manual"
)
```

Aggiungere a `SegmentAssetCandidate`:

```go
Purpose ImagePurpose `json:"purpose,omitempty"`
```

È un campo di metadati, non una nuova tabella. I candidati che arrivano dal
catalogo sono `portrait`; quelli da una query di scena sono `contextual`.

### 4.2 Restituire due liste dal discovery plan

File: `internal/capabilities/scripts/vidrush/media_resolver_image_stage.go`.

Sostituire `base = identity` con una struttura:

```go
type imageQuery struct {
    Query   string
    Purpose scriptpkg.ImagePurpose
}

type internetImageDiscoveryPlan struct {
    Mode    internetImageDiscoveryMode
    Queries []imageQuery
}
```

Regole:

- `manual` esplicito: identity queries (portrait) **seguite** dalle query
  manuali (manual), non sostituite;
- senza manual: identity queries + contextual queries, in quest'ordine;
- `explicit_only`: identity + manual, nessuna query contestuale inferita;
- `disabled`: nessuna query.

La funzione `planInternetImageDiscovery` riceve `contextual []string` e
`entity []string` e non fa più `base = identity`; fa
`append(identityQueries, contextualQueries...)`. Il caso "entity vince su
topic" resta per la **selezione**, non per la discovery: un ritratto non può
essere scelto come immagine di scena, ma la query contestuale deve esistere.

### 4.3 Propagare la finalità nella ricerca e nella cache

File: `media_resolver_image_segments.go`, `vidrush_registry_searchers.go`.

- `resolveInternetImageSegmentQueries` riceve `[]imageQuery` e imposta
  `candidate.Purpose` sul risultato di ogni query;
- la cache key include `Purpose` (un risultato portrait non è un risultato
  contextual);
- `AppendProviderCandidatesUnique` conserva la finalità del primo candidato
  con lo stesso asset; se lo stesso asset arriva da entrambe le lane, la
  finalità è `manual`/`portrait` (la più specifica), non `contextual`.

### 4.4 Separare la selezione

File: `processor_vidrush_image_selection.go`.

`selectExactVidRushImages` deve accettare la finalità attesa:

```go
func selectExactVidRushImages(
    candidates []scriptpkg.SegmentAssetCandidate,
    target int,
    plan *scriptpkg.ResolvedGenerationPlan,
    purpose scriptpkg.ImagePurpose,
    segments ...scriptpkg.VidRushSegmentResult,
) []scriptpkg.SegmentAssetCandidate
```

- per l'entity card: solo `PurposePortrait` (o `PurposeManual` se il pin è
  una persona, caso esplicito);
- per l'overlay di scena: solo `PurposeContextual`/`PurposeManual`;
- `removeIdentityPortraitsFromContextSelection` diventa una guardia ridondante
  e può restare per compatibilità, ma il filtro primario è `Purpose`.

`projectEntityImageBindings` accetta solo `PurposePortrait`; se non ce ne
sono, la card resta testo con `FailureReason="NO_PORTRAIT_CANDIDATE"`.

### 4.5 Overlay di scena: leggere solo la lane contestuale

File: `overlayplan/overlay_scene_images.go`.

`SceneImageCandidates` oggi legge `SecondaryImages` + `Candidates`. Con il
campo `Purpose`:

```go
candidates := append(append([]scriptpkg.SegmentAssetCandidate(nil),
    segment.Assets.SecondaryImages...), segment.Assets.Candidates...)
filtered := candidates[:0]
for _, candidate := range candidates {
    if candidate.Purpose == scriptpkg.ImagePurposeContextual ||
        candidate.Purpose == scriptpkg.ImagePurposeManual {
        filtered = append(filtered, candidate)
    }
}
```

In alternativa, se si vuole mantenere il comportamento storico per i
chiamanti che non popolano `Purpose`, trattare `PurposeUnknown` come
contestuale **solo** quando il candidato non ha un `EntityID`/`CanonicalID`.
La regola esplicita è preferibile: un candidato entity non è mai scena.

### 4.6 Scene stock: stock video + overlay contestuale

`clearStockBoundSceneImages` deve continuare a svuotare
`SecondaryImages`/`GeneratedImages` (la scena è stock), ma
`SceneImageCandidates` deve leggere i soli candidati `PurposeContextual`.
Il risultato è:

- video principale: stock, intatto;
- overlay: immagine contestuale sopra lo stock, se richiesta;
- card persona: ritratto dalla lane `portrait`, mai usato come scena.

Aggiungere un test:

```go
func TestStockBoundSceneAllowsContextualOverlayButNotPortraitScene(t *testing.T) {
    seg := stockSegmentWithCandidates(
        candidate{AssetID: "portrait", Purpose: ImagePurposePortrait},
        candidate{AssetID: "context", Purpose: ImagePurposeContextual},
    )
    clearStockBoundSceneImages(&seg)
    got := SceneImageCandidates(resultWith(seg), "scene-1", 0, nil, 30_000_000, 2)
    if len(got) != 1 || got[0].AssetID != "context" {
        t.Fatalf("scene candidates = %+v, want only the contextual still", got)
    }
}
```

### 4.7 Budget: non diluire i ritratti

`internetImagePerQueryLimit(segmentLimit, queryCount)` divide il budget del
segmento per il numero di query. Con due lane, un budget 24 e 4 query dà 6
per query, che può essere troppo poco per 5 varianti di una persona. Separare
i budget:

```go
identityLimit := internetImagePerQueryLimit(portraitBudget, len(identityQueries))
contextualLimit := internetImagePerQueryLimit(contextualBudget, len(contextualQueries))
```

`portraitBudget` = `max_per_entity` × numero identità della scena;
`contextualBudget` = `max_images_per_scene` (o `candidate_limit`), con un
cap per non far esplodere i download. I due budget non si sottraggono.

### 4.8 Manual pin: restano manual

`ResolveManualSegmentQueries` e `overlay_images` restano la corsia
`manual`. Un pin non viene sostituito da una query automatica; la deduplica
per SHA resta, ma un pin può riusare lo stesso SHA di una card persona solo
se il payload lo dichiara (comportamento attuale del planner). Documentare
nel payload che i pin sono contestuali.

## 5. Test

File: `internal/capabilities/scripts/vidrush/media_resolver_image_lanes_test.go`.

| Test | Atteso |
|---|---|
| `TestEntityModeKeepsContextualQueries` | con entity + contestuale, entrambe le query sono nel piano |
| `TestExplicitOnlyKeepsOnlyIdentityAndManual` | nessuna query contestuale inferita |
| `TestPortraitCandidateNeverFillsSceneSlot` | selezione scena ignora `PurposePortrait` |
| `TestContextualCandidateNeverBindsEntityCard` | binder persona ignora `PurposeContextual` |
| `TestStockSceneKeepsContextualOverlay` | stock + contestuale produce 1 overlay scena |
| `TestStockSceneDoesNotPromotePortraitToScene` | nessun ritratto in `SceneImageCandidates` |
| `TestSeparateBudgetsDoNotDilutePortraits` | 2 identità × 5 varianti restano coperte |

Test end-to-end offline: 13 scene, 2 identità, 2 query contestuali per scena;
attesi 13 overlay contestuali + 13 card persona, senza che un ritratto
finisca in una scena.

## 6. Criteri di accettazione

1. In modalità entity, una scena con query contestuale produce **sia** il
   ritratto **sia** l'overlay contestuale, se entrambi hanno candidati
   verificati.
2. Un candidato `PurposePortrait` non compare mai in `SceneImageCandidates`.
3. Una scena `stock_only` può avere un overlay contestuale sopra lo stock e
   nessuna promozione del ritratto a immagine di scena.
4. `explicit_only` continua a non lanciare query contestuali inferite.
5. I budget delle due lane sono indipendenti; `max_per_entity` non viene
   diluito dal numero di query contestuali.

## 7. Rischi e rollback

- Il fix aumenta le query e i download: è P1, va dopo il canary P0. Il budget
  separato e il cap per scena limitano il costo.
- La finalità è un campo nuovo: i fixture e i test che costruiscono
  `SegmentAssetCandidate` senza `Purpose` devono essere aggiornati o trattati
  come `Unknown`. Non usare `Unknown` come "contestuale" in produzione senza
  una migrazione dei dati.
- Rollback: rimuovere il campo e ripristinare `base = identity`. Le due lane
  tornano a sovrascriversi; il test di 5 resta come documentazione.

## 8. Dipendenze

- **07**: il resolver `ImageIntent` è la base per la finalità; non duplicare.
- **08**: il pool run-scoped deve contenere entrambe le lane, separate.
- **04**: il catalogo PERSON-only non copre le immagini contestuali; la 312
  è il passo successivo se il canary resta sotto copertura.
- **12**: il canary P0 non include questo ticket; la lane contestuale si
  misura in un secondo canary.
