# Certificazione stress v2 — 2026-12-14

**Stato:** PARZIALE — Fase A, confronto adapter e wave 1 eseguiti con evidenze;
wave 2, matrice configurazioni e fault injection **non eseguiti**.
**Kit:** `semantic-stress-v2/` (26 casi, 104 scene, 6 lingue, 25 payload).
**Commit di riferimento:** `a819b9b98` + correzioni sotto elencate.

Regola di lettura: `CONTRACT_PASS`, `SUCCEEDED` e `NOT_RUN` **non** sono una
certificazione editoriale. In questo ticket un caso è verde solo quando il
runner dichiara `PASS` su tutti i check eseguiti e le immagini selezionate sono
state guardate.

## Cosa è stato eseguito

| Fase | Comando | Esito |
|---|---|---|
| Prerequisiti | modello GLiNER 2.5 installato in `$HOME/.local/share/visualner/models/gliner2.5-multi-v1-onnx/fp16_25` (copia locale da BrainRust `.tmp/gliner25`) | `ner.model_installed=true` |
| A — motore | `bash semantic-stress-v2/run-brainrust.sh ./bin/semantic-engine results/brainrust-v2-cert-20261214 --score` | 26/26 `CONTRACT_PASS`, scorer **FAIL** |
| Adapter Go | 26 × `cmd/semantic-extract --request` + `compare-adapters.py` | **26/26 identici** al manifest Rust |
| Runtime wave 1 | `run-runtime.sh --run 01 02 04 05 06` (prima, binario senza i fix) | 5 job: 4 `SUCCEEDED`, **0 immagini** |
| Runtime 04 freddo | `editorial_runtime_cert.sh --label 04-cold --cold` | **7/7 immagini**, 3 check falliti |
| Runtime 04 caldo (dopo fix) | `editorial_runtime_cert.sh --label 04-warm` | **7/7 immagini**, 2 check falliti |
| Runtime 01 ritentato | `editorial_runtime_cert.sh --label 01-retry` | job `SUCCEEDED`, **0 immagini**, 7 check falliti |

### Fase A — motore (26 casi, 104 scene)

`results/brainrust-v2-cert-20261214/score.json`:

| Metrica | Valore | Soglia |
|---|---|---|
| persone primarie | 51/54 (0.944) | 1.00 |
| alias collegati | 150/181 (0.829) | 1.00 |
| falsi PERSON | 22 | 0 |
| copertura tipi | 64/93 (0.688) | 1.00 |
| grounding | 0 errori | — |

Casi senza alcun errore semantico: `07-totti-it`, `18-apple-en`,
`24-negative-en` (gli ultimi due con `PASS_WITH_NOT_RUN`). Il resto fallisce su
alias, copertura dei tipi o entrambi. Esempi dai manifest:

- `26-bts-en`: `RM` non riconosciuto come persona, `Seven` tipato `NUMBER`.
- `25-messi-ronaldo-es`: `Barcelona` e `Madrid` come `PERSON`, `Copa Mundial` come `AWARD`.
- `23-roma-milan-it`: `Milan` resta `LOCATION` dove il gold chiede la squadra.

Questi sono difetti del motore (BrainRust), non dell'adapter: il confronto
adapter (sotto) mostra proiezioni identiche.

### Adapter Go

`semantic-stress-v2/compare-adapters.py` confronta, caso per caso, le menzioni
`(scena, superficie, tipo)` e le identità canoniche. Esito: **26/26 casi
identici** (`results/go-adapter-v2-cert-20261214/comparison.json`). Il primo
giro aveva 5 casi "diversi" solo perché il comparatore confrontava il tipo
risolto del Rust con quello dell'identità del Go: sono due livelli diversi, e il
report Go espone entrambi (`kind` = menzione, `type` = identità).

## Difetti trovati e corretti

| # | Componente | Difetto | Prova | Fix |
|---|---|---|---|---|
| 1 | `internal/kernel/script/generation_languages.go` | `allow_script_overlap`, `publishing_targets`, `publication_metadata` accettati dal preflight ma rifiutati dal worker: elenco dei campi scritto a mano e disallineato dalla struct | 5/5 job wave 1: `SUCCEEDED`→`FAILED` in 1 s con `allow_script_overlap: unknown field` | elenco derivato dai tag `json` di `GenerationEnvelopeV2`; test `generation_envelope_fields_test.go` |
| 2 | `internal/capabilities/scripts/vidrush` | un candidato riusato dal catalogo porta lo SHA del contenuto ma nessun URL; i verdetti erano cercati solo per URL, quindi ogni candidato caldo restava non verificato e il gate PERSON li scartava tutti | wave 1: 20 candidati per query → `merged candidates count 0`, 0 immagini; con `--cold` 7/7 | il digest è ora una chiave ammessa, accanto all'URL; test `entity_image_verdict_sha_test.go` |
| 3 | `internal/kernel/script/imageverify` | un ritratto Wikipedia 180×240 valido veniva rifiutato come "not a valid supported image", cioè come file corrotto | log `VidRush internet image verify failed query=Adriano Galliani` | `ErrImageTooSmall`, che avvolge `ErrImageInvalid`; test `verify_dimensions_test.go` |
| 4 | `tests/operational/editorial_runtime_cert.sh` | RT003-SQL pretende Drive anche quando il payload dichiara `drive_required=false`, quindi un run CAS-first corretto risultava fallito | `run_images=0/6` su un caso senza Drive | il check è `NOT_RUN` motivato quando Drive non è richiesto |

