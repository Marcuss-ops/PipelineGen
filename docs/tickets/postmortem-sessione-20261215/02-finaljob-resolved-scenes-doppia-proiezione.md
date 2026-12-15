# Ticket 02 — `intro-clip-01 clip audio asset is missing` con `mix_policy: voiceover_only` (`PrepareClipAudioSnapshot` + proiezione `ResolvedScenes`)

**Stato:** PATCHATO E VERIFICATO IN LOCALE — `RequiredClipAudioIDs` è la regola condivisa da prepare, prefetch e compile; il test `TestFinalJobAudioInputMaterializesProtectedClipUnderVoiceoverOnly` ora riproduce il path vuoto di `intro-clip-01` attraverso l'intera sequenza. **Canarino non ancora rieseguito sul binario rilasciato; la rimozione strutturale della proiezione `ResolvedScenes` resta separata.**
**Priorità:** P0 (blocca l'assemblaggio finale di ogni job `voiceover_only` con clip originali `no_voiceover`)
**Area:** Clip Audio Prepare / Audio Prefetch / Final Job (`internal/capabilities/scripts/clips`, `internal/capabilities/scripts/audio`, `internal/capabilities/scripts/finaljob`)

---

## 1. Sintomo osservato ed evidenze

1. Sul binario `ff9d63a7e` (`run_bd2e13c9-6aa3-4186-96d8-77e088e14c47`) e **di nuovo sul binario pulito `0067bc223`** (`job_1797336118607742314_d7338f06`, `run_1ccd1753-a238-4097-8565-7767bdda9087`, 2026-12-15 12:02:01Z), il canarino `canary2-stock` fallisce in `COMPILING_AUDIO`:
   ```text
   compile canonical audio plan failed: scene intro-clip-01 clip audio asset is missing
   ```
2. Stack trace reale da `/var/log/syslog`:
   `Runner.audioCompilePhase` (`runner_phase_overlay_plan.go:171`) → `runAudioCompilePhase` (`runner_phase_audio.go:188`) → `CompileCanonicalAudioPlanAudioOnlyWithIntentsPool` → `canonical_timeline.go:465`.
3. Nel payload `garlasco-ep01-metodo-garofano-ris-canary2-stock.generate.json`:
   - `audio.mix_policy` è **`"voiceover_only"`** (`MixVoiceoverOnly`),
   - `intro-clip-01` (e le altre 31 clip) sono in `script_params.segments` con `no_voiceover: true` e `playback: null`.

---

## 2. Causa radice REALE nel codice (due bug sovrapposti)

### Bug primario (causa del fallimento anche su `0067bc223`): short-circuit errato in `PrepareClipAudioSnapshot`
Tracciando `runner_phase_audio.go:144-188` sul binario `0067bc223`:
1. `policy, clipAudioSource := r.combinedAudioInputs(result, req)` restituisce `policy = MixVoiceoverOnly` (`"voiceover_only"`).
2. `audioInput := audioCompileInput(result, req)` chiama `FinalJobAudioInput(...)` (`internal/capabilities/scripts/finaljob/final_job_source.go:155-157`), che **riscrive `ExecutionMode` da `FixedMedia` a `SceneExecutionGenerated`** per tutte le scene senza `FixedPlayback.UseFullClip`:
   ```go
   if fixedMedia && (scene.FixedPlayback == nil || !scene.FixedPlayback.UseFullClip) {
       scene.ExecutionMode = scriptpkg.SceneExecutionGenerated
   }
   ```
   Allo stesso tempo `FinalJobAudioInput` **conserva correttamente** l'intent `AudioClip` (`ProtectedOriginalAudio: true` / `UseOriginalAudio: true`) su `intro-clip-01` e sulle altre 31 clip `no_voiceover`.
3. Subito dopo, `runner_phase_audio.go:154` chiama `PrepareClipAudioSnapshot(ctx, &audioInput, clipAudioSource, policy)` in **`internal/capabilities/scripts/clips/audio_prepare.go:150-160`**:
   ```go
   needsFixedAudio := false
   for i := range result.Scenes {
       if result.Scenes[i].ExecutionMode.IsFixedMedia() {
           needsFixedAudio = true
           break
       }
   }
   if policy.Normalize() != capabilityaudio.MixVoiceoverWithDuckedClip && !needsFixedAudio {
       return nil, 0, nil
   }
   ```
   - `policy.Normalize()` è `MixVoiceoverOnly` (`!= MixVoiceoverWithDuckedClip`).
   - `needsFixedAudio` è **`false`** (controlla solo `ExecutionMode.IsFixedMedia()`, NON se esistono scene con intent `AudioClip`!).
   - **`PrepareClipAudioSnapshot` esce subito con `return nil, 0, nil` senza risolvere/materializzare `clip.AudioPath` per NESSUNA delle 32 clip!**
4. Due millisecondi dopo, `CompileCanonicalAudioPlanAudioOnlyWithIntentsPool` (`internal/capabilities/scripts/audio/canonical_timeline.go:453-465`) trova l'intent `AudioClip` su `intro-clip-01`, vede `clip.AudioPath == ""` e schianta con `scene intro-clip-01 clip audio asset is missing`.

**Perché Codex non l'aveva visto:**
- Nei run precedenti `mix_policy` era `"voiceover_with_ducked_clip"`, quindi quel ramo `if` non scattava mai.
- Il test unitario scritto da Codex (`TestFinalJobAudioInputRecompilesFixedClipAudioPath`) pre-popolava a mano `clip.AudioPath = "/tmp/materialized-intro-source.mp4"` e saltava completamente `PrepareClipAudioSnapshot`!

**Stesso bug gemello nel prefetch (`internal/capabilities/scripts/audio/prefetch.go:205`):**
```go
needsClipAudio := policy.Normalize() == capabilityaudio.MixVoiceoverWithDuckedClip && len(clipIDs) > 0
```
Anche il prefetch salta tutte le clip quando `mix_policy == voiceover_only` (infatti syslog mostra `audio prefetch complete: requested: 16, cached: 16`, cioè solo i 16 BGM/SFX e zero clip).

### Bug secondario (già patchato localmente in `0067bc223`, da rendere strutturale): doppia proiezione `ResolvedScenes`
`contract.GenerateResult` trasporta sia `Scenes` sia `ResolvedScenes`, e `ResolvedScenesFor()` (`canonical_timeline.go:560`) preferisce `result.ResolvedScenes` ignorando riscritture su `result.Scenes`. Azzerare `result.ResolvedScenes = nil` in `FinalJobAudioInput` evita il riuso di proiezioni stale, ma non risolve il bug primario sopra.

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.**
Ci sono **due** difetti strutturali:
1. **Semantica frammentata su "quali clip hanno bisogno dell'audio fisico":** `PrepareClipAudioSnapshot`, `PrefetchAudioAssets`, `FinalJobAudioInput`, `canonical_timeline.go` e `layer_separation.go` applicano ciascuno regole diverse invece di derivare l'elenco delle clip da materializzare **dagli effettivi `AudioIntent` di tipo `AudioClip`** presenti sulle scene!
2. **Doppia fonte di verità mutabile (`Scenes` vs `ResolvedScenes`)** su `GenerateResult`.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Fix immediato e definitivo del bug primario (sblocca Ep.01 subito)
1. **In `internal/capabilities/scripts/clips/audio_prepare.go:150-161` (`PrepareClipAudioSnapshot`):**
   - Sostituire il controllo `needsFixedAudio` (che guardava solo `ExecutionMode.IsFixedMedia()`) con un controllo basato sugli **effettivi intent `AudioClip`** (`sceneHasClipAudioIntent(*scene)`):
     ```go
     needsClipAudio := false
     for i := range result.Scenes {
         if result.Scenes[i].ExecutionMode.IsFixedMedia() || SceneHasAnyClipAudio(result.Scenes[i]) {
             needsClipAudio = true
             break
         }
     }
     if policy.Normalize() != capabilityaudio.MixVoiceoverWithDuckedClip && !needsClipAudio {
         return nil, 0, nil
     }
     ```
   - Così, anche con `mix_policy: "voiceover_only"` e dopo che `FinalJobAudioInput` ha normalizzato `ExecutionMode`, **tutte le clip che portano un intent `AudioClip`** (come `intro-clip-01`, i segmenti `no_voiceover: true`, le clip `ProtectedOriginalAudio` e `StockOriginalAudio`) vengono risolte e materializzate con il loro `clip.AudioPath`.
2. **Attenzione al filtro in `FinalJobAudioInput` per `MixVoiceoverOnly`:**
   - Controllare che in modalità `MixVoiceoverOnly` le scene narrate pure (raccordi/epilogo con `no_voiceover: false` e NON `ProtectedOriginalAudio`/`StockOriginalAudio`) non mantengano intent `AudioClip` non protetti che obbligherebbero a scaricare inutilmente l'audio di clip visive poi mutate (o che violerebbero `ValidateAudioLayerSeparation` in `layer_separation.go:25`: `AUDIO_LAYER_UNPROTECTED_CLIP`). Passare `policy` (o filtrare in `FinalJobAudioInput` / `CompileWithMixPolicy`) così solo gli intent `AudioClip` realmente attivi sopravvivono.
3. **In `internal/capabilities/scripts/audio/prefetch.go:205`:**
   - Non condizionare `needsClipAudio` solo a `policy == MixVoiceoverWithDuckedClip`: prefetchare sempre gli ID delle clip che portano `AudioClip` protetto/originale/stock (`len(clipIDs) > 0`), così i path sono già caldi prima di `COMPILING_AUDIO`.
4. **Test end-to-end obbligatorio (che riproduce il crash reale di `0067bc223`):**
   - Scrivere un test in `internal/capabilities/scripts/final_job_audio_projection_test.go` che parte con:
     - `mix_policy = MixVoiceoverOnly`,
     - `intro-clip-01` con `no_voiceover: true`, `AudioClip` intent, `FixedPlayback == nil`, **`clip.AudioPath == ""`** (vuoto, come in produzione!),
     - esegue in sequenza: `FinalJobAudioInput` → `PrepareClipAudioSnapshot` → `ApplyTo` → `CompileCanonicalAudioPlanAudioOnlyWithIntentsPool` → `ValidateAudioLayerSeparation`.
   - Verificare che il test **fallisca prima del fix** (riproducendo esattamente `scene intro-clip-01 clip audio asset is missing`) e **passi dopo il fix** con `intro-clip-01` risolto e presente nel piano audio finale!

### Fase B — Cambiamento strutturale (doppia proiezione `ResolvedScenes` + SSOT degli `AudioClip` intent)
1. **Unico helper SSOT `RequiredClipAudioIDs(scenes, policy)`:** condiviso da `audio/prefetch.go`, `clips/audio_prepare.go` e `audio/canonical_timeline.go`, così è **matematicamente impossibile** che il compilatore richieda un `clip.AudioPath` che il preparatore aveva deciso di saltare!
2. **Eliminare la proiezione `ResolvedScenes` stale:** introdurre `ResolvedScenesMeta{Language, ClipBound, ScenesDigest}` o un metodo `result.WithRewrittenScenes(newScenes)` che azzera sempre `ResolvedScenes` quando `Scenes` viene riscritta.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Test di regressione con `MixVoiceoverOnly` + `intro-clip-01` (`clip.AudioPath == ""`) percorre `FinalJobAudioInput` → prepare/apply snapshot → compile → `ValidateAudioLayerSeparation` e verifica il path fisico nel piano.
- [x] `PrepareClipAudioSnapshot`, `PrefetchAudioAssets` e `CompileCanonicalAudioPlan` condividono `RequiredClipAudioIDs` per determinare quali clip richiedono audio fisico.
- [x] Test locali di `ValidateAudioLayerSeparation` coprono l'audio originale protetto e il rifiuto delle clip non protette sotto `MixVoiceoverOnly`; **la distribuzione live delle 32 clip è ancora da certificare**.
- [ ] Canarino Ep.01 supera `COMPILING_AUDIO`, assemblaggio Master e consegna MP4 con `intro-clip-01` e tutte le 32 clip udibili.
