# SFX, transizioni e silenzi delle clip · 27 dicembre 2026

[Indice generale](../00-INDEX.md) · [Prove](VERIFICA.md) · [Proposta di payload](PAYLOAD.md) · [Profili LIGHT](../fx-light-20261227/00-INDEX.md)

Aggiornamento del 27 dicembre: CF-01, CF-02 e CF-04 sono RISOLTI nel codice con test; CF-03, CF-05, CF-06 e CF-07 sono PARZIALI con residuo esplicito nei singoli ticket. Nessun video consegnato è stato modificato.

| Ticket | Priorità | Risultato richiesto |
|---|---|---|
| [CF-01](CF-01.md) | P0 | **RISOLTO-CODICE** — SFX sui veri inizi clip |
| [CF-02](CF-02.md) | P0 | **RISOLTO-CODICE** — gate A/V post-mux entro un frame |
| [CF-03](CF-03.md) | P1 | **PARZIALE** — report/edges sulla sorgente; applicazione al piano residua |
| [CF-04](CF-04.md) | P1 | **RISOLTO-CODICE** — blocco `clip_effects` e selezione per occorrenza |
| [CF-05](CF-05.md) | P1 | **PARZIALE** — durata 100-1000 ms; fade e prova PCM residui |
| [CF-06](CF-06.md) | P1 | **PARZIALE** — request compiler aggregiornata; consume Rust e prova frame residui |
| [CF-07](CF-07.md) | P1 | **PARZIALE** — receipt e gate attivi; A/B decodificato residuo |

CF-01, 02 e la misurazione di CF-03 si possono affrontare sul Producer. CF-04 definisce il contratto usato da CF-05/06. CF-06 richiede anche BrainRust e la prova del percorso con overlay sul Master e sul worker. Nessuna modifica dei video consegnati.


## Prova eseguita il 27 dicembre

```
go test ./internal/... -count=1
```

Nessun pacchetto in `internal/` risulta in failing state. I residui indicati
nei ticket PARZIALI richiedono modifiche al renderer Rust (fade/PFM,
light-leak timing) o un job reale con misure sui frame/PCM decodificati.
