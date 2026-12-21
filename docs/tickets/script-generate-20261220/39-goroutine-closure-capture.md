# SG-39 · Cattura di closure su finestre e indice clip nel fan-out voiceover

**Stato:** Aperto (fix parziale presente nel worktree locale, non ancora committato né testato)  
**Priorità:** P0  
**Area:** `internal/capabilities/scripts/runner_phase_voiceover_metrics.go`  
**Correlati:** SG-28 (contatore tentativi run), SG-21 (identità finestra nei checkpoint)

## Problema ed evidenza verificata

Nel worktree locale di `refactored/` il diff di `internal/capabilities/scripts/runner_phase_voiceover_metrics.go` mostra che la goroutine lanciata in `projectVoiceoverMetrics` (righe ~106–134) catturava per closure quattro valori mutabili nel ciclo esterno invece di passarli come parametri alla goroutine:

- `sourceInMS`
- `sourceOutMS`
- `maxDurationMS`
- `unit.ClipIndex` (passato a `PlacementIndex`)

In `go.mod` il modulo dichiara `go 1.26.0` (semantica loop-variable per iterazione introdotta in Go 1.22), **ma**:

1. Le variabili dichiarate *fuori* dal `for` (o riutilizzate/mutabili tra iterazioni nidificate) restano condivise tra goroutine concorrenti anche con Go 1.22+.
2. Passare metà dei campi come parametri espliciti (`sceneID, lang, text, sourceText, audioRef, sceneIndex, clipID, clipAssetID, clipSHA256, clipDurationMS, renderSpec`) e lasciare `sourceInMS`, `sourceOutMS`, `maxDurationMS`, `unit.ClipIndex` catturati per riferimento viola la simmetria del contratto e apre la porta a corruzioni silenziose di finestre audio/video e `PlacementIndex` durante render paralleli.

## Causa radice

`projectVoiceoverMetrics` è stato esteso nel tempo aggiungendo `SourceInMS`, `SourceOutMS`, `MaxDurationMS` e `PlacementIndex` alla struct `LocalizedRenderInput` senza aggiornare la firma della closure `go func(...)` e i relativi argomenti di invocazione.

## Soluzione passo per passo

1. **Rendere espliciti tutti i parametri immutabili della goroutine** in `internal/capabilities/scripts/runner_phase_voiceover_metrics.go` (`projectVoiceoverMetrics`):
   - Estendere la firma di `go func(...)` aggiungendo:
     - `sourceInMS, sourceOutMS, maxDurationMS int64`
     - `placementIndex int`
   - Passare `sourceInMS, sourceOutMS, maxDurationMS, unit.ClipIndex` nell'invocazione finale della goroutine.
   - Assegnare `PlacementIndex: placementIndex` dentro `LocalizedRenderInput` invece di `unit.ClipIndex`.
2. **Audit sistematico di tutte le altre `go func(` in `internal/capabilities/scripts/`**:
   - Eseguire `rg -n -A 15 "go func\(" internal/capabilities/scripts/` e verificare che nessuna goroutine di produzione legga campi mutati dopo il lancio (`scene`, `unit`, struct esterne, slice riutilizzate).
   - Dove una struct complessa (`LocalizedRenderInput`) può essere costruita prima del lancio, preferire costruire `input := LocalizedRenderInput{...}` in modo sincrono (come già fa `scene_ready_coordinator.go:463-485`) e passare solo `input` alla goroutine.
3. **Coordinare il fix con SG-28** nello stesso file (`finishLocalizedRenderJoin`):
   - Nel diff locale `finishLocalizedRenderJoin` raccoglie già tutti gli errori di `join.errors` in `renderFailures`, li ordina privilegiando errori deterministici (`!retry.IsTransient`) e chiama `failExecutionStepBestEffort` + `failRunWithRetry` **una sola volta**.
   - Verificare con test che `renderFailures` con 91 errori figli incrementi il contatore run di esattamente `1` (non `91`) e preservi tutte le cause nel diagnostico.
4. **Compilare e testare con race detector** prima del commit:
   - Non lasciare questa modifica mescolata con altri fix non correlati nel worktree sporco.

## Test da aggiungere

1. Test unitario/concorrenza in `internal/capabilities/scripts/runner_localized_render_test.go` che lancia più unità della **stessa** scena/clip con finestre distinte (`[0, 3000]`, `[5000, 9000]`, `[12000, 15000]`) e `ClipIndex` 0, 1, 2:
   - Asserire che lo stub `enqueueLocalizedRender` riceva esattamente le tre coppie `(SourceInMS, SourceOutMS, MaxDurationMS, PlacementIndex)` senza duplicati né mescolamenti.
2. Test in `runner_localized_render_fault_test.go` con N=10 errori figli (mix transitori e deterministici) in `finishLocalizedRenderJoin`:
   - Asserire una sola chiamata a `failRunWithRetry` e una sola a `failExecutionStepBestEffort`.
   - Asserire che la causa primaria selezionata sia quella deterministica.

## Criteri di chiusura

- [ ] Firma e invocazione della goroutine in `projectVoiceoverMetrics` passano per valore tutti i campi usati in `LocalizedRenderInput` (oppure costruiscono `input` prima di `go func`).
- [ ] Audit delle restanti `go func(` in `internal/capabilities/scripts/` completato e annotato nel ticket.
- [ ] `go test -race ./internal/capabilities/scripts/...` verde.
- [ ] Fix committato in commit atomico e incluso nella build deployata.
