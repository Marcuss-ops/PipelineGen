# 02 — Streaming: l'ordinal della scena non è l'ordine di completamento

**Priorità:** P0
**Stato:** corretto e testato.

## Sintomo

```text
stock binding scene-2-famiglia: index 1 does not match the scene position 0
```

Il binding era corretto nel payload: la scena 2 è la seconda scena body. Il
Producer le assegnava posizione 0.

## Causa

`generateSceneTextStreamingWithTrace` emetteva le scene da worker concorrenti:

```go
var bodyOrdinal atomic.Int64
...
applyDurableStockBindingToScene(req, &scene, int(bodyOrdinal.Add(1))-1)
```

L'atomic elimina la data race sul contatore, non garantisce l'ordine
editoriale. Con completamento 2 → 3 → 1:

| Scena | Posizione richiesta | Ordinal assegnato |
| --- | --- | --- |
| 2 | 1 | 0 |
| 3 | 2 | 1 |
| 1 | 0 | 2 |

Il risultato è un binding sulla scena sbagliata oppure l'errore qui sopra.

## Correzione

File:

- `internal/capabilities/scripts/runner_scene_materialization.go`
- `internal/capabilities/scripts/workunits/scene_bindings.go`

L'ordinal viene ora derivato dai segmenti immutabili della richiesta:

```go
func StreamingBodyOrdinal(req contract.GenerateRequest, scene contract.Scene) (int, bool) {
    // 1. trova il segmento per ID (preferito) o per Index
    // 2. se il segmento è no_voiceover, la scena è fixed media: nessun ordinal
    // 3. ordinal = numero di segmenti precedenti non no_voiceover
}
```

Proprietà:

- **indipendente dall'ordine di completamento**;
- **coerente con `stockBodyIndexes`**, che conta le scene non-fixed dopo il
  join: una cutaway `no_voiceover` non occupa una posizione body;
- **fail-closed**: se la richiesta non prova la posizione della scena, il run
  fallisce con

  ```text
  stock binding scene "…": the request segments do not determine its body position
  ```

  invece di assegnare lo stock di un'altra scena;
- nessun mutex: le scene continuano a generarsi in parallelo.

La condizione “il run ha binding stock” è ora una sola definizione,
`StockBindingProjectionActive`, usata da batch, streaming e validazione.

## Test

```bash
cd refactored
go test ./internal/capabilities/scripts/workunits/ -count=1
go test ./internal/capabilities/scripts/ -run TestSceneTextStreaming -count=1
```

Nuovi test:

- `TestStreamingBodyOrdinalIsIndependentOfEmissionOrder`: segmenti
  `s0, cut, s2, s3`; ordinal attesi `s0=0`, `s2=1`, `s3=2`; la cutaway e una
  scena sconosciuta non ricevono posizione.
- `TestApplyDurableStockBindingToSceneFollowsSegmentsNotArrival`: le scene
  arrivano `s3, s2, s0` e ognuna riceve il proprio `asset-*`.

## Verifica in produzione

1. Distribuire il Producer con questo commit.
2. Un job con almeno tre scene body e binding stock per identità
   (`segment_id`), non solo per indice.
3. Cercare nel log `stock binding` e verificare che non compaia
   `does not match the scene position`.
4. Verificare nel risultato finale che ogni scena abbia lo stock previsto:
   `stock.asset_id` uguale al binding della scena, non a quello della scena
   completata prima.

## Criterio di chiusura

- [ ] Il test out-of-order è verde.
- [ ] Un job reale con generazione concorrente non produce mismatch di indice.
- [ ] La validazione finale `ValidateStockBindingsApplied` è verde.
- [ ] Il fix è nel binario distribuito.
