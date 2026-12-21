# SG-44 · P1 · Una decisione dopo PREPARE per flusso diretto e split

Audit del 21 dicembre 2026 · Proposta aperta

Sul 77 [PrepareJob](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/platform/remotejob/client.go#L445) distingue [quattro stati di fallimento](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/platform/remotejob/errors.go#L172). [Il percorso diretto](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/app/modules/script/remote_final_job.go#L391) controlla remoteJobInFlight e altrimenti procede a FINALIZE. [Lo split](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/app/modules/script/remote_final_job_split.go#L126) parte da PREPARED e conserva lo stato solo se in corso. [La funzione condivisa](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/app/modules/script/remote_final_job.go#L495) riconosce RUNNING, QUEUED e RENDERING. [Il polling](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/platform/remotejob/client.go#L587) conosce anche SUCCEEDED, SUCCESS e COMPLETED.

Con una risposta PREPARE riuscita che riporta SUCCEEDED, il diretto tenterebbe FINALIZE e lo split esporrebbe PREPARED. È un caso da simulare. Non è accertato che il Master restituisca tale stato sul replay. [L'handler 51](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/DataServer/internal/handlers/server/pipeline/job_prepare_finalize.go#L38) valorizza anche dispatch_status in funzione della richiesta. Non dedurre da quel campo che il job sia concluso.

## Modifica

1. Registrare fixture anonimizzate di nuovo PREPARE, replay dopo perdita risposta, job attivo, finito, fallito e stato assente. Confermare con il 51 quali combinazioni autorizzano FINALIZE e come riconoscere una preparazione nuova nelle versioni precedenti.
2. Introdurre una funzione pura che riceva ID, stato normalizzato, fase, esito di trasporto e versione. Restituire una delle azioni finalizza, aggancia, verifica risultato, riconcilia, archivia. Conservare ID e stato originale. Entrambi gli adapter consumano la stessa decisione, lo split differisce solo per quando applicarla.
3. Per job attivo riagganciarsi. Per successo verificare corrispondenza del piano, artefatto e stato della consegna richiesta prima del successo locale. Per stato sconosciuto interrogare il Master con attesa limitata e conservare la ricevuta. Su conflitto di lease verificare il proprietario e lo stato prima di sostituire l'ID. Per fallimento definitivo applicare SG-20 e SG-30.
4. Abilitare in osservazione, contare le decisioni discordanti, poi attivare entrambi i percorsi insieme. Se il contratto resta ambiguo lasciare il job in riconciliazione con ID visibile.

## Accettazione

Matrice degli stessi input su entrambi i percorsi. Interrompere dopo creazione e dopo FINALIZE. Un solo job per piano, nessun FINALIZE su job già riuscito o attivo, nessuna nuova identità su timeout ambiguo. Testare separatamente render riuscito con upload pendente. Questo ticket riguarda la decisione di stato, SG-22 riguarda la serializzazione.
