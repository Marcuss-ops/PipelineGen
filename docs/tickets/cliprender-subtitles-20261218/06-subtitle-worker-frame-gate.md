# 06 — [P0] Gate frame sottotitoli prima di NVENC (CR-06 / RenderingGen #7)

**Commit:** RenderingGen `0a6f085`; PipelineGen `9c6ee83a7` (ticket).

**Stato:** PARZIALE — gate RenderingGen implementato e cablato in
`prepareSubtitles`; restano OCR burned-in e verifica lato Chronon3D.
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
1. **Chronon3D**: il motore C++ non ha ancora un controllo simmetrico prima
   dell'encode. Passi:
   - in `Chronon3d/apps/...` (render plan validator) verificare che ogni layer
     text abbia `\n` ≤ 1 (≤2 righe) e che il box stia nel canvas;
   - compilare Chronon3D (`./build-fast.sh`) e aggiungere test C++ in
     `Chronon3d/tests/text/` che rifiuti 3 righe e box fuori canvas;
   - rieseguire i test con `chronon3d_cli doctor --deep` su GPU libera.
   Il gate RenderingGen è già fail-closed, quindi Chronon è difesa in profondità.
2. **Burned-in duplicate guard**: oggi il gate impedisce cue duplicate/overlap
   nel piano, ma non rileva testo già impresso nei pixel della sorgente.
   Passi consigliati:
   - campionare 3–5 frame (inizio/metà/fine) dalla sorgente a 1920×1080;
   - ritagliare la banda sottotitoli (es. y 75–95%);
   - eseguire OCR con `tesseract` (presente su Producer: `/usr/bin/tesseract`)
     in modalità `--psm 7`/`6` e confrontare i token con il transcript;
   - se ≥2 frame contengono ≥2 parole del transcript nella banda, rifiutare il
     burn con codice `SUBTITLE_BURNED_IN_DUPLICATE` (o saltarlo se il payload
     chiede `suppress_if_burned`);
   - aggiungere test con clip fixture che ha testo impresso e clip pulita.
   Non è stato cablato nel hot path perché tesseract non è garantito
   nell'immagine worker e l'OCR va misurato in latenza (target <300 ms).
3. **Certificazione GPU**: allegare al ticket 10 l'output del gate su render
   reali con light leak + SFX + sottotitoli + font differenti.

## Comandi di verifica
```bash
cd RenderingGen/renderinggen
go test ./internal/overlay/ -run SubtitleGate -v
go test ./internal/processor/ -run "Font|Builtin|Subtitle"
go test ./internal/overlay/
```
