# 01 — `detected_entity_count: 0`: nessuna entità estratta sui run Belén/Stefano

**Data:** 2026-12-11
**Priorità:** P0 (senza entità non parte nessuna query immagine, per nessun provider)
**Area:** `internal/capabilities/scripts/vidrush/semantic_chain.go`,
`internal/platform/media/rustexec/semantic_engine.go`,
`internal/platform/media/rustexec/semantic_engine_editorial.go`,
`internal/kernel/script/semantic/scene_cache.go`, `bin/semantic-engine`
**Stato:** `CHIUSO-CODICE/TEST` per la causa individuata (cache di proiezioni
vuote); diagnosi live completata; resta il deploy per la verifica end-to-end.
**Evidenza:** tre job finali letti dal DB jobs (`job_1796939361540169181_4f137dfc`,
`job_1796939888489045991_ec0b693e`, `job_1796940361048833910_6b1bffdb`):
`overlay_audit.detected_entity_count=0`, `entity_images.pipeline` tutto a 0,
`result.semantic_consolidation.Inventory.EntityMentions=0` e
`segments[].insights.entities` assente su tutte le scene. La run Albano/Romina
`e1ca3313` (8/12), con `internet_images="enabled"` e `scope="per_scene"`, è a 0
entità contro le 34 entità / 8 immagini di `ccfa656e` (7/12).

## Aggiornamento 2026-12-11 — diagnosi eseguita e fix

La prova è stata eseguita con i binari e i testi reali della wave:

| Prova | Comando | Esito |
|---|---|---|
| Motore sul brief della wave | `go run ./cmd/semantic-extract --engine ./bin/semantic-engine --language it --input /tmp/belen-source.txt` | **15–16 entità per scena**, incluse Belén Rodríguez e Stefano De Martino |
| Motore sulla narrazione reale della scena 1 | stesso comando su `jq -r '.result.segments[0].text'` del job `4f137dfc` | **Belén Rodríguez, Stefano De Martino, 2012** |
| `bin/visualner` sulla stessa narrazione | `jq -c` + `./bin/visualner` (`operation:"extract"`) | **Belén Rodríguez, Stefano De Martino** (6 entità) |
| Run reale | job `4f137dfc` | **0 entità**, `EntityMentions=0`, `pipeline` tutto a 0 |

Quindi né il motore né i binari sono la causa: il testo contiene le entità e
entrambi gli analyzer le estraggono. Il punto di perdita è la cache run-scoped
`semantic.SceneEntityCache`:

1. `AnalyzeSemanticEditorial` popolava la cache con la proiezione di ogni
   scena, **anche quando la proiezione era vuota**
   (`semantic_engine_editorial.go:110-127`).
2. `SemanticEngineAdapter.Extract` e `VisualNERAdapter.Extract` trattavano
   qualsiasi hit come autorevole, compreso un hit con lista vuota
   (`semantic_engine.go:649-666`, `semantic_adapters.go:399-418`).
3. Una proiezione whole-script vuota (manifest editoriale, proiezione che perde
   le entità del manifest, worker vecchio) diventava così la risposta di tutte
   le scene, senza errore e senza chiamata al motore.

Fix applicato:

- il lettore usa la cache solo se `len(entities) > 0`; un hit vuoto ricade
  sull'estrazione per-scena;
- il writer non pubblica più proiezioni vuote;
- test: `TestEmptySceneCacheEntryDoesNotSuppressExtraction`,
  `TestCacheSemanticSceneEntitiesSkipsEmptyProjection`,
  `TestVisualNERAdapterEmptyCacheEntryDoesNotSuppressExtraction`;
- i test esistenti del cache hit non vuoto restano verdi.

Costo accettato: una scena realmente senza entità paga una seconda estrazione
per-scena. È preferibile a un video di 36 minuti con zero entità, e il caso è
raro nelle storie narrative.

## 1. Sintomo

Le scene vengono chiuse con `annotations.status="completed"` e nessun errore,
ma:

- `overlay_audit.detected_entity_count = 0`;
- `segments[].annotations.primary_entities = 0`;
- `semantic_consolidation.entity_mentions = 0`;
- `entity_images.pipeline.retrieved = 0`.

Non è un problema del gate immagini: se la lista entità è vuota, il planner non
ha nessuna identità da interrogare e nessun provider può rimediare. Per questo
il ticket viene prima di 02/03/05.

## 2. Catena reale (dove si perde l'output)

1. `Runner.beginVidRush` costruisce `SceneIRSegmentEnricher` dal `NERPort`
   (`internal/capabilities/scripts/runner.go:277-288`). Sul path live il port è
   `SemanticEngineAdapter` (Rust `bin/semantic-engine`), non il vecchio
   `visualner` isolato.
2. `SceneIRSegmentEnricher.Enrich` (`semantic_chain.go:70-160`) chiama
   `selectSemanticEntities` (`semantic_chain.go:289-337`), che:
   - richiede una lingua non vuota, altrimenti fallisce con
     `visualner extract: source language is required` (errore fatale, non è il
     nostro caso perché le annotazioni sono `completed`);
   - chiama `e.nerPort.Extract(ctx, language, sourceText, nerLimit)`;
   - valida con `ValidateVisualEntities` (un errore qui è fatale);
   - filtra con `filterSemanticEntities` (categorie e limiti del piano).
3. `SemanticEngineAdapter.Extract`
   (`internal/platform/media/rustexec/semantic_engine.go:649-666`) **prima**
   consulta la cache run-scoped:
   `semantic.SceneEntityCacheFromContext(ctx).Get(language, sourceText)`.
   Un hit restituisce la lista così com'è, anche se è vuota.
4. La cache viene popolata da `cacheSemanticSceneEntities`
   (`internal/platform/media/rustexec/semantic_engine_editorial.go:110-127`)
   dopo la passata whole-script: `projectBundleToVisualEntities` proietta
   `bundle.Entities`; gli errori di proiezione saltano la scena, ma una scena
   con `bundle.Entities` vuoto viene cacheata come lista vuota.
5. `projectBundleToVisualEntities` (`semantic_engine.go:668-729`) non
   ricostruisce nulla da `manifest.Entities`: se il bundle per-scena è vuoto,
   l'output è vuoto.

Quindi lo zero può nascere in tre punti distinti: motore Rust che non emette
entità, proiezione Go che perde il bundle, oppure filtro del piano che scarta
tutto. La cache rende il primo e il secondo indistinguibili a valle.

## 3. Ipotesi in ordine di probabilità (e come discriminarle)

| # | Ipotesi | Verifica | Esito che la conferma |
|---|---|---|---|
| H1 | Il motore non emette entità sul testo italiano della wave (regressione Rust o lingua) | estrazione offline con lo stesso testo (§4.2) | `entities: []` già nell'output del worker |
| H2 | Il motore emette entità ma la proiezione Go le perde (`bundle.Entities` vuoto / identity link rotta) | confronto `manifest.entities` vs `bundle.entities` nel JSON del worker; log `semantic-engine: entity ... references missing linked identity` | worker con entità, adapter con 0 |
| H3 | Il filtro del piano le scarta (`include`, `entity_types`, `max_entities_per_segment`) | rieseguire `filterSemanticEntities` con il piano reale; controllare `media_plan.extraction.include` e `entity_images.entity_types` | entità nell'adapter, 0 dopo il filtro |
| H4 | La cache run-scoped serve una lista vuota prodotta da un input diverso (testo scena vs trascrizione intera) | log/telemetria del cache hit; rieseguire con `semantic.WithSceneEntityCache` assente o con testo identico | 0 sul path cached, >0 sul path diretto |
| H5 | Il binario non è quello atteso (set BrainRust incompleto o `visualner` vecchio) | `scripts/ci/build-semantic-engine.sh --check` e SHA dei binari | check fallito o SHA diverso dal release |

H1 e H5 sono le più probabili perché il 7/12 funzionava e l'8/12 no, senza
modifiche al piano; H4 è la più insidiosa perché non produce errori.

## 4. Procedura di diagnosi passo-passo

