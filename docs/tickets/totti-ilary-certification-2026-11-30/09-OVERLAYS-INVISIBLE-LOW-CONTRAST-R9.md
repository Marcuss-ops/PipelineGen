# Overlay editoriali non leggibili nel master R9

**Data:** 2026-12-01  
**Priorità:** P0 — blocca la consegna del master  
**Stato:** CHIUSO SU R11 — leggibilità verificata nei frame finali

## Problema osservato

Il master R9 contiene 72 elementi nel piano overlay e supera il conteggio richiesto in ogni scena (14, 15, 14, 14, 15). Tuttavia i cartelli non sono chiaramente visibili: un frame durante un elemento della scena 1 mostra sfondo nero e testo nero con solo un alone bianco. Il contrasto rende il testo quasi illeggibile. Perciò il conteggio del piano non equivale alla consegna di overlay editoriali visibili.

## Evidenze

- Job: `job_1796108632995025679_5227d27e`; stato `SUCCEEDED`.
- Master R9: Drive file `1u6PxvH8QygA0J0hc3xMZADNz4mTMSvsz`.
- File verificato: `/var/tmp/pipelinegen/pipelinegen-final-9b714b906f175527.mp4`.
- Frame a 20 s: footage Totti visibile.
- Frame a 26.5 s, durante la card `static__francesco-totti__entity_image__01`: fondo nero; piano overlay con `fill: #000000`, font 96 px e glow `#FFFFFF`.
- Il piano r9 comprende 72 overlay; per scena: 14 / 15 / 14 / 14 / 15.
- La causa è di presentazione/contrasto, non di mancanza di candidati nel piano. Le immagini dei frame sono conservate temporaneamente in `/tmp/r9_s1.jpg` e `/tmp/r9_overlay_s1.jpg`.

## Impatto

Il master non soddisfa il requisito “almeno 10 overlay visibili per scena”, anche se il conteggio dei layer pianificati è superiore a dieci. Il file R9 non va considerato consegna finale.

## Correzione richiesta

Rigenerare lo stesso master con tipografia ad alto contrasto e un fondino testuale leggibile, usando i campi `overlay_style` supportati dal contratto (testo chiaro, glow/stroke scuri e `card_background` opaco o quasi opaco). Non rimuovere overlay e non ridurre il target. Conservare `tts_rate=0%`.

## Verifica di chiusura

1. Controllare almeno due frame con overlay per ciascuna delle cinque scene.
2. Verificare che ogni frame mostri footage o fondino intenzionale e testo leggibile, senza testo nero su nero.
3. Confermare timeline e almeno 10 elementi editoriali distinti effettivamente renderizzati per scena; non contare più volte layer dello stesso elemento.
4. Decodificare il file completo e verificare audio, velocità del voiceover, durata e sincronizzazione.
5. Controllare il nuovo MP4 nella cartella Drive e solo allora indicarlo come master finale.

## Risoluzione R11

Il master R11 usa cartelli avorio espliciti e il renderer aggiornato. I frame campionati delle scene 1–5 mostrano testo nero leggibile su fondo chiaro; i motion con marker restano nel canvas. Il file è stato decodificato integralmente e pubblicato su Drive.

