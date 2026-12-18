# 05 — [P0] Sottotitoli su massimo 2 righe reali (CR-05 / PipelineGen #150)

**Commit:** PipelineGen `9c6ee83a7`.

**Stato:** RISOLTO lato Producer (verificato con test); visual GPU da certificare
nel ticket 10.
**Area:** `internal/capabilities/assets/texttracks`, `internal/capabilities/cliprender/adapters`,
`internal/platform/fontface`, `internal/kernel/script`.

## Sintomo
Alcuni frame mostravano 4–5 righe di sottotitolo invece delle massime 2, con
testo che usciva dalla safe area o si sovrapponeva alla caption successiva.
Su frasi lunghe o parlato veloce il numero di righe dipendeva da un budget
fisso di caratteri (40) invece che dalla larghezza reale del font.

## Causa radice (per filo e per segno)
1. `internal/capabilities/assets/texttracks/shortform_cues.go` usava
   `assWrapChars = 40` e `wrapASSTextBounded`: il wrapping era cieco a font e
   corpo, quindi un font largo o un corpo grande produceva 3+ righe reali.
2. `splitCue` decideva quante cue generare con lo stesso criterio a caratteri;
   una cue poteva eccedere le 2 righe e veniva "raddoppiata" in modo incoerente.
3. `ass_materializer.go` scriveva il testo con `\N` senza un controllo finale
   sul numero di righe prodotte; `ValidateASSContent` non rifiutava >2 righe.
4. La cache ASS durevole non veniva invalidata al cambio dell'algoritmo:
   `ASSCompilerVersion` restava `ass-compiler-v2`.
5. `cliprender_plan.go` compilava le cue senza passare canvas/box reali e
   riusava un artefatto cache anche se la versione del compilatore differiva.

## Fix completo (implementato)
- **Registry metriche reali** (`internal/platform/fontface/fontface.go`):
  `MeasureLine` usa le advance sfnt reali del file TTF; `WrapToWidth` spezza
  solo su spazi, non taglia né perde parole, e segnala overflow se una singola
  parola supera la larghezza del box (fail-closed).
- **Layout sottotitoli** (`internal/capabilities/assets/texttracks/subtitle_layout.go`):
  `SubtitleLayout{CanvasWidth, CanvasHeight, SideMarginPX=120, FontFamily,
  FontSizePX, MaxLines=2}`; `BoxWidthPX = canvasWidth - 2*sideMargin`;
  `Wrap` usa `fontface.WrapToWidth`; `DefaultSubtitleLayout()` 1920×1080
  Montserrat 58; supporta canvas verticale 1080×1920 nei test.
- **Policy pixel** (`shortform_cues.go`): `ShortFormPolicy.Layout` usato da
  `wrapLines`, `fits`, `chunkText`, `needsSplit`; nuova soglia
  `maxSingleLineDwellMs = 3000` per non spezzare una riga singola che resta
  leggibile; fallback a caratteri solo per lane non-clip.
- **ASS** (`ass_materializer.go`): `CompileASSContentWithStyleAndCanvas` fa lo
  split con layout pixel, fallisce se una cue non entra in 2 righe senza
  tagliare parole, scrive `\N`; `scanASS`/`ValidateASSContent` rifiutano
  qualsiasi `Dialogue` che renda >2 righe; allineamento bottom-center (`2`)
  con margini laterali dal box.
- **ClipRender** (`internal/capabilities/cliprender/adapters/cliprender_plan.go`,
  `cliprender/subtitle.go`, `async_worker.go`): il canvas viene derivato da
  `Output.Width/Height`, il layout è passato alla compilazione, e il riuso
  cache richiede anche `GeneratorVersion == CompilerVersion`.
- **Cache**: `ASSCompilerVersion = "ass-compiler-v3"` in
  `texttracks/subtitle_identity.go`; gli artefatti v2 vengono ricalcolati.

## Regole non negoziabili — verifica
| Regola | Implementazione | Test |
|---|---|---|
| Max 2 righe per frame | `MaxLines=2`, gate ASS | `TestPixelLayoutNeverExceedsTwoRealLines`, `TestPixelLayoutRejectsThreeLineDialogue` |
| Una sola caption attiva / nessuna sovrapposizione | split cue con intervalli contigui e non sovrapposti | stesso test (verifica `Start>=prev.End`), `TestSubtitleGateRejectsOverlappingCues` |
| Sempre bottom-center | Alignment ASS `2` + box `Y` nella banda bassa | `TestPixelLayoutNeverExceedsTwoRealLines`, `TestSubtitleGateRejectsOutOfCanvasAndNotBottom` |
| Segmentazione a pixel reali, non 40 caratteri | `fontface.MeasureLine/WrapToWidth` | `TestPixelLayoutVerticalBoxSplitsMoreThanHorizontal`, `TestPixelLayoutNeverExceedsTwoRealLines` (8 font × 2 orientamenti) |
| Nessuna parola tagliata o persa | `WrapToWidth` + ricostruzione parole | test confronto parole normalizzate prima/dopo |
| Fail-closed su parola troppo larga | errore esplicito | `TestPixelLayoutFailsClosedOnUnbreakableOverwideWord` |
| Supporto font e preset personalizzati | layout derivato da `FontFamily`/`FontSizePX` | test multi-font; preset testati in 07 |
| Nessuna duplicazione su clip già sottotitolate | guard strutturale RG (no cue duplicate/overlap) | ticket 06; OCR burned-in fuori scope |

## Residui e passi per chiudere del tutto
1. Il payload `clip.render` rifiuta ancora output verticale (`validateOutput`:
   `width > height` richiesto). Se serve verticale via ClipRender, rimuovere
   quel vincolo con test dedicato e allineare RenderingGen (non fatto qui per
   non cambiare il contratto YouTube orizzontale).
2. Certificazione visiva reale su GPU: eseguire i 4 casi della lista test
   (frase lunga/parlato veloce, tutti i font, orizzontale+verticale, con/senza
   plate) e allegare frame campione + conteggio righe = 2 al ticket 10.
3. Purge degli artefatti ASS v2 eventualmente presenti in object store: il
   riuso è già bloccato dalla versione, ma una verifica `subtitle_artifacts`
   con `compiler_version=v2` va fatta in fase di certificazione.

## Comandi di verifica
```bash
cd refactored
go test ./internal/platform/fontface/ \
  ./internal/capabilities/assets/texttracks/ \
  ./internal/capabilities/cliprender/adapters/ \
  ./internal/capabilities/cliprender/
```
