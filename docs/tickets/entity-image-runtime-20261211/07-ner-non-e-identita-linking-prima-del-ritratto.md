# 07 — Il NER non è un'identità: `Domenica In` non deve diventare un ritratto

**Data:** 2026-12-11
**Priorità:** P0 (un falso PERSON può far fallire un video da 30 minuti o bindare la foto sbagliata)
**Area:** `internal/capabilities/scripts/vidrush/vidrush_fanout_plan.go`,
`internal/capabilities/scripts/vidrush/entity_image_filter.go`,
`internal/capabilities/scripts/vidrush/media_resolver_entity_binding.go`,
`internal/capabilities/scripts/vidrush/entity_image_catalog.go`,
`internal/platform/media/rustexec/semantic_engine_editorial.go`
**Stato:** `APERTO — diagnosi verificata, fix non applicato`
**Evidenza:** `sceneScopedImageQueriesForTypes` (`vidrush_fanout_plan.go:241-283`);
`canonicalImageEntityTypeFromIDs` (`entity_image_filter.go`);
`entityImageSearchQuery` (`media_resolver_entity_binding.go`);
log live `aa87ed16`/`9a2bc8a1` riportati il 2026-12-11 (foto Val di Fiemme per
`L'ambiente di Amici`, `SEARCH_EMPTY` per `Domenica In`).

## 1. Sintomo

Il NER del semantic engine emette una menzione come `PERSON`; il fan-out
costruisce `"<menzione> portrait"` e la tratta come promessa editoriale. Due
casi osservati:

| Menzione | Tipo NER | Query prodotta | Danno |
|---|---|---|---|
| `Belén Rodríguez` | PERSON | `Belén Rodríguez portrait` | corretto |
| `Stefano De Martino` | PERSON | `Stefano De Martino portrait` | corretto |
| `Domenica In` | PERSON (falso) | `Domenica In portrait` | `SEARCH_EMPTY`; con `required=true` il job fallisce al 70% |
| `L'ambiente di Amici` | PERSON (falso) | `L'ambiente di Amici portrait` | una foto della Val di Fiemme passa il gate metadata e viene bindata come persona |

Il problema non è la lista di parole: `Leonardo da Vinci`, `Robert De Niro`
e `Stefano De Martino` contengono articoli/preposizioni e sono persone reali.
Qualsiasi blacklist di `l'`, `di`, `in`, `del` li romperebbe.

## 2. Causa (verificata)

`sceneScopedImageQueriesForTypes` (`vidrush_fanout_plan.go:241-283`) fa
questo, in ordine:

1. normalizza `entity_types`; se è vuoto usa `AnnotationEntityKinds()`;
2. per ogni `segment.Insights.Entities` con tipo ammesso:
   - se `PERSON`, prende `entity.Value`, aggiunge `" portrait"`;
   - l'unica protezione è per i nomi di **una sola parola** (riga ~258):
     prova `canonicalImageEntityName` o un `wd:` linkato, altrimenti salta;
   - per i nomi di due o più parole **non c'è alcun controllo di linking**:
     `Domenica In` e `Belén Rodríguez` prendono la stessa strada.
3. Per i tipi non-PERSON usa `entity.SearchIntents` (query contestuali).

Il tipo NER viene quindi trattato come identità. Non lo è: il NER risponde
"questa stringa sembra un nome proprio"; l'entity linking risponde "questa
stringa è la persona X, l'opera Y, il programma Z". Il codice ha già il
secondo dato:

- `segment.Insights.ImageEntityCanonicalIDs` (mappa superficie → `person:...`,
  `work:...`, `place:...`, `org:...`, `wd:...`);
- `segment.Insights.ImageEntityCanonicalNames` (superficie → nome canonico);
- `canonicalImageEntityTypeFromIDs` (`entity_image_filter.go`) sa leggere il
  prefisso del canonical ID, ma **non viene chiamato** in
  `sceneScopedImageQueriesForTypes`;
- `entityImageSearchQuery` (`media_resolver_entity_binding.go`) usa la mappa
  solo per scegliere la stringa della query, non per decidere se la query è
  un ritratto.

Inoltre il gate metadata (`filterPersonEntityImageCandidates`,
`entity_image_filter.go`) verifica che `candidate.Entity`/`candidate.Query`
contengano il nome canonico. Se la query è già `"L'ambiente di Amici
portrait"`, un candidato con `Entity="L'ambiente di Amici"` passa il gate
metadata; con VLM spento il verdetto deterministico può accettarlo. Il gate
non può correggere un errore commesso a monte.

