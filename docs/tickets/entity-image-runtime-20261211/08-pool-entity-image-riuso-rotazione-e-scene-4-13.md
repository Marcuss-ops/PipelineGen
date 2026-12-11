# 08 — Pool entity-image: riuso, rotazione e scena 4–13 senza candidati

**Data:** 2026-12-11
**Priorità:** P0 per il canary (senza copertura sulle 13 scene il video resta senza immagini)
**Area:** `internal/capabilities/scripts/vidrush/entity_image_catalog.go`,
`internal/capabilities/scripts/vidrush/media_resolver_entity_binding.go`,
`internal/capabilities/scripts/vidrush/media_resolver_image_segments.go`,
`internal/capabilities/scripts/vidrush/processor_vidrush_image_dedupe.go`,
`internal/kernel/script/image_candidate_dedup.go`
**Stato:** `APERTO — il pool esiste; mancano propagazione run-scoped e misura`
**Evidenza:** `durableEntityImagePoolForSegment` (`entity_image_catalog.go:309`);
`projectEntityImageBindings` e `usedCandidates`
(`media_resolver_entity_binding.go:42-160`); `RemoveCrossSceneImageCandidateReuse`
(`media_resolver_image_segments.go:125-136`, `mediacert_barrier.go:68`);
`AllowCrossSceneAssetReuse` (`app/modules/script/media_cert.go:73`);
log live `aa87ed16`: scene-1a 48, 1b 46, 2a 52 candidati, scene-2b..epilogo 0.

## 1. Cosa è già vero (e non va reinventato)

Il report del 2026-12-11 dice che il pool esiste. È vero, e va usato così
com'è:

1. **Catalogo durevole per identità.** `durableEntityImagePoolForSegment`
   carica fino a `entityImageCatalogPoolSize=10` candidati per ogni PERSON
   della scena, dal catalogo SQLite, e li appende ai candidati del segmento
   prima dell'acquisizione (`processor_visual_planning.go:348`).
2. **Riuso cross-scena nel binder.** `projectEntityImageBindings` tiene un
   ledger `usedCandidates`; preferisce una variante non usata, ma se il pool
   è esaurito riusa un'immagine già vista
   (`media_resolver_entity_binding.go:83-120`). Il commento è esplicito:
   "a person with only one verified portrait must be able to reuse it in
   every scene".
3. **La certificazione non cancella i duplicati entity.** Il barrier chiama
   `RemoveCrossSceneImageCandidateReuse` solo se
   `!AllowCrossSceneAssetReuse`; `media_cert.go:73` lo abilita quando la
   superficie entità è attiva. Il media resolver ha la stessa eccezione:
   `if entityImagePolicy.PerScene() && !entityImagePolicy.Enabled` (righe
   125-136), quindi con la lane accesa non deduplica.
4. **Il budget run-level conta gli asset distinti, non le occorrenze.**
   `resolvedEntityAssets` in `projectEntityImageBindings` ammette un asset
   una volta sola nel budget; riusarlo in un'altra scena è gratis.

Quindi **non serve creare un secondo pool**. Serve capire perché le scene
4–13 non ricevono candidati, e correggere i due punti dove il riuso viene
perso.

## 2. Perché le scene 4–13 possono restare a zero

Il report propone otto contatori. È la strada giusta, perché nel codice
attuale ci sono almeno quattro meccanismi che possono produrre zero e non
sono distinguibili dal risultato:

