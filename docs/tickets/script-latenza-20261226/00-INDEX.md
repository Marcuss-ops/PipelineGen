# SL · Latenza e affidabilità di script.generate

26 dicembre 2026 · 21 ticket Markdown (15 CHIUSO-CODICE, 6 PARZIALE, 14 DA CERTIFICARE: la certificazione live non è ancora stata eseguita) · [Verifica e riproduzione](VERIFICA.md) · [Indice generale](../00-INDEX.md)

## Ordine di intervento

1. **SL-01 e SL-02 insieme**. Eliminare il vuoto di heartbeat tra enqueue e dequeue e fermare il lavoro revocato. SL-03 riguarda un altro timer. Questi due tipi di stallo coinvolgono 11 job e 318,02 minuti su 380,51 di FAILED (83,6%). È tempo dei job coinvolti, non una previsione di risparmio.
2. In parallelo proteggere il risultato già prodotto con SL-08, 09, 16 e 17. Per il conteggio degli incidenti applicare SL-07. Ridurre i retry e rendere sicuri gli arresti con SL-05 e 06.
3. Anticipare le verifiche sulle scene e preservare il piano con SL-10…14. Certificare il percorso locale e risolvere gli errori remoti residui con SL-15 e 18.
4. Solo su una base stabile confrontare i profili di concorrenza e i tempi residui con SL-04 e 19…21. Nessun aumento automatico a sei lane.

## Registro

| Ticket | Priorità | Intervento |
|---|---|---|
| [SL-01](SL-01.md) | P0 | Mantenere il lease durante tutta la coda GPU |
| [SL-02](SL-02.md) | P0 | Fermare subito il lavoro dopo la perdita di proprietà |
| [SL-03](SL-03.md) | P0 | Isolare gli stalli IPC nello stato prepared |
| [SL-04](SL-04.md) | P1 | Misurare il parallelismo reale e dimensionare le lane |
| [SL-05](SL-05.md) | P1 | Contenere retry e cancellazioni dei render condivisi |
| [SL-06](SL-06.md) | P1 | Distinguere arresti ordinati e crash del worker |
| [SL-07](SL-07.md) | P1 | Rendere attendibili tempi e cause terminali |
| [SL-08](SL-08.md) | P0 | Ripristinare lo staging del video quando manca .partial |
| [SL-09](SL-09.md) | P0 | Verificare il lease del broker dopo upload lunghi |
| [SL-10](SL-10.md) | P1 | Diagnosticare la durata fisica mancante prima del TTS |
| [SL-11](SL-11.md) | P1 | Rifiutare finestre oltre la clip prima della generazione |
| [SL-12](SL-12.md) | P1 | Evitare la rigenerazione integrale per testo corto |
| [SL-13](SL-13.md) | P1 | Stabilizzare il piano audio tra freeze e join |
| [SL-14](SL-14.md) | P1 | Garantire la ricevuta certificata per ogni placement |
| [SL-15](SL-15.md) | P1 | Verificare il profilo FFmpeg prima dei trim |
| [SL-16](SL-16.md) | P0 | Recuperare la preparazione remota prima del TTL |
| [SL-17](SL-17.md) | P0 | Verificare la reperibilità dei frammenti dal Master |
| [SL-18](SL-18.md) | P1 | Riconciliare il conflitto CAS dello spool di upload |
| [SL-19](SL-19.md) | P1 | Ridurre il costo di assemblaggio a parità di output |
| [SL-20](SL-20.md) | P1 | Separare completamento e consegna Drive dove consentito |
| [SL-21](SL-21.md) | P2 | Misurare e ottimizzare audio e TTS sul percorso critico |

## Come leggere i riferimenti

Percorsi relativi alla root PipelineGen. RG indica `../RenderingGen/renderinggen`, Q indica `../RenderingGen/queue`, BR indica `../BrainRust/pipelinegen-muscles/src`. I collegamenti esterni funzionano nel workspace con checkout affiancati. Le linee si riferiscono al working tree ispezionato. Le modifiche sono proposte. I test di chiusura restano da implementare o eseguire sui rispettivi servizi.

Coordinare il lavoro con [audit PA](../perf-audit-20261226/00-INDEX.md), [render RP](../perf-render-20261224/00-INDEX.md) e [benchmark GPU VS-07](../perf-generation-speed-20261222/VS-07-benchmark-lane-gpu.md). Le priorità sono proposte in base a impatto e perdita di lavoro già eseguito.


## Stato dopo l’attuazione locale — 2026-12-26

Tutti i 21 ticket hanno ricevuto una modifica di codice o una verifica documentale. **CHIUSO-CODICE** significa codice + test verdi nei repository locali, non ticket chiuso in produzione. Conteggio canonico (fonte di verità: questa tabella): 15 **CHIUSO-CODICE** (incluso SL-07), 6 **PARZIALE** (SL-05, 16, 18, 19, 20, 21: manca ancora codice/contratto), 14 **DA CERTIFICARE** (deploy, fault injection, wave, benchmark o log di proprietari esterni). Le due dimensioni si sovrappongono: un ticket CHIUSO-CODICE può essere anche DA CERTIFICARE.

Comandi verificati:
```bash
cd refactored && go build ./... && go test ./... -count=1
cd RenderingGen/renderinggen && go build ./... && go test ./... -count=1
cd RenderingGen/queue && go build ./... && go test ./... -count=1
cd BrainRust && cargo test -p pipelinegen-muscles --lib
cd refactored && python3 -m pytest ops/tools/tests/... -q
cd refactored && bash scripts/ci/check-tickets.sh docs/tickets/00-INDEX.md docs/tickets/script-latenza-20261226
```

Nessun servizio attivo è stato riavviato e nessun job/config di produzione è stato modificato.


## Da fare — piano residuo

Questa tabella elenca le azioni residue, non il conteggio degli stati: include sia i 6 PARZIALE sia i ticket CHIUSO-CODICE in attesa di certificazione. Gli stati canonici sono nella sezione precedente.

| Ticket | Residuo | Dove si chiude |
|---|---|---|
| SL-01, SL-02, SL-03, SL-06, SL-09, SL-15 | certificazione live/fault injection sul build distribuito | RenderingGen + wave controllata |
| SL-04, SL-19, SL-21 | benchmark A/B (lane, assemblaggio, audio BrainRust) | ambienti dedicati, con metriche già instrumentate |
| SL-05 | persistenza budget render | repository locali |
| SL-08, SL-17 | individuazione cleanup/expiry esterni | service proprietari |
| SL-10, SL-11, SL-12 | riconciliazione casi storici e preflight con durata fisica | PipelineGen + evidenze job |
| SL-13 | deep copy completa e `go test -race` | PipelineGen |
| SL-16, SL-18, SL-20 | contratto Master TTL, spool CAS, outbox Drive | servizi remoti + PipelineGen |

Ogni ticket contiene ora una sezione **Da fare — residue** con checkbox operative, prerequisiti e prova di chiusura. Nessun job, config o servizio attivo è stato modificato.


### Chiusure aggiuntive senza lancio di job

- **SL-13**: snapshot strutturale degli slice audio/timeline nel binding; test mirato verde anche con `-race`.
- **SL-14**: audit esatto dei placement cablato al `completeRun`, con normalizzazione delle proiezioni legacy di lingua e finestra; i 4 runner storici tornano verdi.


### Chiusura SL-07 (ultima wave)

- `Cancel` aggiorna `duration_ms` con lo stesso timestamp della transazione, senza toccare la semantica storica del tempo attivo.
- Test dedicati: 30 s di wall su job avviato, 0 su job mai avviato, dual-read con `Job.ElapsedMS()`.