## 3. Contratto da adottare

Tre concetti separati, un solo motore di ricerca:

| Stadio | Risponde | Autorità |
|---|---|---|
| NER | "quale stringa sembra un'entità?" | menzione, confidenza |
| Entity linking | "che cosa è, e qual è l'ID canonico?" | `CanonicalID`, `ImageEntityCanonicalIDs` |
| Image intent | "che immagine chiedo, e per quale scopo?" | tipo canonico + policy |

Regola:

| Superficie | Canonical ID | Intento | Query |
|---|---|---|---|
| `Belén Rodríguez` | `person:bel-n-rodr-guez` | portrait | nome canonico + `portrait` |
| `Stefano De Martino` | `person:stefano-de-martino` | portrait | nome canonico + `portrait` |
| `Domenica In` | `work:domenica-in` / `org:rai` | contextual | `Domenica In studio televisivo` |
| `Amici` | `work:amici` | contextual | `Amici programma televisivo` |
| `L'ambiente di Amici` | assente / `event:...` | contextual o `none` | solo se c'è una query di scena |
| `Leonardo da Vinci` | `person:leonardo-da-vinci` | portrait | nome canonico + `portrait` |
| `Mike Tyson` | `wd:Q...` + tipo PERSON | portrait | nome canonico + `portrait` |
| `Robert De Niro` | `person:robert-de-niro` | portrait | nome canonico + `portrait` |
| `Ilary` (una parola) | `person:ilary-blasi` | portrait | nome completo, non `Ilary` |

Nessuna blacklist. Il discriminante è il **tipo canonico**, non la forma
della stringa. Una persona reale senza Wikidata resta valida se il linking
le assegna un `person:` (alias graph, manifest, piano semantico); se non ha
nessun canonical ID, il default è `none` (card testo), non un ritratto
indovinato. Per i casi editoriali in cui si vuole rischiare, si aggiunge un
opt-in esplicito (sotto), non un'euristica nascosta.

## 4. Fix completo, passo per passo

### 4.1 Introdurre `ImageIntent` e il resolver unico

File nuovo: `internal/capabilities/scripts/vidrush/entity_image_intent.go`.

```go
package vidrush

import (
    "strings"

    scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type imageIntentPurpose string

const (
    imageIntentNone       imageIntentPurpose = ""
    imageIntentPortrait   imageIntentPurpose = "portrait"
    imageIntentContextual imageIntentPurpose = "contextual"
)

type imageIntent struct {
    Purpose     imageIntentPurpose
    Query       string
    CanonicalID string
    EntityType  string
    Reason      string
}

// resolveImageIntent is the ONE NER -> linking -> query decision. It never
// turns a mention into a portrait unless the canonical identity is a person.
func resolveImageIntent(segment scriptpkg.VidRushSegmentResult, entity scriptpkg.ExtractedEntity) imageIntent {
    surface := strings.TrimSpace(entity.Value)
    if surface == "" {
        return imageIntent{Purpose: imageIntentNone, Reason: "empty surface"}
    }
    canonicalID := canonicalImageEntityIDForSurface(segment, surface)
    canonicalName := canonicalImageEntityName(segment, surface)
    if canonicalName == "" {
        canonicalName = surface
    }
    kind := canonicalImageEntityTypeFromIDs(segment.Insights.ImageEntityCanonicalIDs, surface)
    if kind == "" && strings.TrimSpace(entity.CanonicalID) != "" {
        kind = canonicalImageEntityTypeFromIDs(
            map[string]string{surface: entity.CanonicalID}, surface)
        canonicalID = strings.TrimSpace(entity.CanonicalID)
    }
    // A Wikidata id (wd:Q...) is not a type by itself; the NER/manifest must
    // still classify the surface as PERSON. The prefix only proves that an
    // identity was linked.
    if kind == "WD" && strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") {
        kind = "PERSON"
    }
    switch kind {
    case "PERSON":
        if len(strings.Fields(canonicalName)) < 2 {
            // A mononym is safe only when the canonical resolver linked it.
            if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(canonicalID)), "person:") &&
                !strings.HasPrefix(strings.ToLower(strings.TrimSpace(canonicalID)), "wd:") {
                return imageIntent{Purpose: imageIntentNone, Reason: "ambiguous mononym"}
            }
        }
        return imageIntent{
            Purpose: imageIntentPortrait, Query: canonicalName + " portrait",
            CanonicalID: canonicalID, EntityType: "PERSON",
        }
    case "ORG", "PLACE", "GPE", "LOC", "CITY", "LANDMARK", "WORK_OF_ART", "WORK", "EVENT", "BRAND":
        query := firstImageIntentQuery(entity.SearchIntents)
        if query == "" {
            query = contextualEntityLabel(canonicalName, kind)
        }
        return imageIntent{
            Purpose: imageIntentContextual, Query: query,
            CanonicalID: canonicalID, EntityType: kind,
        }
    default:
        // No canonical type. A two-token PERSON is exactly the NER false
        // positive this ticket exists for; do not guess a portrait.
        if strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") &&
            len(strings.Fields(surface)) >= 2 {
            if query := firstImageIntentQuery(entity.SearchIntents); query != "" {
                return imageIntent{Purpose: imageIntentContextual, Query: query, Reason: "unlinked person surface"}
            }
            return imageIntent{Purpose: imageIntentNone, Reason: "unlinked person surface"}
        }
        query := firstImageIntentQuery(entity.SearchIntents)
        if query == "" {
            return imageIntent{Purpose: imageIntentNone, Reason: "no canonical type and no search intent"}
        }
        return imageIntent{Purpose: imageIntentContextual, Query: query, Reason: "untyped contextual intent"}
    }
}

func firstImageIntentQuery(intents []string) string {
    for _, intent := range intents {
        if value := strings.TrimSpace(intent); value != "" {
            return value
        }
    }
    return ""
}

func contextualEntityLabel(name, kind string) string {
    label := map[string]string{
        "WORK": "programma televisivo", "WORK_OF_ART": "opera",
        "ORG": "organizzazione", "PLACE": "luogo", "GPE": "luogo",
        "LOC": "luogo", "CITY": "città", "LANDMARK": "monumento",
        "EVENT": "evento", "BRAND": "marchio",
    }[strings.ToUpper(strings.TrimSpace(kind))]
    if label == "" {
        return name
    }
    return name + " " + label
}
```

