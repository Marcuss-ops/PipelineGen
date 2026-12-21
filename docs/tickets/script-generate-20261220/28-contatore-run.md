# SG-28 · P0 · Contare una volta il fallimento di un tentativo con più render

Aperto · 21 dicembre 2026 · [Indice](AUDIT-DOPPI-PROCESSI.md)

Estende [SG-11](11-errori-terminali.md) e [SG-20](20-errori-budget.md). Il difetto è visibile nel codice. Manca la correlazione con gli eventi dello specifico 91/3.

## Evidenza
- [finishLocalizedRenderJoin](../../../internal/capabilities/scripts/runner_phase_voiceover_metrics.go#L337-L370) conserva il primo errore ma, se cancelExpected è falso, chiama failRunWithRetry per ogni errore letto dal canale.
- [failRunWithRetry](../../../internal/capabilities/scripts/runner_lifecycle.go#L309-L366) legge il contatore e persiste attempt+1 anche quando non schedula altre esecuzioni. [SQLite](../../../internal/platform/sqlite/scripts/run_repository.go#L185-L214) salva il valore ricevuto. Un errore di lettura può inoltre far ripartire il conteggio da zero.
- [Handler](../../../internal/capabilities/scripts/jobs/generation_handler.go#L620-L637) mostra AttemptCount/MaxRetries. Il runner consente nextAttempt <= 3, [pendingRunRetry](../../../internal/capabilities/scripts/jobs/generation_handler.go#L683-L693) rifiuta AttemptCount >= 3. La classe deterministica esiste già e prevale nel gestore. ErrFinalJobPending può ancora attraversare il percorso di fallimento del run.

## Riproduzione e modifica
1. Simulazione aritmetica isolata eseguita, senza runtime Go. Con contatore iniziale zero, un solo join, cancellazione non attesa e scritture sequenziali tutte riuscite, 1, 5 e 91 errori portano rispettivamente a 1, 5 e 91. Recuperare log del job con run_id, attempt_id, avvii effettivi, callback figlie e aggiornamenti FailRun prima di attribuire il caso reale.
2. Nel test Go creare canale con 91 errori e repository spia. Drenare il canale, salvare dettagli per unità, scegliere una causa primaria stabile privilegiando l'errore originario rispetto a cancellazioni derivate. Eseguire una sola transizione di fallimento del passo e del run fuori dal ciclo. Per errore permanente interrompere nuovi dispatch e annullare i figli tenendo attivo il drenaggio.
3. Proteggere anche altri percorsi con scrittura atomica condizionata su run_id, ID di esecuzione e stato attivo. Un secondo evento del medesimo tentativo aggiorna soltanto diagnostica. Se lettura fallisce non assumere zero. Usare una sola funzione per classificazione, budget, next_retry_at e decisione del padre.
4. Esplicitare se 3 significa tentativi totali o retry aggiuntivi. Proposta coerente col limite del gestore, 3 esecuzioni totali. Persistenza e handler devono applicare la stessa regola. Separare contatori di avvio, errori figli, attese remote, riprese e retry reali. Su remoto ancora attivo conservare job ID, rinviare la lettura dello stato senza nuovo submit né incremento del budget.
5. Regressione con 0/1/5/91 errori, callback concorrenti, timeout reale, input invalido, 100 polling, arresto worker e riavvio. Con 91 errori nel primo tentativo attendere una scrittura di fallimento, 91 dettagli e 1/3. Al limite nessun retry schedulato. Non mascherare lo storico con un semplice clamp a 3.
