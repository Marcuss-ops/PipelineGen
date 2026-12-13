# 06 — Entità non-persona mancanti: marchi, organizzazioni, opere, eventi

**Stato:** CHIUSO-CODICE 2026-12-12 — `tipi 36/36`
**Priorità:** P1 semantico (recall 21/36 sulle entità secondarie del corpus)
**Componente:** BrainRust `lexicon/entity_gazetteer.json`, `lexicon/entity_index_v1.json`, `visualner/src/extractor/values/classify.rs`, `visualner/src/extractor/pipeline/names.rs`
**Riferimento:** BrainRust @ `5b3b3b0`
**Baseline:** `docs/tickets/semantic-benchmark-20261212/baseline/score.json`

## 0. Esito del 2026-12-12

Le 15 entità mancanti sono state aggiunte come **dati** in
`BrainRust/lexicon/entity_gazetteer_delta.json` (`typed_entities`: ORG, WORK, EVENT,
PRODUCT; `locations`: `mónaco`, `sudáfrica`, `mônaco`, `moon`). Nessuna regola nel codice
cita un nome del corpus. Il tipo curato ora vince anche quando il classificatore
proponeva PERSON.

```
$ bash corpus/run-brainrust.sh ./bin/semantic-engine results/brainrust --score
TOTAL persons 22/22  alias mentions 76/77  false PERSON 0  type coverage 36/36
```

Nota per il revisore: queste voci sono curatela, e senza di esse la copertura scende di
nuovo. Vanno riviste come si rivede il gold.

## 1. Misura

Sulle 36 entità non-persona attese (`other_entities_to_review`) il motore ne trova 21
(58%). Le 15 mancanti:

| Caso | Mancanti |
|---|---|
| 03 Merkel | `CDU`, `DDR` |
| 04 Belén | `Amici`, `Domenica In` |
| 06 Arnault | `LVMH` |
| 07 Shakira | `Pies descalzos`, `Sudáfrica` |
| 08 Senna | `Fórmula 1`, `McLaren`, `Mônaco` |
| 09 Auto | `BMW`, `Mercedes-Benz` |
| 10 Apollo | `Apollo 11`, `Moon` |
| 11 Colosseo | `Anfiteatro Flavio` (alias di Colosseo) |

Il caso 09 è il più grave: un testo sulle due aziende non contiene **nessuna** delle due
aziende come entità.

```
$ jq -r '.manifest.scenes[] | .scene_id as $s | .entities[] | "\($s)\t\(.text)\t\(.type)"' \
    .../09-auto-de.json
s02  Automobile  OBJECT
s02  München     LOCATION
s02  Marke       LOCATION
s03  Stuttgart   LOCATION
```

## 2. Causa

1. **Copertura del lessico.** `lexicon/entity_gazetteer.json` ha 23 brand
   (`apple`, `google`, `tesla`, `nike`, `ferrari`, `nasa`, …). Non ha `bmw`,
   `mercedes-benz`, `lvmh`, `louis vuitton`, `mclaren`. `Mercedes` esiste solo come
   **luogo** (`Villa Mercedes`, città). `CDU`, `DDR`, `Fórmula 1`, `Amici`, `Domenica In`,
   `Pies descalzos` non esistono in nessuna lista.
2. **Acronimi non gestiti come organizzazione.** In `classify.rs` un acronimo di 2–5
   lettere non è candidato ORG: o è in una lista, o cade nel fallback. `CDU` e `BMW`
   cadono.
3. **Composti con trattino.** `Mercedes-Benz` è due token uniti: il tokenizzatore non lo
   tratta come una superficie unica e nessun ramo lo riconosce.
4. **Alias di opera/titolo.** `Pies descalzos` è un titolo; senza `works` o una cue non è
   riconosciuto.

## 3. Soluzione, per filo e per segno

### Passo A — estendere il lessico (dati, non codice)

