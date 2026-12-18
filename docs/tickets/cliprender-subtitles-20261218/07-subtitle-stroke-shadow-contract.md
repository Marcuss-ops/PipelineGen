# 07 — [P0] Contratto unico stroke/shadow sottotitoli (CR-07 / PipelineGen #151)

**Commit:** PipelineGen `9c6ee83a7`.

**Stato:** RISOLTO lato contratto, preset e test; verifica visiva su frame
reali demandata al ticket 10 (GPU bloccata).
**Area:** `internal/kernel/script/subtitle_presets.go`,
`internal/capabilities/cliprender/request_overlay_text_style.go`,
`internal/platform/renderinggen/clip_plan_mapper.go`,
`internal/capabilities/assets/texttracks/ass_materializer.go`,
RenderingGen `internal/overlay/style_geometry.go` + `subtitle_burn.go`.

## Sintomo
Lo stesso sottotitolo poteva uscire con bordo e ombra diversi a seconda di chi
lo generava:
- preset con outline 4.0 / 5.0 / 3.5 e shadow ASS 5/6;
- default ClipRender con shadow opacity 0.95, blur/offset diversi;
- il mapper Go introduceva una "derived keyline" quando mancava il bordo e
  rimpiazzava zeri espliciti con i default;
- il worker non inventava nulla (`style_geometry` fails closed), quindi la
  divergenza era tutta a monte e invisibile finché non si guardava il frame.

## Contratto canonico (unica fonte: `internal/kernel/script/subtitle_presets.go`)
| Parametro | Valore canonico | Costante |
|---|---|---|
| Testo | bianco `#FFFFFF` | preset / default |
| Bordo | nero `#000000`, 3.0 px a 1080p | `SubtitleDefaultStrokeColor`, `SubtitleDefaultStrokeWidth = 3.0` |
| Ombra colore | nero `#000000` | `SubtitleDefaultShadowColor` |
| Ombra opacità | **0.60** (ASS BackColour `&H66……`) | `SubtitleDefaultShadowOpacity = 0.60` |
| Ombra blur | 6.0 px | `SubtitleDefaultShadowBlurPX = 6.0` |
| Ombra offset | X 2.0 px, Y 3.0 px | `SubtitleDefaultShadowOffsetX/Y` |

`DefaultSubtitleStroke()` e `DefaultSubtitleShadow()` espongono i blocchi;
ogni preset (`shorts-v1`, `poppins`, `oswald`, `impact`, `anton`, `bebas`,
`roboto`, `subs-young*`, `matt-damon-benchmark-v1-poppins`) è normalizzato a
outline 3.0 e shadow 3, con proiezione che emette sempre il blocco ombra.
Gli zeri espliciti sono una scelta del chiamante e vengono rispettati.

## Fix completo (implementato)
1. **Costanti + preset** (`subtitle_presets.go`): costanti canoniche, default
   shadow 60%, outline preset uniformato a 3.0, ASSShadow 3.
2. **Default ClipRender** (`request_overlay_text_style.go`): usa le costanti
   canoniche (shadow 60%, blur 6, offset 2/3, stroke 3).
3. **Mapper** (`clip_plan_mapper.go`): `marshalStyle` trasporta stroke/shadow
   verbatim, inclusi zeri espliciti; rimossa la derived keyline e il
   re-default. Test: `TestMapClipPlanToOverlayPlan_ShadowIsCarriedVerbatim`,
   `TestExplicitZeroStrokeStaysZero`.
4. **Writer ASS** (`ass_materializer.go`): `writeASSStyleBlockWithStyle` usa
   `>= 0` per outline e shadow offset (0 resta 0), converte opacità in alpha
   ASS con `assShadowAlphaOctet` (0.60 → `66`, 1.0 → `00`, 0 → `FF`) e scrive
   `BackColour` reale dal colore/opacità ombra.
5. **Test**:
   - `TestResolveFontPreset_SharesCanonicalStrokeAndShadow` (tutti i preset);
   - `TestCompileASSContent_PoppinsPresetStrongerShadow` (riga stile canonica);
   - `TestCompileASSContent_ExplicitZeroStrokeAndShadowStayZero` (0/0/FF);
   - `TestCompileASSContent_CustomShadowOpacityEncodesAlpha` (1.0 → 00);
   - test mapper aggiornati/aggiunti in `internal/platform/renderinggen`.

## Residui e passi per chiudere del tutto
1. **Frame visivi sotto NVENC**: eseguire render reali con sfondo chiaro e
   scuro, con/senza plate, e misurare nei frame che bordo/ombra corrispondano
   al contratto (differenza pixel attesa: bordo 3 px nero, ombra 60% offset
   2/3). Il test automatico richiede GPU + campionamento frame; va nel ticket 10.
2. **Chronon3D**: verificare che il lowering Chronon usi `BackColour` ASS come
   alpha ombra e non applichi un default proprio; aggiungere test C++ se emerge
   una divergenza. Il worker RG oggi consuma lo stile verbatim e fallisce
   closed, quindi non inventa valori.
3. **Verticale**: offset/blur sono espressi a 1080p; se si abilita il verticale
   in ClipRender, scalare i valori in base all'altezza canvas e fissare test.

## Comandi di verifica
```bash
cd refactored
go test ./internal/kernel/script/ \
  ./internal/capabilities/assets/texttracks/ \
  ./internal/capabilities/cliprender/ \
  ./internal/platform/renderinggen/
```
