# 10 — Blur a risoluzione ridotta e ordine canonico degli effetti

**Stato:** APERTO
**Priorità:** P3 (ottimizzazione e prevedibilità, non correttezza)

## Parte A — blur a risoluzione ridotta

Oggi la lastra `blur_source` è calcolata alla risoluzione di output. Il costo
del blur cresce con i pixel:

| Risoluzione | Pixel relativi |
|---|---|
| 1920×1080 | 100% |
| 960×540 | 25% |
| 480×270 | 6,25% |

Ipotesi da misurare: calcolare la lastra a 1/2 o 1/4, sfocare, ricampionare.
Non è un risparmio sull'intero render, solo sul pass di blur.

**Procedura**

1. Aggiungere una misura per-pass nel sidecar Chronon (`blur_ms`,
   `blur_pixels`).
2. Produrre tre artifact della stessa sorgente con blur a 1/1, 1/2, 1/4.
3. Confronto SSIM/PSNR contro 1/1; soglia: SSIM ≥ 0,995 e nessuna banda
   visibile sui gradienti.
4. Se la soglia regge, esporre `background.blur_scale` (default 1.0) e NON
   cambiarlo per gli stili esistenti.
5. Il valore entra nel piano e nel fingerprint (cambia i pixel).

**Criterio di chiusura:** misura documentata, default invariato, test golden
sul caso 1/2.

## Parte B — ordine canonico

Quando si combinano grid, scanlines, vignette, blur, watermark e sottotitoli,
l'ordine decide il risultato. Oggi l'ordine è implicito nel render graph.

Ordine proposto (da verificare contro il graph esistente):

1. decode sorgente / finestra temporale
2. background (blur, zoom, asset)
3. foreground (scala, crop, maschera)
4. decorazioni (border, stroke, shadow, grid)
5. effetti grafici (scanlines, grain, vignette, …)
6. overlay (sottotitoli, watermark, entità)
7. transizione finale (light leak)
8. encode e mux

Domande da risolvere con un test, non a parole:

- una vignette sul video deve oscurare anche i sottotitoli? (proposta: no)
- uno scanlines "foreground" deve finire sulla plate? (proposta: no)
- il light leak copre gli overlay? (proposta: sì, è una transizione finale)

**Procedura**

1. Aggiungere al piano un campo `effect_scope` solo se il renderer può
   rispettarlo (`composite` / `foreground`).
2. Creare tre frame di prova: solo vignette, solo scanlines, entrambi.
3. Verificare che il testo resti leggibile e che la maschera non venga
   attraversata.
4. Solo dopo il profiling, valutare la fusione di pass compatibili.

**Criterio di chiusura:** ordine documentato in
`docs/operations/renderinggen-worker.md`, test visivo per ogni scope, nessun
cambio di default senza misura.

## Cosa NON fare

- Non introdurre un graph editor arbitrario per l'utente.
- Non riscrivere shader funzionanti per aggiungere uno stile.
- Non fondere pass senza profiling.
