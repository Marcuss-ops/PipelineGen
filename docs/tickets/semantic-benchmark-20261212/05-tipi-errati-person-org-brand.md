# 05 — Tipi errati: organizzazioni, marchi, opere e luoghi classificati come PERSON

**Stato:** CHIUSO-CODICE 2026-12-12 — `false PERSON 0` sui 12 casi
**Priorità:** P0 semantico (4 falsi PERSON su 12 casi; un falso PERSON produce un ritratto sbagliato)
**Componente:** BrainRust `visualner/src/extractor/values/classify.rs`, `visualner/src/extractor/pipeline/names.rs`, `lexicon/entity_gazetteer.json`, `lexicon/type_cues.json`
**Riferimento:** BrainRust @ `5b3b3b0`

## 0. Esito del 2026-12-12

Tre cambi in `pipeline/names.rs`, tutti misurati dallo scorer:

- `demote_compound_persons` lavora sulle entità, non sui candidati: un PERSON con
  articolo eliso, con DET iniziale o (tedesco) non tutto PROPN torna concetto. Il tipo
  PERSON veniva riassegnato in `validate_evidence`, quindi il filtro sui candidati non
  bastava.
- Il tipo curato vince sul declassamento (`L’Anfiteatro Flavio` → WORK).
- `drop_name_fragments` scarta i frammenti di un token dentro un nome composto
  proprietario (`L’Anfiteatro`, `Flavio`).

```
$ bash corpus/run-brainrust.sh ./bin/semantic-engine results/brainrust --score
TOTAL persons 22/22  alias mentions 76/77  false PERSON 0  type coverage 36/36
```

## 1. Evidenza

Dal baseline (`docs/tickets/semantic-benchmark-20261212/baseline/score.json`):

