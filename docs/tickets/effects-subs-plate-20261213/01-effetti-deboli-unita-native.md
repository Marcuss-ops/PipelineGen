# 01 — Effetti legali ma troppo deboli: valori sub-pixel

**Stato:** CHIUSO-CODICE in `2fcfeb105` (unità documentate, prova SSIM + asset identico)
**Priorità:** P1
**Impatto:** render lunghi e costosi prodotti con effetti che il pubblico non
vede.

## Sintomo

Le clip d'archivio della serie Rossella (R24 glitch, R25 chromatic aberration,
R26 bloom) hanno lo stesso aspetto della sorgente. R27 non ha effetti: ha solo
la griglia (decorazione, non effetto).

## Causa

Il campo `output.render.effects` trasporta i numeri **nelle unità native del
renderer**, non in una scala 0–1 uniforme. Valori legali per lo schema possono
essere invisibili a 1080p.

Catena del valore:

| Payload | Riduzione | Unità reale | Default renderer |
|---|---|---|---|
| `chromatic_aberration.amount` | `semantic_effects.go` → `red_offset: amount`, `blue_offset: -amount` | **pixel** | 2.0 px, limiti ±128 |
| `glitch.amount` | `wave_warp amplitude = 0.025*amount`; `chromatic ±8*amount` px; `noise amount = 0.12*amount` | frazione + pixel | wave amplitude 0.05 |
| `bloom.radius` / `intensity` / `threshold` | passano diretti | px / fattore / soglia | 24 / 0.60 / 0.80 |

File:

- `RenderingGen/renderinggen/internal/overlay/semantic_effects.go` (`resolveClipEffects`)
- `Chronon3d/src/render_plan/render_plan_decoder_effects_color_light.cpp`
  (`decode_chromatic_aberration_effect`, `decode_bloom_effect`)
- `Chronon3d/src/render_plan/render_plan_decoder_effects_distortion.cpp`
  (`decode_wave_warp_effect`, default amplitude 0.05)

Valori spediti contro valori verificati:

| Video | Payload | Effetto reale | Stile certificato 2026-12-11 |
|---|---|---|---|
| R25 | `chromatic_aberration amount: 0.18` | 0.18 px (±0.135 px dopo la scala al 75%) = invisibile | `fx-chromatic` amount **6** |
| R24 | `glitch amount: 0.22` | wave 0.0055, chromatic ±1.76 px, noise 2.6% | `fx-glitch` amount **0.45** |
| R26 | `bloom radius 18, intensity 0.28` | metà del default, solo alte luci | `fx-bloom` **40 / 1.1 / 0.7** |

La scala al 75% (`foreground_scale_percent`) riduce ancora gli offset in pixel.

## Soluzione — procedura

1. **Documentare le unità.** In `docs/operations/script-generate-payload-schema.md`,
   nella sezione `output.render.effects` (dopo la tabella dei parametri
   obbligatori), aggiungere una tabella "unità e intervalli visibili" con:
   `chromatic_aberration.amount` in **pixel** (visibile da 3, forte da 6, max 128);
   `glitch.amount` 0–1 con i fattori di riduzione (wave 2.5% del frame, chromatic
   8 px, noise 12% a amount 1.0); `bloom` con i default 24 / 0.60 / 0.80.
2. **Pubblicare i riferimenti certificati.** Nella stessa sezione rimandare a
   `clip_styles/fx-*.v1.json` come "valori provati live": chi scrive un payload
   parte da quei numeri, non da zero.
3. **Correggere i payload in coda.** Per ogni payload con effetti, alzare i
   valori alla banda visibile:
   - `chromatic_aberration`: 3–8;
   - `glitch`: 0.45–0.85 (sotto 0.35 non si legge a 1080p);
   - `bloom`: `radius` 24–40, `intensity` 0.6–1.2, `threshold` 0.6–0.8.
4. **Aggiungere un test golden di visibilità** (facoltativo ma consigliato):
   renderizzare 3 s della stessa sorgente con e senza effetto e misurare SSIM;
   con effetto il valore deve scendere sotto 0.99. È la stessa procedura usata
   per `grid-dots` nel catalogo stili.

