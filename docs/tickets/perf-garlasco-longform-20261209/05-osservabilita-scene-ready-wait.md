# 05 — `scene_ready_wait` è una sola etichetta per tre attese diverse

**Data:** 2026-12-09
**Priorità:** P2 — non produce throughput, ma evita di ottimizzare la cosa sbagliata
**Area:** `refactored/internal/capabilities/scripts/scene_ready_coordinator.go:447-490`,
`refactored/internal/capabilities/scripts/runner_phase_script.go:138`
**Spreco:** Attese non attribuite (diagnosi)
**Stato:** CHIUSO — implementato, testato e verificato live (tre barrier distinte)

## Sintomo

L'heartbeat della fase script dice:

```text
stage=GENERATING_SCENE_TEXT operation=scene_ready_wait stage_elapsed=1140 operation_elapsed=700
```

Da questa riga non si può sapere se il run sta aspettando:

1. il fan-out TTS (`c.wg.Wait()`),
2. l'analisi NLP (`c.nlpWg.Wait()`),
3. i render locali (`c.renderWg.Wait()`).

Il 2026-12-09 l'etichetta ha fatto concludere “TTS lento” mentre il TTS aveva
finito da 16 minuti e l'attesa era sui render. Il costo non è il tempo del job,
è il tempo speso a ottimizzare la fase sbagliata.

## Evidenza

| Fatto | Dove |
|---|---|
| Un solo `setOp("scene_ready_wait")` prima della chiamata | `runner_phase_script.go:138` |
| La `wait` esegue **tre** barrier in sequenza | `scene_ready_coordinator.go:447-475` |
| I render hanno già un contatore pubblico (job stage `RENDER`) | `runner_localized_render.go:99-135` (`recordLocalizedRenderReady` → `writeJobStageProgress`) |
| L'heartbeat sa già leggere `completed/total` dal dettaglio del job stage | `runner_stage_heartbeat.go:60-87` (`parseProgressDetail`) |

## Causa radice

Il coordinatore non conosce l'heartbeat: `wait` è un metodo del coordinatore, e
`hb` vive nel chiamante. L'unico punto di contatto è `setOp`, chiamato una volta
prima di entrare nella `wait`. Le tre attese condividono quindi un nome, e la
diagnosi deve essere ricostruita a mano dai log di altri processi.

## Soluzione passo per passo

### Passo 1 — il coordinatore espone la fase corrente

In `scene_ready_coordinator.go`, aggiungere un campo e un setter:

```go
type sceneReadyCoordinator struct {
    // ...esistenti...
    waitObserver func(operation string, completed, total int)
}

// observeWait notifica la barrier corrente senza accoppiare il coordinatore
// allo stageHeartbeat del runner (nil-safe: i test possono ometterlo).
func (c *sceneReadyCoordinator) observeWait(operation string, completed, total int) {
    if c == nil || c.waitObserver == nil {
        return
    }
    c.waitObserver(operation, completed, total)
}
```

### Passo 2 — tre nomi distinti nella `wait`

```diff
 func (c *sceneReadyCoordinator) wait(ctx context.Context, scenes []contract.Scene) (...) {
+    c.observeWait("scene_ready_wait_tts", 0, len(scenes))
     done := make(chan struct{})
     go func() { c.wg.Wait(); close(done) }()
     ...
+    c.observeWait("scene_ready_wait_nlp", 0, len(scenes))
     nlpDone := make(chan struct{})
     go func() { c.nlpWg.Wait(); close(nlpDone) }()
     ...
+    c.observeWait("scene_ready_wait_localized_renders", c.renderCompleted(), c.rendersDispatched)
     renderDone := make(chan struct{})
     go func() { c.renderWg.Wait(); close(renderDone) }()
```

`renderCompleted()` e `rendersDispatched` sono due contatori che il coordinatore
può già derivare: `rendersDispatched` incrementato in
`dispatchSceneLocalizedRender` e in `launchFixedMediaRenders`, `renderCompleted`
= `len(rendered)+len(failures)` sotto `c.mu`. In alternativa, se si vuole un
solo owner, leggere il dettaglio del job stage `RENDER` che
`recordLocalizedRenderReady` aggiorna già.

### Passo 3 — il runner collega l'osservatore all'heartbeat

In `runner_phase_script.go`, prima della `wait`:

