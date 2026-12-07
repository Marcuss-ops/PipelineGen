# 24 — Il font run-level non arrivava alle caption delle immagini

**Data:** 2026-12-06
**Area:** `internal/capabilities/scripts/overlayplan/overlay_plan_finalize.go`
**Impatto:** medio — "un solo font" impossibile: i nomi sotto i ritratti restavano
`playfair_display_italic` mentre tutto il resto seguiva il payload
**Stato:** RISOLTO

## Sintomo

Con `overlay_style.font_family: "poppins"` nel payload, il piano di r7 aveva:

```
font_family        = poppins  x190
font               = poppins  x3      (sottotitoli)
caption_font_family = playfair_display_italic  x32
```

Le 32 occorrenze sono le caption degli otto ritratti (Al Bano, Romina Power,
Tyrone Power, Linda Christian, Ylenia, Riccardo Fogli, Romina Jr., Papa
Giovanni Paolo II): il payload chiedeva una famiglia, il video ne mostrava due.

## Causa

`CaptionFontFamily` è un campo separato da `params.font_family`:
`applyTextStyleToItem`/`applyTextStyleToChainSegment` fondevano lo stile run-level
in `Params` e `Style`, ma non toccavano `caption_font_family`. Il planner Rust
scrive quel campo in `presentation.rs` (`caption_font_family =
PLAYFAIR_RUNTIME_FAMILY`, anche incondizionatamente nel ramo delle catene), e
nessuno lo sovrascriveva: la proiezione run-level si fermava al corpo della card.

Il caso peggiore era la frase con `phrase_family` lock: lì il run style viene
filtrato (`plannerPhraseStyleParams`) prima di arrivare alla caption, quindi una
correzione dentro gli `apply*` non bastava.

## Fix

`ApplyPayloadOverlayStyleToItems` proietta ora la famiglia run-level su
`caption_font_family` in un punto solo, `applyCaptionFamily` /
`applyCaptionFamilyToSegment`, eseguito una volta per item e per segmento
**prima** dei rami che possono fare `continue` e fuori dal lock della frase. Il
lock resta sovrano sulla tipografia della frase (Oswald per il display,
Playfair per l'editoriale), non sulla caption sotto un ritratto.

Il contenitore di una catena non disegna caption, ma porta anch'esso il campo nel
piano: viene allineato perché un piano con parti discordi è ciò che leggono gli
audit successivi.

## Verifica

- `go test ./internal/capabilities/scripts/overlayplan/ -count=1` PASS, incluso
  `TestApplyPayloadOverlayStyleProjectsRunFontOntoCaptions` (item con caption,
  item senza caption, segmento di catena, contenitore di catena, e payload che
  non sceglie famiglia → nessuna invenzione).
- Run r8 (`job_1796575276821088076_45fd0803`, SUCCEEDED): tutte le 8 caption
  visibili `poppins`; restavano 4 campi `playfair` sui soli contenitori di catena.
- Run r9 (`job_1796575900463181362_f38c1977`, SUCCEEDED, Drive
  `10a5tU7qFGMDFH4-Hf4R_pLuYioUZ8iz6`): `font_family = poppins` ×190,
  `caption_font_family = poppins` ×32, `font = poppins` ×3 — una sola famiglia
  in tutto il piano.
