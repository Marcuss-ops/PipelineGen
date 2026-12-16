# Postmortem sessione clip 2026-12-16 — batch 15 job, extra Yaya e 3 video Bugalalla

**Fonte analizzata:** sessione operativa del 16 dicembre 2026 su `refactored/ops/jobs/clips_20261216/` e `refactored/ops/jobs/bugalalla_garlasco_20261216/` (batch 15 job iniziali, verifica indicizzazione, extra Yaya `eaAHXmTPJEA-more`, ultimi 3 video `@Bugalalla`).
**Data:** 2026-12-16
**Obiettivo:** catalogare **ogni problema incontrato** nella sessione, spiegare **per filo e per segno** come risolverlo definitivamente e distinguere i fix locali già applicati dai cambiamenti strutturali ancora aperti.

**Risultato operativo della sessione (per contesto):** 16/16 job `clips_20261216` `SUCCEEDED`, 181/181 segmenti caricati e indicizzati; 3/3 job `bugalalla_garlasco_20261216` `SUCCEEDED`, 65/65 segmenti caricati e indicizzati; nessun commit/push eseguito.

---

## Mappa completa dei 9 problemi

| # | Ticket | Problema | Priorità | Stato attuale | Cambiamento strutturale? |
| --- | --- | --- | --- | --- | --- |
| 01 | [Builder duplicato e arrotondamento durata oltre limite](01-builder-payload-duplicato-e-taglio-durata.md) | `build_payloads.py` copiato per job: la copia vecchia non riapplica il limite dopo l'arrotondamento MM:SS e genera un hook da 16 s con limite 15 s | **P1** | RISOLTO — builder canonico, test, wrapper, dry-run 65 segmenti OK | **SÌ (builder unico)** |
| 02 | [Metadati canale YouTube troncati con flat-playlist](02-metadati-canale-youtube-troncati.md) | `yt-dlp --flat-playlist` tronca i titoli (`...`) e mancano data di caricamento e durata esatta | **P2** | RISOLTO — `latest_channel_videos.py`, test, verifica live canale OK | **SÌ (script condiviso)** |
| 03 | [Trascrizioni YouTube: HTTP 502 senza retry né fallback](03-trascrizioni-502-senza-retry-fallback.md) | 4 video esclusi perché `/api/clips/transcript` risponde 502 (`yt-dlp failed`); nessun retry, classificazione o fallback audio | **P1** | RISOLTO — retry/classificazione UI/API, client strutturato, fallback Whisper verificato, 4 video recuperati | **SÌ (retry + fallback)** |
| 04 | [Aggiunta clip a video già processato senza flusso append/dedupe](04-aggiunta-clip-video-gia-processato-senza-append.md) | Per Yaya servono 48 segmenti in più nella stessa cartella: merge manuale di output, ID e verifica; rischio duplicati | **P1** | RISOLTO — `--append` canonico, dry-run Yaya 10+48=58, test, verifica aggregata OK | **SÌ (append canonico)** |
| 05 | [Interviste lunghe senza soglia minima di copertura](05-interviste-lunghe-copertura-editoriale-minima.md) | Intervista NoJumper da 88 minuti: primo job con soli 10 segmenti, l'utente ne ha chiesti molti di più | **P2** | RISOLTO — audit copertura + gate, Yaya base KO / finale OK, test | **SÌ (gate copertura)** |
| 06 | [Monitoraggio batch: timeout 540 s e uscita 0 con job ancora running](06-monitoraggio-batch-timeout-e-uscita-zero.md) | `wait_all.py` esce con `TIMEOUT` e exit 0 mentre `KY2REyCqGBI` è ancora `RUNNING`; servono altri 183 s | **P2** | RISOLTO — `clips_wait.py` timeout dinamico, exit 0/1/2, `--resume`, test | **SÌ (monitor unico)** |
| 07 | [Helper cue/editoriale ad hoc e quoting annidato](07-helper-cue-editoriale-ad-hoc-e-quoting.md) | `show_cues.py` interpreta i range come secondi e filtra male; heredoc dentro `with-velox-auth bash -c` rompe il quoting; errori Python temporanei | **P2** | RISOLTO — `clip_cues.py` + test, wrapper job, docs quoting sicuro | **SÌ (tool unico testato)** |
| 08 | [Verifica Drive/indice duplicata e fragile per job split](08-verifica-drive-indice-duplicata-e-split-job.md) | `verify.py` e `verify_indexed.py` copiati per job; richiedono modifiche manuali per job multipli sulla stessa cartella | **P2** | RISOLTO — `clips_verify.py`, test, verifica reale 181/181 e 65/65 con Drive | **SÌ (verifica canonica)** |
| 09 | [Trascrizioni auto-tradotte preferite all'originale](09-trascrizioni-auto-tradotte-scelta-lingua.md) | `fetch_transcripts.py` prova `it` prima di `en`: su video inglesi/spagnoli può prendere caption auto-tradotte invece dell'originale | **P2** | RISOLTO — selezione originale, audit 19/19 originali, campi `translated`, test | **SÌ (selezione traccia originale)** |

---

## Ordine rigoroso di esecuzione consigliato

1. **Fermare il drift dei builder e delle verifiche ([Ticket 01](01-builder-payload-duplicato-e-taglio-durata.md), [Ticket 08](08-verifica-drive-indice-duplicata-e-split-job.md)):** estrarre un'unica libreria/CLI per costruire payload e verificare consegna; ogni job conserva solo editoriali e sorgenti. Questo elimina alla radice i bug copiati da un job all'altro.
2. **Rendere affidabile l'acquisizione sorgenti ([Ticket 02](02-metadati-canale-youtube-troncati.md), [Ticket 03](03-trascrizioni-502-senza-retry-fallback.md), [Ticket 09](09-trascrizioni-auto-tradotte-scelta-lingua.md)):** script unico per ultimi N video con metadati completi, trascrizioni con retry/classificazione/fallback e scelta della traccia originale.
3. **Rendere sicuro l'append su video esistenti ([Ticket 04](04-aggiunta-clip-video-gia-processato-senza-append.md)):** controllo finestre già presenti, ID progressivi, output unito e verifica del totale cartella.
4. **Alzare la qualità editoriale e il monitoraggio ([Ticket 05](05-interviste-lunghe-copertura-editoriale-minima.md), [Ticket 06](06-monitoraggio-batch-timeout-e-uscita-zero.md), [Ticket 07](07-helper-cue-editoriale-ad-hoc-e-quoting.md)):** gate di copertura per interviste lunghe, monitor con timeout proporzionale ed exit code corretto, utility cue testata.
5. **Verifica finale:** rieseguire i job di controllo su `clips_20261216` (181/181) e `bugalalla_garlasco_20261216` (65/65), più test automatici dei nuovi strumenti.

---

## Chiusura 2026-12-16

Tutti i 9 ticket sono **RISOLTI** nel repository: strumenti condivisi in `ops/tools/` con test in `ops/tools/tests/`, fix Go su `GET /api/clips/transcript` (retry, `error_class`, `attempts`, `http_status`, `retryable`, `prefer_original`, `translated`), wrapper minimi nelle cartelle job, documentazione in `docs/operations/media-clip-discovery-and-review.md` §5. Prove: `python3 -m pytest -q ops/tools/tests` verde; `go test ./internal/capabilities/assets/youtube/...` verde; `clips_verify.py --drive` verde su `clips_20261216` (181/181) e `bugalalla_garlasco_20261216` (65/65); 4 trascritti Charleston recuperati e indicizzati (19/19 ok); fallback Whisper verificato su video sintetico senza sottotitoli (1 cue prodotta). I ticket di questa ondata sono chiusi in locale; nessun commit/push eseguito.