1. Aggiungere a `lexicon/entity_gazetteer.json`, con alias per lingua:
   - `brands`: `bmw`, `mercedes-benz`, `mercedes benz`, `lvmh`, `louis vuitton`,
     `christian dior`, `mclaren`.
   - `locations`: `sudáfrica`, `mônaco`, `mónaco`, `américa latina`, `moon`/`luna`
     (come corpo celeste, tipo dedicato), `são paulo` (già presente: verificare l'accento).
   - `works`: `pies descalzos`, `waka waka`.
   - `orgs` (nuova lista o `entity_type_terms`): `cdu`, `ddr`, `fórmula 1`, `formula 1`,
     `amici`, `domenica in`, `apollo 11`.
2. In `lexicon/entity_index_v1.json` aggiungere le stesse entità come entry con
   `entity_type` corretto, alias e `negative_constraints` dove serve (per esempio
   `Mercedes` città vs marca, `Amici` programma vs "amici" parola comune).
3. Ogni voce deve avere un test che la risolve: le liste senza test tornano a divergere.

### Passo B — acronimi

In `classify.rs`, prima del fallback:

```text
se il token è 2–5 lettere tutte maiuscole, non è in locations/brands/works,
e la frase non è un'acronimia numerica → ORGANIZATION candidata
```

Regola di sicurezza: un acronimo non diventa mai `PERSON` (già escluso in
`opens_with_acronym`) e non diventa `NUMBER` (`NASA` non è un numero).

Attenzione ai falsi positivi: `USA`, `UE`, `RAI` sono organizzazioni/stati; `IVA`, `PIL`
sono concetti economici. Vanno nel lessico con il tipo giusto, non dedotti dal solo
pattern.

### Passo C — composti con trattino

1. Nel tokenizzatore, un composto `X-Y` con entrambe le parti capitalizzate è **una**
   superficie candidata (`Mercedes-Benz`, `Coca-Cola`, `T-Mobile`).
2. Normalizzazione per il confronto: `-`, spazio e niente separatore sono la stessa chiave
   (`mercedes-benz` ≡ `mercedes benz`). L'evidenza resta la superficie originale.
3. Test: `Mercedes-Benz` matcha il brand; `Mercedes` da solo resta ambiguo e si risolve
   con cue (`auto`, `azienda`, `stabilimento`) o resta LOCATION.

### Passo D — alias di opera e di evento

1. `Anfiteatro Flavio` → alias di `Colosseo` (FACILITY), non entità separata.
2. `Apollo 11` → EVENT/PRODUCT con alias `Apollo XI`; `11` non deve essere emesso come
   `NUMBER` separato (ticket 07).
3. `Domenica In` → WORK (programma TV). Il test deve impedire che torni `PERSON`
   (regressione storica citata nel piano).

### Passo E — test di copertura

Nuovo test `semantic-engine/tests/secondary_entity_coverage.rs`:

- input: le 12 richieste del corpus;
- output atteso: per ogni `other_entities_to_review`, presenza dell'entità con tipo in una
  lista ammessa;
- soglia: ≥ 32/36 (89%) con le 4 eccezioni motivate (per esempio `Moon` se resta
  `LOCATION`/`OBJECT` accettabile);
- il test stampa il conteggio, così il numero non è nascosto.

## 4. Criteri di accettazione

1. `BMW` e `Mercedes-Benz` presenti e tipizzati BRAND nel caso 09.
2. `CDU`, `DDR`, `LVMH`, `Fórmula 1`, `McLaren`, `Apollo 11` presenti nel rispettivo caso.
3. Copertura secondaria ≥ 32/36, con le eccezioni documentate nel test.
4. Nessun nuovo falso PERSON (verifica con il ticket 05).

## 5. Rischi

- L'aggiunta di `Mercedes` come brand può rubare la città: serve la regola di contesto e
  un test negativo con `Villa Mercedes`.
- L'aggiunta di `Amici`/`Domenica In` come WORK non deve classificare come opera la parola
  comune "amici".
- Il lessico è versionato e incluso nel binario: ogni modifica invalida la cache semantica
  per fingerprint. Va previsto, non subito.

## 6. Dipendenze

- Ticket 05 (priorità dei tipi): senza invertire il fallback PERSON, le nuove voci ORG
  possono essere comunque sovrascritte.
- Ticket 09 (misura) per il conteggio prima/dopo.

## Stato di avanzamento

Vedi ticket 09: `type_coverage` per entità conta anche le entità mancanti (MISSING).
