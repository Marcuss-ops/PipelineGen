# P1 — Limitare la memoria dei piani split e preservare la ripresa

**Aperto** · [Indice audit](AUDIT-DOPPI-PROCESSI.md)

[storeFinalJobSplitHandoff](../../../internal/app/modules/script/remote_final_job_split.go#L231-L252) inserisce il piano per job_id, la lettura non lo elimina. Nei riferimenti ispezionati alla mappa splitHandoffs non emerge una rimozione. Con adapter longevo la memoria può crescere con i job distinti. Dopo perdita della cache FINALIZE ricostruisce il piano di base alle righe 166–177. La crescita reale dipende dalla durata dell'adapter.

## Correzione
1. Verificare la durata dell'istanza nel wiring. Contare entry, byte stimati, età, hit, miss e ricostruzioni senza etichettare le metriche con ID ad alta cardinalità. Profilare heap dopo 1, 100 e 1000 job sequenziali sulla stessa istanza.
2. Rilasciare la voce dopo conferma definitiva di FINALIZE o terminalità accertata inclusi cancel e stale. Non eliminare al primo accesso. Per esiti ambigui mantenere una finestra di ripresa e riconciliare il job remoto.
3. Introdurre limite di byte e scadenza con protezione degli utilizzi attivi. Su cache miss usare manifesto persistito o ricostruire deterministicamente, verificare binding e digest di PREPARE prima di FINALIZE. Non creare un secondo job.
4. Testare concorrenza con race detector, remoto già attivo, retry, riavvio, cancellazione e perdita di risposta. Accettare se le entry terminali vengono rilasciate, la memoria si stabilizza e la ripresa mantiene ID e digest originari.