| Caso | Superficie | Tipo emesso | Tipo atteso |
|---|---|---|---|
| 02 | `Mayweather Promotions` | PERSON | ORG |
| 03 | `Europäische Union` | PERSON | ORG |
| 06 | `Louis Vuitton` | PERSON | BRAND |
| 06 | `Christian Dior` | PERSON | BRAND |
| 07 | `Waka Waka` | PERSON | WORK |
| 07 | `América Latina` | PERSON | LOCATION |
| 08 | `Grande Prêmio` | PERSON | EVENT |
| 11 | `L’Anfiteatro Flavio` | PERSON | FACILITY |
| 10 | `Eagle` | ANIMAL | PRODUCT / VEHICLE |
| 11 | `centro di Roma` | ORG | LOCATION |
| 09 | `Marke` | LOCATION | — (parola comune tedesca: non è un'entità) |
| 10 | `11 crew`, `11` | NUMBER | — (parte di `Apollo 11`) |

Nota: `Mayweather Promotions` è già elencato nel gold fra le "other entities"; il motore
lo tratta come persona. Questo è il caso più grave: la pipeline associa a
"un'organizzazione" un ritratto di persona.

## 2. Riproduzione

```bash
refactored/bin/semantic-engine < docs/tickets/semantic-benchmark-20261212/corpus/requests/11-colosseo-it.json \
  | jq -r '.manifest.scenes[] | .scene_id as $s | .entities[] | "\($s)\t\(.text)\t\(.type)"'
# s01  Colosseo   LOCATION
# s01  Roma       LOCATION
# s02  L’Anfiteatro Flavio  PERSON     <-- falso PERSON
# s02  80         NUMBER
# s03  centro di Roma       ORG        <-- luogo → organizzazione
```

## 3. Causa

Tre meccanismi concorrono:

1. **Fallback "title case = persona".** `classify.rs:236`: qualunque sequenza di ≥2 token
   capitalizzati diventa `PERSON` se non è stata intercettata prima da una lista. Le liste
   controllate prima (`object_words`, `entity_type_terms`, `company_suffixes`,
   `has_organization_marker`, `generic_visual_nouns`, `brands`, `works`, `persons`) non
   coprono "Promotions", "Europäische Union", "Louis Vuitton", "Waka Waka",
   "América Latina", "Grande Prêmio", "Anfiteatro".
2. **Cue istituzionale troppo larga.** `institution_cue_kind` accetta "centro" come testa
   istituzionale: `centro di Roma` diventa ORG.
3. **Nessuna regola di prodotto per i veicoli missione.** `Eagle` è nel vocabolario
   animale: senza cue di contesto ("lunar module", "Apollo 11") vince `ANIMAL`.

## 4. Soluzione, per filo e per segno

### Passo A — invertire la priorità: la persona richiede una prova

In `classify.rs`, il ramo `count() >= 2 → PERSON` non deve essere un fallback ma una
decisione vincolata. Ordine proposto:

1. cue espliciti (persone: gazetteer, given name, onorifico, ruolo personale);
2. cue di organizzazione (`Promotions`, `Union`, `S.p.A.`, `GmbH`, `AG`, `Inc.`, `Ltd`,
   `Foundation`, `Agency`, `Committee`, `Federation`, `University`, `Bank`);
3. cue di opera (`film`, `canzone`, `song`, `album`, `serie`, `championship`,
   `tournament`, `Grand Prix`, `Premio`);
4. cue di facility (`Stadio`, `Stadium`, `Anfiteatro`, `Amphitheatre`, `Arena`, `Palazzo`,
   `Teatro`);
5. cue di luogo (gazetteer, GeoNames, preposizioni `a/in/da` + nome);
6. cue di brand (`brands` + `company_head_words`);
7. se nessuna prova: `UNKNOWN_PROPER_NOUN` (ticket 03), **non** `PERSON`.

La superficie "Louis Vuitton" cade quindi in 6, "Mayweather Promotions" in 2,
"Waka Waka" in 3 solo con lessico (Passo B), "América Latina" in 5 con gazetteer.
Un'espressione senza prova non deve diventare persona solo perché ha due maiuscole.

### Passo B — dati, non euristiche nuove

Aggiungere a `lexicon/entity_gazetteer.json` / `lexicon/entity_index_v1.json` le
superfici del corpus con il tipo corretto:

| Superficie | Tipo | Note |
|---|---|---|
| Mayweather Promotions | ORG | test alternativo 2 token + `Promotions` |
| Europäische Union | ORG | |
| CDU | ORG | acronimo, etichetta tedesca |
| DDR | ORG_STATE / COUNTRY | entità geopolitica storica |
| Louis Vuitton, Christian Dior, LVMH | BRAND | collisione con i nomi di persona dei fondatori |
| Waka Waka, Pies descalzos | WORK | canzone/album |
| Grande Prêmio, Fórmula 1 | EVENT | |
| Anfiteatro Flavio | FACILITY | alias di `Colosseo` |
| Apollo 11 | EVENT / PRODUCT | missione |
| Eagle | PRODUCT | solo con cue missione; altrimenti ANIMAL |
| América Latina, Sudáfrica, Mônaco | LOCATION | |
| BMW, Mercedes-Benz | BRAND | vedi ticket 06 |

Nessuna di queste voci deve finire in una `if` del codice: sono dati versionati e
testati. `Mercedes` è già un luogo nel gazetteer: l'aggiunta del brand deve risolvere la
collisione con una regola di contesto, altrimenti il caso 09 romperà il luogo.

### Passo C — correggere il cue istituzionale

`institution_cue_kind` deve richiedere una testa istituzionale vera (`Tribunale`,
`Corte`, `Procura`, `Ministero`, `Agenzia`), non `centro`. Aggiungere test negativo:
`centro di Roma` → `LOCATION`, `centro storico` → `VISUAL_CONCEPT`/nessuna entità.

### Passo D — preposizioni e articoli non fanno parte del nome

`L’Anfiteatro Flavio`: l'articolo eliso non deve entrare nella superficie canonica.
Normalizzare l'articolo in testa (`L'`, `Il`, `La`, `The`, `Das`) prima della
classificazione, mantenendo i byte originali nell'evidenza. Vale anche per
`centro di Roma`, dove "di" indica una relazione, non un nome proprio: la testa è
`centro`.

### Passo E — "Marke" e nomi comuni capitalizzati nel tedesco

Il tedesco capitalizza tutti i sostantivi: la maiuscola non è prova di nome proprio. In
`language_profiles`, per `de` (e per le lingue `capitalized_nouns`), il ramo PERSON deve
richiedere un cue esplicito, mai la sola forma. `Marke`, `Automobile`, `Jahre` non devono
produrre entità: se serve un concetto visivo, è `VISUAL_CONCEPT` con `role=concept`
(ticket 07), non `LOCATION`.

### Passo F — test di regressione (matrice)

Nuovo test `visualner/tests/type_matrix.rs` (o estensione di `values_tests.rs`) con una
tabella `(language, surface, expected_types)` che copre tutte le righe della tabella del
Passo B più i negativi:

- `Europäische Union` non è PERSON in `de`;
- `Mayweather Promotions` è ORG in `en`;
- `Waka Waka` è WORK in `es`;
- `centro di Roma` è LOCATION in `it`;
- `Eagle` è ANIMAL senza cue e PRODUCT con cue missione;
- `Marke` non produce entità in `de`.

Il test deve fallire se una superficie passa a PERSON senza cue: agganciarlo al
`analyzer_versions` per invalidare la cache quando cambia.

## 5. Criteri di accettazione

1. Zero PERSON sulle superfici `Mayweather Promotions`, `Europäische Union`,
   `Louis Vuitton`, `Christian Dior`, `Waka Waka`, `América Latina`, `Grande Prêmio`,
   `L'Anfiteatro Flavio`.
2. I 12 casi non peggiorano su `persons` (21/22) né su `alias` (44/77 → obiettivo ticket
   04).
3. `09-auto-de` e `12-interest-en` restano a zero PERSON (test negativo).

## 6. Rischi

- La matrice di tipi è sensibile al contesto (`Apple` azienda vs frutto, `Mercedes`
  città vs marca). Le voci ambigue vanno risolte con cue di contesto e test dedicati, non
  con una scelta fissa.
- Cambiare il tipo di una superficie cambia le query di ricerca: misurare con il baseline
  e non introdurre query nuove per tipi `concept`.

## Stato di avanzamento

Vedi ticket 09: `type_coverage 15/36` sul baseline con i tipi attesi ora annotati nel gold v2.
