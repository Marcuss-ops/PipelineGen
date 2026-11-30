# BR-RES-05: chain conformance fixture and producer are out of sync

**Stato:** CLOSED
**Priorità:** P1
**Rilevato:** 2026-11-30

## Evidenza

`TestChainSegmentsConformanceFixtureMatchesProducer` fallisce perché il
fixture aggiornato si aspetta `entity_style_id: "random"`, mentre il binario
`refactored/bin/semantic-engine`, costruito dal commit pulito
`BrainRust@b9ac201`, emette ancora `premium_below_random_v1`.

Nella working tree ci sono modifiche non committate BR-RES-05 in
`BrainRust/overlay-compiler/src/editorial_plan_v2/planner/media.rs`, nella
copia del contratto in `refactored/testdata/contracts/chain-segments-v1.json`
e nel test di conformance. La copia corrispondente in
`RenderingGen/contracts/chain-segments-v1.json` deve restare sincronizzata.
Test e fixture locali quindi descrivono un producer diverso dal binario
attualmente installato.

## Risultato richiesto

- Decidere se BR-RES-05 fa parte del rilascio corrente o è WIP separato.
- Se incluso: committare la patch BrainRust, sincronizzare entrambe le copie del
  contratto, ricostruire `semantic-engine` e verificare SHA sorgente e binario.
- Se separato: isolare le modifiche compiler/fixture/test senza sovrascrivere il
  lavoro locale.
- Ottenere PASS da
  `go test ./internal/capabilities/scripts -run TestChainSegmentsConformanceFixtureMatchesProducer -count=1`
  con fixture, producer e binario della stessa revisione.

## Impatto

La conformance suite non può attestare il contratto chain finché il test gira
contro un binario costruito da una revisione diversa dal producer atteso.

## Correzione e verifica

Il commit BrainRust `814e861` preserva gli entity style esplicitamente pinnati
e aggiorna la fixture producer. Le copie del contratto sono allineate nei tre
repository (`PipelineGen@43ec45437`, `RenderingGen@ae9f39b`). Rebuild pulito da
`BrainRust@814e861` con semantic-engine SHA-256
`5521e2a939b7207e60e1850c21eed774beb89cb6607bd83d683bcb38d6ae26a3`; il test
`TestChainSegmentsConformanceFixtureMatchesProducer` passa contro quel binario.
