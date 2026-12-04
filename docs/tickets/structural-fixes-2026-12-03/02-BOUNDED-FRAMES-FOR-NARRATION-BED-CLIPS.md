# Ticket 02 — Eliminare il doppio render GPU integrale delle clip usate come tappeto visivo (`contesto-*` + `clip-originale-*`)

**Data:** 2026-12-03
**Priorità:** **P1** — dimezza il carico GPU Chronon3d sulle scene introduttive dei longform a clip
**Stato:** IMPLEMENTATO — test locali verdi (finestra limitata + coalescing multi-scena); riduzione GPU live pendente (vedi [09-IMPLEMENTATION-STATUS-2026-12-03.md](./09-IMPLEMENTATION-STATUS-2026-12-03.md))
**Repository coinvolti:** `refactored/` (PipelineGen), `RenderingGen/`
**Impatto stimato:** **-35% / -50% sul tempo GPU di `RENDERING_VIDEO`** nei longform con coppie `contesto-N` (voce breve) + `clip-originale-N` (clip integrale sottotitolata).

---

## 1. Problema ed Evidenza Misurata (2026-12-03)

Nei job longform strutturati a coppie `contesto-N` (introduzione parlata di 15–24 parole = ~5–8 secondi senza sottotitoli della clip) seguita da `clip-originale-N` (clip integrale di 45–90 secondi con sottotitoli ASS bruciati), **`Chronon3d` renderizza la stessa clip sorgente DUE volte per l'intera durata fisica**.

Evidenza dai log `renderinggen-worker.service` su `gratteri-de-gennaro-v8-20261203` (2026-12-03 16:31–16:37 UTC):

| Clip | Variante 1 (`clip-originale-*`, CON sottotitoli ASS) | Variante 2 (`contesto-*`, SENZA sottotitoli ASS) | Frame effettivamente usati da `contesto-*` | Spreco GPU sulla Variante 2 |
|---|---|---|---|---|
| `7BVZlFKYz3k_main_10_part01` (48s = `1.152` frame) | `44,0s` GPU (`:ass:cb02aaa961224071`) | **`32,0s` GPU** (`overlay-v6:e8b3971c...`, tutti i `1.152` frame!) | ~144–192 frame (6–8s) | **~85% dei frame renderizzati e poi buttati via** |
| `7BVZlFKYz3k_main_10_part02` (50s = `1.200` frame) | `42,3s` GPU (`:ass:0e74ce0efc01e80a`) | **`27,7s` GPU** (`overlay-v6:26e83f2a...`, tutti i `1.200` frame!) | ~144–192 frame (6–8s) | **~85% dei frame renderizzati e poi buttati via** |

Moltiplicato per 20–30 clip in un episodio da 40 minuti, Chronon3d renderizza migliaia di frame 1080p con blur + scanlines + chromatic aberration che non finiranno mai nella timeline finale.

---

## 2. Causa Radice (verificata nel codice)

1. Quando `contesto-N` dichiara `clip_ids: ["<clip>"]` (o eredita la clip successiva via `nextCertifiedClipVisual` in `internal/capabilities/scripts/finaljob/final_job_payload_builder.go:383-407`), la pipeline di localizzazione vede due unità con policy sottotitoli diversa:
   - `clip-originale-N`: `subtitles.enabled = true` → piano con layer ASS (`:ass:<hash>`);
   - `contesto-N`: scena narrata dal voiceover → sottotitoli del parlato originale soppressi per non sovrapporli alla voce narrante → piano senza layer ASS.
2. Tuttavia, il compilatore di `ClipRenderPlanV1` (`internal/capabilities/localization` / `internal/capabilities/scripts/renderunits`) **non limita `duration_frames` della variante senza ASS alla durata già sigillata del voiceover di `contesto-N`** (`scene.DurationUS`, nota già alla fine di `scene_ready_wait` prima che parta il render!): invia a `RenderingGen` l'intera durata sorgente della clip.
3. Solo alla fine, `final_job_payload_builder.go` / `SegmentPreparer` taglia via tutto ciò che eccede `segment.DurationUS`.

---

## 3. Piano di Risoluzione Strutturale Completo

### Passo 1 — Propagare la finestra temporale effettiva alle render unit di copertura (`narration` su clip)
1. In `internal/capabilities/scripts/renderunits/` e nell'enqueuer dei render localizzati (`internal/app/wiring/localizedrender/`):
   - Dopo `scene_ready_wait`, la durata canonica del voiceover di `contesto-N` (`scene.DurationUS`) è già deterministica e sigillata.
   - Se una render unit appartiene a una scena narrata (`!scene.ExecutionMode.IsFixedMedia()`) e `scene.DurationUS < clipSourceDurationUS`:
     - Calcolare `requiredFrames = ceil(scene.DurationUS * 24 / 1_000_000)`.
     - Opzionalmente arrotondare `requiredFrames` al multiplo superiore di `48` frame (2s, confine di GOP) così il render resta allineato alla griglia GOP e cache-friendly, con cap a `sourceFrames`.
     - Passare `MaxDurationFrames = requiredFrames` (o `SourceOutMS`) nel `ClipRenderPlanV1` e includerlo nella chiave `plan_revision` (`:frames-<N>`), così non può mai collidere in cache con un uso full-length della stessa clip senza sottotitoli.

### Passo 2 — Rispettare `DurationFrames` in `MapClipPlanToOverlayPlan` (`internal/platform/renderinggen/`)
1. Quando `ClipRenderPlanV1` specifica un `DurationFrames` esplicito inferiore alla durata sorgente, mappare `Canvas.DurationFrames` esattamente a quel valore (e se combinato col Ticket 01, quando `requiredFrames == exactSceneFrames` per un singolo `contesto-N`, l'artefatto entra direttamente in `finalJobSourceIsExactPreparedFragment` → **`reused` a 0 ms** senza nemmeno il `-c copy`!).
2. Se due scene narrate diverse chiedono la stessa clip senza sottotitoli (es. 6s e 9s), il coalescer per `(clip_id, lang, overlay_spec_without_duration)` prende `max(requiredFrames)` delle scene richiedenti nella run, facendo **un solo render GPU** della lunghezza massima effettivamente usata (9s invece di 50s).

---

## 4. Test e Criteri di Accettazione

1. **Unit Test (`internal/capabilities/scripts/renderunits/` e `internal/platform/renderinggen/`):**
   - Una scena `contesto-01` con voiceover di `6.200 ms` legata a una clip sorgente da `50.000 ms` genera un `ClipRenderPlanV1` senza ASS di `149` frame (o `192` frame se allineato a GOP 48), mai `1.200` frame.
   - La scena `clip-originale-01` (`no_voiceover: true`) sulla stessa clip mantiene i suoi `1.200` frame completi con ASS.
   - Due scene narrate sulla stessa clip senza ASS (6s e 10s) vengono coalesciate in un unico job `RenderingGen` da 10s.
2. **Verifica live:**
   - Su un longform da 23 clip, i frame totali renderizzati da `Chronon3d` sulle unità prive di `:ass:` scendono di **≥ 75%**, e il tempo totale dello stage `RENDERING_VIDEO` scende di **≥ 35%**.
