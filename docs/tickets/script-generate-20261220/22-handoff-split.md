# P2 — Ridurre conversioni duplicate di PREPARE e FINALIZE

**Aperto** · [Indice audit](AUDIT-DOPPI-PROCESSI.md)

Nel [percorso split](../../../internal/app/modules/script/remote_final_job_split.go#L67-L108) finalJobSplitPlan decodifica il piano anche senza preflight. [BuildFinalJobSplitEnvelopeV1](../../../internal/capabilities/scripts/finaljob/final_job_payload.go#L65-L89) lo decodifica di nuovo con validazione stretta. [MasterPayloads](../../../internal/kernel/script/finaljob/contract.go#L521-L529) rivalida e [converte entrambe le parti](../../../internal/kernel/script/finaljob/contract.go#L122-L145). Durante FINALIZE si ricostruiscono anche i dati PREPARE. Solo una parte viene inviata per fase. Il dump opzionale riscrive entrambi i file, benché il piano di consegna venga aggiunto al PREPARE nella prima fase. Non è un doppio montaggio.

## Correzione
1. Benchmark su 90 e 500 scene, riportare ns/op, B/op, allocazioni, tempo di conversione e dimensioni, dump acceso e spento. Separare rete e preparazione. HandoffMS e SplitPrepareMS partono entrambi da started e includono PrepareMS. Evitare di sommarli. Misurare fino alla vera serializzazione, oltre payloadBuiltAt.
2. Decodificare una volta con controllo campi sconosciuti e trailing JSON, riusare il piano tipizzato per preflight. Mantenere controlli dopo modifica del worker pin e del piano di consegna. Condividere solo dati immutabili verificati.
3. Separare adattatori PREPARE e FINALIZE mantenendo validazione dei vincoli incrociati e degli asset. Scrivere il dump solo della fase realmente inviata, distinguere tentativi e non sovrascrivere il PREPARE originale.
4. Test equivalenza payload, numeri interi grandi, hash e chiavi, piano alterato respinto, resume dopo riavvio e confronto del dump con richieste catturate. Conservare entrambe le operazioni remote. Adottare l'ottimizzazione se il benchmark mostra beneficio.
