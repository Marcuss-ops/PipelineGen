# Final job usa canvas nero al posto del footage durante gli overlay

**Data:** 2026-12-01  
**Priorità:** P0 — overlay non leggibili nel master  
**Stato:** MITIGATO E VERIFICATO SU R11; proiezione del footage resta follow-up

## Sintomo e prove

Nel master r9 il footage della scena è visibile a 20 s, mentre il frame a 26.5 s durante la card `static__francesco-totti__entity_image__01` ha canvas nero. La request è un `final_job` su clip, ma omette `media_mode`.

## Causa

`SceneOverlayBackgrounds` costruisce il fondo video per i render overlay isolati soltanto quando `req.MediaMode == clip_only`. Con `media_mode` omesso il fondo video della scena non viene associato ai child overlay; il profilo finale può lasciare il canvas nero. Il risultato è uno stacco nero invece del footage.

## Impatto

Ogni finestra overlay interrompe visivamente il filmato e mostra solo il canvas del layer. Il conteggio overlay nel piano non prova la loro corretta composizione sul video.

## Mitigazione r10

Per consegnare il master rapidamente, impostare un `overlay_background` esplicito color avorio (`[0.96, 0.95, 0.92, 1]`) per i cartelli. Non usare `media_mode=clip_only` come unica mitigazione finché il seek/offset della clip di sfondo non è rappresentato: la clip potrebbe ripartire da zero a ogni overlay.

## Fix strutturale successivo

Valutare l’attivazione del fondo video per final job `source.type=clips` quando il media mode è omesso, mantenendo una corrispondenza affidabile tra scena, clip e offset temporale.

## Chiusura

Verificare frame di ogni scena, controllare assenza di finestre nere indesiderate e assicurarsi che il fondo scelto sia intenzionale e coerente.

## Esito R11

Il payload ha impostato un canvas avorio esplicito. I cartelli del master R11 non mostrano finestre nere e sono leggibili. La proiezione automatica della clip sotto gli overlay con media mode implicito non è stata cambiata e resta un follow-up separato.
