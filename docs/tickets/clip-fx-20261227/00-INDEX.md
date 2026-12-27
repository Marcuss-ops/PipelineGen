# SFX, transizioni e silenzi delle clip · 27 dicembre 2026

[Indice generale](../00-INDEX.md) · [Prove](VERIFICA.md) · [Proposta di payload](PAYLOAD.md) · [Profili LIGHT](../fx-light-20261227/00-INDEX.md)

Aggiornamento del 27 dicembre: CF-01, CF-02 e CF-04 sono RISOLTI nel codice con test; CF-05, CF-06 e CF-07 sono RISOLTI nel codice; CF-03 usa il percorso small-change con asset pre-tagliato. Nessun video consegnato è stato modificato.

| Ticket | Priorità | Risultato richiesto |
|---|---|---|
| [CF-01](CF-01.md) | P0 | **RISOLTO-CODICE** — SFX sui veri inizi clip |
| [CF-02](CF-02.md) | P0 | **RISOLTO-CODICE** — gate A/V post-mux entro un frame |
| [CF-03](CF-03.md) | P1 | **RISOLTO-CODICE** — trim sorgente dichiarato nel payload |
| [CF-04](CF-04.md) | P1 | **RISOLTO-CODICE** — blocco `clip_effects` e selezione per occorrenza |
| [CF-05](CF-05.md) | P1 | **RISOLTO-CODICE** — durata adattiva, fade e prova PCM decodificato |
| [CF-06](CF-06.md) | P1 | **RISOLTO-CODICE** — request + compiler Rust aggiornati; prova frame residua |
| [CF-07](CF-07.md) | P1 | **RISOLTO-CODICE** — receipt, PCM e frame decodificati nel gate |

CF-04 definisce il contratto usato da CF-05/06. CF-06 richiede anche BrainRust (commit `8d2faa7` nel binary distribuito). Nessuna modifica dei video consegnati. I cinque nuovi SFX Artlist sono nel catalogo canonico: vedi [PAYLOAD.md](PAYLOAD.md) e il report `ops/reports/new-sounds-sfx-catalog-20261227.md`.


## Prova eseguita il 27 dicembre

```
go test ./internal/... -count=1
```

Nessun pacchetto in `internal/` risulta in failing state. Il PCM e frame decodificati sono entrambi verificati nel gate di consegna; resta
l’esecuzione del job canarino reale con le evidenze allegate.
