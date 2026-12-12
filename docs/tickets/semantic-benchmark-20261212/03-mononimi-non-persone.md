# 03 — Mononimi e nomi propri di un solo token non diventano PERSON

**Stato:** CHIUSO-CODICE 2026-12-12 — `persons 22/22` con il motore `bin/semantic-engine`
**Priorità:** P0 semantico (perdita totale del protagonista in un caso su 12)
**Componente:** BrainRust `visualner/src/extractor/values/classify.rs`, `visualner/src/extractor/pipeline/names.rs`, `lexicon/entity_gazetteer.json`
**Riferimento:** BrainRust @ `5b3b3b0`, engine `refactored/bin/semantic-engine`
**Corpus:** `refactored/docs/tickets/semantic-benchmark-20261212/corpus/`

## 0. Esito del 2026-12-12

Il fix è `mark_contextual_persons` in `BrainRust/visualner/src/extractor/pipeline/names.rs`: un
mononimo PROPN che è soggetto (`nsubj`) di un verbo personale diventa PERSON. Guardie:
lingua che capitalizza i nomi comuni (tedesco) esclusa, acronimi, luoghi del gazetteer,
entità curate e function words esclusi.

```
$ bash corpus/run-brainrust.sh ./bin/semantic-engine results/brainrust --score
TOTAL persons 22/22  alias mentions 65/77  false PERSON 0  type coverage 36/36
```

## 1. Sintomo

Caso 07 `La trayectoria de Shakira` (ES): il protagonista non esiste come persona.

```
== 07-shakira-es  persons 0/1  alias-mentions 0/4  PERSON_entities 2
   MISSING persons: ['Shakira']
   FALSE PERSON: [('s02', 'América Latina')]
```

`Shakira` compare in tutte e quattro le scene del testo. Il motore la emette come
`VISUAL_CONCEPT`, non come `PERSON`:

```
$ jq -r '.manifest.scenes[0].identities[] | "\(.type)\t\(.canonical_surface)"' \
    docs/tickets/semantic-benchmark-20261212/baseline/.../07-shakira-es.json
LOCATION        Barranquilla
LOCATION        Colombia
VISUAL_CONCEPT  Shakira
VISUAL_CONCEPT  trayectoria musical
...
```

Lo stesso difetto, in forma parziale, rompe il caso 01: in `s02` la menzione `Ilary`
diventa `entity:ilary` di tipo `VISUAL_CONCEPT`, separata da `person:ilary-blasi`.

## 2. Riproduzione minima (2 scene, 30 secondi)

```bash
cat > /tmp/mini.json <<'JSON'
{"operation":"analyze_script","language":"it","scenes":[
 {"scene_id":"s01","text":"Francesco Totti e Ilary Blasi si sposarono a Roma nel 2005."},
 {"scene_id":"s02","text":"Francesco era il capitano della squadra. Ilary lavorava in televisione."}]}
JSON
refactored/bin/semantic-engine < /tmp/mini.json > /tmp/mini-out.json

jq -r '.manifest.scenes[1].identities[] | [.type,.canonical_surface] | @tsv' /tmp/mini-out.json
# PERSON         Francesco Totti
# PERSON         Ilary Blasi
# VISUAL_CONCEPT Francesco
# VISUAL_CONCEPT capitano
# VISUAL_CONCEPT Ilary
```

Due difetti nello stesso output:

1. `Francesco` e `Ilary` non si agganciano a `person:francesco-totti` /
   `person:ilary-blasi` (ticket 04).
2. Il token singolo è tipizzato `VISUAL_CONCEPT`, non persona (questo ticket).

## 3. Causa

In `visualner/src/extractor/values/classify.rs:236` il fallback finale è:

```rust
if lexicon.language_profiles.capitalized_nouns(language)
    && proper_noun
    && !opens_with_acronym
    && text.split_whitespace().count() >= 2
{
    return "PERSON".to_string();
}
"VISUAL_CONCEPT".to_string()
```

La condizione `count() >= 2` esclude per costruzione ogni nome di un solo token. Un nome
come `Shakira` è `PROPN`, non è nel gazetteer `persons`, non è un
`is_curated_given_name`, non è un brand né un luogo: cade nell'ultima riga e diventa un
concetto visivo.

`lexicon/entity_gazetteer.json` contiene `totti`, `merkel`, `senna`, `armstrong`, ma non
`shakira`, `mayweather`, `arnault`: la copertura è un seed, non una garanzia. La logica
non deve dipendere dalla presenza nel seed per non perdere il soggetto di un testo.

## 4. Soluzione, per filo e per segno

### Passo A — introdurre il concetto di "candidato persona"

1. Aggiungere in `semantic-core` un tipo interno `UNKNOWN_PROPER_NOUN` (o un flag
   `person_candidate` su `VisualEntity`). Non introdurre nuovi valori nel contratto v3
   pubblico finché non è deciso il mapping: il manifest continua a esporre solo i tipi
   esistenti.
