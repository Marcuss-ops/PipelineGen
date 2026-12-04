# V11 arresto: copione finale contiene affermazioni non affidabili

**Status:** FIXED IN CODE + DB BONIFIED (2026-12-04) — artifact da revisionare
**Priority:** P1
**Area:** Script generation / groundedness editoriale
**Observed:** 2026-12-04
**Job:** `job_1796389170440295584_8098647a` (`SUCCEEDED`)
**Payload:** `contorno-arresto-1989-v11.generate.json`
**Artifact:** Google Drive file `1pMosgq--w9fy6ZwtulCQ8ZALl4mguASX`

## Errore

Il job ha completato il render, ma il copione iniziale attribuisce a Michela Greco il ruolo di "capocommissione" durante l'interrogatorio e usa formulazioni vaghe non sostenute da riferimenti puntuali. Il testo inizia: "Michela Greco, capocommissione, presiede questi momenti cruciali" senza fonte né contesto che sostenga l'affermazione. La qualità del testo non è sufficiente per un documentario pronto all'uso.

## Causa osservata

Il generatore ha prodotto una narrazione fluida solo in apparenza, con nomi/ruoli non verificati. Ridurre il budget locale delle parole ha sbloccato la validazione tecnica, ma non ha corretto la debolezza del grounding. L'output riporta 4.829 parole e audio di 2.515.542 ms (circa 41:56), nel range di durata.

## Azione

Revisionare e verificare ogni affermazione con fonti affidabili prima di usare o ridistribuire il video. Per un nuovo tentativo, fornire materiale fattuale e citazioni verificate per ciascuna scena oppure approvare lo script prima del TTS; la sola validazione tecnica non basta.

## Esito tecnico

Rendering completato: 22/22 localized render riusciti; file pubblicato su Drive. Ticket aperto per la qualità editoriale, separato dal successo tecnico del job.

## Bonifica e prevenzione (2026-12-04)

- La riga `Michela Greco, capocommissione.` (confidenza 0,756, quindi sopra il
  filtro 0,65) è stata quarantinata insieme alle altre 208 righe inaffidabili;
  vedi `ops/jobs/de_gennaro_contorno_20261204/db-cleanup-20261204/README.md`.
- Il gate canonico pre-prompt (`gencore/source_text_canonical.go`) blocca testi
  strutturalmente corrotti e omette i transcript sotto 10 parole: un frammento
  ASR non può più essere citato come fatto. La correttezza dei nomi resta
  responsabilità editoriale (`required_facts`, revisione umana).
