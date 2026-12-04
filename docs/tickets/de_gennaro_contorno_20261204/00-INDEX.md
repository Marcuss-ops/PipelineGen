# Ticket errori job video Contorno — 2026-12-04

Ogni job fallito ha un ticket Markdown individuale. I job v8/v9 sono falliti a `RENDERING_VIDEO` per le tracce sottotitoli; il v10 arresto è fallito a `GENERATING_SCENE_TEXT` (ticket 19). I v10/v11 hanno completato il render tecnico, ma il formato editoriale non corrispondeva alla compilation richiesta (ticket 22); il v11 arresto ha anche un problema di groundedness (ticket 21). Le 6 clip con ASR misdetected sono state riparate in `it` (ticket 20 e 23).

**Consegna 2026-12-04 14:23:** il video “Totuccio Contorno — il rientro e l’arresto del 1989” è stato consegnato dal job `job_1796393655777275235_69f7167a` (v2e): [file Drive](https://drive.google.com/file/d/1-3x2a5qctIdRKG9jJAznQQF8XfDNog75/view?usp=drivesdk), 35:05, 728 MB. Il v2d era fallito per 11 ms di finestra audio (ticket 28); il v2e ha corretto il payload. Il job “carte” resta da lanciare.

**Infrastruttura:** il binario attivo è `dda5ea95b` (build 14:12:41, `git_dirty:false`). Il fix TTS Remy è attivo e usato dal v2e (ticket 26 chiuso). La retention objectstore è disabilitata a runtime per proteggere i font; il pin resta da attivare con l’immagine nuova (ticket 27).

**Carte:** il job v2d è fallito per timeout TTS e retry senza scena 0 (ticket 29/30); il v2e ha superato il voiceover con il fallback Diego (ticket 31), ma è fallito in `COMPILING_AUDIO` sulla clip 13 (ticket 32). Il v2f ha corretto l’audio ma è stato rifiutato in `PUBLISHING_DOCUMENTS` perché la clip localizzata dura 105541 ms contro 106000 ms del final job (ticket 33). Serve un payload allineato.

- [01-v1-outro-350words.md](01-v1-outro-350words.md)
- [02-v2-narration-100words.md](02-v2-narration-100words.md)
- [03-v2b-outro-500words.md](03-v2b-outro-500words.md)
- [04-v1c-no-segments.md](04-v1c-no-segments.md)
- [05-v2d-outro-250words.md](05-v2d-outro-250words.md)
- [06-v4-minimo-65-su-70.md](06-v4-minimo-65-su-70.md)
- [07-v4-minimo-65-su-70-carte.md](07-v4-minimo-65-su-70-carte.md)
- [08-v5-minimo-65-su-70.md](08-v5-minimo-65-su-70.md)
- [09-v5-minimo-65-su-70-carte.md](09-v5-minimo-65-su-70-carte.md)
- [10-v6-minimo-65-su-70.md](10-v6-minimo-65-su-70.md)
- [11-v6-minimo-65-su-70-carte.md](11-v6-minimo-65-su-70-carte.md)
- [12-v7-minimo-120-su-165.md](12-v7-minimo-120-su-165.md)
- [13-v7-minimo-120-su-165-carte.md](13-v7-minimo-120-su-165-carte.md)
- [14-v8-caso-clip-senza-traccia-sottotitoli.md](14-v8-caso-clip-senza-traccia-sottotitoli.md)
- [15-v8-arresto-clip-senza-traccia-sottotitoli.md](15-v8-arresto-clip-senza-traccia-sottotitoli.md)
- [16-v8-intro-muto-sottotitoli.md](16-v8-intro-muto-sottotitoli.md)

- [17-v9-carte-sottotitoli-disabled.md](17-v9-carte-sottotitoli-disabled.md)
- [18-v9-arresto-sottotitoli-disabled.md](18-v9-arresto-sottotitoli-disabled.md)
- [19-v10-arresto-paragrafo-non-valido.md](19-v10-arresto-paragrafo-non-valido.md)
- [20-backfill-lingua-rilevata.md](20-backfill-lingua-rilevata.md)
- [20-v10-carte-narrazione-ripetitiva.md](20-v10-carte-narrazione-ripetitiva.md)
- [21-v11-arresto-narrazione-non-affidabile.md](21-v11-arresto-narrazione-non-affidabile.md)
- [22-v10-v11-formato-compilation-errato.md](22-v10-v11-formato-compilation-errato.md)
- [23-backfill-lingua-forzata-e-nil-source.md](23-backfill-lingua-forzata-e-nil-source.md)
- [23-v2-epilogo-sotto-il-minimo.md](23-v2-epilogo-sotto-il-minimo.md)
- [24-v2b-epilogo-sotto-il-minimo.md](24-v2b-epilogo-sotto-il-minimo.md)
- [25-v2c-epilogo-sotto-il-minimo.md](25-v2c-epilogo-sotto-il-minimo.md)
- [26-tts-detect-language-dtype.md](26-tts-detect-language-dtype.md)
- [27-objectstore-pin-non-attivo.md](27-objectstore-pin-non-attivo.md)
- [26-v2d-limite-segmenti.md](26-v2d-limite-segmenti.md)
- [28-v2d-audio-window-11ms.md](28-v2d-audio-window-11ms.md)
- [29-tts-timeout-25s-carte.md](29-tts-timeout-25s-carte.md)
- [30-retry-scene-0-missing.md](30-retry-scene-0-missing.md)
- [31-remy-language-mismatch-carte-v2e.md](31-remy-language-mismatch-carte-v2e.md)
- [32-carte-v2e-audio-window-clip-13.md](32-carte-v2e-audio-window-clip-13.md)
- [33-carte-v2f-localized-duration-final-job.md](33-carte-v2f-localized-duration-final-job.md)
- [29-carte-tts-timeout.md](29-carte-tts-timeout.md)
- [30-carte-scena-mancante-al-retry.md](30-carte-scena-mancante-al-retry.md)
- [31-carte-audio-window-451ms.md](31-carte-audio-window-451ms.md)
- [32-carte-localized-clip-duration.md](32-carte-localized-clip-duration.md)
