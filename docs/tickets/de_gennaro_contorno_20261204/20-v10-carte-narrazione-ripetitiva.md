# V10 carte: copione finale generico e non affidabile

**Status:** FIXED IN CODE + DB BONIFIED (2026-12-04) — artifact da revisionare
**Priority:** P1
**Area:** Script generation / groundedness editoriale
**Observed:** 2026-12-04
**Job:** `job_1796388642247306280_0efd81c1` (`SUCCEEDED`)
**Payload:** `contorno-carte-caso-de-gennaro-v10.generate.json`
**Artifact:** Google Drive file `1YzDYVE6PYh6swjR3CbR28or6LCX0kJTR`

## Errore

Il render è riuscito, ma il copione consegnato contiene formulazioni generiche e ripetitive, compresa una frase apparentemente inventata/mal trascritta attribuita all'interrogatorio ("Lo sarò ricco buono, toduccio il caiglione"). Nei primi paragrafi si ripete la formula "L'interrogatorio di Totuccio Contorno rivela..." e si fanno affermazioni vaghe sulle carte senza identificarne contenuto, data o provenienza. L'artifact ha 5.343 parole (audio 2.485.216 ms), quindi la durata è nel range richiesto ma la sostanza non è pronta per l'uso editoriale.

## Causa osservata

Il brief globale e i temi per scena non hanno dato al modello materiale fattuale sufficiente per sostenere 50 scene lunghe. La generazione ha rispettato il conteggio complessivo ma non l'accuratezza e la varietà narrativa. I sottotitoli non erano il problema di questo job.

## Azione

Revisione umana del copione prima di usare l'artifact. Per il prossimo tentativo, fornire evidenza fattuale distinta per ciascuna scena (atti, date, citazioni verificate e attribuzione), oppure scrivere e approvare il testo delle scene prima di TTS; non accettare il solo superamento del word budget come criterio di qualità.

## Esito tecnico

Rendering completato: 22/22 localized render riusciti; file pubblicato su Drive. Ticket aperto per la qualità editoriale, separato dal successo tecnico del job.

## Bonifica e prevenzione (2026-12-04)

- Le tracce ASR che avevano prodotto le frasi inventate sono state messe in
  quarantena (`is_current=0`) e i loro asset riacquisiti solo in modo
  controllato. Dettaglio, numeri e rollback in
  `ops/jobs/de_gennaro_contorno_20261204/db-cleanup-20261204/README.md`.
- Nuovo gate canonico prima dell'iniezione nel prompt
  (`gencore/source_text_canonical.go`): un `source_text` con encoding rotto,
  placeholder, marcatori di prompt o ripetizioni degeneri fallisce chiuso prima
  di qualsiasi chiamata al modello; i transcript di evidenza sotto
  `MinEvidenceTranscriptWords` (10) vengono omessi invece di essere offerti come
  citazione. Test: `source_text_canonical_test.go`.
