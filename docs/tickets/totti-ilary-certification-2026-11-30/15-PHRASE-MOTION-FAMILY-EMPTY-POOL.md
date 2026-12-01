# Il planner live rifiuta `modern_apple` perché il pool effettivo è vuoto

**Data:** 2026-12-01  
**Priorità:** P1 — blocca la compilazione overlay del job  
**Stato:** FIX STRUTTURALE APPLICATO — verifica R15 pendente

## Sintomo

Il job r10 `job_1796110996745572078_5ded8329` è fallito in `COMPILING_AUDIO` prima del rendering con `invalid canvas.phrase_motion_family: no motion in the supplied pool matches requested family "modern_apple"`.

## Causa osservata

Il catalogo locale di PipelineGen contiene riferimenti `phrase.modern_apple`, ma il planner/semantic-engine live ha ricevuto un pool che non contiene alcun motion compatibile con la famiglia richiesta. La documentazione del catalogo e la disponibilità effettiva nella compilazione del job non sono allineate.

## Impatto

Un pin di famiglia apparentemente valido supera il payload lint ma blocca la compilazione overlay live. R10 non ha prodotto video e non ha raggiunto il rendering.

## Workaround r11

Omettere `phrase_motion_family` e usare il pool predefinito già riuscito in R9. Il renderer aggiornato corregge fill e posizionamento dei marker dei motion documentary; il payload mantiene lo sfondo avorio esplicito per la leggibilità.

## Fix strutturale applicato

- Aggiunto `phrase_motion_family_policy` al payload e alla proiezione Go→BrainRust. Il planner riceve `strict`, `fallback` o `auto` e rende esplicita la decisione per una lane senza pool.
- La richiesta R15 dichiara `fallback` per `modern_apple`: i long usano il pool moderno e gli short usano la lane short compatibile, con provenance, senza far fallire la compilazione.
- Resta da verificare che il piano sealed registri la sostituzione in modo visibile e che il render R15 completi.

## Chiusura

La chiusura richiede il test Rust, il test di roundtrip Go e un R15 riuscito con lane short compatibile e fallback esplicito. Una richiesta `strict` con lane vuota deve continuare a fallire in compilazione.
