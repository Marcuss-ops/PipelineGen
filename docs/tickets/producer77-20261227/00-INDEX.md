# Producer 77 · lavoro locale del 27 dicembre 2026

[Indice generale](../00-INDEX.md) · [Trilogie](../trilogie-20261227/00-INDEX.md) · [FX-LIGHT](../fx-light-20261227/00-INDEX.md)

Nota recovery 2026-12-27: il worktree è stato riportato da un processo esterno a `04343ef8d` e il lavoro è stato recuperato dagli stash; il lavoro è stato poi committato localmente fino a `39b55dc2e` per evitare nuove perdite. Server, CLI e worker sono stati ricostruiti e reinstallati da quella revisione.

Aggiornato 2026-12-27: P77-01/02/03 CHIUSI, P77-04…12 CHIUSI-CODICE; restano solo le certificazioni remote sul Master 51 e un episodio con overlay reali.

12 attività operative, 5 P0 e 7 P1. Sono sottoattività dei ticket esistenti. I file RenderingGen sono relativi al checkout adiacente. La modifica del gestore HTTP del Master 51 resta sul nodo remoto.

Procedere subito con P77-01 e P77-02. P77-03 e i test locali di P77-04/05 possono avanzare in parallelo. Il Master serve per la prova integrata di P77-04/05 e per il caso overlay di P77-12. Seguire intanto i due LIGHT già avviati.

| Ticket | Priorità | Area | Risultato atteso | Origine |
|---|---|---|---|---|
| [P77-01](P77-01.md) | P0 · CHIUSO | RenderingGen · retention | Ripristinare l’export delle chiavi protette | [TR-18](../trilogie-20261227/TR-18.md) |
| [P77-02](P77-02.md) | P0 · CHIUSO | PipelineGen · rilascio | Distribuire e verificare la protezione dello staging | [TR-01](../trilogie-20261227/TR-01.md) |
| [P77-03](P77-03.md) | P0 · CHIUSO | RenderingGen · worker | Riservare spazio per il mux e isolare i tentativi falliti | [TR-03](../trilogie-20261227/TR-03.md) · [TR-04](../trilogie-20261227/TR-04.md) |
| [P77-04](P77-04.md) | P0 · CHIUSO-CODICE · live Master 51 | PipelineGen · client Master | Distinguere il rifiuto della policy dalla scadenza della firma | [TR-05](../trilogie-20261227/TR-05.md) |
| [P77-05](P77-05.md) | P0 · CHIUSO-CODICE | PipelineGen · finalizzazione | Persistenza della ricevuta PREPARED prima di FINALIZE | [TR-06](../trilogie-20261227/TR-06.md) |
| [P77-06](P77-06.md) | P1 · CHIUSO-CODICE | PipelineGen · consegna | Recuperare un MP4 assemblato senza nuovo render | [TR-02](../trilogie-20261227/TR-02.md) |
| [P77-07](P77-07.md) | P1 · CHIUSO-CODICE | PipelineGen · montaggio | Separare punto di decodifica GOP e primo frame visibile | [TR-09](../trilogie-20261227/TR-09.md) |
| [P77-08](P77-08.md) | P1 · CHIUSO-CODICE | PipelineGen · preflight | Certificare sottotitoli e sorgente c01 prima del rendering | [TR-11](../trilogie-20261227/TR-11.md) · [TR-13](../trilogie-20261227/TR-13.md) |
| [P77-09](P77-09.md) | P1 · CHIUSO-CODICE | PipelineGen · DAG | Conservare RenderJobID durante la fusione delle ricevute | [TR-15](../trilogie-20261227/TR-15.md) |
| [P77-10](P77-10.md) | P1 · CHIUSO-CODICE | PipelineGen · SQLite | Misurare e limitare la contesa di outbox e campionamento | [TR-16](../trilogie-20261227/TR-16.md) |
| [P77-11](P77-11.md) | P1 · CHIUSO-CODICE | PipelineGen e RenderingGen · integrazione | Verificare i fix locali contro il pool effettivo | [TR-07](../trilogie-20261227/TR-07.md) · [TR-08](../trilogie-20261227/TR-08.md) · [TR-10](../trilogie-20261227/TR-10.md) · [TR-12](../trilogie-20261227/TR-12.md) · [TR-14](../trilogie-20261227/TR-14.md) |
| [P77-12](P77-12.md) | P1 · CHIUSO-CODICE · overlay live | Producer 77 · qualità e consegna | Verificare i due LIGHT e certificare un render con overlay | [TR-17](../trilogie-20261227/TR-17.md) · [FX e OPS](../fx-light-20261227/00-INDEX.md) |
