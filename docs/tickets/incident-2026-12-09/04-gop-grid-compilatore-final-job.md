# 04 — `LOCAL_ENCODE_FORBIDDEN: off_gop_grid`: il compilatore genera finestre che il preparatore non può copiare

**Data:** 2026-12-09
**Priorità:** P0 (uccide il job dopo tutto il voiceover)
**Area:** `refactored/internal/capabilities/scripts/finaljob/final_job_compiled_plan.go`
**Stato:** RISOLTO NEL WORKING TREE — invariante GOP nel compilatore (chunk residuo e SourceLocked) e rifiuto `SOURCE_WINDOW_OFF_GOP_GRID` nel dry-run; test verdi. Residuo: replay del job r4 sui dati reali.
**Evidenza:** `job_1796802452861979722_5259c8b7`, fallito in
`PUBLISHING_DOCUMENTS` con:

```text
segment-0065 ... at 1083333us for 6916667us:
LOCAL_ENCODE_FORBIDDEN ... (off_gop_grid)
```

---

## 1. Causa esatta

Il preparatore accetta la lane di packet-copy solo se la finestra parte su un
confine GOP di 2 secondi **esatto**:

```go
// refactored/internal/platform/media/finaljob/fragment_pipeline.go:336
func finalJobWindowOnGOPGrid(request segment.VideoSegmentRequest) bool {
    return request.SourceInUS >= 0 &&
        request.SourceInUS%2_000_000 == 0 &&
        request.FrameCount > 0
}
```

Il compilatore, nel caso di una sorgente che supera la finestra disponibile
(`exactFrames && timelineFrames > windowFrames`), genera il chunk residuo
partendo dalla **coda** della selezione:

```go
// refactored/internal/capabilities/scripts/finaljob/final_job_compiled_plan.go:646-665
if exactFrames && timelineFrames > windowFrames {
    remaining := timelineFrames
    cursorFrame := startFrame
    for remaining > 0 {
        chunkFrames := min(remaining, windowFrames)
        chunkDurationUS := kerneljob.FrameDurationUSAtFPS(chunkFrames, fpsNum, fpsDen)
        chunkInUS := sourceInUS
        if chunkFrames < windowFrames {
            chunkInUS = source.SourceInUS + source.SourceDurationUS - chunkDurationUS
        }
        ...
    }
}
```

Con `SourceInUS=0`, `SourceDurationUS=8000000` e
`chunkDurationUS=6916667`, il residuo parte da `1083333us`: non è multiplo di
2.000.000. Il preparatore lo rifiuta con `off_gop_grid`, il piano chiede un
encode locale proibito e il job muore dopo aver speso TTS e overlay.

È una contraddizione **interna al compilatore**: il piano descrive una finestra
che il proprio preparatore non può eseguire.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — Definire l'invariante una volta sola

Nel package `finaljob` delle capability, aggiungere:

```go
// finalJobSegmentGridUS is the packet-copy keyframe grid. It must stay
// identical to finalJobDelivery.KeyframeInterval (currently 2s) and is
// asserted by TestFinalJobSegmentGridMatchesDeliveryContract.
const finalJobSegmentGridUS int64 = 2_000_000

func alignFinalJobSourceIn(us int64) int64 {
    if us <= 0 {
        return 0
    }
    return (us / finalJobSegmentGridUS) * finalJobSegmentGridUS
}
```

Aggiungere il test di coerenza con
`mediafinaljob`/`finalJobDelivery.KeyframeInterval` (se l'import non crea un
ciclo, usare direttamente la costante del contratto; altrimenti il test
fallisce appena i due valori divergono).

### Passo 2 — Scegliere la sorgente del chunk residuo con una regola deterministica

Regola: **un chunk che non è la prima passata deve partire da un confine GOP;
se il confine successivo non lascia abbastanza sorgente, si ripete il prefisso
allineato della selezione.**

```go
// desiredIn is where the tail would naturally start.
desiredIn := source.SourceInUS + source.SourceDurationUS - chunkDurationUS
// 1) first keyframe at or after desiredIn
alignedIn := ((desiredIn + finalJobSegmentGridUS - 1) / finalJobSegmentGridUS) * finalJobSegmentGridUS
sourceEnd := source.SourceInUS + source.SourceDurationUS

switch {
case alignedIn >= sourceInUS && alignedIn+chunkDurationUS <= sourceEnd:
    chunkInUS = alignedIn
case sourceInUS%finalJobSegmentGridUS == 0 && sourceInUS+chunkDurationUS <= sourceEnd:
    // 2) fallback: repeat the aligned prefix of the selection
    chunkInUS = sourceInUS
default:
    return nil, nextFrame, fmt.Errorf(
        "final_job clip segment %q has no GOP-aligned window for the residual chunk "+
            "(source_in=%d source_duration=%d chunk=%d)",
        source.AssetID, source.SourceInUS, source.SourceDurationUS, chunkDurationUS)
}
```

