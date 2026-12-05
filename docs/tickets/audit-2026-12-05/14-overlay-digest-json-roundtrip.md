# [P2] Digest overlay: round-trip JSON generico per item, misurato sul payload build

**Priorità:** P2
**Stato:** CLOSED (2026-12-05)
**Area:** 4 — hot path e allocazioni / 4 — movimento dati
**Owner suggerito:** `internal/capabilities/overlays/model` + `internal/capabilities/scripts/finaljob`
**Rischio regressione:** Basso (l'identità del digest deve restare identica byte per byte)

## Evidenze

Misura (benchmark esistente del repo, non una stima):

```text
$ go test ./internal/capabilities/scripts/ -run '^$' -bench BenchmarkFinalJobDemolition -benchtime=3x -benchmem
BenchmarkFinalJobDemolition/PayloadBuild-24   3   11956950 ns/op   387405 B/op   4646 allocs/op

$ go test ./internal/capabilities/scripts/ -run '^$' -bench 'BenchmarkFinalJobDemolition/PayloadBuild' \
    -benchtime=20x -memprofile /tmp/mem.out
$ go tool pprof -top -sample_index=alloc_objects /tmp/mem.out
     65536 22.22% encoding/json.(*decodeState).convertNumber
     65536 22.22% encoding/json.(*decodeState).object
    179905 60.99% encoding/json.(*decodeState).unmarshal   (cum)
     67759 22.97% finaljob.RuntimeAssetV1.MarshalJSON
```

Sorgente del round-trip:

- `internal/capabilities/overlays/model/overlay_fingerprint.go:45-58` — `canonicalParamsMap`:

  ```go
  raw, err := json.Marshal(params)
  …
  var canonical map[string]any
  if err := json.Unmarshal(raw, &canonical); err != nil { return params }
  return canonical
  ```

- `:66` — `params, _ := json.Marshal(canonicalParamsMap(item.Params))`: il valore canonico viene **marshalato una seconda volta** subito dopo.
- `:100-125` — la struct di input del render key viene poi marshalata una terza volta (`b, _ := json.Marshal(input)` a `:125`).
- `internal/capabilities/scripts/finaljob/overlay_plan_binding.go:109-180` — `OverlayPlanRenderDigest` chiama `capmodel.ComputeRenderKey(*plan, item)` **per ogni item** del piano.
- `internal/capabilities/scripts/finaljob/overlay_plan_binding.go:227-243` — `canonicalJSON` fa lo stesso `Marshal → Unmarshal(any) → Marshal` (usato per `background.Style`).
- `internal/capabilities/scripts/finaljob/final_job_preflight_gate.go:15` e `:43` — il digest completo viene ricalcolato due volte nello stesso passaggio quando il marker non è ancora presente.

## Perché è un problema architetturale

Il round-trip `Marshal → Unmarshal(any) → Marshal` esiste per una ragione **corretta**: rendere l'identità indipendente dall'ordine dei campi e dal trasporto (typed struct vs generic map). Il problema non è il principio, è che viene pagato con un decode generico di `map[string]any` per **ogni item** ogni volta che si calcola il digest, e il digest viene calcolato più volte (preflight, binding, validazione, manifest).

Misurato: il 61% delle allocazioni del payload build è dentro `encoding/json` decode, e `convertNumber` da solo è il 22%. Con 50 scene e ~4 item per scena (produzione), il costo scala linearmente con gli item.

Non è la causa dei 58–629 s di `payload_ms` osservati nei receipt (quelli sono dominati dall'encode delle finestre overlay, non da 12 ms di build), quindi questo ticket **non** va presentato come una riduzione del tempo di render. È churn di heap e CPU sul path di handoff, con un obiettivo misurabile separato: allocazioni per build.

## Fatto duplicato / owner

- Esistono due implementazioni della stessa canonicalizzazione: `canonicalParamsMap` (overlays/model) e `canonicalJSON` (scripts/finaljob). Fanno la stessa cosa su tipi diversi.
- Il digest viene ricalcolato in più punti invece di essere calcolato una volta e passato.
- **Owner canonico raccomandato:** `internal/capabilities/overlays/model` per la canonicalizzazione; un solo calcolo del digest per piano, memorizzato nel risultato.

## Intervento consigliato

1. Sostituire il round-trip generico con una canonicalizzazione deterministicamente ordinata dei soli tipi noti (chiavi di `Params` ordinate), evitando `map[string]any` nel percorso per item.
2. Calcolare `OverlayPlanRenderDigest` una volta per piano e riusarlo in `FinalJobImagePreflightOnce` (oggi `FinalJobPreflightCoversPlan` + assegnazione marker lo calcolano due volte).
3. Unificare `canonicalJSON` e `canonicalParamsMap` in un'unica funzione del package owner.
4. Misurare prima/dopo con lo stesso comando e riportare `allocs/op` e `B/op`, non il tempo di render.

## Cosa eliminare dopo la migrazione

- `canonicalParamsMap` con il decode generico, se sostituita.
- Il secondo calcolo del digest in `final_job_preflight_gate.go:43`.

## Verifica

```text
go test ./internal/capabilities/scripts/ -run '^$' -bench 'BenchmarkFinalJobDemolition/PayloadBuild' -benchtime=20x -benchmem
go test ./internal/capabilities/scripts/finaljob/ ./internal/capabilities/overlays/model/ -run 'Digest|Binding|RenderKey' -count=1
```
Il test di identità deve restare verde: `TestOverlayPlanRenderDigest*` e i round-trip typed/generic devono produrre lo stesso digest.

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.**

1. **Un solo proprietario della canonicalizzazione**: `capmodel.CanonicalJSONBytes(value)` in `internal/capabilities/overlays/model/overlay_fingerprint.go`; `canonicalJSON` in `scripts/finaljob` ora delega e non tiene più una seconda copia.
2. **Fast path generic**: un valore già nella forma che un decode produce (`map[string]any`/`[]any`/string/bool/float64/int/int64/null) è canonico in un solo encode — `encoding/json` ordina le chiavi — quindi il round-trip viene saltato. È la forma del checkpoint decodificato, cioè l'handoff di produzione. `float32` è deliberatamente escluso (il widening cambia il valore stampato).
3. **Digest calcolato una volta**: `FinalJobImagePreflightOnce` calcola `OverlayPlanRenderDigest` una volta e lo usa sia per il check del marker sia per scriverlo (prima lo ricalcolava dopo la verifica).
4. `ComputeRenderKey` non fa più `Marshal(canonicalParamsMap(...))`: usa direttamente i byte canonici.

Identità invariata, pinnata da test: `TestCanonicalJSONBytesPreservesRoundTripIdentity` (i byte canonici sono esattamente quelli del round-trip `Marshal → Unmarshal(any) → Marshal`) e `TestComputeRenderKeyIgnoresInMemoryRepresentation` (typed e decodificato producono la stessa chiave).

**Misure** (`-benchmem`, 4 item per piano; la macchina è condivisa, quindi il tempo è rumoroso e **non** viene riportato come speedup):

| Benchmark | Prima | Dopo |
|---|---|---|
| `BenchmarkComputeRenderKeyDecoded` (forma production) | 452 allocs/op, 23 178 B/op | **140 allocs/op, 10 583 B/op** |
| `BenchmarkComputeRenderKey` (params typed) | 396 allocs/op, 21 394 B/op | 376 allocs/op, 21 146 B/op |
| `BenchmarkFinalJobDemolition/PayloadBuild` | 4 646 allocs/op, 387 405 B/op | **4 643 allocs/op, 381 748 B/op** |

**Verifica eseguita.**

```text
go test ./internal/capabilities/scripts/ -run '^$' -bench 'BenchmarkFinalJobDemolition/PayloadBuild' -benchtime=20x -benchmem
go test ./internal/capabilities/scripts/finaljob/ ./internal/capabilities/overlays/model/ -run 'Digest|Binding|RenderKey' -count=1   → ok
```
`TestOverlayPlanRenderDigest*` resta verde: il digest byte per byte non cambia. Come avverte il ticket, questo **non** è una riduzione del tempo di render.
