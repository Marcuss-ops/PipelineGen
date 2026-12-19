# Wave ClipRender — sottotitoli, font, SFX e certificazione GPU (2026-12-18)

**Ambito:** rifinitura e certificazione delle feature ClipRender già esistenti
(sottotitoli, font, SFX su traccia separata, light leak), senza riscrivere il
renderer e senza introdurre assemblaggio locale (PipelineGen #141 resta escluso).
**Architettura:** Producer 77 → RenderingGen (worker) → Chronon3D (GPU/NVENC).
Master 51 e Worker 57 non vengono modificati da questa wave.

Regola di chiusura: un ticket è `RISOLTO` solo con commit + comando di test (o
render reale) che lo dimostrano. I ticket di questa wave restano `PARZIALE`
finché manca la certificazione GPU combinata (ticket 10).

| Ticket | Issue | Priorità | Stato | Oggetto |
|---|---|---|---|---|
| [05](05-subtitle-two-lines-pixel-layout.md) | PipelineGen #150 (CR-05) | P0 | **CHIUSO lato Producer** | Segmentazione a larghezza reale in pixel, max 2 righe, bottom-center, nessuna parola tagliata, nessuna sovrapposizione |
| [06](06-subtitle-worker-frame-gate.md) | RenderingGen #7 (CR-06) | P0 | PARZIALE (gate RG e Chronon3D compilati/testati il 19/12; certificazione GPU resta nel ticket 10) | Gate pre-NVENC su frame/righe/box/glici e una sola caption attiva |
| [07](07-subtitle-stroke-shadow-contract.md) | PipelineGen #151 (CR-07) | P0 | **CHIUSO lato contratto** | Contratto unico stroke 3px nero + shadow nero 60% blur 6 off 2/3; zeri espliciti rispettati. La verifica visiva GPU combinata resta nel ticket 10. |
| [08](08-font-registry-no-substitution.md) | PipelineGen #147 | P0 | PARZIALE (bundle Chronon3D staged; build/deploy da certificare) | Registry unico font con file reale, peso, SHA-256, coverage glifi, nessuna sostituzione silenziosa |
| [09](09-sfx-audio-sync-and-padding.md) | PipelineGen #148 | P0 | **CHIUSO lato codice/test audio** | SFX sincronizzati col light leak, padding audio corto, sorgente senza audio, nessun troncamento. La certificazione combinata resta nel ticket 10. |
| [10](10-renderinggen-gpu-combined-certification.md) | RenderingGen #6 | P1 | IN CORSO (DB media e test C++ verdi; build Release e batch reale da finire) | Certificazione reale su GPU di tutte le feature insieme (frame + audio) |

## Problemi incontrati durante la wave (riepilogo e rimando)

| # | Problema trovato | Effetto | Fix completo | Ticket |
|---|---|---|---|---|
| 1 | Il wrapper usava un budget fisso di 40 caratteri (`assWrapChars`) | Frasi lunghe/veloci andavano a 4–5 righe | Misura reale con metriche sfnt (font + corpo) entro box sicuro; fail-closed se una singola parola non entra | 05 |
| 2 | I preset ASS e il default ClipRender divergevano su outline/shadow (4.0/5.0/3.5, shadow 5/6, opacity 0.95) | Lo stesso stile rendeva diverso tra preset, default e worker | Costanti canoniche uniche in `kernel/script`; preset allineati a outline 3.0, shadow 3, 60%, blur 6, off 2/3 | 07 |
| 3 | Il mapper Go perdeva gli zeri espliciti (`omitempty`, derived keyline, re-default) | `stroke.width=0` o `shadow.opacity=0` sparivano e tornavano i default | Trasporto verbatim even-zero; writer ASS con `>=0`; test zeri espliciti | 07 |
| 4 | Il mapper sostituiva Impact/Anton/Bebas Neue/Roboto con Montserrat Bold | Font richiesto non renderizzato, nessun errore | Registry `fontface` con file+peso+SHA-256+cmap; mapping 1:1 ai file reali; `Resolve` verifica SHA e script | 08 |
| 5 | `clip_plan_assets` materializzava solo Poppins/Montserrat | Font diversi non arrivavano al worker | Materializzazione via `fontAssetID` + `ResolveFontAsset` per ogni famiglia burnable | 08 |
| 6 | `ASSCompilerVersion` non invalidava la cache dopo il cambio di wrapping/stile | Cache riusava ASS v2 (righe vecchie) | Bump a `ass-compiler-v3` e riuso cache condizionato anche a `CompilerVersion` | 05 |
| 7 | `amix duration=first` troncava l'audio alla fine della traccia sorgente | SFX nel finale perso se l'audio finiva prima del video | Base paddata/trimmed alla durata clip (`apad+atrim`), `amix duration=longest`, `atrim` finale | 09 |
| 8 | Sorgente senza stream audio: filtro `[0:a]` falliva | Render SFX impossibile su clip mute | Bed sintetico `anullsrc` stereo 48 kHz della durata clip | 09 |
| 9 | SFX non ancorati al light leak | Foley al secondo 0 invece che sulla transizione (es. 7.1 s) | Campo `anchor` (`clip_start` / `light_leak_start`), auto-sync a `duration - leak.duration` quando `anchor` è omesso e `at_ms=0` | 09 |
| 10 | Bundle font RenderingGen conteneva solo 14 famiglie; Chronon3D non aveva Anton/Bebas/Impact/Roboto | `materializeBuiltinFonts` falliva con "missing from the editorial_v1 bundle" | Copiati i TTF nel bundle RG e in `Chronon3d/assets/fonts`; `runtimeFontsByFamily` esteso; test duplicati verdi | 08 |
| 11 | Supporto canvas verticali in `clip.render` | Caso E non eseguibile dal payload ClipRender | Risolto nel codice: validatore e test accettano 1080×1920, 1080×1080 e 1920×1080; resta la certificazione GPU del caso E | 05/10 |
| 12 | Rilevamento sottotitoli impressi (burned-in) non esiste nel worker | Rischio duplicazione su clip già sottotitolate | Guard strutturale implementato (rifiuta cue duplicate/overlap); rilevamento OCR burned-in dichiarato FUORI SCOPE (non richiesto) | 06 |
| 13 | Snapshot container storico: `VK_ERROR_INCOMPATIBLE_DRIVER (-9)`, 1.5/16 GB liberi | Bloccava il render combinato nel container | Bare-metal: smoke raw 320×180 passato su `vulkan_native`, 13.1 GiB liberi; `doctor --deep` salta (C ABI off); asset API non disponibile | 10 |

## Evidenza comandi (working tree 2026-12-18)

```bash
# Producer
go test ./internal/platform/fontface/ \
  ./internal/platform/renderinggen/ \
  ./internal/kernel/script/ \
  ./internal/capabilities/assets/texttracks/ \
  ./internal/capabilities/cliprender/...

# RenderingGen
cd ../RenderingGen/renderinggen
go test ./internal/overlay/ ./internal/processor/
```

## Commit di riferimento
- PipelineGen (Producer): `9c6ee83a7` — pixel layout, fontface registry,
  contratto stroke/shadow, SFX anchor/padding, ticket di questa wave.
- RenderingGen: `` — gate pre-NVENC `ValidateSubtitleBurn`, bundle font
  esteso (31 TTF), famiglie runtime registrate.
- Chronon3D: TTF copiati in `assets/fonts/` (Impact, Anton, Bebas Neue,
  Roboto Bold e registry completo); gate C++ e certificazione GPU restano
  residui dei ticket 06 e 10.
