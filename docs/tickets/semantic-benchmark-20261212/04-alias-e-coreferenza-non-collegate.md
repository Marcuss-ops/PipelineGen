# 04 — Menzioni parziali (nome, cognome, vezzeggiativo, possessivo) non collegate all'identità

**Stato:** PARZIALE 2026-12-12 — `alias 44/77 → 76/77`; resta 1 menzione (`Merkels`)
**Priorità:** P0 semantico (57% delle menzioni attese è scollegato; è la causa diretta delle scene senza foto)
**Componente:** BrainRust `semantic-engine/src/discourse/references.rs`, `semantic-engine/src/discourse/resolution.rs`, `semantic-core/src/identity.rs`, `semantic-core/src/entity_linker*`
**Riferimento:** BrainRust @ `5b3b3b0`
**Baseline:** `refactored/docs/tickets/semantic-benchmark-20261212/baseline/score.json`

## 0. Esito del 2026-12-12

Collegati il cognome e il nome di battesimo del contesto script e il mononimo promosso dal
ticket 03. Poi `context_person_mentions` (`pipeline/names.rs`) emette le menzioni che lo
script stesso ha introdotto: nome, cognome, nomignolo del cue `nickname`, possessivo
inglese (`Floyd’s` → `Floyd`). Una guardia esclude le superfici con articolo eliso
(`L’ambiente`). Misura: `alias 76/77`.

Chiuse 11 delle 12 menzioni:

| Caso | Menzione | Come |
|---|---|---|
| 02 | `Floyd` | possessivo: la menzione finisce prima di `’s` |
| 02 | `Money` | cue `nickname` → persona nominata nel testo |
| 04 | `Belén` ×2, `Rodríguez`, `Stefano` ×2 | primo e ultimo token di un nome che lo script ha già detto |
| 05 | `Douglas`, `Holyfield` | idem |
| 10 | `Armstrong` ×2 | idem |

Resta `Merkels` (caso 03, `Im Jahr 2021 endete Merkels Amtszeit.`). Il motore la emette
quando `Merkels` apre la scena o segue una parola comune (`Merkels Partei`), non in questa
frase. Il legame del genitivo in `identity_lookup.rs` è pronto: manca l'emissione.

Un tentativo di emettere ogni PROPN singolo come candidato è stato misurato e rimosso:
non risolveva queste menzioni e faceva uscire entità vere dalla selezione top-N.

## 1. Sintomo e misura

```
TOTAL persons 21/22   alias mentions 44/77   false PERSON 4
```

33 menzioni attese non risultano collegate (44/77 = 57%). Elenco completo dal baseline:

| Caso | Menzioni scollegate |
|---|---|
| 01 Totti | `Francesco` s03; `Ilary` s02, s03 |
| 02 Mayweather | `Mayweather` s02; `Floyd` s02, s03, s04; `Money` s04 |
| 03 Merkel | `Angela` s03; `Merkels` s04 (possessivo) |
| 04 Belén | `Belén` s02, s04; `Rodríguez` s04; `Stefano` s02, s03 |
| 05 Tyson | `Mike` s02, s03, s04; `Douglas` s03; `Holyfield` s04 |
| 06 Arnault | `Bernard` s03 |
| 07 Shakira | `Shakira` s01–s04 (dipende dal ticket 03) |
| 08 Senna | `Ayrton` s02, s03, s04 |
| 10 Apollo | `Armstrong` s02 e s04; `Neil` s03; `Buzz` s03; `Michael` s03 |

`persons 21/22` misura solo l'identità canonica: il nome completo c'è quasi sempre, ma
le occorrenze successive perdono il collegamento. Per l'immagine significa: la scena 3 di
Totti non ha un'identità a cui associare la foto, e il pool di immagini per
`person:francesco-totti` non viene riusato in quella scena.

## 2. Riproduzione

```bash
refactored/bin/semantic-engine < docs/tickets/semantic-benchmark-20261212/corpus/requests/01-totti-it.json \
  | jq -r '.manifest.scenes[] | .scene_id as $s | .identities[]
           | select(.type=="PERSON")
           | "\($s) \(.canonical_id) <- \([.mentions[] | select(.scene_id==$s) | .surface] | join("|"))"'
```

`person:francesco-totti` in `s03` ha zero menzioni della scena; `Ilary` non compare in
nessuna identità PERSON di `s02`/`s03`.

## 3. Causa

1. **L'identità è la superficie normalizzata.** `stable_surface_key(kind, surface)`
   (`semantic-core/src/identity.rs:434`) produce una chiave per superficie. `Totti` e
   `Francesco Totti` sono due identità diverse finché qualcosa non le unisce.
2. **Il resolver del discorso vede solo pronomi e ruoli.** `discourse/references.rs`
   rileva "referring expressions" non esplicite (pronomi, ruoli come "il capitano"). Una
   menzione come `Francesco` è un'entità nominata: non passa da
   `detected_reference`, quindi non entra nel resolver. Nessun altro stadio fa il lavoro.
3. **Nessuna morfologia del possessivo.** `Merkels` non è riconducibile a `Merkel` con
   `normalize_surface`; viene tipizzato persona a sé (`Merkels Amtszeit`, vedi ticket 05).