| # | Meccanismo | Dove | Sintomo |
|---|---|---|---|
| A | La lane identità è spenta (`explicit_only`) | ticket 06 | zero query, zero candidati, zero binding |
| B | La scena non ha `Insights.Entities` (NER/linking fallito) | `sceneScopedImageQueriesForTypes` | zero query, `NO_QUERY` |
| C | La ricerca è andata in negative cache (15 min) | `internetImageNegativeTTL`, `media_resolver_image_stage.go` | provider non chiamato, `PROVIDER_EMPTY` |
| D | I candidati sono stati deduplicati tra scene | `RemoveCrossSceneImageCandidateReuse`, `dedupeMaterializedImagesAcrossSegments` | pool svuotato, poi refill incompleto |
| E | Il catalogo ha 4 righe usabili su `max_per_entity=5` e il target del pool è 4 | `entityImageCatalogPoolTarget` | `Sufficient=false`, refresh a ogni scena |
| F | Il target di materializzazione è 2× la domanda di scena, ma la selezione per entità è 1 | `processor_visual_planning.go:326-340`, `selectExactVidRushImages` | una variante per entità per scena, pool non scalda |

Il caso E è verificato nel codice: `entityImageCatalogPoolTarget(limit)`
restituisce `min(limit-2, 4)`; con `candidate_limit=10` il target è **4**,
anche quando `max_per_entity=5`. Il catalogo quindi non si considera mai
"sufficiente" con 4 righe usabili, e continua a chiamare i provider. Non è
la causa diretta dello zero, ma è la causa del costo e della variabilità.

Il caso F è voluto per non scaricare 5 copie per scena, ma con 13 scene e 2
persone il pool si scalda solo se il binder riusa. Il binder lo fa; il
problema è che se i candidati non arrivano alla scena, non c'è nulla da
riusare.

## 3. Fix completo, passo per passo

### 3.1 Prima misurare: gli 8 contatori (obbligatorio prima del resto)

Il ticket 11 definisce il contratto. In sintesi, ogni scena deve riportare:

```json
"entity_image_trace": {
  "scene_id": "scene-2b-...",
  "detected_entities": 2,
  "linked_identities": 2,
  "catalog_available": 8,
  "fanout_new": 0,
  "verified": 6,
  "bound": 2,
  "planned": 2,
  "rendered": 2,
  "reasons": {"REUSED": 2}
}
```

Senza questi numeri non si può decidere se il fix è A, B, C, D, E o F. Il
resto di questo ticket assume che A/B siano già corretti (ticket 06/07) e
che i contatori siano presenti.

### 3.2 Pool run-scoped: una sola acquisizione, molti usi

Il pool durevole è per segmento; manca un pool **run-scoped** che sopravviva
al loop delle scene. Aggiungerlo in
`internal/capabilities/scripts/vidrush/media_resolver_image_stage.go`:

```go
type entityImageRunPool struct {
    mu     sync.Mutex
    byID   map[string][]scriptpkg.SegmentAssetCandidate
    cursor map[string]int
    seen   map[string]struct{}
}

func (p *entityImageRunPool) Add(identity string, candidates []scriptpkg.SegmentAssetCandidate)
func (p *entityImageRunPool) Covers(identity string, demand int) bool
func (p *entityImageRunPool) Take(identity string, demand int) []scriptpkg.SegmentAssetCandidate
```

Regole:

- `Add` accetta solo candidati con `ContentSHA256` valido e
  `imagegate.CandidateEligibleForSlot(candidate, false)`;
- `Covers` è vero se `len(byID[identity]) >= demand` (demand =
  `max_images_per_scene`, non `max_per_entity`);
- `Take` restituisce prima le varianti non ancora usate, poi le
  least-recently-used; non restituisce mai un asset senza bytes durevoli;
- il pool è per run: non scrive su DB, non è un secondo catalogo. È una
  cache di materializzazione.

Nel loop `processInternetImageSegmentsPhase`, dopo ogni segmento:

```go
for _, candidate := range updated.Assets.Candidates {
    if identity := entityIdentityForCandidate(candidate); identity != "" {
        runPool.Add(identity, candidate)
    }
}
```

Prima della ricerca del segmento:

```go
if runPool.Covers(identity, demand) {
    updated.Assets.Candidates = AppendProviderCandidatesUnique(
        updated.Assets.Candidates, runPool.Take(identity, demand))
    // discoveryOutcome = reuse; nessuna chiamata provider
}
```

