# Nuove clip De Gennaro — 2026-12-02

Job live di estrazione per tre video YouTube. I tre source ID non avevano clip nel catalogo al controllo precedente alla submission. Le estrazioni sono state inviate una volta ciascuna con chiavi di idempotenza per sorgente.

- `payload.<video-id>.json`: segmenti editoriali e hook inviati a `POST /api/clips/process`.
- `submission.<video-id>.json`: ACK con il job ID.
- `job.<video-id>.latest.json`: snapshot finale del job.
- `results-manifest.json`: conteggi e asset ID con i riferimenti Drive restituiti dal job.
- `manifest.json`: riepilogo dei job e conteggi aggregati.

Tutti i file sono relativi alla cartella `ops/jobs/de_gennaro_new_clips_20261202/`.
