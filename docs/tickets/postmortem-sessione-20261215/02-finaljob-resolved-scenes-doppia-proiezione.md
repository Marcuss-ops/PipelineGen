# Ticket 02 — Proiezione `ResolvedScenes` obsoleta in `FinalJobAudioInput` (doppia fonte di verità)

**Stato:** PATCHATO localmente (`result.ResolvedScenes = nil`, non ancora rilasciato in produzione) — **cambiamento strutturale ancora APERTO**
**Priorità:** P0 (blocca l'assemblaggio finale dopo ore di render)
**Area:** Pipeline Script / Audio Compiler / Final Job (`internal/capabilities/scripts/finaljob`, `internal/capabilities/scripts/audio`, `internal/capabilities/scripts/contract`)

---

## 1. Sintomo osservato ed evidenze

Durante l'esecuzione del canarino `canary2-stock` (`run_bd2e13c9-6aa3-4186-96d8-77e088e14c47`, `codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md` righe 71440–74684):
- Tutte le 50/50 scene video vengono renderizzate con successo sul worker remoto.
- All'ingresso di `COMPILING_AUDIO`, il job fallisce con:
  ```text
  compile canonical audio plan failed: scene intro-clip-01 clip audio asset is missing
  ```
- Eppure la scena `intro-clip-01` aveva correttamente `ExecutionMode = SceneExecutionFixedMedia`, `FixedPlayback.AudioMode = original_clip`, e il path audio materializzato su `scene.Clip.AudioPath`.

---

## 2. Causa radice nel codice

Il bug deriva da una **doppia fonte di verità mutabile** su `contract.GenerateResult`:

1. `contract.GenerateResult` trasporta sia `Scenes []contract.Scene` sia `ResolvedScenes []contract.ResolvedScene` (una cache pre-calcolata della risoluzione precedente).
2. In `internal/capabilities/scripts/audio/canonical_timeline.go:560-565`:
   ```go
   func ResolvedScenesFor(result contract.GenerateResult, language contract.Language, clipBound bool) ([]contract.ResolvedScene, error) {
       if len(result.ResolvedScenes) > 0 {
           return append([]contract.ResolvedScene(nil), result.ResolvedScenes...), nil
       }
       return scenetimeline.ResolveScenes(result.Scenes, language, result.AudioMode, clipBound)
   }
   ```
   Se `result.ResolvedScenes` è non vuota, `ResolvedScenesFor` **ignora completamente `result.Scenes`**, ignorando persino i parametri `language` e `clipBound`!
3. In `internal/capabilities/scripts/finaljob/final_job_source.go:134`, `FinalJobAudioInput(...)` costruiva una copia di `result` riscrivendo `result.Scenes` (con i nuovi `Clip.AudioPath` materializzati e le modalità `original_clip` / `stock_pool`), ma lasciava intatto il vecchio slice `result.ResolvedScenes` dove `ClipAudioPaths["intro-source-clip"] == ""`.
4. Di conseguenza, `CompileCanonicalAudioPlanAudioOnly` leggeva la vecchia proiezione invece delle scene appena riscritte e moriva su `scene.ID` senza audio asset.

**Perché la patch attuale (`result.ResolvedScenes = nil`) non basta da sola:**
La patch (coperta dal test `TestFinalJobAudioInputRecompilesFixedClipAudioPath` in `internal/capabilities/scripts/final_job_audio_projection_test.go`) chiude questo singolo punto di chiamata, ma **l'invariante resta basata sulla memoria del programmatore**: chiunque in futuro muti `result.Scenes` (traduzione, post-segment visual plan, fix di durata, split stock, retry checkpoint) e dimentichi di azzerare `result.ResolvedScenes` riaprirà esattamente lo stesso guasto silente!

---

## 3. Serve un cambiamento strutturale?

**SÌ — fortemente raccomandato.**
Una struct mutabile che contiene contemporaneamente i dati sorgente (`Scenes`) e un risultato derivato non verificato (`ResolvedScenes`) viola il principio *Single Source of Truth* e genera errori che si manifestano solo a valle (dopo 50 render!).

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Consolidamento immediato della patch (per sbloccare il canarino)
1. Verificare che `FinalJobAudioInput` in `internal/capabilities/scripts/finaljob/final_job_source.go:142` mantenga `result.ResolvedScenes = nil`.
2. Fare un audit con `rg -n "\.Scenes\s*=" internal/capabilities/scripts/` di **tutti** gli altri punti che riscrivono `result.Scenes` (es. `OverlayResolvedScenesFor`, `runner_phase_translation.go`, `runner_phase_audio.go`, `artifact_checkpoint_resume.go`) e assicurarsi che nessuno conservi `ResolvedScenes` stale.
3. Mantenere i due test di regressione:
   - `TestFinalJobAudioInputDropsStaleResolvedSceneProjection`
   - `TestFinalJobAudioInputRecompilesFixedClipAudioPath`

### Fase B — Cambiamento strutturale definitivo (eliminare la proiezione stale per costruzione)
Due opzioni pulite; si raccomanda **l'Opzione 1** (più sicura a compile-time):

#### Opzione 1 (Raccomandata): Separare `GenerateResult` (stato autore) da `CompiledTimelineSnapshot` (proiezione derivata)
1. **Rimuovere il bypass silenzioso in `ResolvedScenesFor`:**
   - Aggiungere un campo esplicito `ResolvedScenesMeta` (o un tipo dedicato `ResolvedSceneProjection{Language, ClipBound, ScenesDigest, Scenes}`) oppure rimuovere del tutto la lettura opportunistica di `result.ResolvedScenes` da `ResolvedScenesFor`.
2. **Calcolare un digest canonico di `Scenes` (`ScenesAudioProjectionDigest`):**
   - Include: `scene.ID`, `scene.ExecutionMode`, `scene.DurationUS`, `scene.Audio`, `scene.AudioIntents`, `scene.Voiceover[lang].ID/Duration/AudioPath`, `scene.Clip/Clips` (`ID`, `AudioPath`, `DurationUS`, `SourceInUS`, `SourceOutUS`).
   - Se `ResolvedScenes` viene persistita nel checkpoint per audit/riproducibilità, `ResolvedScenesFor` deve riutilizzarla **solo se** `(Language == meta.Language && ClipBound == meta.ClipBound && currentDigest == meta.ScenesDigest)`; altrimenti ricalcola automaticamente da `result.Scenes` (e logga un evento `resolved_scenes.invalidated_by_digest` per osservabilità).
3. **Passare `[]contract.ResolvedScene` esplicitamente come argomento** fra le funzioni del compilatore audio e del builder final-job, anziché nasconderla dentro un campo mutabile di `GenerateResult`.
4. **Rimuovere ogni mutazione nascosta:** introdurre un metodo costruttore `result.WithRewrittenScenes(newScenes)` su `contract.GenerateResult` che restituisce una copia con `ResolvedScenes = nil` e `ResolvedScenesMeta = zero`, rendendo impossibile riscrivere `Scenes` lasciando la vecchia proiezione.

### Fase C — Verifica
1. Aggiungere test di regressione che provino:
   - cambio di `language` (`it` → `en`) con `ResolvedScenes` valorizzato: **non** riutilizza la proiezione `it`;
   - cambio di `clipBound` (`false` → `true`) con `ResolvedScenes` valorizzato: **non** riutilizza la proiezione `clipBound=false`;
   - aggiunta di `Clip.AudioPath` dopo materializzazione su `intro-clip-01`: il digest cambia e `ResolvedScenesFor` ricalcola con il nuovo path.
2. Eseguire:
   ```bash
   go test -count=1 ./internal/capabilities/scripts/... ./internal/capabilities/scripts/finaljob/... ./internal/capabilities/scripts/audio/...
   ```

---

## 5. Criteri di accettazione e prove di chiusura

- [ ] Nessun caller nel repo può riscrivere `GenerateResult.Scenes` mantenendo una `ResolvedScenes` incoerente.
- [ ] `ResolvedScenesFor` verifica `(language, clipBound, scenesDigest)` prima di qualsiasi riuso (o calcola sempre da `Scenes` + proiezione esplicita).
- [ ] Test unitari per stale `ResolvedScenes`, cambio lingua, cambio `clipBound` e materializzazione `original_clip` tutti verdi.
- [ ] Canarino Ep.01 supera `COMPILING_AUDIO` con `intro-clip-01` e tutti i placement `no_voiceover` presenti nel piano audio canonico con path risolto e udibili nell'MP4 finale.
