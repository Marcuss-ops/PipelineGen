# 22 — Il font dei sottotitoli richiesto non è quello rasterizzato, e le lane non condividono una famiglia

**Data:** 2026-12-06
**Area:** `internal/kernel/script/output_spec_fonts.go`, `internal/platform/renderinggen`
**Impatto:** medio — il payload dichiara un font che il video non usa, e una
richiesta di "una sola famiglia" non è realizzabile senza saperlo
**Stato:** risolto (2026-12-06)

## Sintomo

Il payload dichiarava `output.render.subtitles.style.font: "inter"`, ma il burn
rasterizza `Montserrat-Bold.ttf`:

```go
// SubtitleFontAssetForStyle: ogni font che non contiene "poppins" brucia Montserrat.
if style != nil && strings.Contains(strings.ToLower(style.Font), "poppins") {
    return SubtitleFontAssetPoppins
}
return SubtitleFontAssetMontserrat
```

Quindi nel video convivono **due** famiglie pur avendone richiesta una sola:

| Lane | Famiglia dichiarata | Famiglia rasterizzata |
|---|---|---|
| Overlay (frasi, numeri, citazioni, card entità, caption immagini) | `playfair_display_italic` | `playfair_display_italic` |
| Sottotitoli burn (intro) | `inter` | `Montserrat-Bold` |

Un `overlay_style.font_family` non può rimediare: la lane burn accetta solo i
due asset spediti (`Montserrat`, `Poppins`), mentre l'elenco chiuso degli
overlay non include `montserrat`. L'unica famiglia comune è `Poppins`.

## Causa

La proiezione è totale e volutamente silenziosa (`SubtitleFontAssetForStyle`
mappa qualunque nome su uno dei due file), ma il payload non viene né
normalizzato né avvisato. Un valore accettato (`inter`) diventa quindi una
dichiarazione falsa nel piano: chi legge `render.subtitles.style.font` crede
di aver scelto Inter.

## Fix proposto

1. **Normalizzare in fase di build del payload:** se il font richiesto non è
   uno dei due asset burn, riscriverlo sul valore effettivo e registrare la
   sostituzione nel risultato (campo `subtitle_font_source: "substituted"`).
2. **Oppure rifiutare** il valore con un errore che nomini l'asset
   rasterizzato (`font inter non è burnable: usa poppins o montserrat`).
3. **Se serve una sola famiglia su tutto il video**, esporre un default
   run-level che scelga `poppins` sia per `overlay_style.font_family` sia per
   `subtitles.style.font`, invece di lasciare la scelta a due liste disgiunte.

## Verifica

- Piano r5: `paths(scalars) as $p | select(($p[-1])=="font")` → solo
  `job.payload.items.0.output.render.subtitles.style.font = inter`.
- Piano r5: tutti gli overlay `font_family = playfair_display_italic`
  (140 occorrenze), `caption_font_family = playfair_display_italic` (32).
- `internal/kernel/script/output_spec_fonts.go` e `output_spec_fonts_test.go`
  pinnano la proiezione: il comportamento è voluto, manca solo la parte
  dichiarativa.

## Correzione applicata (2026-12-06)

Il sintomo originale (`inter` → Montserrat) era già superato dal mapper: la
tabella `fontAssetByFamily` in `clip_plan_mapper.go` risolve `inter` su
`font-inter`, `inter_bold` su `font-inter-bold` e le altre famiglie bundle sui
loro file. Restava il difetto dichiarativo: nessun gate accettava o rifiutava il
font prima del render, e il vocabolario del kernel non era pinnato a quello del
renderer.

- `kernel/script/output_spec_fonts.go`: nuova
  `BurnableSubtitleFontFamilies` + `IsBurnableSubtitleFont`, con la stessa
  normalizzazione (`_`, `-`, spazi, case) del mapper.
- `payloadcheck.SubmissionErrors`: `SUBTITLE_FONT_NOT_BURNABLE` nomina il font e
  l'elenco dei valori risolvibili; un `inter`/`inter_bold` valido passa.
- `renderinggen/clip_plan_mapper_font_test.go`:
  `TestSubtitleFontVocabularyMatchesKernel` pinna i due vocabolari in entrambe
  le direzioni.
- Il vocabolario burn resta quello del renderer; `SubtitleFontAssetForStyle`
  continua a modellare solo i due asset con copertura dichiarata (Montserrat e
  Poppins) per la guardia Cirillico. Un run Cirillico deve quindi scegliere una
  di quelle due famiglie.

Test: `TestSubmissionErrorsRejectsUnburnableSubtitleFont`,
`TestSubmissionErrorsAcceptsBurnableSubtitleFonts`,
`TestSubtitleFontVocabularyMatchesKernel`.