Il pool va inizializzato una volta per `Process` (non per segmento) e
passato a `planSegmentInternetImageDiscovery`. Il tipo esatto è locale al
package; non aggiungere una tabella o un servizio.

### 3.3 Allineare il target del catalogo a `max_per_entity`

File: `internal/capabilities/scripts/vidrush/entity_image_catalog.go`.

Oggi:

```go
func entityImageCatalogPoolTarget(limit int) int {
    if limit <= 1 { return 1 }
    if target := limit - 2; target > 0 {
        return min(target, entityImageCatalogMinimumReusePool)
    }
    return 1
}
```

Aggiungere il parametro della domanda:

```go
func entityImageCatalogPoolTarget(limit, maxPerEntity int) int {
    target := 1
    if limit > 1 {
        target = min(limit-2, entityImageCatalogMinimumReusePool)
        if target < 1 { target = 1 }
    }
    // max_per_entity is the number of DISTINCT portraits the run wants for
    // one identity; the catalog must not report "insufficient" below it.
    if maxPerEntity > target {
        target = maxPerEntity
    }
    if limit > 0 && target > limit {
        target = limit
    }
    return target
}
```

Aggiornare i chiamanti in `entityImageCatalogCandidates` e
`entityImageCatalogPoolMeetsDemand` per passare
`plan.MediaPlan.Extraction.EntityImages.MaxPerEntity`. Con
`max_per_entity=5` e `candidate_limit=10`, il target diventa 5 (non 4):
il catalogo con 5 righe usabili è sufficiente e non richiama il provider.

Attenzione: `entityImageCatalogPoolSize=10` resta il limite superiore; non
alzarlo senza una misura. Se `max_per_entity` è 0, il default resta 1.

### 3.4 Deduplica: separare scena e identità

File: `internal/capabilities/scripts/vidrush/processor_vidrush_image_dedupe.go`.

`dedupeMaterializedImagesAcrossSegments` oggi rimuove i duplicati da
`SecondaryImages` e prova a rifillare da `Candidates`; non ha un parametro
per l'eccezione entity. Aggiungerlo:

```go
func dedupeMaterializedImagesAcrossSegments(
    plan *scriptpkg.ResolvedGenerationPlan,
    segments []scriptpkg.VidRushSegmentResult,
    allowEntityReuse bool,
)
```

- se `allowEntityReuse` è vero (superficie entità attiva), un candidato con
  `EntityID`/`CanonicalID` non viene rimosso solo perché appare in una scena
  precedente; la rotazione la decide il binder;
- la deduplica continua a valere per le immagini di scena generiche e per
  gli asset senza identità;
- `clearStockBoundSceneImages` continua a svuotare `SecondaryImages` e
  `GeneratedImages`, ma **non** `Candidates`: il commento in
  `processor_vidrush_materialization.go:361-370` è il contratto, e va
  testato.

Chiamanti: `processor_vidrush_image_dedupe.go` e il punto in cui viene
invocata la funzione (cercare `dedupeMaterializedImagesAcrossSegments(`).
Passare `plan.MediaPlan.Extraction.EntityImageSurfaceEnabled()`.

### 3.5 Rotazione esplicita nel binder

`projectEntityImageBindings` ha già il fallback "riusa se il pool è
esaurito". Aggiungere la metrica e il caso "least recently used" per
rendere la rotazione deterministica:

```go
type entityVariantLedger struct {
    used     map[string]struct{} // assetKey -> already shown in this run
    lastSeen map[string]int      // assetKey -> scene ordinal
}
```

- `findEntityImageCandidateFrom` riceve il ledger e un `sceneOrdinal`;
- prima passata: candidati mai usati;
- seconda passata: candidati usati, ordinati per `lastSeen` crescente;
- mai restituire un candidato con `ContentSHA256` vuoto o non durevole;
- se non c'è nessun candidato, `entity.Image.Status="not_found"` con
  `FailureReason="POOL_EXHAUSTED"`, non un crash.

