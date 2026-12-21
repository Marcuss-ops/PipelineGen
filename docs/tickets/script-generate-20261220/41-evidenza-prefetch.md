# SG-41 · P1 · Un solo formato per i risultati di prewarm e prefetch

Audit del 21 dicembre 2026 · Proposta aperta

Su 51 [prefetch](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/DataServer/internal/grpcserver/handler_prefetch_lifecycle.go#L44) e [prewarm](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/DataServer/internal/grpcserver/handler_prefetch_lifecycle.go#L147) costruiscono separatamente JSON e WorkerAssetMediaEvidence. Nel primo ramo un errore del catalogo viene registrato e il percorso continua verso markPreparedAsset. Nel secondo si esce su errore e il messaggio di successo parla di media verificati anche se lo store può salvare IDENTITY_ONLY. Questo non prova un dispatch errato. SG-37 ha già ricevuto correzioni in 5bc1d650 e fa8c59e4. Evitare di aggiungere di nuovo i campi audio.

## Modifica

1. Su 57 estrarre da [prefetch](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/RemoteCodex/native/worker-agent-go/internal/worker/prefetch_lifecycle.go) e [prewarm](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/RemoteCodex/native/worker-agent-go/internal/worker/worker_claim_prewarm.go) una conversione comune dal risultato della sonda ai campi media del protocollo. Lasciare distinti richiesta, prenotazione, task e rispettive revisioni.
2. Sul 51 usare un solo adattatore tipizzato per decodificare e validare formato, codec, dimensioni, durata in µs, stream presenti, Hz e canali. Generare JSON dalla stessa struttura. Conservare la differenza tra campo assente e valore zero per worker precedenti.
3. Far restituire allo store l'esito effettivo di SG-42. Distinguere byte presenti, registrazione persistita e media certificati. Consentire il riuso dei byte verificati, richiedere l'esito persistito per le decisioni che dipendono dalla certificazione.
4. Su errore DB ritentare la sola registrazione con identità stabile e limite. Se non è possibile conservarla, richiedere una nuova attestazione dalla cache. Non rilanciare automaticamente download o render. Emettere log e contatori per percorso ed esito effettivo.

## Accettazione

Inviare lo stesso WAV stereo, video muto, immagine e file rifiutato nei due percorsi. Confrontare ogni campo persistito esclusi i dati di correlazione. Iniettare DB indisponibile e duplicazione dell'evento. Zero certificazioni senza commit, un'unica evidenza dopo recupero. Distribuire prima il lettore 51 compatibile, poi il writer 57. Mantenere il vecchio decoder fino al termine dei job precedenti.
