# Mike Tyson — ticket qualità render e traduzione 10 lingue

**Stato:** Aperto — nessuna certificazione 10/10 completata
**Aggiornato:** 2026-11-29
**Ticket di certificazione collegato:** [01-MIKE-TYSON-10LANG-PROGRESSIVE-CERTIFICATION.md](01-MIKE-TYSON-10LANG-PROGRESSIVE-CERTIFICATION.md)

## Problema

I render di prova non rispettano ancora il formato richiesto in modo ripetibile per tutte le lingue. La forma del payload passa il preflight, ma il render può avere intro non volute, mappe geograficamente errate, conflitti di overlay, poche frasi o meno di dieci overlay per scena. Il ritmo della voce varia tra lingue anche con `tts_rate: 0%`.

## Risultato richiesto

Produrre e verificare per EN, IT, PL, RU, DE, ES, PT-BR, FR, TR e ID:

- un video breve e uno lungo, entrambi orizzontali 16:9 (1920×1080);
- voiceover localizzato a ritmo naturale, verificato con durata audio e parole/minuto;
- nessun video intro generato all'apertura;
- clip video varie e pertinenti, senza intro clip indesiderate;
- almeno 10 overlay renderizzati per ogni scena, non solo un valore massimo richiesto;
- frasi, mappe corrette, card-entità e catene presenti e senza sovrapposizioni;
- render H.264/AAC riuscito, frame iniziale leggibile e pubblicazione Drive verificata.

## Cosa stiamo facendo

1. Preparati payload single-language per short e long in `ops/jobs/mike_tyson_multilang_v2/` con TTS `0%`, `intro: null`, canvas 16:9 e voiceover localizzato.
2. Eseguiti render EN/DE di prova per misurare il comportamento reale del planner e dell'audio, invece di trattare il preflight come certificazione.
3. Ridotte le catene e il budget frasi nei payload brevi dopo i conflitti IT/PL.
4. Isolato un errore di identità asset nel long EN: un MP4 content-addressed con stesso SHA/dimensione arrivava tramite URI diversi. È pronta una correzione locale che accetta questi alias e ha due test mirati verdi; non è ancora stata distribuita né verificata con un render.
5. Aggiornato il ticket principale con gli ID job, i file Drive, le metriche e i fallimenti riproducibili.

## Evidenze correnti

- **EN short v2**, job `job_1795941316459753214_40c428dd`: `SUCCEEDED`, Drive `published`, file `1F-QMAZ5CdvxpdhN0dv-mneCAc5nEmVKc`. 1920×1080, 70,959 s audio, 169 parole, 142,9 parole/minuto, 13 overlay totali con conteggi per scena 6/3/4 e solo 4 frasi su 15. La mappa Brooklyn mostra per errore Brooklyn, Ohio ed è presente dal frame iniziale. Non certificato.
- **DE short proof precedente**, job `job_1795940652921467589_0e56301b`: `SUCCEEDED`, Drive `published`, file `1UFmkm5-zCR9sTSfz3wLnUOEe5nZ4bwId`. 171 parole in 110,875 s (92,5 parole/minuto), 17 overlay totali, 7/5/5 per scena. Non certificato e non è il payload DE v2.
- **IT short proof**, job `job_1795940610605730939_c6afd7d0`: fallito in `COMPILING_AUDIO` per una frase sovrapposta a una card-entità.
- **PL short proof**, job `job_1795940610710851708_2cbe6d4a`: fallito in `PUBLISHING_DOCUMENTS` perché una catena non trovava 377 frame liberi.
- **EN long v2**, job `job_1795940559820125284_e2950ab2`: fallito in `PUBLISHING_DOCUMENTS` per alias URI dello stesso asset content-addressed.

## Matrice di avanzamento

`Payload` indica solo che esiste una variante candidata; `Preflight` non equivale a un render verificato. Le righe passeranno a **certificato** solo con video pubblicato e criteri di accettazione soddisfatti.

| Lingua | Short | Long | Stato attuale |
|---|---|---|---|
| EN | Render v2 riuscito, non conforme | Render v2 fallito | Correggere planner/mappa e ripetere entrambi |
| IT | Prova precedente fallita | Payload candidato, non renderizzato | Retry dopo correzione conflitto |
| PL | Prova precedente fallita | Payload candidato, non renderizzato | Retry dopo correzione catene |
| RU | Payload candidato, non renderizzato | Payload candidato, non renderizzato | Da eseguire |
| DE | Prova precedente riuscita, non conforme | Payload candidato, non renderizzato | Ritmo/overlay da correggere e ripetere |
| ES | Tentativo precedente annullato | Payload candidato, non renderizzato | Da eseguire |
| PT-BR | Tentativo precedente annullato | Payload candidato, non renderizzato | Da eseguire |
| FR | Tentativo precedente annullato | Payload candidato, non renderizzato | Da eseguire |
| TR | Tentativo precedente annullato | Payload candidato, non renderizzato | Da eseguire |
| ID | Tentativo precedente annullato | Payload candidato, non renderizzato | Da eseguire |

## Lavoro rimanente

