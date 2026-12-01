# Ticket 02 — Clip localizzata con ASS senza sezione `[Script Info]`

**Stato:** rerun riuscito; causa radice aperta  
**Priorità:** media — affidabilità rendering localizzato

## Evidenza

Il job `job_1796064914320126751_4ed37343` (`crime-today-agenda-rossa-carte-20261130-rerun-r3`) è fallito in `RENDERING_VIDEO` con `LOCALIZED_RENDER_FAILED` sulla scena `saviano-documenti-13`, clip `yt_R4cvKf7y3e8_902_965_v1`, lingua italiana.

Errore riportato: `invalid generated ASS ... missing [Script Info] section`. La clip è stata tolta dal successivo payload e il master r4 è riuscito. Anche i tre master r6 sono riusciti senza usare quell’asset.

## Impatto

Un singolo file sottotitoli generato in modo invalido ha bloccato la renderizzazione localizzata del video finale, nonostante il resto del set potesse essere renderizzato.

## Criteri di accettazione

- Validare il file ASS all’uscita del generatore e prima del render.
- Se la localizzazione è recuperabile, rigenerare o ripiegare sul file sorgente valido; se non lo è, isolare il fallimento senza invalidare gli altri segmenti.
- Aggiungere una fixture per ASS privo della sezione `[Script Info]` e verificare un errore diagnostico che identifichi asset e scena.
