# 02 — Correggere cursore e riuso circolare nel selettore stock pool (`appendExpandedStockPoolScene`)

**Data:** 2026-12-11  
**Priorità:** **P0** (fallimento deterministico dell'intera produzione al primo file invalido o su scene lunghe)  
**Wave:** Wave 1 — Correttezza e lavoro buttato (Master Checklist #2)  
**Repo & Revisione verificata:** `PipelineGen` (`refactored/`) `HEAD=027a1a03bb` (`origin/main=98bf3aa190`)  
**File esatti:**
- `internal/capabilities/scripts/finaljob/final_job_payload_builder.go` (righe 336–398, 429–475)
- `internal/capabilities/scripts/finaljob/final_job_payload_builder_test.go` (o test pool dedicato)  
**Stato:** **RISOLTO** il 2026-12-11 nel commit `b6eff183c` (test `-race` verdi).

---

## 1. Sintomo & spreco misurato

Durante l'espansione di uno `stock_pool_slot` in clip concrete (`appendExpandedStockPoolScene`), due bug nel ciclo di selezione causano il fallimento dell'intero `final_job` **dopo** che voce, traduzioni e overlay sono già stati prodotti:

1. **Bug A (blocco sul primo file invalido):** se il candidato all'indice `start` non è risolvibile (manca dal catalogo, durata mancante, finestra visibile `< 1 frame`), il ciclo riprova lo **stesso identico file** `len(files)` volte di fila fino a esaurire i tentativi e fallire, ignorando decine di clip valide presenti nella cartella.
2. **Bug B (esaurimento prematuro del riuso circolare su scene lunghe):** anche quando **tutti** i file della cartella sono validi, se la durata della scena richiede più chunk di quanti file ci siano nella cartella (es. scena da 60 s con cartella da 10 clip da 4,8 s → servono 13 chunk), alla 11ª iterazione `tried >= len(files)` scatta e fallisce la scena invece di continuare a ciclare il pool.

---

## 2. Evidenza verificata nel codice

File: `internal/capabilities/scripts/finaljob/final_job_payload_builder.go:348-391`:

```go
	start := 0
	if len(files) > 0 {
		start = (localScene.Index * 7) % len(files)
	}
	remaining := sceneMS
	placed, tried := 0, 0
	delivery := finalJobPlanDelivery()
	minFrameUS := kerneljob.FrameDurationUSAtFPS(1, int64(delivery.FPS.Num), int64(delivery.FPS.Den))
	minFrameMS := (minFrameUS + 999) / 1000
	for remaining > 0 {
		if placed > 0 && remaining < minFrameMS {
			last := &b.remoteScenes[len(b.remoteScenes)-1]
			last.DurationSeconds += float64(remaining) / 1000
			b.plannedDurationMS += remaining
			remaining = 0
			break
		}
		if tried >= len(files) {                           // <-- BUG B: conta tentativi totali, non miss del giro!
			return fmt.Errorf("final_job stock pool %q: no resolvable asset for the remaining %dms of scene %q", b.stockPoolFolderID, remaining, segment.ID)
		}
		file := files[(start+placed)%len(files)]           // <-- BUG A: usa `placed`, che non avanza se err != nil!
		tried++
		asset, visibleMS, err := b.stockPoolAsset(file.ID)
		if err != nil || visibleMS <= 0 {
			continue
		}
		...
		remaining -= chunk
		placed++
	}
```

Inoltre, `stockPoolAsset(id)` alle righe 429–475 memorizza in `b.stockAssets[id]` solo gli asset **validi** (riga 473); se un file fallisce `resolveFinalJobStockAsset`, non viene memorizzato come invalido, quindi su scene successive (o su giri circolari) il resolver ripagherebbe la query fallita per lo stesso file.

---

## 3. Causa radice

1. Un unico contatore `placed` (numero di clip inserite) veniva usato sia come contatore di output sia come offset di scansione nel pool, dimenticando che un candidato scartato non incrementa `placed`.
2. Il contatore `tried` non distingueva tra "quanti candidati ho provato per completare **questo** slot senza trovare nulla" (condizione di fallimento: `missesInPass >= len(files)`) e "quanti candidati ho scansionato complessivamente sulla scena" (`cursor`).

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Aggiungere memoizzazione degli ID pool invalidi su `finalJobSceneBuilder`

In `internal/capabilities/scripts/finaljob/final_job_payload_builder.go`:

1. Aggiungere alla struct `finalJobSceneBuilder` (dopo `stockAssets` alla riga 45):
   ```go
   invalidStockPoolAssets map[string]error
   ```
   e inizializzarla in `newFinalJobSceneBuilder()` (riga 68):
   ```go
   invalidStockPoolAssets: make(map[string]error),
   ```
2. In `stockPoolAsset(id string)` (righe 429–475):
   - Subito dopo il check `if asset, ok := b.stockAssets[id]; ok`, controllare:
     ```go
     if cachedErr, bad := b.invalidStockPoolAssets[id]; bad {
         return nil, 0, cachedErr
     }
     ```
   - Prima di restituire errore da `resolveFinalJobStockAsset` (riga 446) o `asset == nil` (riga 449) o quando `visibleMS <= 0` (riga 466), registrare `b.invalidStockPoolAssets[id] = ...` (solo per errori non di cancellazione contesto: `if ctx.Err() == nil`).

### Passo 2 — Separare `cursor`, `placed` e `missesSincePlacement` in `appendExpandedStockPoolScene`

Sostituire le righe 353–391 di `final_job_payload_builder.go` con:

```go
	remaining := sceneMS
	placed := 0
	cursor := 0
	missesSincePlacement := 0
	var lastErr error
	delivery := finalJobPlanDelivery()
	minFrameUS := kerneljob.FrameDurationUSAtFPS(1, int64(delivery.FPS.Num), int64(delivery.FPS.Den))
	minFrameMS := (minFrameUS + 999) / 1000
	for remaining > 0 {
		if placed > 0 && remaining < minFrameMS {
			last := &b.remoteScenes[len(b.remoteScenes)-1]
			last.DurationSeconds += float64(remaining) / 1000
			b.plannedDurationMS += remaining
			remaining = 0
			break
		}
		if missesSincePlacement >= len(files) {
			if lastErr != nil {
				return fmt.Errorf("final_job stock pool %q: no resolvable asset for the remaining %dms of scene %q (scanned %d candidates; last error: %w)",
					b.stockPoolFolderID, remaining, segment.ID, len(files), lastErr)
			}
			return fmt.Errorf("final_job stock pool %q: no resolvable asset for the remaining %dms of scene %q (scanned %d candidates)",
				b.stockPoolFolderID, remaining, segment.ID, len(files))
		}
		file := files[(start+cursor)%len(files)]
		cursor++
		asset, visibleMS, err := b.stockPoolAsset(file.ID)
		if err != nil || visibleMS <= 0 {
			missesSincePlacement++
			if err != nil {
				lastErr = err
			}
			continue
		}
		missesSincePlacement = 0
		chunk := remaining
		if chunk > visibleMS {
			chunk = visibleMS
		}
		sceneID := fmt.Sprintf("scene-%04d", b.clipOrdinal)
		b.stockBoundWindowsMS[sceneID] = chunk
		if err := appendFinalJobRuntimeAssetTyped(&b.runtimeAssets, b.seenRuntimeAssets, "stock", asset); err != nil {
			return err
		}
		b.remoteScenes = append(b.remoteScenes, CompositeVideoScene(sceneID, b.clipOrdinal, "stock", asset, chunk, sceneText))
		b.plannedDurationMS += chunk
		b.clipOrdinal++
		remaining -= chunk
		placed++
	}
```

### Passo 3 — Verificare gli invarianti matematici del ciclo

- **Terminazione garantita:**
  - Ogni iterazione valida riduce `remaining` di almeno `minFrameMS >= 42 ms` (perché `stockPoolAsset` impone `visibleMS*1000 >= minFrameUS`), quindi `remaining` decresce strettamente fino a `0`.
  - Ogni iterazione non valida incrementa `missesSincePlacement`; dopo al massimo `len(files)` miss consecutivi (un giro completo di tutti i candidati senza alcun progresso), il ciclo termina con errore descrittivo.
- **Zero duplicazione di lavoro:**
  - Al secondo giro circolare su una scena lunga, i file invalidi sono già in `b.invalidStockPoolAssets` e i validi in `b.stockAssets`, quindi 0 chiamate al resolver.
- **Ordine deterministico:**
  - Con tutti i file validi e `sceneMS <= len(files)*4800`, `(start+cursor)%len(files)` produce la **stessa identica sequenza** di `(start+placed)%len(files)` (nessuna regressione sui golden test esistenti).

### Passo 4 — Cosa NON fare

- **NON** rimuovere la verifica `preflight` che segnala file non indicizzati nel pool (`stock_gate.go`): questo fix rende resiliente l'espansione del builder, ma non deve nascondere una libreria corrotta al preflight.
- **NON** introdurre `rand` per saltare i file invalidi: il cursore deve restare 100% deterministico rispetto a `localScene.Index`.

---

## 5. Piano di test e comandi di verifica esatti

Aggiungere `internal/capabilities/scripts/finaljob/stock_pool_cursor_test.go` con **6 casi di test**:

1. `TestExpandedStockPoolSkipsInvalidFirstAsset`: `files = [bad0, good1, good2]`, `start = 0`, scena da 9.000 ms → `bad0` tentato **1 sola volta**, piazzati `good1` (4.800 ms) e `good2` (4.200 ms), `err == nil`.
2. `TestExpandedStockPoolSkipsInvalidMiddleAsset`: `files = [good0, bad1, good2]`, scena da 9.000 ms → piazzati `good0` + `good2`, `bad1` saltato con 1 sola lookup.
3. `TestExpandedStockPoolSkipsSubFrameVisibleAsset`: file con `duration_ms = 210` (`visibleMS = 10 ms < minFrameMS = 42 ms`) → scartato senza loop infinito, avanza al candidato successivo.
4. `TestExpandedStockPoolCyclesValidAssetsForLongScene`: `files = [good0, good1]` (2 clip da 4,8 s = 9,6 s), scena da 18.000 ms → 4 placement `[good0, good1, good0, good1]` per somma esatta 18.000 ms, `err == nil`.
5. `TestExpandedStockPoolCyclesSkippingInvalidAndMemoizesFailures`: `files = [bad0, good1]`, scena da 14.000 ms → 3 placement `[good1, good1, good1]`, e il mock resolver conta esattamente **1** chiamata per `bad0` e **1** chiamata per `good1`.
6. `TestExpandedStockPoolFailsClosedWhenAllAssetsInvalid`: `files = [bad0, bad1, bad2]` → errore contenente `"scanned 3 candidates"` e l'ultimo errore sottostante, esattamente 3 lookup (1 per file).

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 -v ./internal/capabilities/scripts/finaljob/ -run 'TestExpandedStockPool|Test.*StockPool'
go test -race -count=1 ./internal/capabilities/scripts/finaljob/...
```

---

## 6. Criteri di accettazione

- [ ] `files[(start+cursor)%len(files)]` usa `cursor` separato da `placed`.
- [ ] `missesSincePlacement` si azzera a ogni placement valido e fallisce chiuso solo dopo un intero giro (`>= len(files)`) senza progressi.
- [ ] Gli ID invalidi vengono memoizzati su `finalJobSceneBuilder` per evitare lookup ripetuti su giri o scene successive.
- [ ] Tutti e 6 i nuovi unit test + l'intera suite `internal/capabilities/scripts/finaljob/` passano con `-race`.

---

## 7. Rischi e rollback

- **Rischio:** un errore transitorio (timeout di rete/DB) su un file viene memoizzato in `invalidStockPoolAssets` per la durata del singolo handoff.  
  **Mitigazione:** non memoizzare se `ctx.Err() != nil` (cancellazione/deadline); inoltre il scope di `finalJobSceneBuilder` è una singola compilazione di piano, non globale.
- **Rollback:** revert singolo del commit su `final_job_payload_builder.go` + test file; nessun impatto su schema DB o contratti wire.

---

## 8. Verifica eseguita (2026-12-11)

Commit: `b6eff183c` — `fix(waste-audit): close stock pool cursor, PTS fail-closed and semantic cache key`.

```
$ go test -race -count=1 ./internal/capabilities/scripts/finaljob/ \
    -run 'TestExpandedStockPool|TestFinalJobExpandsStockPool|TestFinalJobRejects'
ok  github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/finaljob  1.233s

$ go test -race -count=1 ./internal/capabilities/scripts/finaljob/ ./internal/platform/media/assemblyready/ \
    ./internal/platform/media/rustexec/ ./internal/app/wiring/scriptpreflight/
ok  .../finaljob  2.251s
ok  .../assemblyready  1.140s
ok  .../rustexec  7.094s
ok  .../scriptpreflight  1.268s
```

I sei casi nuovi coprono: primo file invalido, file invalido in mezzo, finestra
sub-frame, scena lunga con riuso circolare, memoizzazione del file invalido e
fallimento chiuso con tre file tutti invalidi (`scanned 3 candidates`).

Nota operativa: la suite è stata eseguita in un clone pulito di `origin/main`
perché il worktree condiviso conteneva il WIP rotto descritto nel ticket 22.
