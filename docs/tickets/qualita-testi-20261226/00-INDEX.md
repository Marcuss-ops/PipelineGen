# Wave QT-REG — Regressione qualità testi · 2026-12-26

**Stato:** APERTO — 1 ticket (1 P0); soluzione strutturale implementata in repository per il gate Go, i builder mafia/malanga e i metadati clip. Resta bloccata la rigenerazione Garlasco (generatore/trascritti assenti).
**Scopo:** verificare e correggere la regressione della wave [QT 2026-12-24](../qualita-testi-20261224/00-INDEX.md), chiusa come "5/5 RISOLTI", sui video prodotti il 25/12.
**Area:** `ops/jobs/garlasco_recent_5ep_20261225`, `ops/jobs/mafia_magistrati_pentiti_5ep_20261225`, `ops/jobs/malanga_5ep_20261225`, `ops/jobs/clips_youtube_new_20261226`.

[Indice generale](../00-INDEX.md)

## Ticket

| ID | Problema | Priorità | Stato |
|---|---|---|---|
| [QT-REG-01](QT-REG-01-regressione-narrazione-template-e-asr-troncato.md) | Narrazione di nuovo template-driven, quote/topic ASR troncati e metadata clip inquinati | P0 | APERTO |
| [Soluzione strutturale QT-REG-01](QT-REG-01-SOLUZIONE-STRUTTURALE.md) | Verifica fattuale e fix file-per-file (builders, gate Go, metadati clip, schema) | P0 | IMPLEMENTATA in repository; Garlasco bloccato |

## Collegamenti

- [Wave QS 2026-12-26](../qualita-scene-20261226/00-INDEX.md) —difetti residui di qualità sui job già prodotti (ASR grezzo, narrazione senza valore, epiloghi generici, overlay spenti).
- [QT-01 boilerplate](../qualita-testi-20261224/QT-01-boilerplate-source-text.md)
- [QT-03 struttura narrativa](../qualita-testi-20261224/QT-03-struttura-narrativa-payload.md)
- [QT-05 budget parole e epilogo](../qualita-testi-20261224/QT-05-budget-parole-e-epilogo.md)
