# QS-05 — Tutti gli `overlay_categories` sono `disabled`

**Stato:** CHIUSO — `overlay_for_beat` + validatore; numeri/citazioni/titoli attivi con evidenza nel testo — non è la causa dei testi cattivi, ma ne amplifica l'effetto: quando il testo contiene una data o un numero, lo spettatore non lo vede.
**Priorità:** P2 (miglioramento editoriale; va fatto dopo QS-02/03/04 perché le grafiche devono derivare da fatti già puliti).
**Area:** `ops/jobs/*/build_payloads.py` (`DISABLED`), `ops/scripts/build_longform_story_payload.py`, `internal/capabilities/scripts/usecase/gencore/generation_validator.go`, `docs/operations/editorial-composition-groups.md`.

## Sintomo

Ogni scena dei 15 job ha tutti i 10 `overlay_categories` a `disabled`: nessuna frase a schermo, nessun numero, nessuna citazione evidenziata, nessun titolo, nessuna mappa. Il video è solo clip + sottotitoli + VO.

## Evidenza

**Evidenza:** campo `scene.overlay_categories` dei 15 job; dettaglio in [VERIFICA.md](VERIFICA.md).

- Mafia: 528/528 categorie `disabled` (10 × 87 scene × 5 episodi + intro).
- Malanga: 506/506 per episodio.
- Garlasco: 484/484 o 506/506 per episodio.
- King Azoulay: 330/330.
- I builder dichiarano esplicitamente `DISABLED = {k: "disabled" for k in [phrases, images, numbers, quotes, brand_text, maps, charts, recaps, titles, bullets, entities]}` (per esempio `king_azoulay_downfall_20261225/build_payloads.py:18`;uguale nelle serie IT).

Non è una limitazione del renderer: la wave [EDITORIAL-COMPOSITION](../EDITORIAL-COMPOSITION-WAVE.md) ha ED-01…ED-27 chiusi e il contratto `editorial_composition.v1` supporta date, metriche, citazioni e mappe. È una scelta di payload, probabilmente conservativa dopo i problemi di safe-area del 02/12.

## Causa radice

1. I builder one-off copiano un blocco `DISABLED` globale da un vecchio payload e lo applicano a ogni scena, senza distinzione tra scene con fatti verificabili e scene senza.
2. Non esiste un gate che dica «qui c'è una data verificabile e nessun overlay la mostra»: il validatore controlla la struttura del testo, non la coerenza testo↔grafica.
3. Il canale di riferimento (*Rap Savage*, vedi wave QT 24/12) usa citazioni e numeri a schermo; la nostra produzione ha 0 grafiche pur avendo, nei job Mafia/Garlasco, 4–13 numeri per episodio.

## Soluzione completa

Vedi [SOLUZIONI-STRUTTURALI.md — §QS-05](SOLUZIONI-STRUTTURALI.md#qs-05--overlay-semantici-solo-dove-ci-sono-fatti). Sintesi: `overlay_categories` derivato da `act_beat()` (quando il beat contiene una data → `numbers`; una citazione → `quotes`; un nome proprio rilevante → `titles`), mai un valore fisso globale; gate che richiede almeno 1 categoria attiva ogni 5 scene con evidence numerica; default `disabled` conservato per le scene senza fatti.

## Acceptance

- Su un episodio pilota: almeno 1 overlay `numbers`, 1 `quotes` e 1 `titles` attivi, con testo corrispondente presente nel `source_text` della stessa scena.
- Nessuna grafica introduce un fatto non presente nel body (test di coerenza con la stessa fonte sul `source_text`).
- `docs/operations/editorial-composition-groups.md` e lo schema payload aggiornati con la regola «overlay derivato dal beat, non default globale».
- `go test ./internal/capabilities/scripts/usecase/gencore/... -count=1` verde.

## Nota

Questo ticket non riapre le decisioni di performance: gli overlay restano disabilitati di default e vanno attivati solo esplicitamente nei payload pilota, con misura del costo di render prima di estenderli a tutta la serie.
