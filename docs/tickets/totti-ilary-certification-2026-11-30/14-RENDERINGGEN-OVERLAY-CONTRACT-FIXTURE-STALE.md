# RenderingGen contract fixture `short_phrase_text` non sincronizzato

**Data:** 2026-12-01  
**Priorità:** P2 — test suite del renderer  
**Stato:** CHIUSO — fixture riallineato alla fonte canonica

## Problema

La suite `go test ./internal/overlay` si fermava in `TestContractCorpusMatchesWorkspaceSources`: il fixture vendor `contracts/overlay-v2/fixtures/pipelinegen/short_phrase_text.plan.json` differiva da quello canonico di PipelineGen.

## Evidenza e causa

Il test indicava esplicitamente la copia canonica in `refactored/internal/capabilities/scripts/testdata/overlay_plan/map_plan/short_phrase_text.plan.json`. Le differenze erano il motion catalog digest, il render key e il fingerprint: fixture non aggiornato dopo una modifica del piano di origine.

## Correzione

Il fixture vendor è stato copiato dalla fonte canonica indicata dal test. Nessuna regola di validazione o asserzione è stata indebolita.

## Verifica

Rieseguire `go test ./internal/overlay -count=1`; il controllo di sincronizzazione del corpus deve passare insieme alla suite.
