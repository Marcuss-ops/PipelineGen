# Ticket 05 — Contratto durata Fixed-Media: non promuovere durate non certificate in `FixedPlayback.SourceOutMS` + validazione preflight

**Data:** 2026-12-03
**Priorità:** **P1** — evita fallimenti tardivi in `COMPILING_AUDIO` dopo generazione, TTS e render già completati
**Stato:** IMPLEMENTATO — test locali verdi (sentinel + preflight trim) (vedi [09-IMPLEMENTATION-STATUS-2026-12-03.md](./09-IMPLEMENTATION-STATUS-2026-12-03.md)) *(analisi strutturale e piano di risoluzione completi per [`../2026-12-03-gratteri-v6-fixed-clip-duration-window.md`](../archive/2026-12-02-03-05/2026-12-03-gratteri-v6-fixed-clip-duration-window.md))*
**Repository coinvolti:** `refactored/` (PipelineGen)
**Job affetti:** `job_1796307352016719641_2f67df59` (`v5`, fallito); workaround applicato in `v6` (`job_1796308028117439827_e657ec50`)

---

## 1. Problema ed Evidenza Misurata (2026-12-03)

Sul job `v5` (`job_1796307352016719641_2f67df59`), il segmento `clip-originale-21` dichiarava:
```json
{
  "id": "clip-originale-21",
  "kind": "clip",
  "topic": "La carriera istituzionale di De Gennaro",
  "clip_ids": ["vuqdEtl_gd0_main_02_part01"],
  "no_voiceover": true,
  "target_words": 0
}
```
senza alcun trim `duration_ms` (intendendo *"usa l'intera clip fisica"*). Nel catalogo media l'asset `vuqdEtl_gd0_main_02_part01` ha `duration_ms: 49002` (`49,002s`), ma il job è fallito tardi nello stage `COMPILING_AUDIO` con:
```text
scene clip-originale-21 clip vuqdEtl_gd0_main_02_part01 fixed playback validation failed:
source window [0,70800]ms exceeds original audio duration 49003ms
```

---

## 2. Causa Radice (verificata nel codice)

Il valore `70800 ms` (`70,8s`, pari alla stima WPM sul transcript di 177 parole a 150 parole/min!) è stato trasformato per errore in un **trim editoriale obbligatorio** attraverso tre passaggi:

1. **`internal/capabilities/scripts/contract/model_values.go:122-143` (`ClipReference.AssetDuration`):**
   ```go
   switch c.DurationSource {
   ...
   default:
       // Legacy unprovenanced value: known but not a fresh probe.
       return kernelasset.ProviderDuration(us)
   }
   ```
   Un valore `c.Duration` / `c.DurationUS` **privo di provenienza certificata** (`DurationSource == ""`, es. stima testuale o default di binding) viene marcato come `ProviderDuration`, per cui `assetDuration.Known()` restituisce **`true`**!
2. **`internal/capabilities/scripts/workunits/scene_fixed_sections.go:130-175` (`ApplySegmentNoVoiceoverScenes`):**
   ```go
   durationMS := segment.DurationMS
   playbackDurationKnown := durationMS > 0
   ...
   if durationMS <= 0 && len(clips) > 0 && clips[0] != nil {
       if assetDuration := clips[0].AssetDuration(); assetDuration.Known() {
           durationMS = assetDuration.DurationUS / 1000
           playbackDurationKnown = durationMS > 0
       }
   }
   ...
   playbackOutMS := int64(0)
   if playbackDurationKnown {
       playbackOutMS = durationMS
   }
   scene.FixedPlayback = &scriptpkg.FixedPlaybackPolicy{
       AudioMode:   scriptpkg.FixedPlaybackOriginalClip,
       SourceInMS:  0,
       SourceOutMS: playbackOutMS, // <-- diventa 70800 anziché 0!
   }
   ```
   Anche quando il chiamante **non** ha chiesto alcun trim (`segment.DurationMS == 0`), `ApplySegmentNoVoiceoverScenes` copia `assetDuration` dentro `FixedPlayback.SourceOutMS` (`70800`), perdendo la distinzione tra *"trim richiesto dall'utente"* e *"usa l'intera clip"*.
