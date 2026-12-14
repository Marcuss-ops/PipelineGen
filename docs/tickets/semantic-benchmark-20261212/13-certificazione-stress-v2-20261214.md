# Certificazione stress v2 — 2026-12-14

**Stato:** PARZIALE — Fase A, confronto adapter, wave 1 e wave 2 eseguiti con
evidenze; fault injection isolata completata; matrice configurazioni eseguita
parzialmente. La verifica di determinismo è stata completata il 2026-12-14.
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
| A — determinismo | seconda esecuzione con lo stesso binario/modelli; scorer `--repeat-results` | fingerprint identico in **26/26** casi |
| Adapter Go | 26 × `cmd/semantic-extract --request` + `compare-adapters.py` | **26/26 identici** al manifest Rust |
| Runtime wave 1 | `run-runtime.sh --run 01 02 04 05 06` (prima, binario senza i fix) | 5 job: 4 `SUCCEEDED`, **0 immagini** |
| Runtime 04 freddo | `editorial_runtime_cert.sh --label 04-cold --cold` | **7/7 immagini**, 3 check falliti |
| Runtime 04 caldo (dopo fix) | `editorial_runtime_cert.sh --label 04-warm` | **7/7 immagini**, 2 check falliti |
| Runtime 01 ritentato | `editorial_runtime_cert.sh --label 01-retry` | job `SUCCEEDED`, **0 immagini**, 7 check falliti |

### Fase A — motore (26 casi, 104 scene)

`results/brainrust-v2-cert-20261214/score-with-repeat.json` (confronto ripetuto):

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
| F | 22 falsi PERSON e alias 150/181 in Fase A | `score-with-repeat.json` | BrainRust |
| H | `10-belen-it`: due immagini `verified` e legate, ma **nessun byte locale** (`local_path` assente) e i due SHA non sono in `data/cas`; esistono solo in Drive da run precedenti | `RT001-IMG-BYTES 0/2`; `entity_image_catalog_materializations` ha `drive_link` per entrambi | riuso del catalogo che lega un asset senza riportare/riscaricare i byte per il render |
| I | `Stefano De Martino` e `King Von` risultano su due id (`person_01`, `person_02`) | `RT001-NER-ALIAS` | coreferenza del linker |

**Chiuso in questa ripresa — determinismo:** fingerprint identico in 26/26
manifest (`score-with-repeat.json`); nessun caso conserva `determinism` in
`not_run`. Restano aperti gli altri problemi elencati sopra.

## Wave 2 — omonimie e casi negativi (8 job)

Comando: `run-runtime.sh --run 03 10 17 18 19 21 23 24` →
`results/runtime-wave2-20261214/`. Tutti i job hanno prodotto script e audio;
nessun caso passa tutti i check.

| Caso | Script | Immagini | Check falliti | Nota |
|---|---|---|---|---|
| `03-chicago-drill-en` | 314 | 0/0 | 7 | mancano persone attese; `G Herbo` non collegato |
| `10-belen-it` | 315 | **2/2** | 2 | alias canonico OK, `IMG-MAIN` **PASS**; restano `NER-ALIAS` e `IMG-BYTES 0/2` |
| `17-tesla-en` | 316 | 0/0 | 6 | `Musk` non collegato a `Elon Musk` |
| `18-apple-en` | 317 | 0/0 | 6 | `Wozniak` non collegato |
| `19-bmw-de` | 318 | 0/0 | 4 | **`RT001-NEG-PERSON` PASS**: 0 PERSON, 0 ritratti |
| `21-paris-jordan-en` | 319 | 0/0 | 5 | — |
| `23-roma-milan-it` | 320 | 0/0 | 4 | **`RT001-NEG-PERSON` PASS** |
| `24-negative-en` | 321 → 322 | 0/0 | 4 → **0** | dopo il fix 5 sotto: tutti i check immagini `NOT_RUN` |

Il caso `10-belen-it` è il migliore del corpus: due ritratti verificati e legati
(`Belén Rodríguez`, `Stefano De Martino`), alias canonico completo. Restano due
difetti reali, annotati sotto come H e I.

## Difetto 5 (runner) — i check immagini su un run senza immagini

