# Ticket Garlasco longform del 14 dicembre 2026

I ticket partono dai job persistiti, dai log di submit, dai payload operativi e dal codice PipelineGen in questo checkout. Gli esiti dei job descrivono gli incidenti osservati. Le prove di chiusura documentano ciò che resta da eseguire.

| Ticket | Priorità | Stato |
| --- | --- | --- |
| [01 · Intro e outro con clip di durate diverse](01-intro-multiclip.md) | P0 | PARZIALE — builder corretto e testato; canarino mancante |
| [02 · Audio originale senza asset nel piano canonico](02-binding-audio-clip.md) | P0 | PARZIALE — policy e canarino passano; resume e clip senza audio mancanti |
| [03 · Durata 35–50 minuti, raccordi brevi ed epilogo unico](03-durata-e-struttura.md) | P0 | PARZIALE — due longform nel budget; Pedali longform e revisione editoriale mancanti |
| [04 · Identità TTS verificata fino ai byte finali](04-voce-pitch-mix.md) | P0 | APERTO — richieste con lo stesso profilo; artifact di scena/checkpoint non certificati |
| [05 · Clip italiane pertinenti, con selezione motivata per episodio](05-pertinenza-e-lingua.md) | P0 | APERTO — contaminazione riprodotta nei payload storici |
| [06 · Accesso dei worker alle clip e profili di montaggio misurati](06-cas-e-profilo-media.md) | P1 | PARZIALE — due consegne leggono i rispettivi asset; fallback e fixture mancanti |
| [07 · Cue utilizzabili e grafica approvata in intro e corpo](07-cue-e-grafica.md) | P1 | APERTO — verifica end-to-end |
| [08 · Durata del file AAC pulito nel piano audio](08-audio-post-durata.md) | P0 | CHIUSO — fixture e `ffprobe` sul master consegnato concordano |
| [09 · Copertura video insufficiente alla coda del final job](09-griglia-frame-finale.md) | P0 | APERTO — riprodotto, origine dello scarto da misurare |
| [10 · Retry dello stesso episodio bloccato dallo script del tentativo fallito](10-overlap-e-retry.md) | P1 | PARZIALE — lineage nuovo e confronto cross-episodio corretti; legacy da riconciliare |
| [11 · Misurare riuso di render, TTS e assenza di generazione Gemma](11-riuso-e-verbatim.md) | P1 | PARZIALE — guardia fingerprint sul checkpoint implementata; manca prova live di resume/cache e contatore LLM per run |
| [12 · Parità fra preflight, decoder e piano finale](12-preflight-runtime.md) | P0 | PARZIALE — decoder annidato verificato; validazione del piano runtime ancora differita |
| [13 · Readiness, drift e riavvii che interrompono job](13-deploy-e-drain.md) | P1 | PARZIALE — deploy verde; canarino di consegna/ripresa ancora aperto |
| [14 · Ripresa della sequenza e verifica della consegna Drive](14-orchestrazione-e-status.md) | P1 | PARZIALE — tre clips consegnati; ripresa, durata e revisione editoriale longform aperte |
| [15 · Locator Master per `video.source.certify.v1`](15-master-source-certify-locator.md) | P0 | CHIUSO — retry Pedali v3 completato source-certify e consegna Drive |
| [16 · Piano di lavoro e criteri di accettazione](16-piano-di-lavoro-e-accettazione.md) | P0 | IN CORSO — baseline e accertamenti iniziali completati |
| [17 · Cache del master audio separata per artifact TTS](17-cache-master-identita-tts.md) | P0 | PARZIALE — piano e cache ora legano fingerprint+SHA; manca prova di lineage nel manifest video consegnato |

## Ordine di esecuzione

1. Risolvere insieme le finestre delle intro e le guardie anticipate (01, 12), poi validare i placement con audio originale (02).
2. Certificare durata audio e griglia video sul piano reale (08, 09).
3. Preparare i tre cut secondo durata, clip, voce e stile approvati (03–07). Conservare un’identità stabile per ciascun episodio (10).
4. Chiudere la provenienza dell'audio prima del canarino (04, 11), includendo riferimenti preesistenti in checkpoint e file effettivamente agganciati al piano.
5. Verificare placement ripetuti, frame di coda e recupero asset (02, 09, 15); mantenere testo invariato nei retry tecnici (10).
6. Verificare readiness e supervisione prima del canarino (13, 14), poi distribuire solo a job attivi zero. Il canarino deve passare ascolto/verifica degli artifact prima di autorizzare nuovi longform.
7. Chiudere i ticket con commit o verifica live ripetibile, riportando job ID, durata, profili vocali e SHA dei file controllati.

## Verifiche storiche eseguite il 14 dicembre 2026

- `go test ./internal/app/modules/voiceover/... ./internal/capabilities/scripts/finaljob/... -count=1` → PASS. Copre la durata del file codificato nel post-processing TTS (ticket 08) e le finestre per placement dell’intro (ticket 01).
- `make verify-agent` → PASS (foundation, static, componenti script, voiceover, rust, docs).
- Deploy pulito del commit `c2a6551fe` verificato: binario installato SHA-256 `89bb57b2d19f8b346aca1e6461a0cc7e536f026fb575d1b96d515c0b9045ad15`, `/health` e `/ready` HTTP 200, `git_dirty=false`, zero job attivi al controllo.
- Pedali clips v3 `job_1797277013369413915_00034d25` ha completato 42/42 render e il final handoff; `final_video_delivered=true`, file Drive `1dF8vj5RLCXY0Y3-LExVu_qPU9g5vakJs`. Questo risolve l’incidente del locator per il percorso live verificato; non certifica il cut longform editoriale.

Queste verifiche sono storiche e non chiudono la nuova richiesta. La build runtime attuale è `c2a6551fe`; il checkout sotto esame è `89fc555dd`. Al controllo del 15 dicembre `/ready` risponde 200 ma segnala un job attivo: non riavviare né installare un binario fino al drain. I risultati vocali precedenti verificano i parametri delle richieste TTS, non la provenienza dei byte audio collegati a ciascun placement consegnato.

Gli artefatti editoriali sono in [ops/jobs/garlasco_revisione_20261214](../../../ops/jobs/garlasco_revisione_20261214/). Il log del primo tentativo è `submit-all-35m.log`. Quello della v2 è `submit-all-35m-v2.log`. Il database locale dei job è la prova dello stato terminale, e l’API autenticata fornisce anche lo stato di consegna.