```diff
-            hb.setOp("scene_ready_wait")
+            path.ready.waitObserver = func(operation string, completed, total int) {
+                hb.setOp(operation)
+                c := path.ready
+                c.runner.log.Info("scene_ready_wait_phase",
+                    zap.String("run_id", runID),
+                    zap.String("barrier", operation),
+                    zap.Int("completed", completed),
+                    zap.Int("total", total),
+                )
+            }
             scenes, streamTranslationMetrics, streamAudioMetrics, genErr = path.ready.wait(ctx, scenes)
```

Il log strutturato è ciò che rende la fase leggibile senza dedurla: l'heartbeat
dice “sto aspettando X”, il log dice “X è a 12/35”.

### Passo 4 — (opzionale, ma consigliato) progress durante l'attesa render

La `wait` sul `renderWg` può durare minuti. Aggiungere un ticker di 20–30 s che
ripete `observeWait("scene_ready_wait_localized_renders", completed, total)`
finché la barrier non si chiude. Non serve un nuovo canale: `time.Ticker` +
`select` sulla `done` già esistente. Il heartbeat esistente emette comunque ogni
30 s (`runner_stage_heartbeat.go`), quindi basta aggiornare il contatore prima
del tick.

### Passo 5 — test

Il coordinatore non è testabile end-to-end senza runner; il seam nuovo sì:

```go
func TestSceneReadyWaitReportsDistinctBarriers(t *testing.T) {
    var got []string
    c := &sceneReadyCoordinator{
        runner:      &Runner{log: zap.NewNop()}, // wait logga il dispatch audit
        waitObserver: func(op string, _, _ int) { got = append(got, op) },
    }
    // wg/nlpWg/renderWg già a zero: la wait attraversa le tre barrier.
    if _, _, _, err := c.wait(context.Background(), nil); err != nil {
        t.Fatal(err)
    }
    want := []string{"scene_ready_wait_tts", "scene_ready_wait_nlp", "scene_ready_wait_localized_renders"}
    // assert ordine
}
```

Aggiungere anche un test che, con `rendersDispatched=3` e `rendered=1`,
verifichi il payload `completed/total` passato all'osservatore.

## Criteri di accettazione

- [ ] L'heartbeat mostra tre nomi distinti; nessun run nuovo usa più
      `operation=scene_ready_wait` da solo.
- [ ] Durante l'attesa render compare `completed/total` (log
      `scene_ready_wait_phase` e/o dettaglio job stage).
- [ ] Il test dell'ordine delle barrier è verde.
- [ ] Nessun cambiamento di comportamento: stessi errori, stessi tempi, stessa
      semantica di `wait`.

## Verifica

```bash
go test ./internal/capabilities/scripts -run 'TestSceneReadyWait' -count=1

journalctl -u pipelinegen --since '<inizio run>' --no-pager -o cat \
 | grep 'scene_ready_wait_phase' | tail -20

journalctl -u pipelinegen --since '<inizio run>' --no-pager -o cat \
 | grep 'stage heartbeat' | grep -E 'scene_ready_wait_(tts|nlp|localized_renders)' | tail -10
```

Atteso: una sequenza `tts → nlp → localized_renders`, con i contatori che
crescono durante l'ultima.

## Rischi

- **Accoppiamento**: passare `hb` direttamente al coordinatore lo lega allo stage
  del runner. Usare una funzione (`waitObserver`) mantiene il coordinatore
  testabile e nil-safe.
- **Rumore**: un log per barrier è 3 righe per run, non un flood. Il ticker
  durante l'attesa render va tenuto a 20–30 s, non a 1 s.

## Stato

CHIUSO il 2026-12-09: implementato, testato e verificato live con tre barrier
distinte (`tts`, `nlp`, `localized_renders`).

## Esito 2026-12-09 (implementato e verificato live)

- `sceneReadyCoordinator` espone `waitObserver` (nil-safe), `observeWait`,
  `rendersDispatched`, `renderProgress` (rendered + failures).
- La `wait` riporta `scene_ready_wait_tts`, `scene_ready_wait_nlp`,
  `scene_ready_wait_localized_renders` con contatori e ticker di 25 s durante
  l'attesa render.
- Il runner collega `hb.setOp` e logga `scene_ready_wait_phase` con
  `barrier/completed/total`.
- Test verdi: `TestSceneReadyWaitReportsDistinctBarriers`,
  `TestSceneReadyWaitReportsRenderProgress`,
  `TestSceneReadyWaitObserverIsNilSafe`.
- **Verifica live** (run v4, 13:13Z):

```text
barrier=scene_ready_wait_tts               completed=0  total=71
barrier=scene_ready_wait_nlp               completed=0  total=71
barrier=scene_ready_wait_localized_renders completed=70 total=71
```

Tutti i criteri soddisfatti; nessun cambiamento di semantica.