Scelta dichiarata: i 25 payload portano `allow_script_overlap: true`. Il corpus
era già stato prodotto il 2026-12-13, quindi il preflight rifiutava la seconda
identica run con `SCRIPT_DUPLICATE_OVERLAP` al 95%. L'override è quello previsto
dal contratto e resta nominato nel report (`ALLOWED ... SCRIPT_DUPLICATE_OVERLAP`),
non un gate abbassato di nascosto.

## Cosa resta aperto

| # | Sintomo | Evidenza | Componente probabile |
|---|---|---|---|
| A | `Adriano Galliani`: alias `Galliani` non estratto | `RT002-CANON-ALIAS` fail su 04 (freddo, caldo, warm2) | linker/alias BrainRust |
| B | `Galliani` senza immagine: l'unico ritratto trovato è 180×240 e viene rifiutato (ora con motivo corretto) | `result.json` 04: immagini solo per `Silvio Berlusconi` e `Forza Italia` | soglia dimensioni / alternative del provider |
| C | `Forza Italia` (organizzazione) è nel catalogo come `person:forza-italia`, `entity_type=PERSON`, con 3 immagini | `data/media/media.db.sqlite` | classificazione del tipo in discovery |
| D | `RT001-IMG-MAIN` fallisce: legame richiesto `Galliani` assente | `REPORT.md` 04 | conseguenza di B |
| E | `01-king-von-en` fallito al primo tentativo: `TEXT_GENERATION_FAILED … source resolution failed for type "" query="" results=0`; il ritentativo riesce (script 313), quindi il guasto è transitorio ma non isolato | job `job_1797241562762210068_5eaa9caf`, poi `job_1797242626870048490_7a53fb9c` | fase `GENERATING_SCENE_TEXT` |
| E2 | `01-king-von-en` (ritentato) ha ancora 0 immagini: 20 candidati per query (`King Von portrait`, `Dayvon Bennett portrait`, `Crazy Story portrait`) e `merged candidates count 0` su tutte le 4 scene; nel catalogo **non esiste** una riga per `person:king-von`, `person:lil-durk`, mentre ne esistono 93 per `person:bel-n-rodr-guez` | log 10:03–10:10; `data/media/media.db.sqlite` | l'identità non viene risolta come PERSON per questi artisti (frammentazione alias: `RT001-NER-ALIAS King Von -> person_01, person_02, …`), quindi la discovery non è eleggibile al catalogo e nessun candidato superstite viene verificato |
| F | 22 falsi PERSON e alias 150/181 in Fase A | `score.json` | BrainRust |
| G | `determinism` resta `NOT_RUN` nello scorer | `score.json` | manca il doppio giro identico |

## Cosa non è stato fatto

- **Wave 2** (omonimie e casi negativi: 03, 10, 17, 18, 19, 21, 23, 24): non eseguita.
- **Tutti i 25 payload** (wave 3): non eseguiti.
- **Matrice configurazioni** (`hybrid`/`stock_only` × `entity`/`per_scene` ×
  `required` true/false × immagini off, 36 combinazioni su 4 argomenti): non eseguita.
- **Fault injection** (modello mancante, 429/timeout, immagine corrotta, CAS già
  certificata, resume): non eseguita.
- **Cold/warm estesi** (pool 4 persone × 5 varianti su 13 scene, run A–D): non
  eseguiti; ho solo il confronto freddo/caldo su 04.
- **Revisione visiva** delle 7 immagini di 04: le contact sheet sono prodotte
  (`contact-sheet.html`), `review-template.tsv` **non compilato**. Quindi le
  immagini sono verificate tecnicamente e dal gate deterministico, **non**
  guardate da una persona.

## Evidenze

- `semantic-stress-v2/results/brainrust-v2-cert-20261214/` — manifest, `score.json`, `health.json`, `engine.sha256`.
- `semantic-stress-v2/results/go-adapter-v2-cert-20261214/` — 26 report Go + `comparison.json`.
- `semantic-stress-v2/results/runtime-wave1b-20261214/` — 5 job, `REPORT.md`, `contact-sheet.html`.
- `semantic-stress-v2/results/runtime-cold-04-20261214/`,
  `runtime-warm-04-20261214/`, `runtime-warm2-04-20261214/` — il confronto che
  isola il difetto 2.
- Job coinvolti: `job_1797241562762210068_5eaa9caf` (01, fallito),
  `job_1797241578735721069_a0e6fefb` (02), `job_1797241594435707409_0bc61982` (04),
  `job_1797241606963354809_f4e8fe07` (05), `job_1797241622080992553_f834cb50` (06).

## Comandi (riproducibili)

```bash
cd refactored
KIT=docs/tickets/semantic-benchmark-20261212/semantic-stress-v2

# Fase A
bash "$KIT/run-brainrust.sh" ./bin/semantic-engine "$KIT/results/brainrust-$(date -u +%Y%m%dT%H%M%SZ)" --score

# Adapter + confronto
OUT="$KIT/results/go-adapter-$(date -u +%Y%m%dT%H%M%SZ)"; mkdir -p "$OUT"
for req in "$KIT"/requests/*.json; do
  go run ./cmd/semantic-extract -request "$req" -engine ./bin/semantic-engine -output "$OUT/$(basename "$req" .json).json"
done
python3 "$KIT/compare-adapters.py" --kit "$KIT" --rust results/brainrust-v2-cert-20261214 --go "$OUT" --out "$OUT/comparison.json"

# Runtime (una wave, seriale)
RESULTS_DIR="$PWD/$KIT/results/runtime-$(date -u +%Y%m%dT%H%M%SZ)" \
  bash "$KIT/run-runtime.sh" --run 01-king-von-en 02-lil-durk-en 04-berlusconi-it 05-trump-en 06-macron-fr
```