### 4.1 Binari e versione

```bash
cd refactored
ls -l bin/semantic-engine bin/visualner
bash scripts/ci/build-semantic-engine.sh --check
sha256sum bin/semantic-engine bin/visualner
jq -r '.git_sha, .version, (.binaries|to_entries[]|"\(.key) \(.value)")' bin/BRAINRUST_RELEASE.json
```

Il check deve passare e gli SHA devono coincidere con
`bin/BRAINRUST_RELEASE.json`. Un mismatch è già la causa: ricostruire e
reinstallare il set completo con `bash scripts/ci/build-semantic-engine.sh`.

### 4.2 Estrazione offline sullo stesso testo

Prendere il testo **esatto** della scena dal risultato del job: il payload
`generate.json` non contiene le scene (sono generate a runtime), quindi
copiarle dal payload non è possibile. Il testo deve essere quello che il worker
ha passato al motore, altrimenti la prova non riproduce il caso.

```bash
jq -r '.segments[0].text' /tmp/run-result.json > /tmp/belen-scene.txt
wc -w /tmp/belen-scene.txt

go run ./cmd/semantic-extract \
  --engine bin/semantic-engine \
  --language it \
  --input /tmp/belen-scene.txt \
  --output /tmp/belen-scene.json

jq '.. | objects | select(has("entities")) | .entities | length' /tmp/belen-scene.json
jq '.. | objects | select(has("entities")) | .entities[] | {text, type, role}' /tmp/belen-scene.json | head -40
```

Se qui le entità ci sono, il motore va bene e il difetto è nel path Go
(proiezione, cache o filtro). Se qui è vuoto, il difetto è nel motore o
nell'input.

### 4.3 Confronto con il run

Sul risultato del job (o sul DB dei run):

```bash
jq '.overlay_audit | {detected_entity_count, detected_by_type, entity_images: .entity_images.pipeline}' \
  /tmp/run-result.json
jq '[.segments[] | {scene: .scene_id, entities: (.insights.entities|length), annotations: .annotations.primary_entities}]' \
  /tmp/run-result.json
```

Tre numeri da confrontare: entità nel manifest Rust, entità in
`insights.entities`, entità in `annotations.primary_entities`. Il primo che va
a zero è il punto di perdita.

### 4.4 Cache e lingua

- Verificare che `segments[].text` e il testo passato all'estrazione siano
  identici: la chiave della cache è `(language, testo)`; una differenza di
  spaziatura evita il hit, non lo crea.
- Verificare che `media_plan.extraction.include` contenga `entities` e che
  `entity_images.entity_types` non sia un filtro che esclude tutto.
- Se il sospetto è la cache, rieseguire una scena con un contesto nuovo
  (`context.Background()` senza `WithSceneEntityCache`) e confrontare: è la
  prova che distingue H4.

### 4.5 Log del worker

Cercare, nell'unità del Worker che ha eseguito il job:

```bash
journalctl -u <worker-unit> --since '2026-12-10 00:00' --no-pager |
  rg -n 'semantic-engine|visualner extract|scene "scene"|identity .* references'
```

Un errore di proiezione o di linking è fatale nella `Enrich` e farebbe fallire
la scena: se le annotazioni sono `completed`, l'errore non c'è e resta il caso
"lista vuota silenziosa".

## 5. Correzione definitiva (quando la diagnosi ha un colpevole)

### Se il colpevole è H1/H5 (motore o binario)

1. Ricostruire il set completo dal checkout BrainRust pulito:
   `bash scripts/ci/build-semantic-engine.sh`.
2. Verificare `--check` e gli SHA.
3. Aggiungere al ticket il testo di una scena che prima falliva e l'output
   prima/dopo: è la prova di regressione.
4. Se il difetto è nel motore, il fix va in BrainRust con un test Rust sul
   testo italiano e un rebuild; non nel Go.

### Se il colpevole è H2 (proiezione)

1. In `projectBundleToVisualEntities`, quando `bundle.Entities` è vuoto ma il
   manifest della stessa scena ha entità, restituire un errore esplicito
   (`semantic-engine: scene bundle lost N manifest entities`) invece di una
   lista vuota. L'errore deve nominare scena, lingua e conteggio.
