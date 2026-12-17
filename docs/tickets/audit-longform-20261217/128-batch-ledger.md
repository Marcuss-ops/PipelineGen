# [P1] Batch ledger e recovery: non perdere invii, cancel e revisione del payload

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#128](https://github.com/Marcuss-ops/PipelineGen/issues/128)

## Evidenza
Processi submit-and-poll paralleli terminati dal launcher; registro JSONL mostrava un solo invio mentre i log contenevano più job ID. Cancellazioni manuali basate su file di log e prefissi; revisioni v1/v2/v3 e manifest ricostruito mentre payload attivi erano mantenuti. Causa di perdita record da verificare: race, scrittura non atomica o ACK non persistito.
## Soluzione
1. Batch manifest immutabile con episode_id, revision, payload SHA, idempotency key e destination; separare revision tecnica da editoriale, usare record per tentativo. Per payload tenuti, leggere i byte reali su disco, non metriche ricalcolate su payload diverso.
2. Ledger transazionale con UNIQUE idempotency key, stati PREPARED/SUBMITTING/ACKED/TERMINAL/DELIVERED; persistere intento prima della rete e risposta dopo. Preferire store canonico esistente, non nuovo DB se evitabile. Se JSONL rimane, lock, append singola, fsync e recovery dei record parziali.
3. Riconciliare dopo crash con API per key/job; su timeout non presumere fallimento. Cancel selettivo su job ID registrati e verificare stato terminale e child job, distinguendo già terminale da cancellato. Non riusare destination senza policy di revisione.
4. CLI batch resume/status non dipendente da shell viva; max in-flight secondo readiness/capacity; output CSV/JSON con job/attempt/stage/link e failure class. Agganciare deployment drain e controllare revisioni, bypass solo auditato.
## Test/DoD
10 invii concorrenti, kill fra HTTP ACK e commit, retry dello stesso key, cancel di queued/running/succeeded, riavvio e manifest parziale. Esattamente un record per tentativo e un deliverable per revisione; nessun job orfano. Riferimento: docs/tickets/garlasco-longform-20261214/13-deploy-e-drain.md e 14-orchestrazione-e-status.md.
