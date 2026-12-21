# RJ-03 — Validare durata e confini delle finestre clip prima del taglio

**Stato:** PARZIALE — BUILDER LOCALE CORRETTO; PREFLIGHT HTTP E TEST APERTI  
**Priorità:** P0  
**Area:** builder payload, estrazione e FFprobe  
**Collegamenti:** [SG-01](../script-generate-20261220/01-durata-sorgente.md), [SG-02](../script-generate-20261220/02-finestre-audio-video.md), [RJ-01](01-partial-success-retry.md)

## Evidenza live e offline

Undici item del 20/12 riportano `ffprobe_validation_failed`: il file è più corto della richiesta di 2,0–2,4 s, oltre la tolleranza di 1,0 s. Esempi:

- `yt_lwg82pJbvw0_33_37_v1`: 4,0 s richiesti, 2,0 s reali;
- `yt_M3vZqnQxj14_517_526_v1`: 9,0 s richiesti, 6,8 s reali;
- `yt_cYtySy5vY6g_28_39_v1`: 11,0 s richiesti, 9,0 s reali;
- `yt_f-SLuUxOorU_186_196_v1`: 10,0 s richiesti, 7,7 s reali.

I report Chicago e Lil Durk documentano finestre corrette vicino all’EOF. Il builder può portare una finestra oltre la durata del video; i payload errati raggiungono l’estrazione prima che il difetto sia scoperto. I log API non provano che tutti gli scarti abbiano la stessa origine: registrare la durata della fonte e il comando FFmpeg per distinguere EOF, start time e seek/keyframe.

## File da controllare

- `ops/tools/clips_payload_builder.py` e lo script del batch: validazione prima del submit.
- `internal/capabilities/youtube/usecase/extraction_fanout.go`: finestra e sorgente per item.
- Processor del segmento YouTube: comando di taglio e risultato FFprobe.
- `internal/capabilities/youtube/jobs/classify.go`: non ritentare errori item terminali.

## Modifica richiesta, passo per passo

1. Misurare la durata della sorgente con FFprobe prima di costruire o accettare i segmenti. Salvare durata, time base, start time e origine della misura con la revisione payload.

2. Validare ogni intervallo prima del submit: `0 <= start < end <= source_duration`. Per sorgenti con timestamp iniziale non zero, convertire il tempo trascrizione nella base temporale dell’asset.

3. Se una finestra supera EOF, ridurre `end` solo se resta un intervallo editoriale valido e il payload viene aggiornato esplicitamente. Altrimenti respingere il segmento con video ID, intervallo, durata fonte, margine EOF e correzione proposta. Non cambiare tagli in silenzio.

4. Verificare il comando di taglio: distinguere seek iniziale da durata, usare seek accurato e re-encoding dei bordi quando serve. Misurare i frame effettivi; non affidarsi soltanto a una durata arrotondata del container.

5. Dopo il taglio verificare durata audio e video. Derivare la tolleranza da frame rate/time base. Un errore terminale di finestra non deve essere promosso a transitorio.

6. Conservare un errore item-level con durata attesa/reale, durata sorgente, estremi, margine EOF e dettagli del seek. Se l’operatore corregge la finestra, creare una nuova revisione; il vecchio intervallo impossibile non va ritentato.

7. Integrare il controllo nel generatore e nel preflight API per clip, hook e micro. Un override di coverage non deve bypassare la validazione fisica.

## Test richiesti

- Sorgente da 38 s: 33–37 s accettabile solo se il decoder produce l’intera finestra; 33–39 s respinta prima del submit.
- Sorgente da 37,2 s, richiesta 33–37 s: confrontare i frame prodotti con FPS/time base reali.
- Start time non zero e 30000/1001 fps: conversione senza perdere più di un frame.
- Durata FFprobe incerta o sorgente troncata: errore diagnostico, mai successo implicito.
- Riprodurre gli item API citati e verificare che `retryable=false` non generi retry (RJ-01).

## Criteri di chiusura

- [ ] Finestre fuori sorgente bloccate prima di creare un job.
- [ ] Finestre valide vicino a EOF producono la durata entro tolleranza di frame.
- [ ] Log distinti per EOF, seek e sorgente incompleta.
- [ ] Un payload corretto è processato una volta senza doppioni Drive.
