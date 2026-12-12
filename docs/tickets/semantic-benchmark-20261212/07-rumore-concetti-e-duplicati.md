# 07 — Concetti visivi dentro `entities[]` e duplicati di span (DATA/NUMBER, MONEY annidati)

**Stato:** APERTO 2026-12-12 — non coperto dallo scorer; i duplicati restano
**Priorità:** P1 (la lista entità è l'input della lane immagini: il rumore genera ricerche inutili e diluisce il binding)
**Componente:** BrainRust `semantic-engine/src/lib.rs`, `visualner/src/extractor/values/classify.rs`, `visualner/src/extractor/phrases*`, `semantic-engine/src/quantities.rs` / `facts.rs`
**Riferimento:** BrainRust @ `5b3b3b0`

## 0. Stato del 2026-12-12

Nessuno dei cambi di oggi tocca questo ticket: il motore emette ancora lo stesso span
come DATE e come NUMBER, e la lista `entities[]` contiene concetti visivi. Il caso 09
(tedesco, auto) però non produce più falsi PERSON.

## 1. Evidenza

Caso 01, scena 1, 16 entità su un solo paragrafo:

```
$ jq -r '.manifest.scenes[0].entities[] | [.text,.type] | @tsv' .../01-totti-it.json
Francesco Totti   PERSON
Ilary Blasi       PERSON
Roma              LOCATION
2005              DATE
2005              NUMBER        <- stesso span, tipo diverso
due               NUMBER        <- parola comune
media italiani    VISUAL_CONCEPT
vita privata      VISUAL_CONCEPT
immagini          VISUAL_CONCEPT
cronache          VISUAL_CONCEPT
notorietà         VISUAL_CONCEPT
```

Caso 02, scena 4, MONEY annidati:

```
s04  hypothetical contract worth 100 million dollars  MONEY  [100,147)
s04  100 million dollars                              MONEY  [128,147)
```

Caso 10: `11` e `11 crew` emessi come `NUMBER` mentre `Apollo 11` non esiste (ticket 06);
`surface` come `PRODUCT` in tre scene su quattro.

Tutti i casi: ogni anno in cifre compare due volte, `DATE` e `NUMBER`.

## 2. Causa

1. `visualner` produce concetti visivi (`VISUAL_CONCEPT`) che finiscono nello stesso array
   delle entità nominate; non esiste un ruolo editoriale che li distingua.
2. Due estrattori (temporale e numerico) emettono lo stesso span con tipi diversi; non
   c'è una fase di deduplica per span.
3. La quantità monetaria viene emessa sia come span massimo sia come span interno; nessuna
   regola di nidificazione.
4. Le parole comuni numerali (`due`) sono trattate come `NUMBER` senza contesto di misura.

## 3. Soluzione, per filo e per segno

### Passo A — separare ruolo e tipo

1. Aggiungere al contratto (compatibile, campo nuovo) `entity_role`:
   `named | concept | measurement`.
2. `VISUAL_CONCEPT` → `role=concept`; `DATE|NUMBER|MONEY|PERCENT` → `role=measurement`
   quando sono valori; `PERSON|ORG|BRAND|WORK|EVENT|LOCATION|FACILITY|PRODUCT` →
   `role=named`.
3. `entities[]` resta invariato nell'ordine e nei campi esistenti (compatibilità
   consumatori). Il campo nuovo è additivo.
4. La lane immagini entità (`entity_images.entity_types`) deve accettare solo
   `role=named`. Un `VISUAL_CONCEPT` non deve mai generare un ritratto di persona.

### Passo B — deduplica per span

In `prepare_entities` (`semantic-engine/src/lib.rs`), dopo l'augmentation e prima della
proiezione v3:

1. raggruppare per `(start, end)`;
2. scegliere un tipo con precedenza esplicita:
   `PERSON > ORG > BRAND > WORK > EVENT > LOCATION > FACILITY > PRODUCT > DATE > MONEY >
   PERCENT > NUMBER > VISUAL_CONCEPT`;
3. se i due tipi hanno ruoli diversi (`measurement` vs `named`), non deduplicare: sono
   fatti distinti sullo stesso span. Esempio: `2005` `DATE` e `2005` `NUMBER` sono lo
   stesso fatto → tieni `DATE`; `10` in "10 km" `NUMBER` e `10` `DATE` non possono
   coesistere, quindi il tipo è deciso dalla cue.
4. registrare in `rejected_items` il conteggio delle dedupliche, per l'audit.

Regola: massimo **una** entità per span e per ruolo. Due query per lo stesso span sono
sempre un difetto.

### Passo C — nidificazione delle quantità

1. Se uno span MONEY/PERCENT ne contiene un altro, tenere il massimo e registrare il
   minimo come `parent_id` (o scartarlo con `rejected_items`).
2. Il testo della query usa lo span massimo, così "hypothetical contract worth 100 million
   dollars" non diventa due ricerche.
3. Stessa regola per "11" interno a "Apollo 11": se il token appartiene a un'entità
   nominata, non è un numero autonomo.

### Passo D — parole numerali

1. `due`, `three`, `zwei`, `dois` non sono `NUMBER` senza un'unità o un contesto di
   misura ("due milioni", "two million").
2. Se restano, vanno in `important_words`, non in `entities`.
3. Test: "i due sposi" → nessun `NUMBER`; "due milioni di euro" → `MONEY`.

### Passo E — esposizione contatori

Nel manifest o nel report di certificazione:

```
entities_named, entities_concept, entities_measurement,
duplicate_spans_removed, nested_quantities_collapsed
```

Senza numeri non si distingue "meno rumore" da "meno copertura".

### Passo F — test di regressione

- `year_span_is_single_date_entity` (`2005` → 1 entità, tipo DATE).
- `money_nesting_keeps_outer_span_only`.
- `apollo_11_is_one_entity` (`Apollo 11` EVENT, nessun `11` isolato).
- `numeral_word_without_unit_is_not_a_number` (`due`, `today`).
- `concept_only_scene_has_no_named_entities` (una scena di soli concetti produce
  `named=0`, `concept>0`).

## 4. Criteri di accettazione

1. Zero span duplicati per tipo su tutti i 12 manifest.
2. Zero `NUMBER` che rappresenta un anno.
3. Zero query immagini generate da `role=concept`.
4. I contatori del Passo E compaiono nel report e nel baseline.

## 5. Rischi

- La deduplica può eliminare un tipo che un consumatore usa (per esempio `DATE` per
  l'overlay anno). La precedenza proposta tiene `DATE` sopra `NUMBER`, quindi l'overlay
  non perde nulla.
- `role` è un campo nuovo: i consumatori ignoti non devono rompersi. Additivo, non
  obbligatorio.

## 6. Dipendenze

- Ticket 05 (tipi) e 06 (copertura) devono essere chiusi prima di misurare il rumore
  residuo: altrimenti si deduplica su tipi sbagliati.

## Stato di avanzamento

Il rumore è visibile nel report (`identities` e `types`), ma la soglia non è ancora nel gold: resta `NOT_RUN` finché non viene annotato.
