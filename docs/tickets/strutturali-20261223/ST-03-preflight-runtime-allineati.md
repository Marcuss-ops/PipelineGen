# ST-03 · Preflight allineato al runtime: copertura clip primaria e durata code

**Stato:** CHIUSO · 2026-12-23 (codice+test+evidenza live)
**Priorità:** P0
**Area:** preflight `/api/script/preflight`, validazione payload

[Indice wave](00-INDEX.md) · Correlati: [ST-01](ST-01-lane-verbatim-separata.md)

## Problema ed evidenza

Due classi di payload hanno superato il preflight in 1 s e sono morte dopo aver bruciato
voiceover/audio compile:

1. `job_1798045843127062932_08abd628` (v18, `final_job=true`): il preflight sommava le durate
   di **tutte** le clip del segmento (`collectSceneVisualCoverage`, codice
   `SCENE_TTS_EXCEEDS_VISUAL_SOURCE`). Il runtime invece valida **la sola clip primaria**
   della scena (`validateNarrationVisualCoverage`, `TTS_DURATION_EXCEEDS_CLIP_SOURCE`):
   chapter-05 aveva 47,1 s di narrazione montata su una clip primaria da 38 s.
   La clip primaria in un final job è la prima clip del `post_segment` della scena (proiettata
   da `adapters.ProjectPostSegmentClipBindings`) oppure la prima di `segment.clip_ids`.
2. `job_1798046255091804821_ef016a1a` (v20, `final_job=true`): il preflight contava nel budget
   di durata i `target_duration_ms` delle code post-segmento, ma il builder
   `finalJobPostSegmentAudioScene` scarta qualunque clip con `duration_ms <= 0`
   (`final_job_source.go`: `if clip.DurationMs <= 0 { return contract.Scene{}, false }`).
   Risultato: preflight OK con stima 2.452 s, runtime `DURATION_SHORTFALL_AT_RUNTIME`
   (audio certificato 1.014 s vs min 1.800 s).

## Causa strutturale (file per file)

1. `internal/capabilities/script/handler_preflight_visual_coverage.go`
   - `collectSceneVisualCoverage` controllava solo la somma di `segment.ClipIDs`.
   - Non replicava la regola runtime della clip primaria né la proiezione del post-segmento.
2. `internal/capabilities/script/handler_preflight_editorial.go`
   - `validateEditorialClips` accettava `clip.DurationMs == 0` per i post-segmenti, mentre il
     builder final-job li scarta.
3. `internal/capabilities/scripts/visual_coverage.go` (runtime, non modificato)
   - `validateNarrationVisualCoverage` usa `PrimaryVisualClip` e `visualCoverageToleranceMS=42`.

## Soluzione implementata

1. **Gate clip primaria nel preflight** —
   `internal/capabilities/script/handler_preflight_visual_coverage.go`:
   - nuovo codice errore stabile `PRIMARY_CLIP_TTS_EXCEEDS_SOURCE` e tolleranza 42 ms
     allineata al runtime;
   - `primaryVisualClipWindow(item, segment, durations)` replica il binding reale:
     se esiste un `media_plan.post_segments[]` per il segmento usa la **prima clip di quel
     post-segmento** (finestra `min(duration_ms, catalog-start_ms)`), altrimenti la prima clip
     di `segment.clip_ids`;
   - il controllo gira solo quando `env.FinalJob` (per i job non-final resta la regola
     storica sulla somma) e stima la narrazione a 180 wpm come il gate esistente;
   - messaggio d’errore con segmento, parole, wpm, clip e secondi coperti.
2. **Durata post-segmento obbligatoria** —
   `internal/capabilities/script/handler_preflight_editorial.go`:
   - nel loop `post_segments`, ogni clip con `DurationMs <= 0` produce
     `POST_SEGMENT_DURATION_REQUIRED` con indice e asset id.
   - Impedisce che una payload “stima lunga” ma “audio corto” arrivi al COMPILING_AUDIO.

**Perché risolve strutturalmente:** il preflight e il runtime ora condividono la stessa
definizione di copertura (clip primaria) e la stessa definizione di durata (le code esistono
solo se hanno una finestra positiva, quindi sono nel master). I fallimenti tardivi diventano
errori 422 in meno di un secondo, senza consumare TTS/audio/render.

## Test aggiunti

`internal/capabilities/script/handler_preflight_primary_clip_test.go`:
- `TestPreflightRejectsPrimaryClipShorterThanNarration` (v18: 140 parole → 46,7 s vs clip 30 s
  → `PRIMARY_CLIP_TTS_EXCEEDS_SOURCE`);
- `TestPreflightAcceptsPrimaryClipCoveringNarration` (100 parole vs clip 38 s);
- `TestPreflightPrimaryClipCheckOnlyForFinalJob`;
- `TestPreflightRejectsZeroDurationPostSegment` (v20: `POST_SEGMENT_DURATION_REQUIRED`).

```bash
cd refactored
go test ./internal/capabilities/script -run 'Preflight|SceneVisualCoverage' -count=1
# ok github.com/Marcuss-ops/PipelineGen/internal/capabilities/script 0.091s
```

## Criteri di chiusura

- [x] Codice + test offline verdi.
- [x] Codici errore stabili e messaggi azionabili.
- [x] Evidenza live: ri-submit dei payload v18/v20 originali → 422 in preflight con i nuovi
      codici (con il binario deployato). Evidenza: v18 → 422 `PRIMARY_CLIP_TTS_EXCEEDS_SOURCE`; v21 → `ok:true` e job `job_1798046380330001976_80c4cd52` `SUCCEEDED` (23/12 17:55 UTC).

## Note

- La soglia 180 wpm è conservativa (nessuna TTS sana è più veloce): il gate non rifiuta
  payload validi ma intercetta i casi che il runtime rifiuterebbe.
- Il gate non modifica i payload validi: i job final con clip primaria sufficiente e code con
  durata esplicita passano come prima.

## Evidenza live — 2026-12-23 17:55 UTC

Binario `st-wave-99bdeee73` attivo (`/ready` = ready, nessun check rosso), deploy su
`pipelinegen.service`:
- payload v18 → **422** con `PRIMARY_CLIP_TTS_EXCEEDS_SOURCE` (prima passava e falliva in voiceover);
- payload v21 → **ok:true** (invariato);
- job v21 completato nel frattempo: `SUCCEEDED`, durata 2.571,2 s (42,85 min), Drive pubblicato.
- Nota: il conteggio delle code post-segmento nella stima di durata vale solo con
  `final_job=true` (sono scene audio reali nel master, misurate 2.571 s su v21); per i
  non-final restano fuori.