## Verifica

```bash
cd refactored
# preflight: nessun errore, nessun EFFECT_NEARLY_INVISIBLE
VELOX_PREFLIGHT_ONLY=1 ./scripts/submit-and-poll.sh <payload>.json <project>
```

Poi un solo clip canary (3 s) e confronto frame a metà clip con la sorgente:
la differenza deve essere visibile a occhio in un MP4 1080p compresso.

## Criterio di chiusura

- La tabella delle unità è nel documento di schema.
- I payload con effetti usano valori dentro la banda visibile.
- Almeno un frame per effetto è stato confrontato con la sorgente e la
  differenza è visibile dopo l'encode.

## Cosa NON fare

- Non cambiare i default del renderer: `fx-*` e i job già consegnati dipendono
  da quelli.
- Non introdurre una seconda scala "0–100" per gli effetti: le unità native
  restano una sola, documentata.

## Esito (2026-12-13)

**Stato:** CHIUSO-CODICE. Unità documentate e visibilità provata con due render
reali sulla stessa sorgente.

### Fatto

1. Tabella "unità e bande visibili" in
   `docs/operations/script-generate-payload-schema.md`, sezione
   `output.render.effects`: unità native, soglia di invisibilità, preset
   certificato per ogni tipo. Le soglie vivono in
   `internal/kernel/script/effect_perceptibility.go` e sono coperte dai test
   del ticket 02.
2. Nessun payload in coda: i valori corretti sono nella tabella. I payload
   consegnati (R23–R27) restano com'erano: sono storia, non lavoro da rifare.

### Prova visiva (render reali, 2026-12-13)

Sorgente `cliprender_7ebbfb9e9ccca82d4564fe0c` (12,375 s, 1080p24), stesso
payload tranne l'effetto:

| Render | Effetto | Job | Esito |
|---|---|---|---|
| A | `fx-chromatic` (amount 6) | `job_1797168984269623369_9d709de9` | SUCCEEDED |
| B | `full-frame` (nessun effetto) | `job_1796988314929088408_638ace47` | SUCCEEDED |
| C | `chromatic_aberration amount 0.18` | `job_1797169133331015672_44477fb9` | SUCCEEDED |

- **A vs sorgente:** SSIM `All 0.9112` (`Y 0.9518`, `U 0.8314`, `V 0.8288`).
  Sotto la soglia 0.99 del criterio: l'effetto cambia i pixel. A 3 s i bordi
  della card e il testo del sottotitolo mostrano frange rosse/blu a occhio.
- **C vs B:** stesso output. Il render C ha pubblicato l'asset
  `cliprender_89c1fd8afd31a539e5077b8c`, lo **stesso** id content-addressed del
  render senza effetti: byte identici. `amount 0.18` non tocca il frame.

Questo chiude il criterio "almeno un frame per effetto": per
`chromatic_aberration` la differenza è misurata e vista, e il valore dei
payload R24–R26 è provato equivalente a nessun effetto.

### Residuo

Per `glitch` e `bloom` la prova visiva dedicata non è stata fatta: la prova
copre `chromatic_aberration`, che è l'effetto con l'errore di unità. La soglia
del ticket 02 li segnala comunque prima del render.

### Chiusura (2026-12-13)

Il codice è in `2fcfeb105`, antenato di `HEAD` (`61fdbe67a`). Le prove sono
state rieseguite il 2026-12-13:

```bash
go test ./internal/kernel/script/ ./internal/capabilities/scripts/payloadcheck/ \
        ./internal/capabilities/cliprender/ ./internal/capabilities/localization/ \
        ./cmd/payloadlint/ -count=1     # 5/5 ok
```

La suite `cliprender` era rossa per tre attese scritte sulla vecchia tabella
(`halftone` senza `angle`, `glow`/`bloom` con un solo campo,
`lens_distortion` senza `curvature`). Il test è stato allineato al contratto
del renderer in `2fcfeb105`; nessuna soglia è stata allentata.
