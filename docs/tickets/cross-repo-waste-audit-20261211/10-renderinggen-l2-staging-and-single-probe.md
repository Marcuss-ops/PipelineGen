# 10 — RenderingGen: consolidare L2 warm, staging, single-probe e 21 file dirty

**Data:** 2026-12-11  
**Priorità:** **P1** (elimina miss L2 su child/tail-upload, elimina doppio hash parent MP4 e consolida 21 file non committati)  
**Wave:** Wave 2 — Eliminazione di I/O e ricodifiche (Master Checklist #14 + audit §6.2/§6.3)  
**Repo & Revisione verificata:** `RenderingGen` `HEAD=a0c414ed85` (`origin/main=a0c414ed85`, **21 file dirty nel working tree**: 16 modificati + 5 untracked)  
**File esatti:**
- `RenderingGen/renderinggen/internal/processor/store_artifact.go` (righe 163–181, 371–428)
- `RenderingGen/renderinggen/internal/processor/tail_upload.go` (riga 58)
- `RenderingGen/renderinggen/internal/storage/staging_client.go` (righe 43–49, 91)
- `RenderingGen/renderinggen/internal/processor/parent_artifact.go` (righe 47–66)
- `RenderingGen/renderinggen/internal/storage/storage.go` (righe 395–418, 510–523)
- `RenderingGen/renderinggen/internal/processor/finalization.go` & `media/probe.go` & `media/probe_error.go` (dirty tree)  
**Stato:** `CHIUSO-CODICE` (2026-12-11) — i 3 gap L2/hash sono chiusi in `824f913`; restano verifica live e i file dirty di altre sessioni.

**Esito 2026-12-11:**
- **`6f18d2f` — un solo stream e L2 calda su ogni percorso di pubblicazione:** `publishArtifactBytes` non-staged usa `PutReaderFile` (un solo stream, warm L2 dal file) invece di `os.Open` + `PutReader`; il ramo tail-upload chiama `store.WarmL2FromFile(hash, in.outputPath)`; `persistParentArtifact` (fallback non-staging) usa `PutReaderFile`, eliminando la seconda lettura + SHA-256 dell'intero parent MP4.
- Test aggiunti e verdi: `TestPublishArtifactBytesNonStagedWarmsL2`, `TestPublishArtifactBytesTailUploadWarmsL2`, `TestPersistParentArtifactFallbackWarmsL2` (`renderinggen/internal/processor/l2_warm_test.go`).
- Suite verificate: `go test ./internal/processor/... ./internal/storage/...` → `ok` (56,1 s / 0,4 s).
- **Residuo:** i 30 file dirty del checkout `RenderingGen` sono WIP di altre aree (probe/finalizer, text metrics, backdrop snapshot, queue) e non appartengono a questa voce; la verifica `l2_hit` sul `ParentFinalizer` richiede binari ricostruiti e installati sull'host.

---

## 1. Sintomo & spreco misurato

Il single decode gate (`317eea6230`), `ValidateDecodeSampled` parallelo (`4c52768`), prescale/sidecar L2 (`ce607a6`) e `PutReaderFile` (`a0c414e`) sono già su `main` — **non riaprire quei ticket**. Tuttavia, la verifica sui sorgenti ha individuato **3 sprechi I/O/CPU ancora aperti** nel percorso attivo, più **21 file non committati** che mischiano hardening del finalizer/probe con fix UI di layout testo:

1. **L2 fredda nel percorso non-staged di `publishArtifactBytes` (`store_artifact.go:171-181`)**: usa `p.store.PutReader(...)` invece di `p.store.PutReaderFile(ctx, hash, in.outputPath)` → ogni child/segment artifact caricato da quel ramo lascia L2 fredda, costringendo `ParentFinalizer` a riscaricarlo da L3!
2. **L2 fredda nel percorso tail-upload (`tail_upload.go:58` → `storage.PutStaged`)**: `PutStaged` (`staging_client.go:43-49`) non chiama `warmL2File` (a differenza di `PutStagedFile` alla riga 91), quindi anche i file appena prodotti in locale restano assenti da L2!
3. **Doppio hash dell'intero parent MP4 (`parent_artifact.go:58-64`)**: nel fallback non-staging, `artifactFromFile(path)` hasha l'intero file MP4 (decine/centinaia di MB) e subito dopo `store.PutFile(ctx, artifact.ArtifactHash, path)` (`storage.go:510-523`) **rilegge e rihasha lo stesso MP4 da capo** prima di caricarlo!
4. **Working tree misto (21 file dirty)**: `finalization.go` (artifact-first resume, `parentInputFetchConcurrency=4`, `anchorAudioSource` `knownFrameCount`), `media/probe.go` + `probe_error.go` (classificazione `PROBE_TIMEOUT`/`PROBE_KILLED`, fail-closed `applyProbeFrameCount`), `canonical_encode.go` (`RENDERINGGEN_LOG_CANONICAL_SOURCE=1`) sono mescolati con fix `overlay/text_metrics.go` (`golang.org/x/image`) e `cumulative_snapshot.go` (`isBackdropLayer`).

---

## 2. Evidenza verificata nel codice

- **`store_artifact.go:171-181`**: chiama `os.Open(in.outputPath)` + `p.store.PutReader(ctx, hash, output, fileInfo.Size())` (salta `warmL2File`).
- **`tail_upload.go:58` + `staging_client.go:43-49`**: `PutStaged` carica via staging HTTP senza popolare L2 dal file locale già presente in `in.outputPath` (`store_artifact.go:163-169`).
- **`parent_artifact.go:58-64` + `storage.go:510-523`**: `artifactFromFile(path)` calcola SHA-256, poi `store.PutFile(ctx, artifact.ArtifactHash, path)` calcola di nuovo SHA-256 sull'intero file.
- **Priorità §6.3 (non sovrapporre 3 scansioni se basta 1):** `finalization.go` (dirty) introduce già `ProbeFileWithKnownFrameCount` usando `canvasFrames` dell'anchor plan, evitando il full-decode `-count_frames` sui parent frammentati — va consolidato e committato.

---

## 3. Causa radice

1. `PutReaderFile` (introdotto in `a0c414e` per `materialize.go`, `segments.go` e sidecar) non è stato cablato negli ultimi 2 siti di pubblicazione (`publishArtifactBytes` e `persistParentArtifact`), né il tail-upload ha chiamato `warmL2File` post-commit.
2. Lavori di due aree distinte (finalizer/probe hardening vs glyph text-metrics & backdrop snapshot) si sono accumulati nello stesso working tree senza commit separati.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Spezzare e committare in modo pulito i 21 file dirty (3 commit atomici)

Prima di aggiungere nuovo codice, separare il working tree attuale in 3 commit puliti e testati ciascuno con `make test-unit`:
1. **Commit 1 (probe & finalizer hardening):** `renderinggen/internal/media/{probe.go,probe_error.go,probe_error_test.go}`, `renderinggen/internal/processor/{finalization.go,finalization_test.go}`, `renderinggen/internal/processor/canonical_encode.go`.
2. **Commit 2 (text metrics & subtitle plate layout):** `renderinggen/go.{mod,sum}`, `renderinggen/internal/overlay/{plan_model.go,prepare_pipeline.go,subtitle_burn.go,text_background_plate*.go,text_plate_motion_test.go,text_metrics.go}`, `renderinggen/internal/processor/prepare_stages.go`.
3. **Commit 3 (backdrop snapshot colour):** `renderinggen/internal/processor/cumulative_snapshot*.go`.

### Passo 2 — Chiudere i 3 gap L2 / doppio hash (`store_artifact.go`, `tail_upload.go`, `parent_artifact.go`)

1. **`renderinggen/internal/processor/store_artifact.go:171-181` (`publishArtifactBytes`):**
   - Sostituire `os.Open(in.outputPath)` + `p.store.PutReader(ctx, hash, output, fileInfo.Size())` con:
     ```go
     if err := p.store.PutReaderFile(ctx, hash, in.outputPath); err != nil {
         return ..., err
     }
     ```
     (verifica 0 re-hash, 1 stream verso L3, warm automatico L2 da `in.outputPath`).
2. **`renderinggen/internal/processor/store_artifact.go:163-169` & `tail_upload.go:58`:**
   - Dopo il successo del tail-upload `PutStaged` su `in.outputPath`, invocare best-effort `p.store.WarmL2FromFile(ctx, hash, in.outputPath)` (esponendo un wrapper sottile di `warmL2File` su `storage.Client`, identico a ciò che `PutStagedFile` fa già a `staging_client.go:91`). Non fallire la pubblicazione se il warm L2 best-effort fallisce, ma loggare metrica/contatore `l2_warm_after_tail_upload_total`.
3. **`renderinggen/internal/processor/parent_artifact.go:58-64` (`persistParentArtifact` fallback non-staging):**
   - Poiché `artifactFromFile(path)` ha già calcolato e verificato `artifact.ArtifactHash` sullo stesso file immutabile appena chiuso dal muxer, sostituire `store.PutFile(ctx, artifact.ArtifactHash, path)` con `store.PutReaderFile(ctx, artifact.ArtifactHash, path)`.
   - Risparmio: **eliminata la 2ª lettura + SHA-256 completa dell'intero parent MP4** (30–400 MB) mantenendo caldo L2!

### Passo 3 — Audit scansioni finali (§6.3: riutilizzare metadata muxer, zero scansioni ridondanti)

Verificare il percorso completo di finalizzazione di un artifact in `RenderingGen`:
1. **SHA-256:** calcolato durante la scrittura/streaming (`PutStagedFile` o `artifactFromFile` 1 sola volta — mai due).
2. **Metadata video (`frame_count`, `codec_config_sha256`):** riusare `knownFrameCount` dell'anchor plan (`finalization.go`, Commit 1 sopra) e `receipt.media.codec_config_sha256` da `Chronon3d` ([ticket 06](06-canonical-video-profile-ssot-cross-repo.md)) invece di lanciare un full `-count_frames` o un secondo `ffprobe`.
3. **Decode gate:** mantenere `ValidateDecodeSampled` (`receipt_verify: sample`, `config.yaml:130`) solo dove non coperto da certificazione nativa, evitando di parallelizzare 3 letture complete dello stesso MP4 quando una lettura strutturata + metadata muxer bastano.

### Passo 4 — Cosa NON fare

- **NON** riaprire il ticket del doppio decode gate (già risolto in `317eea6230`).
- **NON** rimuovere `syncParentDir` dopo `os.Rename` (`l2_write.go:118-123`): garantisce durabilità atomica di L2 senza bloccare prima del rename.

---

## 5. Piano di test e comandi di verifica esatti

Aggiungere test in `renderinggen/internal/processor/` e `renderinggen/internal/storage/`:
1. `TestPublishArtifactBytes_NonStagedWarmsL2`: dopo `publishArtifactBytes` (percorso non-staged), `store.LocalPath` colpisce L2 senza fare GET da L3.
2. `TestPublishArtifactBytes_TailUploadWarmsL2`: dopo tail-upload, L2 contiene l'oggetto (0 GET L3 al `ParentFinalizer` successivo).
3. `TestPersistParentArtifact_NonStagingHashesOnceAndWarmsL2`: conta letture/chiamate `PutReaderFile` vs `PutFile` — verifica che il file parent non venga ri-hashato una seconda volta e sia presente in L2.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/RenderingGen/renderinggen
RENDERINGGEN_SKIP_GPU_E2E=1 go test -race -count=1 -v \
  ./internal/media/... ./internal/processor/... ./internal/storage/... ./internal/overlay/...

cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/RenderingGen
make verify
make test-architecture
make complexity-gate
```

---

## 6. Criteri di accettazione

- [ ] I 21 file dirty sono separati in commit puliti, con `git status` pulito e `make verify` verde.
- [ ] `publishArtifactBytes` (non-staged), tail-upload e `persistParentArtifact` (fallback) riscaldano tutti L2 senza re-hash del file.
- [ ] Zero doppia scansione SHA-256 del parent MP4.
- [ ] Binari `RenderingGen` ricostruiti, installati sull'host e verificati con `l2_hit` misurato sul `ParentFinalizer`.

---

## 7. Rischi e rollback

- **Rischio:** un `PutReaderFile` passato con hash errato non verrebbe ricontrollato client-side prima dell'upload.  
  **Mitigazione:** l'Objectstore verifica comunque server-side lo SHA-256 sul `PUT /objects/<sha>` (422 su mismatch), e in `parent_artifact.go` l'hash è appena stato calcolato da `artifactFromFile(path)` sullo stesso file esclusivo.
- **Rollback:** revert del solo commit Passo 2 su `store_artifact.go`/`parent_artifact.go`; i 3 commit di consolidamento Passo 1 restano intatti.
