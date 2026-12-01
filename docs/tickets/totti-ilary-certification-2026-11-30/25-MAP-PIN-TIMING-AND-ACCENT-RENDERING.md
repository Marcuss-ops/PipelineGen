# Timing pin e palette mappa semplificati nel renderer live

**Data:** 2026-12-01  
**Priorità:** P2 — perdita di dettaglio visivo nelle mappe  
**Stato:** APERTO — mappe visibili, contratto per-pin incompleto

## Evidenza R17

Le mappe Roma e Curva Sud sono nel piano, sono state renderizzate e compaiono nel master. Le decisioni live segnalano `per_pin_timing_not_ported`, `pin_presentation_simplified` e, per alcune composizioni, `area_glow_not_ported`.

Nel frame R17 a 26 s Roma è visibile con pin e label. La mappa Curva Sud mostra la palette semplificata con pin/label, ma non espone tutte le proprietà accent e il timing per-pin dichiarati dal piano. Non è un errore di coordinate e non blocca il requisito P0 del ticket 21.

## Lavoro richiesto

- Portare nel renderer effettivo le finestre temporali per singolo pin e le proprietà colore/accent dichiarate nel piano.
- Se il renderer non supporta una proprietà richiesta, riportare `UNSUPPORTED` nel report invece di dichiararla applicata.
- Aggiungere fixture per due pin con start time e colori distinti, verificando frame iniziale, handoff e frame finale.
- Certificare la versione host effettivamente distribuita.
