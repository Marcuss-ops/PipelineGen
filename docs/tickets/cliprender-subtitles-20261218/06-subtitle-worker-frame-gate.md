# 06 — [P0] Gate frame sottotitoli prima di NVENC (CR-06 / RenderingGen #7)

**Commit:** RenderingGen `0a6f085`; PipelineGen `9c6ee83a7` (ticket).

**Stato:** PARZIALE — gate RenderingGen implementato e cablato in `prepareSubtitles`; gate simmetrico Chronon3D **compilato e verde** (2026-12-19: `ctest -R chronon3d_c_abi_tests` 476/476 casi, incluso `test_render_plan_decoder_validation.cpp` del commit `f0f823f87a`; `chronon3d_cli_tests` 274/274 casi; gate osservato live nei log worker 2026-12-18 20:38 `lowered N ASS cues ... (gate: cues=29 max_lines=2 max_width=1211.6/1800px)`). Resta solo la certificazione GPU (ticket 10). Rilevamento burned-in OCR dichiarato FUORI SCOPE (decisione operatore 2026-12-18). **Evidenza build 2026-12-19:** `linux-video-test`: build `chronon3d_cli_tests` + `chronon3d_c_abi_tests` `-j 12` ok, ctest 100% passed.
**Repo:** RenderingGen (`renderinggen/internal/overlay/subtitle_frame_gate.go`,
`internal/processor/prepare_stages.go`) + Chronon3D.

## Sintomo
Il worker poteva consegnare a Chronon/NVENC un piano con:
- cue oltre 2 righe;
- cue fuori dalla safe area o fuori dalla banda bassa;
- due cue attive nello stesso frame (doppia caption);
- glifi mancanti (tofu) o font non parsabile;
- box troppo basso per il numero di righe richiesto.

## Causa radice
`overlay.BurnASSIntoPlanTyped` produceva i layer `subtitle_cue_*` e il worker
passava direttamente alla codifica: nessun controllo aggregato sul piano
finale. Le verifiche esistenti erano per-cue nella geometria, non un gate
unico fail-closed prima di NVENC.

## Fix completo (implementato)
Nuovo file `renderinggen/internal/overlay/subtitle_frame_gate.go`:
- `ValidateSubtitleBurn(plan *Plan, box SubtitleStyleBox, fontFile string) (SubtitleBurnReport, error)`
  eseguito **dopo** `BurnASSIntoPlanTyped` e **prima** di
  `rebuildPreparedPackage`/Chronon/NVENC in
  `internal/processor/prepare_stages.go:prepareSubtitles`.
- Controlli:
  1. box positivo e dentro il canvas (`X/Y >= 0`, `X+W <= canvas.W`, `Y+H <= canvas.H`);
  2. box nella banda bassa (`box.Y >= canvas.Height/2`) → bottom-center;
  3. font obbligatorio, parsato con sfnt (`captionFont`), altrimenti errore;
  4. ogni layer `subtitle_cue_*`: tipo `text`, testo non vuoto, split su `\n`
     con `len(lines) <= 2` (`MaxSubtitleLines`);
  5. altezza necessaria `ceil(lines * fontSize * 1.25) <= box.Height + 1`;
  6. larghezza reale di ogni riga con `measuredLineWidthErr` (stesso sfnt del
     font materializzato) `<= box.Width + 0.5`;
  7. copertura glifi rune per rune (`GlyphIndex != 0`), niente tofu;
  8. durata cue positiva e finestra dentro `canvas.DurationFrames`;
  9. almeno una cue presente se il burn è richiesto;
  10. cue ordinate per `StartFrame`: `cues[i].StartFrame >= cues[i-1].End` →
      una sola caption attiva per frame.
- Log del risultato (`cues`, `max_lines`, `max_width/box`) in `prepareSubtitles`.
- Test `renderinggen/internal/overlay/subtitle_frame_gate_test.go` (7 test):
  due righe valide, 3 righe rifiutate, overlap rifiutato, riga oltre box con
  metriche reali, glifo mancante (emoji), box fuori canvas / non bottom, font
  mancante / zero cue / box troppo basso.

## Residui e passi esatti per chiudere
1. **Chronon3D**: il gate C++ è stato aggiunto al decoder e copre righe,
   posizione nel canvas/metà inferiore, durata e overlap. Restano build,
   test mirati, commit e verifica del binario distribuito.
2. **Burned-in duplicate guard**: dichiarato FUORI SCOPE su richiesta operatore (2026-12-18): non serve OCR tesseract né rilevamento testo impresso. Resta solo il guard strutturale (niente cue duplicate/overlap).
3. **Certificazione GPU**: allegare al ticket 10 l'output del gate su render
   reali con light leak + SFX + sottotitoli + font differenti.

## Comandi di verifica
```bash
cd RenderingGen/renderinggen
go test ./internal/overlay/ -run SubtitleGate -v
go test ./internal/processor/ -run "Font|Builtin|Subtitle"
go test ./internal/overlay/
```
