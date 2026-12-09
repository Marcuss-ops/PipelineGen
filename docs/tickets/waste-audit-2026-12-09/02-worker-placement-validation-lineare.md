# 02 — Worker: validazione placement da O(n²) a O(n)

**Priorità:** P1 (costo CPU deterministico, non il collo di bottiglia principale)
**Stato:** **FATTO nel working tree del worker — NON committato** (2026-12-09)
**Repository:** `VeloxEditiingg`
**File:** `RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go`
**Test:** `.../video_assemble_copy_test.go`

## 1. Sintomo

`validateCopyOnlyPlan` verificava che la placement registrata nel manifest di
un frammento fosse una delle posizioni che lo referenziano. La verifica era un
doppio ciclo:

```go
for _, segment := range plan.VideoTracks[0].Segments {
    ...
    matched := false
    for _, use := range plan.VideoTracks[0].Segments {
        if use.AssetID == segment.AssetID && use.TimelineStartFrame == asset.TimelineStartFrame {
            matched = true
            break
        }
    }
    ...
}
```

Nel caso peggiore (frammento riusato in molte posizioni) è O(n²). Non è il
costo dominante rispetto all'encoding, ma è un predicato deterministico che
gira su ogni piano copy-only, compresi i long-form da centinaia di segmenti.

## 2. Correzione applicata

Il set delle placement referenziate viene costruito **una volta**:

```go
type placement struct {
    assetID    string
    startFrame int64
}
used := make(map[placement]struct{}, len(plan.VideoTracks[0].Segments))
for _, segment := range plan.VideoTracks[0].Segments {
    used[placement{assetID: segment.AssetID, startFrame: segment.TimelineStartFrame}] = struct{}{}
}
for _, segment := range plan.VideoTracks[0].Segments {
    asset := assets[segment.AssetID]
    if asset.Kind != "prepared_video_fragment" {
        continue
    }
    if asset.TimelineStartFrame == segment.TimelineStartFrame {
        continue
    }
    if _, ok := used[placement{assetID: segment.AssetID, startFrame: asset.TimelineStartFrame}]; !ok {
        return fmt.Errorf("%w: asset %q manifest placement is not used by the plan", ErrCopyOnlyCertification, segment.AssetID)
    }
}
```

La semantica è identica: il manifest deve puntare a una posizione realmente
usata; le altre posizioni possono condividere lo stesso asset.

## 3. Test

`TestValidateCopyOnlyPlan_AllowsSamePreparedAssetAtMultiplePlacements` ora
costruisce **10 placement** dello stesso frammento (frame 0, 24, …, 216),
imposta il manifest sull'ultima e richiede l'accettazione. Poi sposta il
manifest a `placements*24` (non referenziata) e richiede
`ErrCopyOnlyCertification`.

Questo è anche il test che il ticket 03 userà come prova lato worker: il
contratto copy-only accetta la condivisione di un asset content-addressed.

## 4. Misura

Benchmark già presente nel repository, 194 segmenti, stesso asset:

```bash
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go
go test ./internal/taskrunner/executors/ \
  -run '^$' -bench 'BenchmarkValidateCopyOnlyPlan_ReusedPreparedAsset194Segments' \
  -benchmem -count=3
```

| Versione | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| prima (doppio ciclo) | ~250.000 | 480 | 2 |
| dopo (set) | ~57.700 | 9.992 | 5 |

Guadagno misurato: **~4,3×** a 194 segmenti. Il costo è ~9,5 KB di mappa per
piano; il guadagno cresce quadraticamente con n, quindi il trade-off è
favorevole già a questa dimensione.

## 5. Comandi eseguiti

```bash
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go
go test ./internal/taskrunner/executors/ -run 'TestValidateCopyOnlyPlan' -count=1 -v
```

Esito: `PASS` (entrambi i test `TestValidateCopyOnlyPlan_*`).

### 5.1 Verifica indipendente del 2026-12-09

Rieseguito in questa passata dal workspace, non dal documento:

```bash
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go
grep -n 'placement{' internal/taskrunner/executors/video_assemble_copy.go
go test ./internal/taskrunner/executors/ -run 'TestValidateCopyOnlyPlan' -count=1
```

Output reale:

```text
389:  used[placement{assetID: segment.AssetID, startFrame: segment.TimelineStartFrame}] = struct{}{}
399:  if _, ok := used[placement{assetID: segment.AssetID, startFrame: asset.TimelineStartFrame}]; !ok {
ok  velox-worker-agent/internal/taskrunner/executors  0.038s
```

Il test a 10 placement è presente (`video_assemble_copy_test.go:235`), il
benchmark a 194 segmenti è presente (`:124`). Il ticket è confermato **FATTO**
nella repository del worker.

**Ma non è committato.** `git status` nel repo `VeloxEditiingg` (HEAD
`d24448bd`) mostra:

```text
 M RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go
 M RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy_test.go
```

Vale lo stesso rischio del ticket 01: un `git checkout` o uno `stash` cancella
la correzione, e una CI che parte da un checkout pulito non la vede. La
procedura di commit è nel ticket [15](15-lavoro-non-committato.md) §9.

## 6. Cosa resta

- Il test prova il contratto del worker, non l'accettazione del Master. Per
  chiudere il ticket 03 serve una run end-to-end con lo stesso asset in più
  posizioni.
- Se in futuro la validazione dovesse controllare altre proprietà per
  placement (es. durata), estendere la chiave del set, non reintrodurre il
  doppio ciclo.
