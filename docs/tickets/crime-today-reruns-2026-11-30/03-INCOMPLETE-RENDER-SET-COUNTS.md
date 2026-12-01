# Ticket 03 — Conteggi incoerenti in `INCOMPLETE_RENDER_SET`

**Stato:** rerun riusciti; causa radice aperta  
**Priorità:** alta — correttezza del completamento job

## Evidenza

Il job `job_1796063739296007575_c2f4102d` (`crime-today-borsa-carte-contorno-20261130-rerun-r2`) è fallito in `PUBLISHING_DOCUMENTS` con:

`INCOMPLETE_RENDER_SET: expected=27 successful=27 failed=2`

Il conteggio dichiara tutti i 27 render attesi riusciti e contemporaneamente due fallimenti. Il r4 successivo ha completato 29/29 render; il master r6 ha completato 49/49.

## Impatto

Il job può essere classificato come incompleto per metriche che non concordano, anche quando il conteggio dei render riusciti raggiunge il numero atteso. Questo rende difficile distinguere un buco nel set da errori secondari o duplicati.

## Criteri di accettazione

- Rendere mutuamente coerenti `expected`, `successful` e `failed`, definendo esplicitamente come vengono conteggiati retry, duplicati e unità fuori dal set atteso.
- Includere nel messaggio diagnostico gli ID delle due unità fallite e la relazione con il conteggio atteso.
- Aggiungere una verifica del caso `successful == expected && failed > 0` per assicurare che il job usi la semantica prevista.
