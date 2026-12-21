# PERF-YT-02 · P1 · Scegliere tra sezioni e sorgente condivisa

21 dicembre 2026 · Aperto

Estensione del [ticket 15](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/docs/tickets/perf-forensic-20261218/PipelineGen/15-youtube-section-staging.md). [Il planner](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/internal/capabilities/youtube/usecase/extraction_staging.go#L198) unisce già entro 15 s. [Il fanout](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/internal/capabilities/youtube/usecase/extraction_fanout.go#L118) lavora in streaming e acquisisce il semaforo di elaborazione dopo la disponibilità. Il limite di 4 per staging è locale alla chiamata. Quattordici blocchi logici non dimostrano quattordici download. Nel report 797,2 s di staging ricadono nei 879,2 s di fanout, con sovrapposizione.

## Intervento su 77

1. Verificare nel processo attivo la root PIPELINEGEN_YTDLP_MIRROR_ROOT, la policy PIPELINEGEN_YTDLP_MIRROR_SECTIONS, spazio, permessi, retention e hit per firma formato. Root assente o off esclude il mirror. Sezioni off esclude l'uso per intervalli. Fare il primo test in ambiente isolato. Non scaricare indiscriminatamente sorgenti intere.
2. Correlare job, tentativo, blocco e fetch fisico. Registrare attesa di slot, lock del mirror, avvio processo, primo byte, byte di rete, retry, backoff, tempo disco, probe, taglio e ricodifiche. Correggere il warning di extraction_staging.go che annuncia un fallback per segmento quando extraction_fanout.go lo sopprime per errore con Attempted vero. Testare un errore condiviso e contare i processi effettivi.
3. Dopo PERF-YT-01 stimare tempo di sezioni, gruppi e sorgente intera usando costo di avvio, bitrate, durata coperta, velocità effettiva e parallelismo osservato. Preferire copie calde verificate, mantenere la regola del singolo blocco freddo. Se la sorgente intera è troppo grande, il disco è insufficiente o mancano stime attendibili, conservare sezioni limitate. Congelare la scelta per tentativo. Rispettare ambito di accesso, versione e formato.
4. Misurare la concorrenza aggregata di tutti i processi prima di aggiungere limiti. Se più job saturano la rete, ripartire un budget host tra processi con quote e coda equa per sorgente. Contare solo fetch fisici. Riutilizzare i limiti esistenti sui tagli. Non occupare capacità CPU per attese di rete. Su 429 ridurre pressione e rispettare il tempo di ripresa.
5. Applicare [SG-45](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/docs/tickets/script-generate-20261220/45-deploy-drain-guard-and-dirty-build.md) per drenare i job prima del deploy. Verificare stop dei nuovi claim, heartbeat e chiusura dei job attivi. Misurare tempo dalla prima coda includendo tutti i tentativi.

## Rilascio

Confrontare il medesimo batch da 10–15 job. Obiettivo sperimentale di almeno 25% in meno sul p90 di staging, con p90 totale inferiore, più clip certificate per ora, zero differenze nelle finestre e nessun aumento di errori o superamento dei budget. A parità di risultati scegliere meno corsie. In caso di regressione tornare al planner 15 s e ai limiti precedenti per i nuovi job.
