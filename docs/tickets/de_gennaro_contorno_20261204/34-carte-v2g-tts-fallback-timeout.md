# Compilation carte v2g: Remy rifiutato e fallback TTS in timeout

**Status:** MITIGATED in v2h + ROOT-CAUSE FIX IN CODE (campione 10 s); voiceover completato
**Priority:** P1
**Area:** Voiceover / TTS language gate and provider timeout
**Observed:** 2026-12-04
**Job:** `job_1796396870321065799_bf07bc4b`
**Scene:** `epilogo-finale-01`

## Errore

La scena dell’epilogo è fallita durante `scene_ready_wait`. La voce primaria Remy è stata rifiutata tre volte perché il detector ha classificato l’italiano come francese (`fr`, 0.99). Anche il fallback italiano Diego ha superato il timeout di sintesi di 25 secondi in tutti e tre i tentativi. Il job è terminato a `GENERATING_SCENE_TEXT` prima del render.

## Causa e correzione operativa

La voce multilingue selezionata dal gruppo non supera sempre il controllo lingua; durante questo tentativo il bridge era inoltre troppo lento per il fallback. Nel payload v2h l’epilogo mantiene 1.800 parole complessive ma viene diviso in 18 paragrafi da circa 100 parole, così ogni singola sintesi è più breve. Il servizio TTS risponde a `/health`; non è stato riavviato.

## Esito

Il job v2g non ha prodotto video. Il job v2h è l’unica nuova submission prevista.

## Esito finale (2026-12-04 15:25)

Con 18 paragrafi d’epilogo da circa 100 parole, il v2h ha completato tutte le scene TTS e il render. Video pubblicato: `job_1796397244239700472_0b90bfa2`, durata audio 2.121.892 ms (35 min 22 s).
