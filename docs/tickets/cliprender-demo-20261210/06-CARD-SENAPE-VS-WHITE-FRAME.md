# 06 — Il bordo crema del card appare senape: scelta la frame bianca

**Data:** 2026-12-10
**Priorità:** P3 (resa estetica)
**Area:** payload `output.source_frame`; lowering del card in
`RenderingGen/renderinggen/internal/overlay/semantic_frame.go`
**Stato:** SUPERATO dal ticket 07. La frame bianca resta come ripiego
storico, ma la richiesta finale è una clip davvero arrotondata senza bordo.

---

## 1. Sintomo

Con il bounded box precedente:

```json
"source_frame": {
  "border": { "width_px": 8, "color": "#F2E6D0", "radius_px": 24 },
  "shadow": { "color": "#000000", "opacity": 0.55, "blur_px": 24,
              "offset_x_px": 0, "offset_y_px": 12 },
  "clip_radius_px": 16
}
```

il bordo attorno alla clip appariva **senape / giallastro sporco**, non crema.
Campione reale sul frame renderizzato (`/tmp/albano-final-1.jpg`, y=540,
x=136..142):

```
RGB(214,199,170)  RGB(218,201,158)  RGB(223,201,160)  RGB(221,202,160)
```

Il valore nominale `#F2E6D0` = RGB(242,230,208); alla resa, ombra nera,
antialiasing e compressione JPEG/YCbCr lo spostano verso il giallo-verde.
Su un canvas nero il contrasto rende il difetto ancora più evidente.

## 2. Causa

Non è un bug del renderer: il colore richiesto è davvero un crema caldo. Il
problema è percettivo:

- il crema ha una componente blu bassa (208 su 255) e, circondato di nero,
  viene letto come senape;
- l'ombra nera sotto il bordo abbassa ulteriormente la luminanza e aggiunge
  un alone scuro che “sporca” il crema;
- lo scaling 85% e la compressione del frame esaltano la dominante gialla.

## 3. Varianti testate

Tutte con griglia `full_canvas`, sottotitoli invariati, nessuno `stroke`.

| Variante | `source_frame` | Render | Esito visivo |
|---|---|---|---|
| A — card scuro | border `#121214` 10 px, radius 28, shadow 0.7/40/18, clip radius 20 | `cliprender_9ff1a4ed979f46ed2c2a032b` | si confonde con il canvas nero: il box quasi non si vede |
| B — frame bianca | border `#FFFFFF` 6 px, radius 24, shadow 0.5/30/14, clip radius 18 | `cliprender_c0f66c8822a310a0d172bf31` | **scelta**: bordo nitido, bounded box leggibile, nessun senape |
| C — clip flottante | nessun border, shadow 0.75/48/20, clip radius 22 | `cliprender_950e75c6b601b71e4b04c2cf` | l'ombra sparisce sul nero: la clip sembra senza box |

## 4. Soluzione applicata

```json
"source_frame": {
  "border": { "width_px": 6, "color": "#FFFFFF", "radius_px": 24 },
  "shadow": { "color": "#000000", "opacity": 0.5, "blur_px": 30,
              "offset_x_px": 0, "offset_y_px": 14 },
  "clip_radius_px": 18
}
```

Perché funziona:

- il bianco puro non ha dominante gialla, anche dopo compressione e ombra;
- 6 px bastano a leggere il box senza rubare spazio alla clip;
- il radius 24 + clip radius 18 danno un angolo pulito e concentrico;
- l'ombra morbida (30 px, offset 14) stacca la card dal nero senza linee
  dure.

Render finale: `cliprender_c0f66c8822a310a0d172bf31`, 2.188.092 byte,
SHA-256 `608366ebe1ae2e50654a17effa923497d9e7de7441f8f6d656577ccfbfedfecb`.
Verifica pixel sul frame: il bordo campiona bianco pieno, senza componenti
gialle.

## 5. Linee guida

- Su canvas nero usare **bianco** o **grigio neutro freddo** per il bordo;
  evitare crema, avorio, oro, beige.
- Se si vuole un tono caldo, alzare la componente blu (es. `#F5F2EA` è ancora
  crema; `#F2F4F7` è neutro) e verificare sempre su un frame compresso, non
  solo sul JSON.
- Non sommare `border` chiaro e `stroke` scuro: il contrasto interno crea una
  doppia linea (vedi ticket 05).
- Con `background: none` l'ombra non si vede sul nero: il box deve essere
  definito dal bordo, non dall'ombra.

## 6. Criterio di accettazione

Il frame finale mostra un bordo bianco uniforme attorno alla clip, senza
alone senape; il campione RGB del bordo ha R≈G≈B (neutralità) e il box resta
leggibile ai quattro lati. Il payload demo aggiornato deve produrre
`cliprender_c0f66c8822a310a0d172bf31`.

## 7. Superamento (2026-12-10, ticket 07)

La frame bianca risolveva il colore, non il taglio: era una plate disegnata
dietro un video quadrato. Quando l'utente ha chiesto un clip **davvero
arrotondato e trasparente**, il bordo è stato rimosso e sostituito da
`background.mode=blur_source` + `source_frame.clip_radius_px: 30`.

Il payload attuale non contiene più `border` né `shadow`; la resa finale
richiede la maschera arrotondata della clip, che il lane GPU native oggi
ignora. Il workaround di post-produzione e il fix nativo sono descritti nel
[ticket 07](07-ROUNDED-CLIP-MASK-DROPPED-ON-GPU-NATIVE.md). La frame bianca
non è più il file finale su Drive.
