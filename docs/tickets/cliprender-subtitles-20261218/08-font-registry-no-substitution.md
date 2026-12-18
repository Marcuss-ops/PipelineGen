# 08 — [P0] Font veri: registry unico, SHA-256, coverage glifi, nessuna sostituzione (PipelineGen #147)

**Commit:** PipelineGen `9c6ee83a7`; RenderingGen `0a6f085`.

**Stato:** PARZIALE — registry, mapping, materializzazione e bundle RG fatti e
testati; i 26 TTF runtime del bundle RG e le licenze disponibili sono stati
aggiunti allo staging Chronon3D. Restano build/deploy e certificazione render
reale (ticket 10).
**Area:** `internal/platform/fontface/` (nuovo),
`internal/platform/renderinggen/{font_assets,clip_plan_mapper,clip_plan_assets}.go`,
`internal/kernel/script/output_spec_fonts.go`, `assets/fonts/`,
RenderingGen `assets/fonts` + `internal/overlay/official_presets.go`,
`Chronon3d/assets/fonts`.

## Sintomo
Famiglie richieste come Impact, Anton, Bebas Neue o Roboto venivano
silenziosamente sostituite con `Montserrat Bold`: il render riusciva ma il font
era sbagliato. Solo Poppins e Montserrat venivano materializzati; il bundle
RenderingGen non conteneva le altre famiglie (errore "missing from the
editorial_v1 bundle" per le famiglie non presenti). Non c'era verifica SHA né
controllo glifi (rischio tofu su cirillico).

## Causa radice
- `clip_plan_mapper.go:fontAssetByFamily`: tabella di sostituzione legacy.
- `clip_plan_assets.go`: whitelist Poppins/Montserrat.
- Nessun owner unico di file/peso/SHA/coverage: preset, mapper e bundle
  potevano divergere.
- `output_spec_fonts.go`: coverage dichiarata a mano, non verificata sul cmap.

## Fix completo (implementato)
1. **Registry unico** `internal/platform/fontface/fontface.go`:
   - voce con `ID`, `Family`, `Weight`, `Italic`, `File`, `SHA256`, `Aliases`,
     `Scripts` (Latin/Cyrillic);
   - `Resolve` verifica l'esistenza del file, il **SHA-256 pinnato** e la
     copertura reale delle script dichiarate sul cmap del font; errore se
     manca o diverge (mai fallback silenzioso);
   - `LookupID/Family/File`, `ZeroGlyphs`, `Coverage`, `MeasureLine`,
     `WrapToWidth` (metriche sfnt reali), `Reset` per i test;
   - discovery dell'asset root via `PIPELINEGEN_ASSET_ROOT`.
2. **Font aggiunti e pinnati** in `assets/fonts/`:
   Anton-Regular.ttf (`a4ba3a92…`), BebasNeue-Regular.ttf (`08e46238…`),
   Roboto-Bold.ttf (`61f89f8d…`), Impact.ttf (`d8bbdb72…`) con relative
   licenze OFL/LICENSE.
3. **Mapper** (`clip_plan_mapper.go`): `impact→font-impact`,
   `anton→font-anton`, `bebas/bebas neue→font-bebas-neue`,
   `roboto/roboto bold→font-roboto-bold`; test
   `TestFontAssetIDResolvesLegacyPresetFacesToRealFiles`.
4. **Materializzazione** (`clip_plan_assets.go`): ogni famiglia burnable
   risolve il proprio file via `fontAssetID` + `ResolveFontAsset`, non solo
   Poppins/Montserrat.
5. **Coverage** (`output_spec_fonts.go`): costanti per ogni faccia spedita,
   mapping famiglia esaustivo (case/underscore/dash fold), script per file
   reale; `ValidateSubtitleFontResolvable`, `IsBurnableSubtitleFont`,
   `SubtitleFontAssetForStyle`, `FontCoversScript`.
6. **Copertura glifi verificata** con programma Go temporaneo sul cmap reale:
   Cirillico true per DejaVu, Google Sans, Impact, Inter, Manrope, Montserrat,
   Oswald, Playfair, Roboto, SF Pro; false per Anton, Bebas, Poppins, DM Sans,
   Sora, Urbanist, Outfit, Plus Jakarta, Instrument Sans, Space Grotesk,
   Bricolage, Abril, Changa One, DM Serif. I test kernel/script riflettono la
   realtà (Impact/Roboto cirillico, Anton sostituito da un font cirillico nei
   test di copertura).
7. **Bundle RenderingGen**: copiati i TTF nel bundle
   `RenderingGen/renderinggen/assets/fonts` (31 file) e aggiunte 18 famiglie a
   `runtimeFontsByFamily`; il test sui duplicati ha richiesto di rimuovere
   l'alias `montserrat_bold` (stesso file di `montserrat`).
8. **Chronon3D**: copiati i TTF mancanti in `Chronon3d/assets/fonts/`
   (Anton, Bebas, Impact, Roboto-Bold e gli altri del registry).
   `materializeBuiltinFonts` embedda `assets/fonts/*.ttf`.

## Famiglie utente richieste — stato
| Famiglia | Registry | File reale | Cyrillic |
|---|---|---|---|
| Poppins (Regular/Bold) | sì (Bold spedito) | `Poppins-Bold.ttf` | no |
| Montserrat / Montserrat Bold | sì | `Montserrat-Bold.ttf` | sì |
| Inter / Inter Bold | sì | `Inter.ttf`, `Inter-Bold.ttf` | sì |
| Manrope | sì | `Manrope.ttf` | sì |
| Oswald | sì | `Oswald.ttf` | sì |
| DM Sans | sì | `DM-Sans.ttf` | no |
| Outfit | sì | `Outfit.ttf` | no |
| Sora | sì | `Sora.ttf` | no |
| Urbanist | sì | `Urbanist.ttf` | no |
| Space Grotesk | sì | `Space-Grotesk.ttf` | no |
| Bricolage Grotesque | sì | `Bricolage-Grotesque.ttf` | no |
| Playfair Display Italic | sì | `PlayfairDisplay-Italic.ttf` | sì |
| Abril Fatface | sì | `AbrilFatface-Regular.ttf` | no |
| Instrument Sans | sì | `Instrument-Sans.ttf` | no |
| Plus Jakarta Sans | sì | `Plus-Jakarta-Sans.ttf` | no |
| Changa One | sì | `Changa-One.ttf` | no |
| DM Serif Display (+Italic) | sì | `DM-Serif-Display*.ttf` | no |
| Impact / Anton / Bebas Neue / Roboto | sì (ex sostituiti) | file reali | Impact/Roboto sì; Anton/Bebas no |
| SF Pro Display (pesi) | sì | `.otf` in `assets/fonts` | sì |

Nota: `assets.Fonts` embedda solo `fonts/*.ttf`, quindi SF Pro `.otf` non è nel
bundle RG: se una richiesta ClipRender vuole SF Pro come sottotitolo burn, va
aggiunto `fonts/*.otf` all'embed o convertita la famiglia. Aggiungere test.

## Residui e passi per chiudere
1. **Deploy immagine worker/Chronon**: ricostruire l'immagine RenderingGen con i
   nuovi TTF embeddati e verificare su worker 57 che
   `materializeBuiltinFonts` trovi ogni famiglia (`RuntimeFontAssets`).
2. **SF Pro / OTF**: decidere se supportarla nel burn ClipRender; se sì,
   estendere `//go:embed fonts/*.ttf fonts/*.otf` e i test bundle.
3. **Test di render reale per ogni famiglia** (lista ticket 10): produrre un
   frame per famiglia con lo stesso testo, verificare che il glifo non sia tofu
   e che l'hash del font usato corrisponda a quello registry.
4. **Weight**: oggi ogni famiglia spedita ha un solo peso (es. Poppins Bold,
   Roboto Bold). Richieste di weight diversi vanno rifiutate o mappate a una
   faccia reale pinnata, mai sintetizzate in silenzio.

## Comandi di verifica
```bash
cd refactored
go test ./internal/platform/fontface/ -v
go test ./internal/kernel/script/ -run Font
go test ./internal/platform/renderinggen/ -run Font
cd ../RenderingGen/renderinggen && go test ./internal/processor/ -run "Font|Builtin"
```
