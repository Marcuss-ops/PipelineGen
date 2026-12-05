# Enrichment editoriale → semantic search sono seriali per dato

**Status:** CLOSED (2026-12-05, verifica rieseguita)
**Priority:** P3
**Area:** Script generation / fasi post-generazione
**Observed:** 2026-12-04/05

## Evidenza

Costo delle due fasi nei job recenti (`operation_elapsed_seconds`):

| Job | scene | enrichment | semantic search | insieme |
|---|---:|---:|---:|---:|
| `5e7290f1` Saviano | 50 | 14 s | 59 s | 73 s |
| `8706a69b` figlio Riina v8 | 50 | 35 s | 7 s | 42 s |
| `cf48e287` v10 | 50 | 96 s | 62 s | 158 s |
| `aea3a68d` v9 | 50 | 106 s | 83 s | 189 s |
| `50d9bded` Albano story | 5 | **126 s** | 34 s | 160 s |

Le due fasi sono sempre consecutive: `editorial_enrichment` chiude, poi parte
`semantic_search_batch`. Su un video da 5 scene l'enrichment da solo costa più
della generazione (126 s contro 59 s).

## Perché non si possono parallelizzare (verificato)

La ricerca consuma l'output dell'enrichment:

- `applySceneEditorialEnrichment` (`runner_phase_script.go:568`) scrive
  `result.SemanticProductionPlan`, `SemanticSearchFeedback`, `Summary`,
  `BulletPoints`, `HeavySentences`, `ChapterManifest`, `SceneHighlights`,
  `Editorial`, `SemanticConsolidation`, `SearchFeedback`.
- `semanticplan.ExecuteBatch` (`semanticplan/execution.go:33`) esce subito se
  `result.SemanticProductionPlan == nil` e interroga
  `result.SemanticProductionPlan.SearchableUnits()`.

Senza il piano non ci sono unità da cercare: le due fasi sono un **pipeline di
dati**, non due task indipendenti. Eseguirle insieme non è un'ottimizzazione
possibile senza prima separare il piano semantico dall'arricchimento editoriale,
che è un cambio di contratto.

## Perché non si possono eliminare in blocco

L'enrichment produce gli `SceneHighlights` che il pianificatore overlay consuma
(`overlay_plan.go:90`), e il batch di ricerca è l'unico owner della scoperta
visiva quando il media plan non è disabilitato. Renderle obbligatorie è
deliberato: il fallimento è già non-fatale (`r.log.Warn(... continuing without
extractive summary)`), quindi un servizio Rust assente non costa il video.

## Cosa resta percorribile (misurabile, non implementato qui)

1. **Opt-out esplicito per run.** Un flag nel payload (o `media_plan.mode:
   disabled` per i run senza superficie visiva) eviterebbe entrambe le fasi:
   risparmio 42–189 s/run. Va deciso editorialmente: senza enrichment non ci
   sono highlights, quindi il video cambia.
2. **Solo l'opt-out della ricerca** è già disponibile e non è stato usato in
   questi payload: `semanticSearchBatchDisabled` esce quando `media_plan.mode ==
   disabled`, e il log dice esplicitamente
   `semantic search batch skipped: visual media plan is disabled`.
3. **Costo fisso dell'enrichment.** 126 s su 5 scene indica un batch Rust legato
   al testo, non al numero di scene: il tempo non scende accorciando lo script.
   Prima di ottimizzarlo serve il timing interno del servizio Rust
   (`observePhraseImpactTimings` esiste già ma non è stato raccolto qui).

## Implementazione (2026-12-05) — punto 1 del ticket

La scelta editoriale ora è del payload, con un campo dedicato item-level:

```json
{ "disable_editorial_enrichment": true }
```

- Envelope: `scriptpkg.GenerationEnvelopeV2` item
  (`internal/kernel/script/generation_envelope.go`).
- Richiesta durevole: `GenerateRequest.DisableEditorialEnrichment`
  (`internal/capabilities/scripts/contract/model.go`), copiato in
  `builder.go`.
