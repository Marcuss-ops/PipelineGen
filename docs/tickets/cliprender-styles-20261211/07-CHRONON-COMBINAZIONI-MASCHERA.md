# 07 — Chronon: certificazione delle combinazioni di maschera

**Stato:** APERTO
**Priorità:** P2
**Prerequisito:** build GPU `video-dev` funzionante (già disponibile).

## Perché

Il fix `41b605b00` certifica la maschera rounded-rect **da sola**
(`mask_rounded_rect_surface`, coverage poligonale, `matte`, zero readback).
Con il catalogo stili le combinazioni diventano la norma: radius + border,
radius + shadow, radius + stroke, blur + radius, grid full canvas/foreground.
Una combinazione non testata può perdere la maschera o produrre un bordo
quadrato senza che il job fallisca.

## Matrice di test richiesta

| Test | Cosa deve garantire | Come misurarlo |
|---|---|---|
| Radius + border | il bordo segue la curva, spessore costante | scanline sull'arco: distanza bordo/maschera ≤ 1 px |
| Radius + shadow | l'ombra è ritagliata dalla stessa maschera | nessun pixel d'ombra dentro il raggio |
| Radius + stroke | nessun angolo quadrato residuo | 4 angoli: alpha/colore = sfondo, non stroke |
| Blur + radius | sfondo separato dal foreground | pixel a `(x,y)` fuori dal raggio = lastra sfocata |
| Grid full canvas | copertura dell'intero canvas | griglia presente anche fuori dal box foreground |
| Grid foreground | clipping corretto sulla maschera | nessuna linea oltre il raggio |
| Plate sottotitoli | padding e radius corretti | box plate = testo + padding, angoli arrotondati |
| Zero-copy | nessun readback inatteso | `gpu_readback_bytes == 0` |
| Fallimento maschera | job non certificato | forzare il fallimento del download maschera: il job deve fallire |

## Punti di aggancio nel codice

- `Chronon3d/src/render_graph/nodes/mask_node.cpp` — applicazione e fail-closed.
- `Chronon3d/include/chronon3d/render_graph/nodes/mask_node.hpp` — contratto.
- `Chronon3d/src/render_graph/nodes/fill_rect.comp` — coverage poligonale.
- `Chronon3d/tests/backends/test_vulkan_rounded_mask.cpp` — test esistente
  (radius singolo).
- `refactored/internal/platform/renderinggen/clip_source_frame_test.go` —
  trasporto del blocco `source_frame` (border/shadow/stroke/radius).
- `refactored/internal/capabilities/cliprender/plan.go` — validazione.

## Procedura

1. Aggiungere in Chronon un fixture di piano con le combinazioni, non un test
   per combinazione: una tabella `{radius, border, shadow, stroke, grid}` e un
   golden frame per riga.
2. Rendere i golden con la lane `full_graph_native` (quella di produzione):
   la lane software arrotonda anche quando il native no, quindi un golden
   software non prova nulla.
3. Confronto: SHA-256 del frame + tolleranza per-pixel (max 2/255 su 0,1% dei
   pixel) per assorbire il rumore GPU.
4. Fallire il test se `mask_native_failed_frames > 0` o
   `gpu_readback_bytes > 0`.
5. Ripetere la matrice nel job reale (`plan_sha256`, contatori nel sidecar).

## Criterio di chiusura

La matrice è verde su GPU reale, i golden sono versionati in
`Chronon3d/tests/golden/rounded_mask/`, e il job ClipRender espone i contatori
`mask_*_frames` (già fatto dal ticket 10 della wave demo).
