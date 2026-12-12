# Semantic benchmark kit — BrainRust + PipelineGen

12 testi sintetici, 48 scene, sei lingue. Non sono articoli di ricerca né testi pronti per la pubblicazione: sono fixture di collaudo con fatti storici di contesto e un esempio finanziario esplicitamente ipotetico. Le annotazioni sono proposte da revisionare, non gold umano esaustivo. Nessuna immagine o mapping di entità viene iniettato nel payload.

## Contenuto
- `requests/`: richieste native `analyze_script` (scene fisse).
- `gold/`: attese indipendenti dall'output, da usare solo dopo l'esecuzione.
- `texts/`: testi per il CLI esistente `cmd/semantic-extract` (il CLI può ricomporre i confini delle scene).
- `payloads/`: bozze V3 derivate dalla fixture runtime editoriale esistente. NON sono state validate contro il server live. Usare `/api/script/preflight` prima di ogni submit; adattare eventuali campi ai contratti realmente installati. Il profilo è ibrido, senza final job o destinazione Drive esplicita, con TTS per ottenere timing reali. Non è una suite stock_only: quella va derivata da un payload stock certificato sul server.

## Esecuzione
Dal checkout PipelineGen, dopo deploy pulito e verifica del modello/immutabilità CAS, usare `run-brainrust.sh` con ambiente equivalente a quello del servizio. Non stampare credenziali. Il runner salva output e controlla soltanto schema, scene e status: NON certifica accuratezza semantica o immagini. Rivedere i gold e usare/estendere lo scorer già presente in `semantic_acceptance/`.

Per PipelineGen riutilizzare `tests/operational/editorial_runtime_cert.sh` e `tests/operational/lib/common.sh`: generalizzare prima i controlli hardcoded Albano, italiano, Drive e budget con gold per caso e CAS-first. Usare i payload come input dopo preflight e avviare i job uno alla volta. Non modificare la configurazione per far passare il test. Le immagini sono acquisite a runtime; le etichette attese non devono entrare nella query. Il test negativo 12 deve ammettere zero PERSON e zero ritratti; 09 e 11 richiedono review delle categorie non-persona e della lane contestuale, non ritratti.

Per i test stock_only clonare il profilo stock funzionante e certificato, mantenendo identico il testo; confrontare scope=entity e per_scene, required=false e required=true, cache fredda controllata e warm. Mai azzerare il CAS di produzione. Non eseguire immagini dinamiche prima di certificare il fix CAS. Aggiungere anche replay di 13 scene del vero caso Belén e test di fallimento modello. Solo dopo passare a tre mini video e poi ai longform.

Le query attese sono esempi, non stringhe da iniettare o imporre. Per immagini di eventi, controllare soggetto, luogo, epoca, fonte, diritti e coerenza editoriale con una contact sheet; una ricerca riuscita o uno SHA valido non provano la correttezza semantica. Non accettare NOT_RUN come PASS.
