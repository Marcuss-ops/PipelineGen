
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 09 — La suite non misura nulla: manca lo scorer gold e il gold non copre date/numeri/tipi

**Stato:** CHIUSO
**Priorità:** P1 (senza questo, ogni altra correzione è non verificabile)
**Componente:** `semantic_acceptance/corpus_acceptance.py`, `docs/tickets/semantic-benchmark-20261212/corpus/run-brainrust.sh`, `corpus/gold/*.json`
**Riferimento:** `refactored` @ `059cb69aa`

## 1. Sintomo

`run-brainrust.sh` stampa `CONTRACT_PASS` per tutti e 12 i casi anche quando il
protagonista del testo non è una persona (caso 07). Il suo stesso commento lo dichiara:

```bash
echo "CONTRACT_PASS (not semantic gold): $id"
```

`corpus_acceptance.py` è esplicito nella docstring:

> Semantic entity/phrase relevance is NOT scored here: it needs independently annotated
> gold, which this checkout does not contain.

Quindi oggi non esiste un numero che separi "il contratto regge" da "il risultato è
giusto". Il corpus gold c'è, ma nessuno lo legge.

## 2. Stato misurato (baseline, 2026-12-12)

Riproducibile in due comandi:

```bash
cd refactored
T=docs/tickets/semantic-benchmark-20261212
bash "$T/corpus/run-brainrust.sh" ./bin/semantic-engine "$T/results/brainrust"
python3 "$T/baseline/score.py" "$T/baseline/score.json"
# TOTAL persons 21/22  alias mentions 44/77  false PERSON 4
```

Con lo scorer di riferimento incluso in questo ticket
(`baseline/score.py`, output `baseline/score.json`, manifest in `results/brainrust/`):

```
TOTAL persons 21/22   alias mentions 44/77   false PERSON 4
```

| Caso | Persone | Menzioni alias | Falsi PERSON | Attese no-person |
|---|---|---|---|---|
| 01 Totti | 2/2 | 5/8 | 0 | no |
| 02 Mayweather | 3/3 | 4/9 | 0 | no |
| 03 Merkel | 3/3 | 8/10 | 1 | no |
| 04 Belén | 2/2 | 2/7 | 0 | no |
| 05 Tyson | 5/5 | 8/13 | 0 | no |
| 06 Arnault | 1/1 | 3/4 | 0 | no |
| 07 Shakira | 0/1 | 0/4 | 1 | no |
| 08 Senna | 2/2 | 7/10 | 1 | no |
| 09 Auto | 0/0 | — | 0 | **sì** |
| 10 Apollo | 3/3 | 7/12 | 0 | no |
| 11 Colosseo | 0/0 | — | **1** | **sì** |
| 12 Interesse | 0/0 | — | 0 | **sì** |

Il caso 11 è un test negativo **fallito**: un falso `PERSON` su un testo senza persone.
Il caso 07 è un test positivo fallito con perdita totale del protagonista.

## 3. Causa

1. **Nessuno scorer.** Il corpus è stato consegnato con gold separato, ma non esiste il
   programma che lo applica. `garlasco_semantic_gold_test.py` esiste per un solo corpus
   storico, non è generalizzato.