2. Test in `semantic_engine_projection_test.go` con un manifest che ha entità e
   un bundle vuoto: il test deve fallire con quel messaggio, non restituire 0.
3. La correzione non deve mai inventare entità: fail-closed, non fallback
   silenzioso.

### Se il colpevole è H3 (filtro del piano)

1. Aggiungere un log/metrica al boundary `filterSemanticEntities`: entità in
   ingresso, entità in uscita, policy `include` e `entity_types`.
2. Test in `vidrush_semantic_chain_test.go` che una policy
   `entity_images.entity_types=["PERSON"]` non scarti un'entità PERSON e che
   una categoria non richiesta venga scartata.
3. Correggere il filtro solo se scarta una categoria richiesta: il filtro è
   legittimo per le categorie non richieste.

### Se il colpevole è H4 (cache)

1. `SceneEntityCache.Put` deve rifiutare una lista vuota **solo** quando la
   proiezione ha visto entità nel manifest (cioè quando l'utente vuole
   distinguere "scena senza entità" da "proiezione persa").
2. In alternativa, aggiungere un contatore `empty_hits` alla cache ed esporlo
   nell'audit: un hit vuoto non è più invisibile.
3. Test: cache con lista vuota + runner fake che restituisce entità; il secondo
   `Extract` deve chiamare il worker e restituire le entità (oppure incrementare
   `empty_hits`, se si sceglie la sola osservabilità). Non cambiare il
   comportamento senza questa prova: la cache evita una chiamata Rust da ~17 s
   per scena.

## 6. Criteri di accettazione

1. Un'estrazione offline sul testo della wave restituisce `≥ 1` entità PERSON
   (Belén, Stefano, Maria De Filippi, …) e il conteggio è nel ticket.
2. Un run nuovo con `media_plan.extraction.include=["entities"]` produce
   `overlay_audit.detected_entity_count > 0` e
   `entity_images.pipeline.retrieved > 0` **prima** di applicare il payload 05.
3. Se lo zero era la cache, il test che distingue hit vuoto e hit non vuoto è
   presente e verde.
4. Il ticket cita il run e il comando con cui è stata misurata la correzione;
   senza questa prova resta `APERTO`.

Stato dei criteri l'11/12:

- **1 MET**: 15–16 entità per scena sul brief, `Belén Rodríguez` e
  `Stefano De Martino` sulla narrazione reale della scena 1.
- **2 NON MET**: richiede deploy e un run nuovo; il preflight è bloccato dai
  clip stock non assembly-ready (ticket postmortem 01).
- **3 MET**: `TestEmptySceneCacheEntryDoesNotSuppressExtraction`,
  `TestCacheSemanticSceneEntitiesSkipsEmptyProjection`,
  `TestVisualNERAdapterEmptyCacheEntryDoesNotSuppressExtraction` verdi.
- **4 MET**: run `job_1796939361540169181_4f137dfc`,
  `job_1796939888489045991_ec0b693e`, `job_1796940361048833910_6b1bffdb` e
  comandi citati nell'aggiornamento.

## 7. Rischi e rollback

- Un fail-closed sulla proiezione può trasformare uno zero silenzioso in un job
  fallito: è voluto, perché un video senza entità non può essere certificato.
  Rollback: ripristinare il return vuoto e riaprire il ticket.
- Non alzare `SEMANTIC_CACHE_DIR` o disabilitare la cache in produzione come
  "fix": la cache è per-run e il costo è una chiamata Rust per scena.
- Il rebuild dei binari tocca il deploy: seguire il lock di deploy della wave
  (`14-guardrail-processo-batch.md`), non riavviare mentre ci sono job attivi.

## 8. Dipendenze

- **02/03**: pronti in codice; senza entità restano inerti.
- **05**: il payload non può essere validato finché questo ticket non produce
  almeno un'entità su un run di prova.
- **04**: riguarda il catalogo, non l'estrazione; non sblocca questo ticket.