2. In `classify.rs`, dopo il ramo `count() >= 2`, gestire il token singolo:
   - se il token è in `gazetteer.persons` → `PERSON` (comportamento attuale);
   - se `is_curated_given_name(language, token)` → `PERSON` (comportamento attuale);
   - altrimenti, se il token è `PROPN` e **non** è una parola comune del language pack e
     **non** è in `locations`/`brands`/`object_words`/`generic_visual_nouns` →
     `UNKNOWN_PROPER_NOUN`, non `VISUAL_CONCEPT`.
3. Regola di sicurezza: un token che è anche parola comune capitalizzata a inizio frase
   non diventa `UNKNOWN_PROPER_NOUN`.

### Passo B — promozione a PERSON con evidenza contestuale

Un `UNKNOWN_PROPER_NOUN` diventa `PERSON` solo con evidenza, mai per iniziale maiuscola:

1. **Cue di ruolo**: il token è soggetto di un verbo/ruolo personale (cantante, cantora,
   singer, Sängerin, nació/nato/born, ha venduto/sold, sposò/married).
2. **Cue di apposizione**: `Shakira, cantante colombiana, ...` — il token precede una
   virgola e una testa di ruolo personale.
3. **Cue di genere/accordo**: participio o aggettivo con genere compatibile e singolare.
4. **Cross-check con l'indice**: `semantic_core::entity_linker::entity_index()` contiene
   un'entità di tipo PERSON con alias uguale al token → promozione con
   `provenance=entity_index`.

Senza evidenza, il token resta `UNKNOWN_PROPER_NOUN`: non entra nella lane immagini e
non produce un ritratto. Meglio nessuna immagine che un ritratto sbagliato.

### Passo C — portare il candidato nel registry

1. `IdentityRegistry` deve registrare le menzioni `UNKNOWN_PROPER_NOUN` come identità
   candidate, senza renderle `PERSON` finché il Passo B non le promuove.
2. La promozione deve essere **retroattiva sulla scena**: se `Shakira` è promossa in
   `s02`, la menzione di `s01` deve passare a `PERSON` nella stessa run (l'engine
   analizza scena per scena ma il manifesto è consolidato).
3. Idempotenza: due menzioni identiche dello stesso candidato non devono produrre due
   identità.

### Passo D — copertura del lessico, senza hardcode nel codice

1. Estendere `lexicon/entity_index_v1.json` con le entità primarie del corpus (Shakira e
   le altre dei 12 casi, ticket 06): è il posto giusto per l'identità canonica e gli
   alias, non il codice.
2. Aggiungere a `lexicon/given_names.json` i nomi propri frequenti delle sei lingue del
   corpus, se mancanti. Nessuna lista di personaggi nel codice.

### Passo E — test di regressione

In `visualner/src/extractor/` (unit) e `semantic-engine/src/` (integrazione):

- `single_token_proper_noun_is_candidate_not_visual_concept`: `"Shakira"` → non
  `VISUAL_CONCEPT`.
- `mononym_with_occupation_cue_promotes_to_person`: `"Shakira, cantante colombiana, ..."`
  → `PERSON`.
- `capitalized_common_noun_at_sentence_start_is_not_person`: `"Domenica In"` /
  `"Grande Prêmio"` → non `PERSON` (vedi ticket 05).
- `first_name_mention_after_full_name_links_to_canonical` (con ticket 04):
  `"Ilary Blasi ... Ilary ..."` → un solo `person:ilary-blasi`.
- `unknown_proper_noun_never_enters_image_search`: conteggio query candidate = 0 con
  provenance `unknown_proper_noun`.

## 5. Criteri di accettazione

```bash
cd refactored
./bin/semantic-engine < docs/tickets/semantic-benchmark-20261212/corpus/requests/07-shakira-es.json \
  | jq -r '[.manifest.scenes[].identities[] | select(.type=="PERSON") | .canonical_surface] | unique'
# atteso: ["Shakira"]
./bin/semantic-engine < docs/tickets/semantic-benchmark-20261212/corpus/requests/07-shakira-es.json \
  | jq -r '[.manifest.scenes[].entities[] | select(.type=="PERSON" and (.text|test("América Latina")))] | length'
# atteso: 0
```

E sul caso 01: `Francesco` in `s03` e `Ilary` in `s02`/`s03` devono risultare menzioni di
`person:francesco-totti` / `person:ilary-blasi` (dipende dal ticket 04).

## 6. Rischi

- Promuovere troppo: un token maiuscolo sconosciuto diventa persona e genera ritratti
  sbagliati. Per questo la promozione richiede evidenza e la lane immagini accetta solo
  `PERSON` con `score` pieno o `provenance=entity_index`.
- Il cambio di tipo di un token può cambiare le query contestuali. Va misurato con il
  baseline (`docs/tickets/semantic-benchmark-20261212/baseline/score.json`).

## 7. Dipendenze

- Ticket 04 per il linking delle menzioni parziali.
- Ticket 06 per la copertura dell'indice.
- Ticket 09 per misurare recall/precisione prima e dopo.

## Stato di avanzamento

Il fix vive nel motore Rust (`semantic_engine`). In `refactored/` il comportamento si misura con lo scorer del ticket 09: `alias_link_recall` e `false PERSON` sono i numeri da muovere.