2. **Gold incompleto rispetto alle soglie dichiarate.** I 12 file hanno
   `primary_persons`, `other_entities_to_review`, `expect_no_person`. Non hanno:
   - `types` (tipo atteso per ogni entità secondaria);
   - `dates` e `numbers` (le soglie "100% delle date annotate" non hanno annotazioni);
   - `required_images` / `binding` (cosa deve avere un'immagine obbligatoria).
3. **Esito binario ambiguo.** `CONTRACT_PASS` viene letto come PASS. `NOT_RUN` non è
   distinto da un fallimento nei report manuali.

## 4. Soluzione, per filo e per segno

### Passo A — scorer, dentro `semantic_acceptance/`

Nuovo file `semantic_acceptance/benchmark_gold_score.py`. Non un nuovo sottosistema: usa
la stessa directory, lo stesso stile, lo stesso `--out` JSON.

```
python3 semantic_acceptance/benchmark_gold_score.py \
  --corpus docs/tickets/semantic-benchmark-20261212/corpus \
  --results docs/tickets/semantic-benchmark-20261212/results/brainrust \
  --out docs/tickets/semantic-benchmark-20261212/results/score.json \
  --thresholds semantic_acceptance/benchmark_thresholds.json
```

Misure per caso:

1. **person recall**: ogni `primary_persons[].canonical` deve esistere come identità
   `PERSON` con superficie canonica compatibile.
2. **alias recall**: per ogni `mentions_by_scene`, la menzione deve essere agganciata
   all'identità canonica **in quella scena** (`identities[].mentions[]`).
3. **false PERSON**: entità `PERSON` che non sono una persona del gold. Se
   `expect_no_person` è `true` e ne esiste una, il caso è FAIL.
4. **type coverage**: per ogni `other_entities_to_review`, presenza e tipo ammesso.
5. **grounding**: ogni menzione ha `start_byte/end_byte` che tagliano il testo originale.
6. **determinismo**: due run dello stesso input producono lo stesso `fingerprint`.

Uscita: `report.json` con per caso e totali `precision`, `recall`, `f1`, `alias_rate`,
`false_persons`, `not_run[]`; exit 1 se una soglia non è rispettata; exit 0 se tutto
verde; exit 2 su errore di setup.

### Passo B — soglie esplicite

Nuovo `semantic_acceptance/benchmark_thresholds.json`:

```json
{"primary_person_recall": 1.0, "ner_precision": 0.95, "ner_recall": 0.90,
 "alias_link_recall": 1.0, "critical_false_person": 0, "type_coverage": 0.89}
```

Sono le soglie del piano. Un caso `proposed_reference_review_required` (tutti, oggi) va
marcato `PROVISIONAL`: lo scorer misura ma non dichiara "gold umano certificato".

### Passo C — completare lo schema gold (gold v2, additivo)

Per ogni caso aggiungere:

```json
"expectations": {
  "types": {"Mayweather Promotions": ["ORG"], "Las Vegas": ["LOCATION"]},
  "dates": ["2005"], "numbers": ["100 million", "20 percent"],
  "required_persons_with_image": ["Francesco Totti", "Ilary Blasi"]
}
```

Regola: i campi mancanti sono `NOT_RUN`, non PASS. Lo scorer deve rifiutarsi di dare
verde a una soglia senza annotazioni.

### Passo D — integrazione nel runner

`run-brainrust.sh` prende un terzo argomento `--score`:

1. esegue il contratto (come oggi);
2. chiama lo scorer;
3. stampa `CONTRACT_PASS` e `SEMANTIC_PASS|FAIL` separati, mai un'unica parola.

Senza `--score` il comportamento resta identico (retrocompatibile).

### Passo E — dashboard

Il `report.json` dello scorer alimenta la tabella del piano (NER / linking / immagini /
binding). Le celle non eseguite restano vuote: `NOT_RUN` non è PASS.

## 5. Criteri di accettazione

1. `benchmark_gold_score.py` esiste, è testato e produce il report qui sopra sul baseline.
2. Sul baseline esce 1, elencando i 5 difetti osservati (07, 04, 03, 08, 11).
3. Dopo i ticket 03–07 esce 0.
4. Nessun caso può passare senza gold completo: `NOT_RUN` esplicito.
5. La soglia `critical_false_person = 0` è bloccante per i casi negativi.

## 6. Cosa non fare

- Non modificare le aspettative per adattarle ai risultati.
- Non dedurre il gold dall'output del motore.
- Non usare il nome del caso per scegliere la metrica.
- Non rendere lo scorer un servizio: è uno script Python nella suite esistente.

## 7. Dipendenze

- Ticket 08 (report con identità) per misurare l'alias linking senza leggere il manifest
  a mano. Nel frattempo lo scorer legge il manifest diretto, come `baseline/score.py`.

## Stato di avanzamento

- `semantic_acceptance/benchmark_gold_score.py`: recall persone, alias per scena, falsi PERSON, copertura tipi, grounding (offset **byte** UTF-8), determinismo via `--repeat-results`; `NOT_RUN` esplicito quando il gold non annota.
- `semantic_acceptance/benchmark_thresholds.json` con le soglie del piano.
- Gold v2 additivo: `expectations.types/dates/numbers/required_persons_with_image` nei 12 file.
- `run-brainrust.sh --score`: stampa `CONTRACT_PASS` e poi `SEMANTIC_PASS|FAIL`, exit 1 sul rosso.
- Baseline: `TOTAL persons 21/22  alias mentions 44/77  false PERSON 4  type coverage 15/36`, exit 1 con `primary_person_recall`, `alias_link_recall`, `critical_false_person`, `type_coverage`.
- Test: `python3 -m unittest semantic_acceptance/test_benchmark_gold_score.py` (6 verdi).