1. Il job non correlato `job_1795941991273907620_f70d3b44` è terminato `FAILED` alle `08:50:11Z`; prima di riavviare il servizio e distribuire il fix di identità asset, completare gli altri fix planner e verificare che non ci siano nuovi job live.
2. Ripetere il long EN e confermare che il fix chiuda il fallimento in `PUBLISHING_DOCUMENTS`.
3. Correggere il planner: la richiesta di almeno 10 overlay deve essere una quota effettiva per scena; le frasi richieste devono materializzarsi; le mappe devono rispettare i luoghi disambiguati; le catene devono avere finestre temporali valide. La disattivazione mappe per scena ha una guardia Go locale, ancora da verificare.
4. Verificare un nuovo short EN e un render localizzato di controllo prima di inviare wave più ampie. Misurare il ritmo per ogni locale e adeguare la velocità senza alterare il timbro in modo innaturale.
5. Eseguire short e long per le 10 lingue in wave piccole. Registrare job ID, status, ID/link Drive, `ffprobe`, parole/minuto, `intro`, overlay effettivi per scena e tipi overlay presenti.
6. Aggiornare questa matrice progressivamente; non promuovere il solo preflight o i job `SUCCEEDED` con Drive ancora non pubblicato a certificazione.

## Criteri di chiusura

- 20 video pubblicati su Drive, 10 brevi e 10 lunghi;
- ogni file è 1920×1080, H.264/AAC e senza intro generata;
- metriche audio per tutti i 20 output in una fascia di parlato naturale, con verifica manuale dei campioni;
- almeno 10 overlay effettivi in ogni scena, compresi esempi verificati di frasi, mappe, entità e catene in ogni lingua;
- nessuna mappa errata, overlay che nasconde la clip iniziale o conflitto temporale;
- tabella lingua per lingua aggiornata con evidenza riproducibile e link Drive.

## Fix locale planner — 2026-11-29

### Certificazione r15 — 2026-11-30

- Deploy pulito PipelineGen `b87fb036d` e BrainRust `ee4c292`; SHA live verificati.
- Job long EN `job_1796030082575769727_e67daa1f` inviato con
  `PIPELINEGEN_EDITORIAL_GATE_POLICY=strict` e attesa Drive publication.
- Il job è fallito in `COMPILING_AUDIO`: `maps_dynamic_map_render` per
  `static__new-york__map__01` ha superato il timeout di cinque minuti.
- Nessun report gate finale e nessuna pubblicazione Drive. Ticket aperto:
  [06-R15-DYNAMIC-MAP-RENDER-TIMEOUT.md](06-R15-DYNAMIC-MAP-RENDER-TIMEOUT.md).
- La suite Go pulita `internal/capabilities/scripts` resta rossa su due
  aspettative di test non allineate e sul fixture condiviso mancante; dettagli
  nei ticket [03](03-GO-PHRASE-HARD-LIMIT-TEST-DRIFT.md),
  [04](04-GO-RUN-BUDGET-DATE-TAIL.md) e
  [05](05-CLEAN-WORKTREE-CROSS-REPO-FIXTURE.md).

### Verifica successiva — 2026-11-29

- Il recupero delle frasi esplicite ora controlla le finestre già pianificate
  prima dell'inserimento. Una frase che collide temporalmente con una card
  entità, una frase o una catena viene omessa; è coperto il caso della frase
  aggiunta dopo il compiler che prima poteva fallire in `COMPILING_AUDIO`.
- Verifiche Go completate: `go test ./internal/capabilities/scripts/...` e
  `go test ./internal/capabilities/...` sono verdi.
- Il servizio risponde e non ha job `RUNNING` al momento del controllo.
- Il protocollo v2 espone `max_overlays_per_scene`, che è un tetto massimo;
  non definisce un minimo. Il requisito di 10 overlay effettivi per scena è
  quindi ancora aperto: non va simulato duplicando overlay o conteggiando
  segmenti non renderizzati. Serve una quota minima supportata dal planner e
  contenuti/asset distinti sufficienti, seguiti da un render di controllo.
- Nessun deploy o nuovo render è stato eseguito: il worktree contiene ancora
  modifiche non committate e il gate richiede un albero pulito.

- Aggiunta una guardia al confine di adozione del piano: dopo la risposta del compiler Rust e prima del sealing, PipelineGen rimuove gli item `map` appartenenti a scene con `overlay_categories.maps = disabled`.
- Aggiunta geocodifica contestuale: se una scena scrive un luogo ambiguo seguito da un altro luogo esplicito, il secondo viene risolto prima e fornisce il contesto certificato per il primo. Il caso `Brooklyn, New York City` ora passa al geocoder con stato/paese NY/US.
- Aggiunto il recupero delle frasi esplicite assenti dal piano Rust: inserisce solo superfici già presenti nelle annotazioni e le ancora ai tempi parola certificati. Il job EN storico aveva 15 richieste esplicite ma solo 4 card pianificate, pur avendo le frasi nelle annotazioni.
- Le catene fuse senza alcuna finestra libera possono essere scartate in modo tipizzato durante l'assemblaggio, evitando di far fallire tutto il final job in pubblicazione.
- Verifica locale: `go test ./internal/capabilities/scripts/geography ./internal/capabilities/scripts/overlayplan ./internal/capabilities/scripts/finaljob` passa. I fix non sono ancora deployati né verificati con un render.
- Restano aperti quota minima effettiva di 10 overlay per scena, validazione dei render EN/localizzati, calibrazione TTS per lingua e deploy/retry long EN del fix asset.