`RT001-IMG-QUERY`, `IMG-VERIFIED`, `IMG-BYTES`, `IMG-ASSETID` erano `FAIL`
quando il run non aveva immagini, quindi un caso negativo corretto (nessun
ritratto per un testo senza persone) risultava fallito 4 volte. Ora sono
`NOT_RUN` motivati; `IMG-MAIN` resta `FAIL` solo se ci sono legami richiesti.
Prova: `24-negative-en` prima 4 FAIL → dopo `exit 0`, tutti `NOT_RUN`
(`results/runtime-negative24-20261214/console.log`).

## Fault injection isolata (senza toccare la produzione)

Nessun test ha modificato il runtime live: i due probe del motore usano solo
variabili d'ambiente, gli altri sono test Go già nel repository.

| Simulazione | Esito atteso | Esito osservato | Prova |
|---|---|---|---|
| Modello GLiNER mancante | capability non pronta | `{"ok":true,"ner.model_installed":false}`; il runner si ferma con `MODEL_CONFIG_FAIL` | `GLINER25_MODEL_DIR=/tmp/fault-empty bin/semantic-engine` |
| UDPipe tedesco (e le altre 5 lingue) assente | errore esplicito | `MODEL_CONFIG_FAIL: GLiNER installed=false missing_UDPipe_languages=de,en,es,fr,it,pt` | `VISUALNER_MODEL_DIR=/tmp/fault-empty run-brainrust.sh …` |
| Provider HTTP 429 | errore esplicito, nessun candidato inventato | `TestForceRefreshCatalogFallbackUnavailableIsExplicit` PASS | `go test ./internal/capabilities/scripts/vidrush -run ForceRefresh` |
| Provider in timeout | retry limitato | `TestVidRushProviderTimeoutsBoundRemoteOperations` PASS | stesso pacchetto |
| Immagine corrotta | rifiuto, nessuna pubblicazione CAS | `TestVerifyBytesKeepsCorruptPayloadAsInvalid` PASS | `go test ./internal/kernel/script/imageverify` |
| Stesso SHA scaricato due volte | un solo contenuto fisico | `TestDropPerceptualDuplicates*` PASS | pacchetto `vidrush` |
| CAS già certificata | nessuna riscrittura | `TestVerifyVidRushImageFileDoesNotMutateCAS`, `TestInternetImageCandidateReady_AcceptsCASOnlyLocation` PASS | pacchetto `vidrush` |
| Immagine obbligatoria mancante | fallimento motivato | test `finaljob -run 'Optional\|Required'` PASS | `internal/capabilities/scripts/finaljob` |
| Immagine opzionale mancante | degrado consentito | `AllowsEmptyOptionalSurface` PASS | stesso pacchetto |
| Testo senza persone | nessun ritratto forzato | caso `24-negative-en` (wave 2) + `RT001-NEG-PERSON` | vedi esiti wave 2 |
| Entità realmente ambigua | nessuna identità inventata | **difetto**: il motore non inventa, ma spezza `King Von` in `person_01`/`person_02` | log `RT001-NER-ALIAS King Von` |
| Restart del Producer | ripresa dai checkpoint | dopo un riavvio un job ha registrato `resuming from checkpoint` + `skipping completed stage NORMALIZING` | log job `job_1797241140970396183_39469dd5` |

## Ripresa freddo/caldo (riuso del pool)

Misurata su `04-berlusconi-it`, l'unico caso con catalogo già popolato:

| Run | Immagini verificate | Note |
|---|---|---|
| freddo (`force_refresh`) | 7/7 | ricerca provider reale, verdetti nuovi scritti nel catalogo |
| caldo (senza force) dopo il fix 2 | 7/7 | riuso dal catalogo, stessi byte, nessun nuovo download |
| caldo **prima** del fix 2 | 0/0 | è la prova del difetto: i candidati riusati non potevano reclamare il verdetto |

Il test a 13 scene con 4 persone e 5 varianti **non** è stato fatto: il kit
stesso dichiara che quella variante «è un'estensione successiva del corpus, non
uno dei payload già inclusi». Richiede un payload nuovo, quindi è fuori dal
perimetro del kit consegnato.

## Matrice configurazioni (parziale, job reali)

Base: `04-berlusconi-it`. Payload e expect dei varianti in
`results/matrix-20261214/`. Ogni riga è un job vero, non una dichiarazione.

