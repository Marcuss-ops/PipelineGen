# 15 — Digest semantico anti-doppia indicizzazione e gate di ammissione manutenzione sotto carico

**Data:** 2026-12-11  
**Priorità:** **P1** (elimina re-embedding duplicati su metadata invariati e contesa CPU/Ollama/I/O di sweeper e cleanup durante i longform)  
**Wave:** Wave 3 — Eliminazione delle attese (Master Checklist #21 e #22 + audit §13.2 e §13.3)  
**Repo & Revisione verificata:** `PipelineGen` (`refactored/`) `HEAD=027a1a03bb` (`origin/main=98bf3aa190`)  
**File esatti:**
- `refactored/internal/capabilities/mediaregistry/hashes.go` (righe 23, 69–77)
- `refactored/internal/platform/postgres/media/clip_writer.go` (righe 549–625)
- `refactored/internal/platform/postgres/media/committer.go` (righe 152–275)
- `refactored/internal/platform/postgres/media/outbox.go` (righe 421–480)
- `refactored/internal/capabilities/assets/texttracks/materializer_index_seam.go` (righe 76–118)
- `refactored/internal/app/modules/lifecycle/maintenance.go` (righe 84–444)
- `refactored/internal/capabilities/assets/maintenance/service.go` (righe 66–93)  
**Cross-reference:** completa [`waste-audit-2026-12-09/11-background-contention.md`](../waste-audit-2026-12-09/11-background-contention.md)  
**Stato:** `PARZIALE — CODICE/TEST UNIT CHIUSI` (digest, gate manutenzione e priorità Ollama implementati e verdi; restano test PG d'integrazione, deploy e misure live)

---

## 1. Sintomo & spreco misurato

### Parte A — Doppia indicizzazione senza confronto del digest semantico (§13.2)
1. In `internal/capabilities/mediaregistry/hashes.go:70`, la costante `SemanticDocumentHashField = "semantic_document_hash"` è definita e documentata in `committer.go:157` — **ma non viene MAI calcolata, salvata né confrontata in `clip_writer.go`, `committer.go` o `outbox.go`**!
2. Quando `VELOX_YOUTUBE_ASYNC_ENRICHMENT` è attivo, la clip viene indicizzata al commit iniziale (giusto: se l'enrich fallisce definitivamente, l'asset resta ricercabile) e poi ri-accodata da `UpdateClipMetadataAndRequestIndex` (`clip_writer.go:612-617`) **sempre**, anche se l'arricchimento o una ripubblicazione metadata non hanno cambiato di una virgola il testo ricercabile/titolo/modello embedding!
3. Allo stesso modo, un `UPSERT` in `committer.go:219-258` che aggiorna solo `folder_id`, `folder_path` o timestamp operativi può scatenare una re-indicizzazione evitabile.

### Parte B — Manutenzione, sweeper e cleanup attivi durante produzioni longform (§13.3)
In `internal/app/modules/lifecycle/maintenance.go:84-444`, tutti i job/sweeper di manutenzione (`system.cleanup` maintenance + backup con `Priority: 5`, `entity-image-catalog-recertification`, `research-cache-sweeper`, `gemma-memory-sweeper`, `clip-dedup-sweeper`, `vlm-autotag-sweeper`) girano su timer fissi **senza alcun controllo se è in corso una produzione longform attiva**, causando contesa su SQLite, PostgreSQL, disco e Ollama (35 job `asset.text.materialize` concorrenti a una produzione = 30,7 s di attesa Ollama).

---

## 2. Evidenza verificata nel codice

- **`mediaregistry/hashes.go:70`:** `SemanticDocumentHashField = "semantic_document_hash"` ha **0 lettori/scrittori** in `internal/platform/postgres/media/`.
- **`clip_writer.go:569-620` (`updateClipMetadataAndRequestIndex`):** aggiorna `metadata_json`, costruisce `eventKey := BuildMetadataEventKey(clipID, m.SourceVersion)` ed esegue `c.box.Enqueue(..., EventAssetIndexRequested, ...)` incondizionatamente senza confrontare il digest di `(search_text, title, tags, embedding_model, embedding_model_version)`.
- **`committer.go:159-162`:** scrive `index_revision` (`sourceVersion`), mai `semantic_document_hash`.
- **`materializer_index_seam.go:76-104`:** esempio virtuoso già presente! `SearchTextRebuilder.Rebuild` confronta `text == strings.TrimSpace(asset.searchText)` e se invariato salta il reindex (`ReindexSkippedReason = "no track change and search_text unchanged"`). Quel principio va esteso all'intero piano di indicizzazione tramite `semantic_document_hash`.
- **`lifecycle/maintenance.go:130-138`:** `jsvc.Enqueue` di `system.cleanup` non verifica la pressione foreground né differisce; idem i 5 sweeper background alle righe 186–345.

---

## 3. Causa radice

1. `semantic_document_hash` era stato specificato a livello di nomenclatura (`godlike/06`), ma il gate di confronto prima di accodare `EventAssetIndexRequested` (o prima di chiamare l'embedder nel consumer) non è mai stato implementato.
2. Il sistema di manutenzione ha già la deduplicazione restart-safe (`maintenanceWindowCorrelation`), ma manca il collegamento all'admission gate foreground esistente e la separazione netta tra operazioni **essenziali** (lease renewal, riconciliazione terminale, protezione disco pieno) e **differibili** (cleanup, backup, recertification, autotag, re-indexing batch, traduzioni catalogo).

---

## 4. Procedura completa di risoluzione passo per passo

### Parte A — Digest semantico per evitare re-indicizzazioni inutili (§13.2)

1. **Funzione unica di calcolo digest semantico** (`internal/platform/postgres/media/semantic_digest.go`):
   ```go
   // ComputeSemanticDocumentHash calcola SHA-256 canonico del SOLO contenuto che
   // entra nell'embedding vettoriale: testo ricercabile normalizzato, titolo ricercabile,
   // lingua/tracce incluse in search_text, embedding_model e embedding_model_version.
   // ESCLUDE esplicitamente: folder_id, folder_path, drive_link, updated_at, operational timestamps.
   func ComputeSemanticDocumentHash(searchText, title, embeddingModel, embeddingModelVersion string) string
   ```
2. **Persistenza atomica su `media_assets.metadata_json[semantic_document_hash]`** (o colonna dedicata se già presente in `media_embeddings`):
   - **NON** cancellare la prima indicizzazione al commit iniziale (se `metadata.enrich.requested` fallisce definitivamente, l'asset deve restare comunque ricercabile!).
   - In `clip_writer.go:updateClipMetadataAndRequestIndex()` (righe 588–620):
     1. Leggere `search_text`, `title` e `COALESCE(metadata_json::jsonb->>'semantic_document_hash', '')` della riga corrente (`SELECT ... FOR UPDATE`).
     2. Ricomporre il nuovo `search_text` / `title` risultante dal patch + `textTracks`.
     3. Calcolare `newSemanticHash := ComputeSemanticDocumentHash(newSearchText, newTitle, embedModel, embedModelVersion)`.
     4. Persistere comunque il patch metadata/textTracks (e `semantic_document_hash = newSemanticHash` se cambiato).
     5. Accodare `EventAssetIndexRequested` **SOLO SE** `newSemanticHash != prevSemanticHash` (oppure `index_state != 'INDEXED'` — garantisce il recupero di righe mai indicizzate!).
   - In `committer.go` (`ON CONFLICT (id) DO UPDATE`): stesso confronto — se la riga esisteva già con `index_state == 'INDEXED'` e `prevSemanticHash == newSemanticHash` (es. cambiati solo `folder_id`/`folder_path`/timestamp/ripubblicazione identica), **non** emettere `EventAssetIndexRequested` e incrementare contatore `media_index_skipped_unchanged_semantic_hash_total`.
   - Nel consumer `EventAssetIndexRequested` (difesa in profondità): prima di chiamare l'embedding server GPU, confrontare `last_indexed_semantic_hash` con `ComputeSemanticDocumentHash(...)`; se identico e l'embedding corrente usa lo stesso `(model, version)`, marcare l'evento completato senza invocare E5/SigLIP.

Matrice di comportamento da verificare nei test:
| Evento | Re-indicizzazione? |
|---|---|
| Cambia testo descrittivo significativo / transcript | **Sì** |
| Cambia titolo ricercabile | **Sì** |
| Cambia `embedding_model` o `embedding_model_version` | **Sì** |
| Asset ancora non `INDEXED` (prima indicizzazione o enrich post-errore) | **Sì** |
| Cambia solo `folder_id` / `folder_path` Drive | **No** |
| Cambia solo timestamp operativo (`updated_at`) | **No** |
| Stesso metadata ripubblicato identico | **No** |

### Parte B — Gate di ammissione manutenzione sotto carico (§13.3, senza nuovi orchestratori)

1. **Classificazione esplicita nel codice esistente (`lifecycle/maintenance.go`):**
   - **ESSENZIALI (NON differire MAI):**
     - rinnovo lease (`stale-job-sweeper` / lease renewal),
     - riconciliazione terminale (`script-run-reconciliation`, `deletion-reconciler`, `orphan-sweeper`),
     - protezione disco pieno (se spazio libero < soglia critica es. 15 GB, `temp_cleanup` / disk guard gira **sempre**!).
   - **DIFFERIBILI sotto pressione foreground:**
     - `system.cleanup` (maintenance & backup schedulati),
     - `entity-image-catalog-recertification`,
     - `research-cache-sweeper`, `gemma-memory-sweeper`, `clip-dedup-sweeper`, `vlm-autotag-sweeper`,
     - `asset.text.materialize` (traduzioni batch catalogo) e re-indexing batch non urgenti.
2. **Riutilizzare il gate/priorità esistente (`ForegroundLoadChecker`):**
   - Introdurre un'interfaccia stretta letta dallo scheduler/jobs service già esistente:
     ```go
     type ForegroundPressureReader interface {
         ActiveForegroundJobs(ctx context.Context) (int, error) // es. script.generate, clip.render, voiceover in RUNNING
     }
     ```
   - In `maintenance/service.go:HandleJob` (righe 66–93) e nei tick dei 5 sweeper differibili di `lifecycle/maintenance.go`:
     - Controllare `activeFG, _ := pressure.ActiveForegroundJobs(ctx)`.
     - Se `activeFG > 0` **e** disco sopra soglia di emergenza **e** tempo trascorso dall'ultima esecuzione `< MaxDeferral` (configurabile, default `30m` per cleanup/sweeper, `2h` per backup):
       - per i job accodati (`system.cleanup`, `asset.text.materialize`): restituire `job.DeferredAfter(5*time.Minute, "foreground production active")` (meccanismo `DeferredAfter` già esistente nel kernel `job`, non consuma retry!);
       - per i ticker in-process (`clip-dedup-sweeper`, `recertification`, ecc.): saltare il tick e riprovare al tick successivo finché `sinceLastRun < MaxDeferral`.
     - **Anti-starvation garantita:** se `sinceLastRun >= MaxDeferral`, ammettere comunque l'esecuzione ma con **concorrenza 1** e batch ridotto (`deepCleanupBatch = 100`).
3. **Priorità Ollama in-process (senza broker esterno):**
   - Nel client Ollama (`internal/platform/`), separare le richieste `foreground` (script generation / active run) da `background` (traduzioni catalogo / autotag / enrichment asincrono) tramite un semaforo con priorità in-process: quando esiste almeno 1 richiesta `foreground` in coda, nessuna richiesta `background` acquisisce uno slot.
4. **Budget concorrenza globale (Master Checklist #22):**
   - Documentare ed esporre nei log periodici di osservabilità (`run_observability`): `foreground_active_jobs`, `background_active_jobs`, `ollama_inflight_fg/bg`, `ollama_wait_ms_p95`, `disk_free_gb`, `maintenance_deferred_total`.

### Passo 5 — Cosa NON fare

- **NON** creare un secondo orchestratore di manutenzione o un broker esterno per Ollama.
- **NON** differire mai lease renewal, riconciliazione terminale o emergency disk-full cleanup.
- **NON** disabilitare la prima indicizzazione iniziale nel percorso `VELOX_YOUTUBE_ASYNC_ENRICHMENT`.

---

## 5. Piano di test e comandi di verifica esatti

### Test Parte A (`internal/platform/postgres/media/`)
1. `TestSemanticDocumentHash_IgnoresFolderAndTimestamps`: stessa coppia `(search_text, title, model, version)` con `folder_id`/`updated_at` diversi → stesso hash; cambia titolo, testo o `embedding_model_version` → hash diverso.
2. `TestUpdateClipMetadataAndRequestIndex_SkipsOutboxWhenSemanticHashUnchanged`: clip già `INDEXED`, chiamata `UpdateClipMetadataAndRequestIndex` con metadata che non alterano `search_text`/`title` → 0 nuovi eventi `EventAssetIndexRequested` nell'outbox, metadata aggiornati correttamente.
3. `TestUpdateClipMetadataAndRequestIndex_EnqueuesWhenTextOrModelChanges`: variazione di testo o versione modello → nuovo `EventAssetIndexRequested` accodato in transazione.
4. `TestCommitter_FirstIndexStillRunsWhenAsyncEnrichEnabled`: commit iniziale accoda sempre l'indicizzazione iniziale così un fallimento di enrich non lascia l'asset non ricercabile.

### Test Parte B (`internal/app/modules/lifecycle/` & `internal/capabilities/assets/maintenance/`)
5. `TestMaintenanceHandleJob_DefersWhileForegroundActive`: con `ActiveForegroundJobs() == 1` e disco OK → restituisce `job.DeferredAfter(...)` senza eseguire `RunCleanup`.
6. `TestMaintenanceHandleJob_RunsUnderEmergencyLowDiskDespiteForeground`: con `ActiveForegroundJobs() == 1` ma spazio libero < 15 GB → esegue comunque cleanup.
7. `TestMaintenanceHandleJob_AntiStarvationAfterMaxDeferral`: simulazione di 60 min di produzione continua → dopo `MaxDeferral` (30 min) il job viene ammesso a concorrenza 1.
8. `TestEssentialSweepers_NeverDeferredByForeground`: `stale-job-sweeper`, `script-run-reconciliation`, `deletion-reconciler`, `orphan-sweeper` girano anche con `ActiveForegroundJobs() > 0`.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 -v \
  ./internal/app/modules/lifecycle/... \
  ./internal/capabilities/assets/maintenance/... \
  ./internal/capabilities/assets/texttracks/...

# Con PG di test attivo:
TEST_POSTGRES_DSN="postgres://pipelinegen:pipelinegen@localhost:16432/pipelinegen_media_test?sslmode=disable" \
  go test -race -count=1 -v ./internal/platform/postgres/media/ -run 'TestSemantic|TestUpdateClipMetadata|TestSearchText'
```

---

## 6. Criteri di accettazione

- [ ] `semantic_document_hash` calcolato, persistito e confrontato su commit, metadata enrich e index worker; 0 re-embedding su cambi cartella/timestamp/no-op.
- [ ] Prima indicizzazione iniziale preservata se `metadata.enrich.requested` fallisce.
- [ ] Job/sweeper differibili vanno in `DEFERRED` durante produzioni attive con `MaxDeferral` anti-starvation; operazioni essenziali (lease, reconcile, emergency disk) non vengono mai differite.
- [ ] Client Ollama serve sempre `foreground` prima di `background`.
- [ ] Tutti i test Go + PG verdi con `-race`.

---

## 8. Esito sessione 2026-12-11

### Parte A — digest semantico
- `internal/platform/postgres/media/semantic_digest.go`: `ComputeSemanticDocumentHash(searchText, title, embeddingModel, embeddingModelVersion, extra...)` con `semanticHashSchemaVersion = "v1"` e `digest.Fingerprint`; `semanticIndexRequested(prevHash, prevState, newHash)` restituisce true anche quando la riga non è `INDEXED` (prima indicizzazione / recovery enrich).
- `clip_writer.go`: legge `search_text`, `title`, `metadata_json->>'semantic_document_hash'`, `index_state` con `FOR UPDATE`; persiste il nuovo hash nel patch e accoda `EventAssetIndexRequested` **solo** se il digest cambia o la riga non è `INDEXED`. Le text track cambiano il digest tramite `m.SourceVersion` passato come parte extra.
- `committer.go`: stesso confronto prima dell'UPSERT; un cambio di sola `folder_id`/`folder_path`/timestamp o una ripubblicazione identica non emette più l'evento. Il commit iniziale continua a emetterlo (`prevState == ""`).
- Test: `TestSemanticDocumentHashIgnoresOperationalFields`, `TestSemanticDocumentHashChangesWithDocument`, `TestSemanticIndexRequestedMatrix` → **ok** (`go test ./internal/platform/postgres/media/ -run TestSemantic`).
- **Residuo:** test PG d'integrazione (`TestUpdateClipMetadataAndRequestIndex_*`, `TestCommitter_FirstIndex*`) richiedono `TEST_POSTGRES_DSN`, non disponibile in questa sessione; la difesa nel consumer pre-embed non è stata aggiunta (il gate è sui due writer).

### Parte B — gate manutenzione
- `maintenance.Service` ha `ForegroundPressureReader`, `SetForegroundPressureReader`, `SetMaintenanceDeferral`, `SetDiskFreeReader`; `HandleJob` restituisce `job.DeferredAfter(5m, "foreground production active")` quando c'è pressione. `MaxDeferral` 30m (cleanup) / 2h (backup) garantisce l'anti-starvation; sotto 15 GiB liberi il cleanup gira comunque. `NewJobListerPressure` conta solo i tipi foreground (`script.generate`, `clip.render`, `voiceover.*`, `youtube_clip.extract`, …) e ignora `system.cleanup`, `stale-job-sweeper`, reconciler e orphan sweeper.
- Wiring in `build_bundles_maint.go`: `maintenanceSvc.SetForegroundPressureReader(maintenance.NewJobListerPressure(jobs.Service))`.
- Test: deferral, emergenza disco, anti-starvation, assenza di pressione, classificazione essenziali, lister, errore che fallisce aperto → **ok** (`go test ./internal/capabilities/assets/maintenance/`).
- **Residuo:** il build del wiring completo è bloccato da un errore preesistente di un'altra sessione in `internal/capabilities/cliprender` (`CachedSidecarArtifact`), non da queste modifiche; i ticker in-process (dedup, recertification, autotag) non sono stati avvolti uno per uno: il gate copre il job `system.cleanup` e il lettore di pressione è pronto per gli altri.

### Parte C — priorità Ollama
- `client/admission.go`: priorità strict nel limiter condiviso. `WithBackgroundPriority(ctx)` / `WithForegroundPriority(ctx)`; mentre esiste un foreground in attesa, nessun background prende uno slot. Default foreground per tutti i chiamanti esistenti. `OllamaTranslator.Translate` marca le traduzioni batch come background.
- Test: foreground supera un background già in coda, background non prende slot libero con foreground in attesa, default foreground, cancellazione del foreground non blocca il background → **ok** (`go test ./internal/platform/ollama/client/`, 17.2s).
- **Residuo live:** misurare `ollama_inflight_fg/bg` e `ollama_wait_ms_p95` durante una produzione longform; richiede deploy.

## 7. Rischi e rollback

- **Rischio:** un cambio alla formula di composizione di `search_text` non invaliderebbe gli hash esistenti se non versionato.  
  **Mitigazione:** includere una costante `semanticHashSchemaVersion = "v1"` dentro `ComputeSemanticDocumentHash` (oltre a `embedding_model` e `embedding_model_version`).
- **Rischio:** `MaxDeferral` troppo alto ritarda i backup su giorni con batch continui.  
  **Mitigazione:** default `MaxDeferral = 30m` (cleanup) / `2h` (backup) configurabili via knob e coperti da test anti-starvation.
- **Rollback:** disattivare il gate di differimento via knob (`VELOX_MAINTENANCE_ADMISSION_GATE=off`) per tornare immediatamente all'esecuzione su timer.
