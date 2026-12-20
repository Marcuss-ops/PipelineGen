# P0 — Invii duplicati durante ripresa e timeout

**Aperto** · [Indice audit](AUDIT-DOPPI-PROCESSI.md)

Estende [SG-13](13-coda.md). Il difetto riguarda il runner Python del batch 19 dicembre. Non generalizzarlo a ogni chiamata API.

[queue_runner.py](../../../ops/jobs/batch_20261219/queue_runner.py#L81-L164) cambia insieme progetto e chiave a ogni tentativo. Salva running prima del sottoprocesso e job_id dopo la sua fine. Il secondo ciclo esclude solo done e alcuni failed. Un errore transitorio può cambiare identità anche se l'output contiene già un job_id.

## Riproduzione offline eseguita
Eseguire main con load_items in memoria, salvataggio, disco, token, sleep e rete simulati. Sostituire subprocess.run con un registratore di argv[2] che ritorna exit 1 e righe JSON separate per job_id=jobA ed error=timeout. Per il polling simulare TIMEOUT. Con slug demo si osserva quanto segue.

| Stato | retries | ID | Invii |
|---|---|---|---|
| cancelled | 0 | assente | demo-v3-r1 |
| running | 1 | assente | demo-v3-r2 |
| running | 0 | old | demo-v3-r1 |
| done | 0 | assente | nessuno |

Con pending e provider_timeout al posto di timeout si osservano r1 e r2 anche se è stato restituito jobA. Con running, retries=1 e ID old, il timeout non reinvia subito. Sono chiamate simulate al sottoprocesso, non prova di due video prodotti.

## Correzione
1. Conciliare in sola lettura stato locale, job server e consegne come SG-13. Preservare cancellazioni e revisioni sostituite. Un solo proprietario per episodio con vincolo persistente.
2. Consentire un primo submit solo a pending approvato. Persistere atomicamente progetto stabile, revisione, digest canonico e chiave prima della richiesta. Dividere submit e polling. Salvare subito l'ID da risposta strutturata, senza analizzare insieme stdout e stderr.
3. Per running senza ID o risposta ambigua cercare la chiave sul server. Se la ricerca non è disponibile usare replay con la stessa chiave solo se l'API garantisce idempotenza, altrimenti sospendere per riconciliazione. Per ID noto riprendere il polling sino allo stato terminale e verificare la consegna richiesta. Un timeout del client lascia stato incerto.
4. Distinguere retry HTTP da nuova esecuzione autorizzata dopo errore terminale. Nessun recupero automatico di cancelled. Testare arresto prima/dopo POST, due runner, risposta persa, errore con ID, stato terminale senza Drive richiesto e consegna obbligatoria ancora pendente.
5. Accettare con una sola creazione server per revisione e zero nuovi invii nei casi cancellati o già attivi. Registrare submit, attach, retry e cause separatamente.

## Riscontro sulla coda versionata
Nel [file al commit fe8e781](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/ops/jobs/batch_20261219/queue_state.json) risultano 3 done, 3 failed, 15 pending e 1 running con retries=1 senza job_id. Proprio quest'ultimo caso produce r2 nella simulazione. SG-13 descrive invece una fotografia locale con un cancelled. Non assumere che lo stato versionato sia quello operativo. Riconciliare la chiave r1 sul server e le eventuali cancellazioni prima di qualsiasi riavvio.