| Modalità | Scope | Required | Immagini | Esito |
|---|---|---|---|---|
| hybrid | per_scene | false | 7/7 | 2 fail: alias `Galliani`, `IMG-MAIN` |
| hybrid | per_scene | **true** | 7/7 | idem: `required=true` non cambia l'esito |
| hybrid | **entity** | false | 7/7 | idem: `scope=entity` **non** spegne la ricerca |
| stock_only | per_scene | true | — | preflight **422**: la fixture stock `19l0pp0R…` ha 132/132 clip non assembly-ready |
| immagini disabilitate | — | false | 0 | check immagini `NOT_RUN`, resta solo l'alias |

Due varianti sono state rifiutate dal preflight al primo tentativo per errori
miei nel payload (`stock_folder_id` nel posto sbagliato; `entity_images`
ancora attivo con `overlay_categories.images=disabled`). Il gate ha rifiutato
entrambe con un codice esplicito: è il comportamento corretto.

Copertura: **4 combinazioni su 36** (le due modalità `stock_only` con scope e
`required` diversi non sono certificabili finché la fixture stock non è
assembly-ready; le altre 30 non sono state eseguite).

## Cosa non è stato fatto

- **Wave 3** (payload non ancora eseguiti dopo wave 1 e 2): non eseguita.
- **Matrice completa** (`hybrid`/`stock_only` × `entity`/`per_scene` ×
  `required` true/false × immagini off, 36 combinazioni su 4 argomenti): eseguite
  **4** su 36, tutte su `04`; gli altri tre argomenti (01, 06, 23) non sono
  stati provati.
- **Cold/warm estesi** (pool 4 persone × 5 varianti su 13 scene, run A–D): non
  eseguiti; ho solo il confronto freddo/caldo su 04. La variante a 13 scene non
  è nel kit consegnato.
- **Wave 3** (tutti i 25 payload): non eseguita: dopo la wave 2 le stesse due
  cause (alias spezzati, tipi promossi) bloccano ogni caso, e il mandato stesso
  chiede di non ripetere lo stesso bug 25 volte senza averlo corretto.
- **Revisione visiva** delle 7 immagini di 04: le contact sheet sono prodotte
  (`contact-sheet.html`), `review-template.tsv` **non compilato**. Quindi le
  immagini sono verificate tecnicamente e dal gate deterministico, **non**
  guardate da una persona.

La ripetizione di Fase A usa lo stesso SHA del binario (`c181ed7e…`) e i
modelli registrati nell'health originale. Lo scorer confronta il fingerprint
del manifest per ogni caso: determinismo **26/26**; le metriche gold restano
`SEMANTIC_FAIL` (persone 51/54, alias 150/181, tipi 64/93).

## Evidenze

- `semantic-stress-v2/results/brainrust-v2-cert-20261214/` — manifest, `score.json`, `health.json`, `engine.sha256`.
- `semantic-stress-v2/results/brainrust-determinism-repeat-20261214/` — seconda serie dei 26 manifest, SHA engine identico.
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

# Determinismo: ripetere con lo stesso engine, health e modelli
GLINER25_MODEL_DIR=/home/pierone/freebuff_agents/profilo1/.local/share/visualner/models/gliner2.5-multi-v1-onnx \
VISUALNER_MODEL_DIR=/home/pierone/freebuff_agents/profilo3/.local/share/visualner/models \
  bash "$KIT/run-brainrust.sh" ./bin/semantic-engine "$KIT/results/brainrust-determinism-repeat-20261214"
python3 semantic_acceptance/benchmark_gold_score.py \
  --corpus "$KIT" \
  --results "$KIT/results/brainrust-v2-cert-20261214" \
  --repeat-results "$KIT/results/brainrust-determinism-repeat-20261214" \
  --thresholds semantic_acceptance/benchmark_thresholds.json \
  --out "$KIT/results/brainrust-v2-cert-20261214/score-with-repeat.json"

# Runtime (una wave, seriale)
RESULTS_DIR="$PWD/$KIT/results/runtime-$(date -u +%Y%m%dT%H%M%SZ)" \
  bash "$KIT/run-runtime.sh" --run 01-king-von-en 02-lil-durk-en 04-berlusconi-it 05-trump-en 06-macron-fr
```