3. **`internal/capabilities/scripts/clips/audio_prepare.go:343-349` (`ApplyFixedPlaybackWindow`):**
   - Quando `playback.SourceOutMS == 0`, usa correttamente la durata fisica reale (`endUS = sourceDurationUS`, riga `344-346`).
   - Ma poiché `SourceOutMS` è stato sovrascritto a `70800`, interpreta `[0, 70800]ms` come finestra esplicita e abortisce l'intero job perché `70800 > 49003`!
4. **Assenza di check in `/api/script/preflight` (`internal/capabilities/scripts/media_preflight.go:432-440`):**
   - Se invece un chiamante specifica davvero un `segment.DurationMS` esplicito superiore alla durata catalogo dell'asset (es. `duration_ms: 60000` su clip da `49002`), il preflight dei segmenti body `no_voiceover` non lo blocca prima del submit.

---

## 3. Piano di Risoluzione Strutturale Completo

### Passo 1 — Separare rigorosamente il trim esplicito dal sentinel "intera clip" (`SourceOutMS = 0`)
In `internal/capabilities/scripts/workunits/scene_fixed_sections.go` (`ApplySegmentNoVoiceoverScenes`):
1. `playbackOutMS` (`FixedPlayback.SourceOutMS` e `clip.SourceOutMS`) deve essere `> 0` **esclusivamente quando il chiamante ha dichiarato un trim esplicito sul segmento** (`segment.DurationMS > 0`).
2. Quando `segment.DurationMS <= 0`:
   - `playbackOutMS` resta **`0`** (il sentinel canonico *"usa l'intera durata fisica certificata dal probe audio/video in `ApplyFixedPlaybackWindow`"*);
   - per l'ordinamento provvisorio della scena prima del probe fisico (`scene.DurationMS`), usare la durata dell'asset **solo** se `assetDuration.Source == kernelasset.DurationProbe` (o catalogo verificato), e in ogni caso lasciare `FixedPlayback.SourceOutMS = 0` finché `ApplyFixedPlaybackWindow` + `RebuildFixedMediaTiming` non sigillano la durata reale dai byte estratti.

### Passo 2 — Non trattare durate senza `DurationSource` come `ProviderDuration`
In `internal/capabilities/scripts/contract/model_values.go:133-143`:
- Se `c.DurationSource == ""` (nessuna provenienza dichiarata), restituire `kernelasset.UnknownDuration()` (o introdurre una distinzione esplicita tra durata misurata/catalogo e stima WPM) verificando che nessun caller legacy si appoggi a `Known()` per stime testuali.

### Passo 3 — Validare in `/api/script/preflight` sia i trim espliciti sia le scene finali prive di clip
In `internal/capabilities/scripts/media_preflight.go`:
1. Includere nel controllo preflight fixed-media tutti i segmenti `script_params.segments[]` con `no_voiceover: true` e `duration_ms > 0`: se `source_in_ms + duration_ms > resolvedCatalogDurationMS`, rifiutare subito in preflight con `segment_id`, `asset_id`, range richiesto e durata certificata.
2. Nello stesso preflight, se `final_job: true` e modalità `clips` (senza stock), rifiutare subito segmenti narrativi/epiloghi in coda al timeline privi sia di `clip_ids` propri sia di un `outro` successivo (prevenendo anche il fallimento tardivo `has no certified rendered clip` osservato su `v1`).

---

## 4. Test e Criteri di Accettazione

1. **Unit Test (`internal/capabilities/scripts/workunits/` e `internal/capabilities/scripts/clips/`):**
   - Una scena `no_voiceover: true` con `segment.DurationMS == 0`, `clip.Duration == 70.8` (senza `DurationProbe`) e file fisico da `49.002 ms` mantiene `FixedPlayback.SourceOutMS == 0` in `ApplySegmentNoVoiceoverScenes` e viene sigillata esattamente a `49.002 ms` in `ApplyFixedPlaybackWindow` senza errori.
   - Una scena `no_voiceover: true` con `segment.DurationMS == 60000` esplicito su asset da `49.002 ms` viene **rifiutata già da `/api/script/preflight`** con HTTP 200 `ok: false` (prima di spendere LLM/TTS/render).
2. **Verifica live:**
   - Il payload `v6` privato del workaround `duration_ms: 49002` su `clip-originale-21` supera sia preflight sia `COMPILING_AUDIO` usando i `49.002 ms` reali dell'asset.
