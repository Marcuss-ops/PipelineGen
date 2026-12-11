# 08 — Eliminare remux video intermedio in `ClipRender` per il solo mix SFX (`worker_sound_effect.go`)

**Data:** 2026-12-11  
**Priorità:** **P1** (elimina copia intera del video, hash dell'MP4 derivato e staging/upload MP4 su clip lunghe con SFX)  
**Wave:** Wave 2 — Eliminazione di I/O e ricodifiche (Master Checklist #13)  
**Repo & Revisioni verificate:**
- `PipelineGen` (`refactored/`): `HEAD=027a1a03bb`
- `RenderingGen`: `HEAD=a0c414ed85`  
**File esatti:**
- `refactored/internal/capabilities/cliprender/worker_sound_effect.go` (righe 63–135, 196–243)
- `refactored/internal/capabilities/cliprender/plan.go` & `plan_compile.go`
- `refactored/internal/platform/renderinggen/` (traduzione `ClipRenderPlanV1` → piano `RenderingGen`)
- `RenderingGen/renderinggen/internal/processor/` (mux finale audio)  
**Stato:** `COMPLETO` (codice e test; il rollout coordinato RenderingGen → PipelineGen resta un'operazione di deploy)

---

## 1. Sintomo & spreco misurato

Quando una richiesta `clip.render` include `audio.sound_effects`, `applySoundEffects()` produce un **intero file MP4 derivato** (`source-with-sfx.mp4`) copiando tutto lo stream video (`-c:v copy`) accanto al solo audio mixato, poi:
1. scrive su disco decine/centinaia di MB di video copiato (`+faststart` = doppia scrittura su disco);
2. calcola lo SHA-256 sull'intero MP4 derivato (`digest.SHA256File(out)`);
3. carica l'intero MP4 derivato in Objectstore (`uploadObject(ctx, sha, out)`);
4. fa riscaricare l'intero MP4 derivato a `RenderingGen` (che invece aveva già in L1/L2 il video sorgente originale!).

Su clip brevi da 4 s il costo è modesto; su sorgenti lunghe (es. clip da 60–300 s o documentari) moltiplica I/O disco, banda Objectstore e cold-miss L2 pur non toccando un singolo pixel del video sorgente.

---

## 2. Evidenza verificata nel codice

File: `refactored/internal/capabilities/cliprender/worker_sound_effect.go:65-125`:

```go
func (w *Worker) applySoundEffects(ctx context.Context, source *MaterializedAsset, cues []ResolvedSoundEffect, runDir string) (*MaterializedAsset, error) {
	...
	out := filepath.Join(runDir, "source-with-sfx.mp4")
	if err := mixSoundEffects(ctx, source.LocalPath, source.DurationMS, cues, out); err != nil {
		return nil, err
	}
	sha, size, err := digest.SHA256File(out)            // <-- hash dell'INTERO MP4 (video + audio)
	...
	if err := uploadObject(ctx, sha, out); err != nil { // <-- upload dell'INTERO MP4 in Objectstore
		return nil, err
	}
	derived := *source
	derived.LocalPath = out
	derived.SHA256 = sha
	...
}
```
E dentro `mixSoundEffects` (righe 116–124):
```go
	args = append(args,
		"-filter_complex", strings.Join(filters, ";"),
		"-map", "0:v:0", "-map", "[a]",
		"-c:v", "copy",                                 // <-- copia l'intero stream video!
		"-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-ac", "2",
		"-t", ..., "-movflags", "+faststart", outPath,
	)
```

---

## 3. Causa radice

Il contratto di input di `ClipRenderPlanV1` / `RenderingGen` assume che la traccia audio da muxare sul video renderizzato provenga dallo stesso asset video sorgente (`source.SHA256`). Per evitare un remux post-render che invaliderebbe il receipt di certificazione di `RenderingGen`, il mix SFX era stato infilato prima del render clonando l'intero container MP4 sorgente.

---

## 4. Procedura completa di risoluzione passo per passo

**Ordine obbligatorio:** prima estendere il contratto audio di `RenderingGen`, poi cambiare `ClipRender` — mai fare un remux post-render fuori dal confine certificato.

### Passo 1 — Estendere il contratto di input audio separato in `RenderingGen`

1. Nel modello del piano di `RenderingGen` (`renderinggen/internal/overlay/plan_model.go` o contratto clip render corrispondente):
   - Aggiungere un campo opzionale `ExternalAudio *AudioAssetRef` (con `AssetID`, `SHA256`, `SizeBytes`, `ContentType` = `"audio/mp4"`, `DurationMS`, `Codec` = `"aac"`, `SampleRate` = `48000`, `Channels` = `2`).
   - Includere `ExternalAudio.SHA256` nella **chiave di fingerprint / plan SHA-256** del piano così due render con lo stesso video e SFX diversi non collidono mai.
2. Nel processor / mux finale di `RenderingGen` (`renderinggen/internal/processor/`):
   - Materializzare `ExternalAudio.SHA256` dallo storage (L1/L2/L3) proprio come gli altri input.
   - Se `ExternalAudio != nil`, nel mux finale audio (`-c:v copy -c:a copy`) mappare la traccia audio da `ExternalAudio` invece che dallo stream audio del video sorgente (`-map 0:v:0 -map 1:a:0 -c:v copy -c:a copy`), verificando che sia già AAC-LC 48 kHz stereo e entro la tolleranza di durata del video.
   - Certificare l'output nel receipt standard (`chronon3d`/`renderinggen`): nessuna seconda passata di certificazione!
3. Esporre capability/versione del contratto così `PipelineGen` sappia che `RenderingGen` supporta `external_audio`.

### Passo 2 — Produrre una sola traccia audio certificata in `worker_sound_effect.go` (`PipelineGen`)

1. In `refactored/internal/capabilities/cliprender/worker_sound_effect.go`:
   - Creare `mixSoundEffectsAudioOnly(ctx, sourcePath, durationMS, cues, outM4A string) error`:
     ```go
     args = append(args,
         "-filter_complex", strings.Join(filters, ";"),
         "-vn",                          // <-- ZERO copia video!
         "-map", "[a]",
         "-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-ac", "2",
         "-t", strconv.FormatFloat(float64(durationMS)/1000, 'f', 3, 64),
         "-movflags", "+faststart",
         outPath,                        // es. filepath.Join(runDir, "audio-with-sfx.m4a")
     )
     ```
   - Calcolare SHA-256 e size **solo** su `audio-with-sfx.m4a` (tipicamente ~1,4 MB per 60 s vs ~40–120 MB di MP4!).
   - Caricare in Objectstore **solo** `audio-with-sfx.m4a` con `Content-Type: audio/mp4`.
   - Restituire un `*MaterializedAudioTrack{LocalPath, SHA256, SizeBytes, DurationMS}` lasciando **intatto** `source` (che conserva il suo SHA originale e resta 100% cache-hit in L1/L2 su `RenderingGen`!).
2. Aggiornare `ClipRenderPlanV1` (`plan.go`, `plan_compile.go`) e l'adapter `internal/platform/renderinggen/` per trasportare `ExternalAudio` verso `RenderingGen`.
3. Includere `ExternalAudio.SHA256` in `InputDigestFromPrepared` / `RenderRequest.RenderFingerprint()` così la cache render invalida se cambia un SFX.
4. Quando `RenderingGen` è distribuito con supporto `external_audio`, rimuovere il vecchio ramo `mixSoundEffects` con `-c:v copy` e il file `source-with-sfx.mp4`.

### Passo 3 — Cosa NON fare

- **NON** fare il mix SFX *dopo* il render di `RenderingGen`: invaliderebbe lo SHA-256 certificato, il receipt e la cache di `RenderingGen`.
- **NON** saltare `silenceremove` / `adelay` / `alimiter=limit=0.95` già tarati in `mixSoundEffects`: la semantica acustica deve restare identica bit-per-bit sul segnale audio.

---

## 5. Piano di test e comandi di verifica esatti

### Test da aggiungere
1. **`RenderingGen`:**
   - `TestPlanWithExternalAudioMuxesWithoutReencodingVideoOrAudio`: piano con video sorgente + `ExternalAudio` `.m4a` (48 kHz stereo AAC) → video muxato contiene la traccia `ExternalAudio` (verificato con energia/durata o ffprobe), receipt valido, 0 ricodifiche audio extra.
   - `TestPlanSHA256ChangesWhenExternalAudioChanges`: stesso video, due `ExternalAudio.SHA256` diversi → `PlanSHA256` diversi.
2. **`PipelineGen` (`internal/capabilities/cliprender/`):**
   - `TestMixSoundEffectsAudioOnly_ProducesAudioOnlyM4A`: output ha `video_streams == 0`, `audio_streams == 1`, `codec == aac`, `sample_rate == 48000`, `channels == 2`, durata entro ±50 ms.
   - `TestApplySoundEffects_PreservesOriginalVideoSourceSHA`: `source.SHA256` resta invariato; viene caricato in Objectstore solo lo SHA della traccia `.m4a` (< 5% dei byte rispetto all'MP4).
   - `TestRenderFingerprint_DistinguishesSoundEffectChanges`: cambiare `AtMS`, `GainDB` o `AssetID` di un SFX produce fingerprint diverso.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/RenderingGen/renderinggen
RENDERINGGEN_SKIP_GPU_E2E=1 go test -race -count=1 ./internal/overlay/... ./internal/processor/...

cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 ./internal/capabilities/cliprender/... ./internal/platform/renderinggen/...
```

---

## 6. Criteri di accettazione

- [x] `RenderingGen` accetta `ExternalAudio` separato, lo include nel piano e lo usa come sorgente audio di Chronon (`--gop-source`) dentro il confine certificato.
- [x] `ClipRender` con SFX non crea più `source-with-sfx.mp4`, non copia byte video, non hasha né carica un MP4 derivato.
- [x] Il video sorgente mantiene il proprio SHA originale (100% hit nella cache L1/L2 di `RenderingGen`).
- [x] Suite `RenderingGen` e `cliprender` verdi con `-race`.

---

## 6.1 Evidenza di chiusura (2026-12-11)

- **RenderingGen `824f913`** `fix(overlay): accept a pre-mixed external audio master`: schema `audio.asset_refs`, registrazione dell'asset nel compiler, `audioSourcePathFromPlan` che preferisce il master esterno, finalizer dei chunk che lo usa come sorgente audio.
- **PipelineGen**: `PlanAudio.ExternalAudio`, `mixSoundEffectsAudioOnly` (solo `.m4a`, `-vn`), mapper verso `audio.asset_refs`; le modifiche sono entrate nel commit `a361c993c` insieme a modifiche stock di un'altra sessione.
- **Verifiche eseguite**:
  - `RENDERINGGEN_SKIP_GPU_E2E=1 go test -race -count=1 ./internal/overlay/... ./internal/processor/...` → verde.
  - `go test -race -count=1 ./internal/capabilities/cliprender/... ./internal/platform/renderinggen/...` → verde.
  - `TestCompileResolvesExternalAudioMaster`, `TestAudioSourcePrefersExternalMaster`, `TestCompileSealsExternalAudioKeepsSource`, `TestMixSoundEffectsProducesAudio` (0 stream video) → verdi.
- **Rollout**: distribuire prima RenderingGen, poi abilitare `external_audio` in PipelineGen; il fallback al vecchio remux MP4 resta possibile finché non è confermato su clip reali.

---

## 7. Rischi e rollback

- **Rischio:** deploy asincrono in cui `PipelineGen` invia `ExternalAudio` a un `RenderingGen` vecchio che ignora il campo (perdendo gli SFX).  
  **Mitigazione:** deployare **prima** `RenderingGen` (fail-closed su campi sconosciuti o verifica capability) e abilitare `external_audio` in `PipelineGen` solo dopo conferma SHA live su `RenderingGen`.
- **Rollback:** flag temporaneo lato `PipelineGen` per ricadere al remux MP4 derivato finché la transizione non è certificata su 3 clip con SFX reali.
