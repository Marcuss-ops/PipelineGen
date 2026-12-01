# Final job remoto non scarica un asset Drive autenticato

**Data:** 2026-12-01  
**Priorità:** P1 — final job fallisce in `PUBLISHING_DOCUMENTS`  
**Stato:** APERTO — retry automatico R4 riuscito; preflight worker-fetch ancora da correggere

## Evidenza

Job `job_1796119250232742232_3932e0ba`, correlation `typewriter-black-dates-numbers-20261201-r3`: il lavoro locale ha completato voiceover e rendering, ma il remote final job `job_f97ddd8e7cdf3fe6` è fallito durante `preparation task ... source`.

Il resolver ha tentato di scaricare asset hash `9beb3feb7eca91b6404c19ef17e31d02135f6abb93539e05f61da679e62ec2ca`, Drive file `1GRJGqoDtNkuyGQeuYn1JRdbkPQXenQ3b`. Google ha risposto con redirect a `accounts.google.com/ServiceLogin`; il worker ha rifiutato correttamente l'host inatteso. Il preflight locale aveva comunque riportato l'asset di fondo nero come `resolved=true`, `certified=true`, senza verificare che il worker remoto possa leggerne i byte.

## Diagnosi e lavoro richiesto

- Verificare permessi/ACL e modalità di download del file Drive `1GRJGqoDtNkuyGQeuYn1JRdbkPQXenQ3b`.
- Materializzare l'asset in uno storage condiviso leggibile dal worker oppure usare un asset Drive accessibile al worker; non disabilitare il controllo anti-redirect.
- Aggiungere un preflight remoto o una prova di reachability/autorizzazione che distingua `catalog-resolved` da `worker-downloadable`.
- Ripetere lo stesso test typewriter con una chiave nuova solo dopo aver certificato il fetch remoto.

Il sistema ha avviato automaticamente il retry R4 `job_1796119952816784697_13452c3a` dopo il fallimento R3. R4 è ancora `RUNNING`; non è stato lanciato un altro retry manuale. R18 Totti era già attivo quando il retry automatico è comparso e usa clip certificate e sfondo avorio. Finché entrambi sono attivi non verranno inviati altri job.


## Aggiornamento R4

Il retry automatico `job_1796119952816784697_13452c3a` è terminato `SUCCEEDED` e il relativo output è stato pubblicato. Il fallimento R3 resta riproducibile come problema di reachability del file Drive nel remote final job; il successo del retry non dimostra che il preflight verifichi l'accesso dal worker. Mantenere aperto il ticket per il controllo ACL/fetch remoto e aggiornare il test con una prova ripetibile.
