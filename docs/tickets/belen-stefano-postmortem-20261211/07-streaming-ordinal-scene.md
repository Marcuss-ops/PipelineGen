# 07 — `bodyOrdinal` fuori ordine con lo streaming delle scene

**Data:** 2026-12-11
**Priorità:** P1 (ha forzato `concurrency=1` per tutta la sessione)
**Area:** `internal/capabilities/scripts/workunits/scene_bindings.go`,
`runner_scene_materialization.go`
**Stato:** fix `e3eed6f3c` committato e testato; Producer live ancora
`73329a0e0`, quindi il fix non è in esecuzione.

## Aggiornamento 2026-12-11 — prova unitaria

```text
=== RUN   TestStreamingBodyOrdinalIsIndependentOfEmissionOrder
--- PASS: TestStreamingBodyOrdinalIsIndependentOfEmissionOrder (0.00s)
ok  github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/workunits
```

Il test dimostra che `bodyOrdinal` non dipende dall'ordine di emissione. Resta
da verificare sul Master distribuito con `concurrency=3` (vedi
`consolidation-20261211/07`).

## 1. Sintomo

Quattro job sono falliti subito al 5% con:

```text
stock binding scene "scene-2-famiglia": index 1 does not match the scene
position 0
```

I quattro job (DB del Producer):

| Job | Run |
|---|---|
| `job_1796907795037381155_b2bc77c6` | `run_64b2a6cf-d346-4f41-9f82-bb0875f0ac98` |
| `job_1796907815135588743_1010f1df` | `run_62cd7acc-5414-459f-a858-e3530e3ac7c2` |
| `job_1796907816450680292_c844fb92` | `run_35d0aeb8-ab01-4904-a86c-600e9d063fdb` |
| `job_1796921361266990133_ae5d044f` | `run_87875aec-53a4-4c1e-a61b-c32ad142d26d` |

Tutti a `GENERATING_SCENE_TEXT` con `index 1 does not match the scene
position 0`. Per evitare il problema l'operatore ha pinnato
`script_params.concurrency=1`, triplicando i tempi di scrittura del testo.

## 2. Evidenza verificata

- `e3eed6f3c` modifica `scene_bindings.go` e
  `scene_bindings_streaming_test.go`:
  `TestSceneTextStreaming_OutOfOrderScenesKeepTheirStockBindings`.
- Il commit è in `main` ma non nel binario live (`/health` `73329a0e0`).
- DB: 3 job `FAILED` con `index N does not match the scene position 0`.

## 3. Causa

Le scene in streaming venivano materializzate in ordine di arrivo, mentre
l'indice del binding stock era calcolato sulla posizione nel payload. Con
`concurrency=3`, una scena successiva poteva essere processata prima della
prima e ricevere `index 0` invece della propria posizione. Il binding
falliva il controllo di coerenza e uccideva il job.

## 4. Procedura completa

### Passo 1 — Verificare il fix nel codice

```bash
cd refactored
git show e3eed6f3c -- internal/capabilities/scripts/workunits/scene_bindings.go
go test ./internal/capabilities/scripts/workunits/ -run Streaming -count=1
go test ./internal/capabilities/scripts/ -run TestSceneTextStreaming -count=1
```

Il test deve coprire:

- scene arrivate fuori ordine (`scene-3`, `scene-1`, `scene-2`);
- ogni scena mantiene il proprio `bodyOrdinal` e il proprio stock binding;
- lo stesso payload con `concurrency=1` produce lo stesso ordine.

### Passo 2 — Deploy del Producer

```bash
cd refactored
go build ./cmd/... ./internal/... ./pkg/...
curl -fsS localhost:8000/ready | jq '{git_sha,git_dirty,running_jobs}'
# atteso: git_sha c9a57c133 o successivo
```

### Passo 3 — Prova live con concorrenza

Eseguire **5 run** della stessa forma con:

```json
{"script_params":{"concurrency":3}}
```

e un pool stock su tutte le sezioni. Ogni run deve:

- arrivare oltre `GENERATING_SCENE_TEXT` senza `index mismatch`;
- produrre lo stesso mapping scena→clip di una run `concurrency=1`;
- non duplicare né perdere scene.

Confronto:

```bash
# esportare scene e stock_binding da job_results e diffare
jq '.result.scenes[] | {id, body_ordinal, stock_binding}' run-c1.json > c1.jsonl
jq '.result.scenes[] | {id, body_ordinal, stock_binding}' run-c3.json > c3.jsonl
diff <(sort c1.jsonl) <(sort c3.jsonl)
```

### Passo 4 — Guardia nel preflight

Aggiungere un warning quando `script_params.concurrency > 1` e il payload usa
stock binding posizionali senza `scene_id` esplicito. Non bloccare, ma
segnalare che il fix richiede il binario ≥ `e3eed6f3c`.

## 5. Verifica

```bash
cd refactored
go test ./internal/capabilities/scripts/workunits/ -count=1
go test -race ./internal/capabilities/scripts/ -run Streaming -count=1
```

Live: 5 run con `concurrency=3`, 0 `index does not match`, mapping identico
alla run seriale.

## 6. Criteri di accettazione

- [ ] Il Producer live contiene `e3eed6f3c`.
- [ ] 5 run con `concurrency=3` non falliscono sul binding.
- [ ] Il mapping scena→clip è identico alla run seriale.
- [ ] Il test `-race` è verde.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Se il fix non è nel binario, `concurrency=1` resta il workaround operativo;
  non alzare la concorrenza prima del deploy.
- Il fix non deve cambiare l'ordine dei segmenti nel payload finale: solo la
  posizione logica della scena.