4. **Nessun uso dell'indice per gli alias.** `lexicon/entity_index_v1.json` ha alias per
   entità, ma il linker v3 collega l'identità canonica, non le menzioni parziali.

## 4. Soluzione, per filo e per segno

### Passo A — nuovo stadio "mention resolution"

Dopo che tutte le scene hanno registrato le identità (in `semantic-engine/src/lib.rs`,
dopo il ciclo di analisi e prima della proiezione v3), eseguire un passaggio
deterministico che, per ogni `VisualEntity` di tipo persona-candidato:

1. normalizza la superficie per il confronto (minuscolo, apostrofi, accenti, articoli,
   possessivo — Passo B);
2. costruisce l'insieme delle identità PERSON registrate nel documento;
3. se la superficie **è un token** contenuto in **esattamente una** identità PERSON
   canonica → allega la menzione a quella identità:
   - `mentions[] += {scene_id, surface, start_byte, end_byte}`;
   - l'entità per scena diventa `PERSON` con `canonical_id` dell'identità;
   - `resolution.basis = "first_name"`, `confidence` esplicita.
4. se il token è contenuto in **due o più** identità PERSON → `ambiguous`, nessun
   collegamento, `reason` con i candidati. Esempio reale: due persone con lo stesso nome
   nel testo non devono essere fuse.
5. se la superficie è un cognome (suffisso dell'identità canonica) → stesso criterio,
   `basis = "surname"`. `Adams` e `Aldrin` non devono collidere con altre identità.

Regola di ammissibilità: il token deve essere un nome proprio o un cognome noto, mai una
parola comune. `Michael` funziona solo se nel documento c'è una sola persona con quel
nome; `centro`, `mondo`, `capitano` restano esclusi perché non sono nomi propri.

### Passo B — morfologia per lingua, confinata nella chiave di confronto

Aggiungere a `semantic-core` una funzione
`mention_match_key(language, surface) -> String`:

- `de`: rimuove il suffisso possessivo `-s` (`Merkels` → `merkel`) **solo** su token
  singolo con iniziale maiuscola.
- `en`: rimuove `'s` / `’s`.
- `it`/`es`/`pt`/`fr`: rimuove l'articolo preposto (`la Blasi`, `le Blasi`) e gestisce
  l'elisione (`l'Ilary` non esiste, ma `d'Ilary` sì).
- Non tocca le forme plurali o i diminutivi: `Tottino` non è `Totti`.

Vincolo: la chiave serve solo al confronto. La superficie originale resta quella
dell'evidenza, byte per byte, perché il grounding la verifica sul testo.

### Passo C — vezzeggiativi e soprannomi: dati, non codice

`Money` → Floyd Mayweather Jr. non è deducibile: è conoscenza enciclopedica. Va inserito
come alias in `lexicon/entity_index_v1.json` per l'entità del caso, e il linker delle
menzioni lo usa al Passo A.4 solo se l'alias è univoco nell'indice. Nessuna regola
`if surface == "Money"` nel codice.

### Passo D — esposizione e misura

1. Ogni menzione deve portare `resolution` con `basis`, `confidence`, `candidate_ids`
   (vuoto se risolta) e `reason` (vuoto se risolta). Formato stabile: è ciò che il
   ticket 08 deve riportare nel CLI e il ticket 09 deve misurare.
2. Le identità per scena devono includere le menzioni risolte (`identities[].mentions[]`),
   non solo l'elenco top-level.

### Passo E — test di regressione

In `semantic-engine/src/discourse/` e `semantic-core/src/entity_linker_tests.rs`:

- `given_name_mention_links_to_the_only_person_with_that_name` (Totti, Ilary, Mike,
  Ayrton, Bernard).
- `surname_mention_links_after_full_name` (`Armstrong` dopo `Neil Armstrong`).
- `two_persons_with_the_same_given_name_stay_ambiguous`.
- `possessive_german_form_links` (`Merkels`) e `english_possessive_links` (`Merkel's`).
- `common_noun_is_never_linked` (`capitano`, `centro`).
- `no_duplicate_identity_per_surface`: `Ilary` non deve produrre `entity:ilary` se
  esiste `person:ilary-blasi`.

## 5. Criteri di accettazione

1. `alias mentions` ≥ 94/94 sui casi non ambigui del corpus; le uniche eccezioni
   ammesse sono ambiguità dichiarate nel gold.
2. Zero identità duplicate per la stessa persona in un documento.
3. Nessun collegamento errato: la matrice gold non deve introdurre identità sbagliate
   (`Roma` città vs squadra resta separata).

## 6. Non obiettivi

- Non fondere `Roma` città e `Roma` squadra: il linking lavora per tipo persona in
  questo ticket; i luoghi omonimi restano al ticket 05.
- Non usare il nome del caso come chiave: nessuna regola specifica per Totti o Belén.

## 7. Dipendenze

- Ticket 03 (candidati persona) per i mononimi.
- Ticket 08 (report) per misurare senza leggere il manifest a mano.

## Stato di avanzamento

Vedi ticket 09: `alias_link_recall 0.57` sul baseline è la misura del difetto; la correzione è nel motore.
