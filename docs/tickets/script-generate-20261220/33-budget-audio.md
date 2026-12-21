# SG-33 · P1 · Verificare il timeout Go/Rust sulle produzioni lunghe

Aperto · 21 dicembre 2026 · [Indice](AUDIT-DOPPI-PROCESSI.md)

Il report indica 10 minuti su v20/v21 e superamento in v22. Verificare la patch sulla build effettivamente installata prima di intervenire ancora.

1. Acquisire SHA e configurazione di wrapper, chiamante e mixer. Registrare deadline del contesto padre, timeout RPC, budget Rust e tempi di attesa, mix, encoding e certificazione. Identificare quale deadline scade per prima.
2. Calcolare il budget una volta con margine per trasferimento risultato e certificazione. Se il padre scade prima, respingere il piano o correggere il budget a monte. Distinguere assenza di progresso e limite assoluto. Propagare cancellazione e attendere uscita del processo.
3. Testare audio di durata tale da superare 600 secondi di elaborazione con progresso, mixer fermo e cancellazione esplicita. Verificare una sola esecuzione, nessun processo residuo e durata certificata. In v23 riusare il master audio se digest del piano e contenuto coincidono.