- Gate: `shouldComputeEditorialEnrichment`
  (`runner_scene_text_generation.go`) esce sul flag prima di ogni altra
  condizione, quindi vale anche per i run non verbatim (prima l'opt-out
  esisteva solo come `disable_editorial_overlays` sui verbatim).
- Il percorso di skip è quello già certificato: `computePhraseImpactEnrichment`
  sigilla la sezione `editorial` vuota ma **certificata** che lo schema del
  piano richiede, quindi il job resta valido.
- Log osservabile in `applySceneEditorialEnrichment`: dichiara che vengono
  saltati anche il semantic search batch e le card editoriali automatiche.

Nessun cambio al flag di proiezione: `disable_editorial_overlays` resta
indipendente (si possono disabilitare le card tenendo il batch, o viceversa).
Documentato in `docs/operations/script-generate-payload-schema.md`.

## Verifica

- `TestBuildGenerateRequestCarriesDisableEditorialEnrichment`: il flag viaggia
  envelope → request e l'omissione lo lascia `false`.
- `TestShouldComputeEditorialEnrichmentHonorsThePayloadComputeOptOut`: vale per
  non-verbatim e verbatim, e non tocca il caso senza flag.
- `TestComputePhraseImpactEnrichmentSkipsTheBatchWhenThePayloadDisablesIt`: con
  il flag l'analyzer Rust è chiamato **0 volte** (controllo senza flag: 1),
  niente highlights, `productionPlan` nil, sezione `editorial` certificata.
  Con il gate disattivato il test fallisce con
  `Rust batch calls = 1, want 0`: è esattamente il costo che si elimina.
- `go test ./internal/capabilities/scripts/ ./internal/kernel/script/`: ok.
- `payloadlint -mode=compilation` su una copia del payload Saviano con e senza
  il campo: `ok` in entrambi i casi, stessi 2 warning preesistenti
  (`CONCURRENCY_PIN_BELOW_DEFAULT`, `TARGET_WORDS_WIDE`). Il decoder stretto
  accetta la chiave item-level senza allentare nessun controllo.

## Criterio di chiusura

Raggiunto: il guadagno di 42–189 s/run è disponibile come scelta esplicita del
payload, senza cambiare il comportamento dei payload che non lo impostano. Il
guadagno in parete su un run reale non è misurato (nessun rerun live in questa
sede): il test prova che la chiamata Rust non parte.

## Esito della chiusura (2026-12-05)

**Test rieseguiti (tutti verdi, `-count=1`).**

```text
--- PASS: TestBuildGenerateRequestCarriesDisableEditorialEnrichment
--- PASS: TestShouldComputeEditorialEnrichmentHonorsThePayloadComputeOptOut
          (4 subtest: non-verbatim default / non-verbatim opt-out / verbatim opt-out / short verbatim)
--- PASS: TestComputePhraseImpactEnrichmentSkipsTheBatchWhenThePayloadDisablesIt
ok  github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts
```

**Decoder stretto, con controllo negativo** — questa è la parte che il ticket
asseriva senza una prova indipendente, quindi è stata rifatta su un payload
reale (`ops/jobs/albano_romina_power_20261204/story-5scene.generate.json`):

```text
$ payloadlint -dir <base>  -mode=compilation   → exit 1 (10 righe)
$ payloadlint -dir <flag>  -mode=compilation   → exit 1 (10 righe)
   con items[0].disable_editorial_enrichment = true
diff dei due output → identico
```

L'exit 1 in entrambi i casi è un finding **preesistente del payload**
(`COMPILATION_NO_GRID` + 5 `SEGMENT_TARGET_TOO_LARGE`), non il campo nuovo:
l'output è identico byte per byte. Controllo negativo per dimostrare che il
decoder è davvero stretto (altrimenti "nessun errore nuovo" non proverebbe
nulla): lo stesso payload con `disable_editorial_enrichment_typo` produce

```text
json: unknown field "disable_editorial_enrichment_typo"
```

Quindi la chiave corretta è accettata **senza allentare** il contratto.
