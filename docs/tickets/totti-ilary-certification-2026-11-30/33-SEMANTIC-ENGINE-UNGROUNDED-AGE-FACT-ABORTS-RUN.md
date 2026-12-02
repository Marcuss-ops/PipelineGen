# `semantic-engine` abortisce l'intero job su un singolo `age fact` non fondato

**Data:** 2026-12-02
**Priorità:** P1 — fallimento evitabile in `GENERATING_SCENE_TEXT` su testi multilingua
**Stato:** FIX DEPLOYATO — warning + skip del singolo age fact invalid

## Evidenza

Nel run polacco R4 (`job_1796163677361590152_a4154e3f`, `2026-12-01T22:21:17Z`, 4m 05s), l'intero job è fallito al 40% durante l'enrichment VidRush di `scene-04`:

```text
vidrush scene "scene-04" (index 3) enrichment: visualner extract: semantic-engine: scene "scene" age facts: age fact for "person_02" is ungrounded or invalid
```

Un singolo attributo secondario (`age fact`) non verificabile sul testo polacco ha fatto fallire l'intera pipeline invece di essere scartato mantenendo valide le altre entità e la scena.

## Correzione richiesta

- In `BrainRust` (`semantic-engine`) o nel boundary di consumo in PipelineGen, rendere non-fatale un singolo `age fact` non fondato: scartare l'attributo non valido registrando un warning/metrica diagnostica invece di restituire errore fatale sull'intera scena.
- Aggiungere un test di regressione con testo che produce un `age fact` non fondato su una persona verificando che l'estrazione completi e ometta solo il fatto invalido.

## Stato della correzione

- Il boundary Go `internal/platform/media/rustexec/semantic_engine_people_events.go` riconosce i marker polacchi e scarta con warning il solo age fact non fondato, invece di abortire la scena.
- Regression test in `semantic_engine_people_events_test.go`; il fix è incluso nel deploy PipelineGen `9485234aa` e successivi.
- La run PL che fallì (`a4154e3f`) precede il fix. La conferma live su un nuovo rilancio PL resta utile, ma non blocca lo stato del fix codice.

## Criteri di accettazione

- Un `age fact` non fondato non interrompe `GENERATING_SCENE_TEXT`; l'estrazione prosegue conservando le entità valide e tracciando lo scarto nei log/audit.