Questo non sostituisce il pool run-scoped: lo completa. Il binder non può
riusare ciò che la scena non ha ricevuto.

### 3.6 Non azzerare la scena con `stock_only`

Test obbligatorio:

```go
func TestStockBoundSceneKeepsEntityCandidates(t *testing.T) {
    seg := segmentWithEntityCandidates(2)
    clearStockBoundSceneImages(&seg)
    if len(seg.Assets.Candidates) != 2 {
        t.Fatal("entity candidates must survive the stock scene-media clear")
    }
    if len(seg.Assets.SecondaryImages) != 0 {
        t.Fatal("scene media must not be promoted on a stock-bound scene")
    }
}
```

Il test esiste già in forma parziale (`processor_vidrush_materialization_test.go:960`);
verificare che copra anche `GeneratedImages` e che il binder usi
`Candidates`, non `SecondaryImages`.

## 4. Test end-to-end offline (13 scene, niente GPU)

Fixture: 13 scene, 2 identità (`person:belen`, `person:stefano`), 5 varianti
verificate per identità, `max_per_entity=5`, `max_images_per_scene=2`,
`media_mode=stock_only`, `scope=per_scene`.

Attesi:

| Metrica | Valore |
|---|---|
| scene con `entity.Image.Status="resolved"` | 13/13 |
| asset distinti usati | 10 (5 + 5) |
| occorrenze totali | 26 (2 per scena) |
| scene con 0 immagini | 0 |
| download provider dopo il warm-up | 0 |
| `max_per_entity` superato | no |
| SHA duplicato nella stessa scena | no |

Test:

```go
func TestEntityImagePoolCoversThirteenScenes(t *testing.T)
func TestEntityImagePoolRotatesVariantsAndReusesLRU(t *testing.T)
func TestEntityImagePoolDoesNotRedownloadWarmCatalog(t *testing.T)
func TestEntityImagePoolRespectsMaxPerEntityDistinct(t *testing.T)
```

Il test deve usare il catalogo finto e un provider che conta le chiamate;
non deve richiedere rete, DB media o GPU.

## 5. Criteri di accettazione

1. Con 13 scene e 5 varianti per identità, tutte le scene hanno almeno
   un'immagine bindata; il conteggio è nel ticket con il run ID.
2. `entity_images.pipeline.bound >= 12` su 13 scene (tolleranza: una scena
   senza entità reali), e `pipeline.retrieved` non cresce a ogni scena.
3. Il catalogo con 5 righe usabili non chiama il provider per la stessa
   identità (`max_per_entity=5`).
4. `max_per_entity` limita gli asset **distinti** acquisiti, non le
   occorrenze sulla timeline.
5. `clearStockBoundSceneImages` non rimuove `Candidates`; il test di 3.6 è
   verde.
6. I contatori di 3.1 sono presenti nel risultato e nel ticket 12.

## 6. Rischi e rollback

- Il pool run-scoped aumenta la memoria: 13 scene × 2 identità × 10
  candidati è trascurabile (metadati, non bytes). Non tiene i file aperti.
- Il riuso LRU può mostrare la stessa foto in scene vicine: è accettabile
  quando il pool è esaurito; la preferenza per le varianti non usate resta.
- Allineare il target a `max_per_entity=5` può aumentare i download iniziali
  da 4 a 5 per identità: è il numero richiesto dal payload, non un extra.
- Rollback: rimuovere il pool run-scoped e ripristinare il target 4. I
  candidati restano nel catalogo; nessun dato viene perso.

## 7. Dipendenze

- **06**: senza la lane identità accesa, il pool non viene nemmeno
  interrogato.
- **07**: il pool deve contenere solo identità-persona, non `Domenica In`.
- **11**: i contatori e il gate di copertura sono la prova del canary.
- **12**: esecuzione del canary con i 13 segmenti e senza stock concorrenti.
