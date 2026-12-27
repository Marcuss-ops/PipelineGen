# SFX, transizioni e silenzi delle clip · 27 dicembre 2026

[Indice generale](../00-INDEX.md) · [Prove](VERIFICA.md) · [Proposta di payload](PAYLOAD.md) · [Profili LIGHT](../fx-light-20261227/00-INDEX.md)

Sette ticket aperti. Correggere prima il percorso degli effetti e lo scarto audio/video. La verifica finale di CF-07 va preparata già durante CF-01.

| Ticket | Priorità | Risultato richiesto |
|---|---|---|
| [CF-01](CF-01.md) | P0 | Ripristinare gli SFX richiesti sui veri inizi clip |
| [CF-02](CF-02.md) | P0 | Impedire la consegna con due secondi di scarto audio/video |
| [CF-03](CF-03.md) | P1 | Ritagliare i silenzi ai bordi preservando parole, pause e sincronismo |
| [CF-04](CF-04.md) | P1 | Selezionare effetti e transizioni per singola occorrenza dal payload |
| [CF-05](CF-05.md) | P1 | Adattare gli SFX fra 100 e 1000 ms e verificarne l’udibilità |
| [CF-06](CF-06.md) | P1 | Selezionare light leak da 200 a 1000 ms per taglio |
| [CF-07](CF-07.md) | P1 | Dimostrare nel file finale quali effetti sono udibili e visibili |

CF-01, 02 e la misurazione di CF-03 si possono affrontare sul Producer. CF-04 definisce il contratto usato da CF-05/06. CF-06 richiede anche BrainRust e la prova del percorso con overlay sul Master e sul worker. Nessuna modifica dei video consegnati.
