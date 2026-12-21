# SG-43 · P1 · Regole comuni per i trasferimenti condivisi

Audit del 21 dicembre 2026 · Proposta aperta

Sul 51 la [migrazione 195](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/DataServer/internal/store/migrations/sqlite/195_job_required_asset_transfers.sql) correla riferimenti e trasferimenti verificati per worker e chiave. [Il recupero amministrativo](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/DataServer/internal/store/store_admin_assembly_recovery.go#L550) cerca per digest tra worker con hash verificato e READY o CACHE_HIT. [Il flusso live](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/DataServer/internal/store/store_asset_download_progress.go#L148) cancella i riferimenti per worker e chiave e li ricrea dai jobRefs ricevuti, associando per SHA anche prima della verifica. La migrazione ha già introdotto le associazioni di SG-38. Resta da distinguere il significato delle righe. Un evento parziale sarebbe rischioso se trattato come elenco completo.

## Modifica

1. Tenere il manifest come elenco degli asset richiesti. Rappresentare distintamente il trasferimento osservato, la copia verificata su un worker e l'assegnazione effettiva del job. Più asset logici possono puntare allo stesso SHA. Una copia su un altro worker è candidata al riuso.
2. Verificare chi produce jobRefs. Documentare snapshot completo o aggiornamento parziale con numero progressivo per worker, chiave e generazione trasferimento. Per aggiornamenti parziali fare upsert solo dei riferimenti presenti e rimozione esplicita per quelli cessati. Sostituire l'insieme solo con snapshot completo più recente, in transazione.
3. Estrarre una vista comune per copie verificate con digest normalizzato, hash_verified=1 e stato READY o CACHE_HIT. Unire l'assegnazione quando si chiede se il worker scelto è pronto. Per telemetria conservare anche i trasferimenti pendenti. Il recupero non deve dipendere dalla completezza della telemetria.
4. Usare la stessa proiezione in live, riparazione e nuova migrazione incrementale. Non modificare la 195 già applicata. Confrontare prima gli insiemi delle tuple per job, asset, worker e chiave, senza cancellare dati.

## Accettazione

Job A e B condividono SHA su 57, A ha due alias. Mandare un delta solo per A, poi un vecchio snapshot, poi una copia su altro worker. B rimane, entrambi gli alias di A sono visibili, la copia esterna non rende pronto 57. Simulare recovery due volte e confrontare con il live a parità di stato. In caso di divergenza sospendere la riparazione automatica e mantenere il manifest.