Perché è corretto:

- `sourceInUS` della prima passata è già multiplo della griglia (altrimenti il
  piano sarebbe già fallito alla prima finestra).
- Il caso 1 mantiene la continuità narrativa quando la sorgente ha spazio.
- Il caso 2 ripete il clip dall'inizio, che è il comportamento già usato per
  le sorgenti `SourceLocked` quando la voce supera la durata del clip: è
  preferibile a un frame non copiabile.
- Il caso 3 fallisce **presto e con numeri**, non a metà render.

### Passo 3 — Applicare la stessa regola al ramo `SourceLocked`

Il ramo `source.SourceLocked` (`final_job_compiled_plan.go:558-590`) parte già
da `source.SourceInUS` per ogni ripetizione; va solo **verificato** che
`source.SourceInUS%2_000_000 == 0` prima di emettere il piano, con un errore
esplicito `STOCK_WINDOW_NOT_ON_GOP_GRID` se non lo è. Non serve cambiare la
semantica: serve impedire che un binding stock non allineato entri nel piano.

### Passo 4 — Invariante nel dry-run

`DryRunFinalJobPlan` deve rifiutare il piano che il preparatore rifiuterebbe.
Aggiungere in `internal/capabilities/scripts/finaljob/` un validatore puro:

```go
func validateFinalJobPlanGOPGrid(plan *FinalJobPlan) error {
    for _, seg := range plan.Segments {
        if seg.StockPoolSlot || seg.AssetID == "" {
            continue
        }
        if seg.SourceInUS%finalJobSegmentGridUS != 0 {
            return fmt.Errorf(
                "segment %s starts at %dus, off the %dus packet-copy grid",
                seg.SegmentID, seg.SourceInUS, finalJobSegmentGridUS)
        }
    }
    return nil
}
```

e chiamarlo sia nel dry-run sia subito prima del submit del final job. Il
dry-run esiste già (`collectFinalJobPlanDryRun`); aggiungere il caso al suo
report come **errore**, non warning.

### Passo 5 — Test di regressione sul caso reale

Aggiungere in `final_job_compiled_plan_test.go`:

```go
// r4 failure: source window 8s, timeline overrun, residual 6.916.667us.
// Every emitted segment must start on the 2s grid; the residual repeats
// the aligned prefix when the natural tail is off-grid.
func TestCompiledPlanResidualChunkStaysOnGOPGrid(t *testing.T) {
    // fps 30, sourceIn 0, sourceDuration 8_000_000, timeline 21s
    // atteso: nessun segmento con SourceInUS%2_000_000 != 0
}
```

e un test negativo: una sorgente con `SourceInUS=500000` deve produrre
`STOCK_WINDOW_NOT_ON_GOP_GRID` al dry-run, mai un piano eseguibile.

### Passo 6 — Verifica

```bash
cd refactored
go test ./internal/capabilities/scripts/finaljob \
  -run 'GOPGrid|ResidualChunk|CompiledPlan' -count=1
go test ./internal/platform/media/finaljob -run 'GOP|Segments' -count=1
```

Replay del payload `r4` che ha fallito: il dry-run deve dire `ok: true` e il
piano deve contenere solo `SourceInUS` multipli di 2.000.000 (o nessun
segmento di coda quando non c'è sorgente sufficiente).

---

## 3. Criteri di accettazione

- [ ] Nessun segmento emesso dal compilatore ha `SourceInUS % 2_000_000 != 0`.
- [ ] Il caso `SourceInUS=0, SourceDurationUS=8s, chunk=6.916.667us` produce
      una finestra copiabile (prefisso allineato o confine successivo).
- [ ] `DryRunFinalJobPlan` rifiuta i piani off-grid con un codice dedicato.
- [ ] Replay del job che ha fallito: `PUBLISHING_DOCUMENTS` non produce più
      `off_gop_grid`.
- [ ] Il test di coerenza tra costante locale e contratto delivery è verde.

## 4. Rischi

- **Contenuto ripetuto:** il fallback ripete il prefisso del clip. È lo stesso
  comportamento già accettato per le sorgenti stock bloccate; l'alternativa
  (frame non copiabile) è un fallimento certo.
- **Sorgenti fuori griglia:** un binding stock con `SourceInUS` non allineato
  ora viene rifiutato al dry-run invece che a metà render. È un cambiamento
  voluto: il preflight deve dire la verità.