`canonicalImageEntityIDForSurface` è un helper nuovo che normalizza la
superficie e cerca la chiave in `ImageEntityCanonicalIDs` (la mappa non è
normalizzata: le chiavi possono avere maiuscole/accenti). Implementarlo con
`normalizeEntityMatch`, come gli altri join del package.

### 4.2 Usare il resolver nel fan-out

File: `internal/capabilities/scripts/vidrush/vidrush_fanout_plan.go`.

Sostituire il ramo `PERSON` di `sceneScopedImageQueriesForTypes`:

```go
intent := resolveImageIntent(segment, entity)
if intent.Purpose != imageIntentPortrait {
    continue // contestuale: ticket 10, non questo fan-out identitario
}
queries = appendUniqueImageQueries(queries, []string{intent.Query})
```

Per i tipi non-PERSON, usare `intent.Purpose == imageIntentContextual` e
`intent.Query`: oggi `entity.SearchIntents` può essere vuoto e la stringa
`Domenica In` non produce nulla; il resolver aggiunge il label di tipo.

### 4.3 Usare lo stesso resolver nel media stage e nel binder

File: `internal/capabilities/scripts/vidrush/media_resolver_entity_binding.go`.

- `entityImageSearchQuery`: chiamare `resolveImageIntent` e restituire
  `intent.Query` solo se `Purpose == portrait`; altrimenti stringa vuota
  (il binder registra `NO_QUERY`, non un ritratto).
- `findEntityImageCandidateFrom`: prima di accettare un candidato,
  verificare che il canonical ID del candidato (`candidate.Entity` o
  `candidate.Query`) corrisponda a `intent.CanonicalID` quando presente.
  Un candidato con `Entity="Domenica In"` non può bindare una card
  `person:...`.
- `projectEntityImageBindings`: per una `AnnotatedEntity` con tipo
  canonico non-PERSON, non impostare `entity.Image` da un candidato
  portrait; lasciare `not_found` con `FailureReason="IDENTITY_TYPE_MISMATCH"`.

File: `internal/capabilities/scripts/vidrush/media_resolver_image_segments.go`.

`scenePrimaryEntityQueries` deve usare lo stesso resolver. Non duplicare la
logica in due punti: una funzione, un test.

### 4.4 BrainRust: correggere il tipo nel manifest, non aggiungere un LLM

Il fix Go non può inventare il tipo che il manifest non ha. In
`internal/platform/media/rustexec/semantic_engine_editorial.go` e nel
progetto BrainRust:

1. la proiezione deve conservare `manifest.entities[].type` e
   `canonical_id` anche quando il bundle per-scena è vuoto;
