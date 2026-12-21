# RJ-02 — Rendere stabile il root di staging condiviso

**Stato:** PARZIALE — ROOT RIPRISTINATA; CLEANUP ESTERNO DA RISOLVERE  
**Priorità:** P1  
**Area:** download sezioni YouTube / storage temporaneo  
**Job:** `job_1797783310234090706_b573b398`, `job_1797783308223698191_e302b12b`; il report `ops/jobs/keefe_d_tupac_20261220/REPORT.md` documenta tre job della stessa famiglia.

## Errore osservato

Gli item falliscono in `section_staging_failed`: il probe dello spazio non riesce a fare stat su `/var/tmp/pipelinegen/stock_pipeline_staging` (`no such file or directory`). Il problema si propaga a tutti gli item coperti dal blocco condiviso. Gli item sono non retryable; ripetere il job senza riparare il path non può risolvere l’errore.

Il report Keefe D attribuisce un incidente simile a un processo GC che avrebbe rimosso la directory durante l’elaborazione e annota che ricrearla ha sbloccato tentativi successivi. È un’indicazione concreta di gara tra cleanup e job; per questi due ID i log non identificano ancora il processo responsabile.

## File da controllare

- `internal/app/wiring/buildbundle/build_bundles_staging.go`: root configurato.
- `internal/capabilities/assets/providers/stock/stockpipeline/staging.go`: lifecycle e rilascio dello staging.
- `internal/capabilities/youtube/usecase/extraction_fanout.go`: errore per tutte le finestre del blocco.
- Unit file, tmpfiles e job cleanup del worker: identificare chi rimuove il path.

## Modifica richiesta, passo per passo

1. Nel wiring dello stager creare e verificare il root prima di accettare nuovi job: directory, ownership, mount e spazio libero. Un probe fallito deve bloccare il job prima della fan-out.

2. Creare un sottodirectory univoco per job/attempt sotto il root stabile. Scrivere un marker con job ID, attempt ID, creazione, scadenza lease e versione. Non usare il root condiviso come area di lavoro eliminabile.

3. Consentire al GC di eliminare solo jobdir con marker valido, lease scaduta e nessun job attivo. Non rimuovere o ricreare il root con lease attive. In assenza di marker valido, conservare i dati e registrare un warning.

4. Fare in modo che `Prepare` possa ricreare in modo atomico una directory di job mancante. Non deve mascherare root assente o filesystem non montato: verificare il parent e lo spazio prima del download, quindi ripetere il probe.

5. Se `systemd-tmpfiles` o altro cleanup rimuove dati vecchi sotto `/var/tmp`, spostare il path a una directory di servizio con policy esplicita. La scadenza deve rispettare le lease e lo stato job, non solo l’età dei file.

6. Classificare l’errore come recuperabile solo dopo una riparazione verificata. Se il probe fallisce, conservare gli item non processati nel manifest; non ripetere il batch intero mentre il root resta assente.

7. Registrare root assente, ricreazione, lease attive, byte liberi e GC deferito. Il messaggio deve indicare operazione e path.

## Test richiesti

- GC concorrente con stager: il root resta presente durante una lease.
- Lease scaduta: il cleanup rimuove solo il jobdir del marker scaduto.
- Root assente prima dell’accettazione: errore rapido senza job parziale o download.
- Root rimosso tra probe e scrittura: ricreazione sicura o errore recuperabile senza N nuove richieste yt-dlp.
- Riavvio worker: job attivi riusano staging valido; job scaduti vengono raccolti.

## Criteri di chiusura

- [ ] Identificato il processo che ha rimosso il path nell’incidente Keefe D.
- [ ] GC non elimina root o jobdir con job attivi.
- [ ] Il probe fallisce prima del download e espone causa e misura.
- [ ] Un canarino completa gli item con cleanup concorrente simulato.
