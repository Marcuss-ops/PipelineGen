# Trilogie del 26–27 dicembre 2026

[Indice generale](../00-INDEX.md) · [Registro dei 51 invii e prove](VERIFICA.md)

**Riepilogo del 27 dicembre 2026.** Le schede riportano 6 TR chiusi nel codice per il perimetro indicato, 1 parziale e 11 aperti. Vedi le [attività del Producer 77](../producer77-20261227/00-INDEX.md) per rilascio e verifiche.

**12 episodi consegnati secondo il resoconto.** Il database conferma 12 invii riusciti, 25 falliti e 14 cancellati. Ogni progetto ha un solo successo. Tutti i successi usano categorie overlay disabilitate. Restano da certificare il percorso remoto con overlay e l’equivalenza editoriale delle varianti. Non è stata ripetuta la verifica audiovisiva su Drive.

## Ordine di intervento

1. Proteggere gli artifact con TR-01, 02 e 18. Il GC locale e la retention ObjectStore operano su risorse diverse.
2. Stabilizzare il worker con TR-03 e 04 prima di ritentare la stessa clip. Il secondo invio ha effettivamente ottenuto un nuovo claim.
3. Tracciare le fasi di TR-06, correggere la policy di TR-05 e certificare TR-07–09. Un prewarm respinto da solo non spiega l’assenza di ID.
4. Portare i controlli TR-10–13 prima del fan-out. Chiudere TR-14–16 con prove di concorrenza. Usare TR-17 per l’accettazione finale.

P0 indica rischio di interruzione o blocco di un percorso richiesto. P1 indica affidabilità, qualità o copertura residua. Le priorità sono proposte. Le quattro patch del resoconto sono già presenti nel checkout. I test di accettazione descritti nei ticket restano da eseguire salvo indicazione esplicita nel registro delle prove.

| Ticket | Priorità | Intervento | Stato al rilievo |
|---|---|---|---|
| [TR-01](TR-01.md) | P0 | Proteggere lo staging durante il GC | CHIUSO-CODICE (deploy GC/stager) |
| [TR-02](TR-02.md) | P1 | Riprendere la consegna dopo un errore di staging | CHIUSO-CODICE |
| [TR-03](TR-03.md) | P0 | Riservare spazio per il mux prima di riempire la cache L2 | CHIUSO · prova tmpfs |
| [TR-04](TR-04.md) | P0 | Recuperare una clip fallita senza riusare output incompleti | CHIUSO |
| [TR-05](TR-05.md) | P0 | Configurare la politica delle sorgenti sul Master | CHIUSO-CODICE · Master 51 remoto |
| [TR-06](TR-06.md) | P0 | Rendere osservabile e riprendibile PREPARE e FINALIZE | CHIUSO-CODICE |
| [TR-07](TR-07.md) | P1 | Eliminare il panic e le collisioni degli ID di prewarm | CHIUSO-CODICE |
| [TR-08](TR-08.md) | P1 | Verificare le sorgenti con lo stesso metodo della firma | CHIUSO-CODICE |
| [TR-09](TR-09.md) | P1 | Preservare continuità e griglia GOP dopo gli overlay | CHIUSO-CODICE · attivazione strict da consumer |
| [TR-10](TR-10.md) | P1 | Unificare il calcolo della finestra fixed-media | CHIUSO-CODICE |
| [TR-11](TR-11.md) | P1 | Validare i sottotitoli prima di impegnare le lane | CHIUSO-CODICE |
| [TR-12](TR-12.md) | P1 | Validare la famiglia di animazioni sul pool effettivo | CHIUSO-CODICE (parte repo) |
| [TR-13](TR-13.md) | P1 | Garantire una sorgente certificata per la scena c01 | CHIUSO-CODICE |
| [TR-14](TR-14.md) | P1 | Conservare la causa delle cancellazioni overlay | CHIUSO-CODICE (parte repo) |
| [TR-15](TR-15.md) | P1 | Evitare la perdita del RenderJobID al ricongiungimento del DAG | CHIUSO-CODICE |
| [TR-16](TR-16.md) | P1 | Contenere la contesa SQLite di outbox e campionamento | CHIUSO-CODICE |
| [TR-17](TR-17.md) | P1 | Certificare la consegna rispetto al piano editoriale | CHIUSO-CODICE · overlay live remoto |
| [TR-18](TR-18.md) | P0 | Ripristinare l’esportazione delle chiavi protette per la retention | CHIUSO |

## Collegamenti con il lavoro precedente

Vedere anche [latenza e fallimenti SL](../script-latenza-20261226/00-INDEX.md), in particolare SL-05 sulle cancellazioni condivise e SL-07 sulle cause terminali. Gli identificativi TR restano locali a questo audit. I riferimenti ../RenderingGen indicano il checkout adiacente, ispezionato in sola lettura.
