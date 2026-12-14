# Cue utilizzabili e grafica approvata in intro e corpo

**Stato** — APERTO — verifica end-to-end
**Priorità** — P1

## Evidenza

Pedali `job_1797249358752520546_ff272523` fallisce perché `yt_gM_7UnW1YZw_537_552_v1` non ha cue temporizzati utilizzabili. Le versioni precedenti riportano plate diversa e glitch eccessivo. Il payload lungo produce un warning di visibilità a 0,15, valore richiesto.

Nel final job Archiviazione clips v2 `job_1797275798582213310_2dc06a92` il report indica `subtitles_enabled=true`, ma il piano registra `overlay_items=0` e `overlay_renders=0`. Questo non dimostra l'applicazione del plate rosso/bianco né del glitch alle scene. Restano necessari il piano/frame campione del file consegnato e la verifica delle cue effettivamente sovrapposte.

## Correzione

1. Controllare prima del submit che almeno un cue valido nella lingua prevista intersechi la finestra effettiva quando sono richiesti sottotitoli. Una traccia READY con zero cue o con cue fuori finestra deve dire quale asset, lingua e intervallo correggere.
2. Ritrascrivere o cambiare finestra con revisione editoriale. Localizzare e ritagliare usando la stessa origine temporale dell’audio. Verificare che le versioni localizzate usino l’identità di render corretta quando cambia il taglio.
3. Applicare plate rossa `#C3132B`, testo bianco `#FFFFFF` e glitch `0.15` nei campi canonici previsti dal payload. Controllare contratto normalizzato, piano di render e frame campione. Lasciare il warning di visibilità con la scelta approvata.

## Prova di chiusura

Test con zero cue, cue a cavallo del taglio, traccia solo tradotta e clip intenzionalmente muta. Verifica frame di intro e narrazione, con confronto fra stili applicati e piano. Collegamenti [tracce senza cue](../sauce-walka-series-20261213/06-rvxd-clips-ready-tracks-without-cues.md) e [effetti e sottotitoli](../effects-subs-plate-20261213/00-INDEX.md).