2. il linking deve assegnare `WORK_OF_ART`/`ORG` a un titolo di programma
   quando la fonte lo descrive come tale; `PERSON` solo con un'identità
   persona (QID umano o alias graph);
3. un'entità senza tipo non deve essere promossa a `PERSON` per default;
   il default è "untyped" e il resolver Go la tratta come contestuale o
   `none`;
4. test Rust/Go con il testo italiano della scena: `Domenica In` →
   `WORK_OF_ART`/`ORG`, `L'ambiente di Amici` → `untyped` o `EVENT`,
   `Belén Rodríguez`/`Stefano De Martino` → `PERSON`.

Non serve un nuovo LLM per ogni entità: il passaggio semantico esiste già.

### 4.5 Opt-in per le persone non linkate

Solo se il canary dimostra che una persona reale resta senza ritratto,
aggiungere a `EntityImagePolicy`:

```go
AllowUnlinkedPersons bool `json:"allow_unlinked_persons,omitempty"`
```

Default `false`. Con `true`, il resolver può emettere un portrait per una
superficie `PERSON` multi-token **senza** canonical ID, ma il binder deve
marcare il candidato `UnlinkedIdentity=true` e l'audit deve riportarlo.
Questo è un opt-in esplicito, non una blacklist e non un default silenzioso.

## 5. Test

File: `internal/capabilities/scripts/vidrush/entity_image_intent_test.go`.

| Caso | Input | Atteso |
|---|---|---|
| Belén | `PERSON`, `person:bel-n-rodr-guez` | `portrait`, `Belén Rodríguez portrait` |
| Stefano | `PERSON`, `person:stefano-de-martino` | `portrait` |
| Domenica In | `PERSON`, `work:domenica-in` | `contextual`, nessun `portrait` |
| L'ambiente di Amici | `PERSON`, nessun ID | `none` o contestuale, mai `portrait` |
| Leonardo da Vinci | `PERSON`, `person:leonardo-da-vinci` | `portrait` (nessun falso rifiuto) |
| Robert De Niro | `PERSON`, `person:robert-de-niro` | `portrait` |
| Amici | `WORK`, `work:amici` | contestuale |
| Ilary | `PERSON`, `person:ilary-blasi` | `portrait` con nome completo |
| Ilary | `PERSON`, nessun ID | `none` (mononym ambiguo) |

Test di integrazione:

```go
func TestDomenicaInNeverProducesPortraitQuery(t *testing.T)
func TestUnlinkedTwoTokenPersonDoesNotProducePortrait(t *testing.T)
func TestLinkedPersonWithPrepositionKeepsPortrait(t *testing.T)
```

Il terzo è la guardia contro la blacklist: `Leonardo da Vinci` e
`Robert De Niro` devono passare.

## 6. Criteri di accettazione

1. Su un'estrazione offline delle 13 scene salvate, `Domenica In` e
   `L'ambiente di Amici` producono **zero** query `* portrait`.
2. `Belén Rodríguez` e `Stefano De Martino` producono query portrait con il
   nome canonico.
3. `Leonardo da Vinci` e `Robert De Niro` restano portrait: nessun falso
   rifiuto da articoli/preposizioni.
4. Il binder non assegna un candidato non-person a una card `person:`; il
   motivo è `IDENTITY_TYPE_MISMATCH`, non `SEARCH_EMPTY`.
5. Il fix non introduce blacklist di stringhe: il test di 5.3 lo dimostra.

## 7. Rischi e rollback

- Persone reali senza canonical ID perdono il ritratto: è il prezzo del
  fail-closed. L'opt-in 4.5 è la valvola, e va misurato prima di accenderlo.
- Il resolver aggiunge query contestuali per i titoli TV: aumentano i
  candidati di scena, non i ritratti. Il budget del ticket 10 le limita.
- Rollback: ripristinare il ramo `PERSON` di `sceneScopedImageQueriesForTypes`
  e rimuovere il resolver. I test di 5 restano come documentazione della
  regressione.

## 8. Dipendenze

- **06**: la lane identità deve essere accesa anche in `explicit_only`,
  altrimenti questo fix non viene eseguito.
- **08**: il pool verificato deve essere riusato; un falso positivo in meno
  non basta se le scene successive restano senza candidati.
- **11**: il gate deve degradare le entità non-primary, non uccidere il job
  per un `SEARCH_EMPTY` su un programma TV.
- **04**: il catalogo è PERSON-only; le immagini contestuali di
  programmi/luoghi restano fuori dal catalogo finché la 312 non viene
  applicata.
