# Gemma 2B non rispetta il massimo di 35 parole sui contesti: il job va in dead letter

**Status:** RESOLVED (2026-12-06) — vedi «Implementazione» in fondo
**Priority:** P1 (blocca la generazione; richiede intervento manuale sui testi)
**Area:** Script generation / validazione word-budget / modelli locali piccoli
**Observed:** 2026-12-06, run `produzioni-20261206`
**Job:** `job_1796545130315600457_a8f623fb` (gemma4:e4b), `job_1796545337446089416_176a6b25` (gemma4:e2b)
**Payload:** `ops/jobs/produzioni-20261206/*.v20-remy-it-20261206.generate.json`,
`ops/jobs/produzioni-20261206/*.v21-remy-it-20261206.generate.json`

## Problema

I 22 segmenti `contesto-*` sono dichiarati con `target_words: 25` e
`max_words: 35`. Il modello locale non riesce a stare sotto il massimo
esplicito: ogni risposta viene rifiutata dal validatore e, esauriti i tre
tentativi, l'intero run fallisce in `GENERATING_SCENE_TEXT`.

```text
segment response rejected segment_id=contesto-01 attempt=1 raw_words=62
validation_reasons=["segment[0] clip introduction words=62 exceeds explicit maximum=35 target=25"]

segment response rejected segment_id=contesto-01 attempt=2 raw_words=52
segment response rejected segment_id=contesto-01 attempt=3 raw_words=59

generate scene text failed: ... no segments generated
(TEXT_GENERATION_FAILED)
```

Con `gemma4:e4b` la prima scena produce 62 parole; con `gemma4:e2b`, scelto
dopo il primo fallimento, i contesti 01–03 restano tra 52 e 62 parole per tutti
e tre i tentativi. Il job viene spostato in dead letter queue con
`retry_count: 0`.

## Impatto

- Nessun video può essere generato finché i testi non vengono forniti a mano.
- Il fallimento è deterministico: ritentare lo stesso payload riproduce la
  stessa lunghezza, quindi i tre tentativi non aggiungono probabilità di
  successo e consumano solo tempo.
- Per consegnare, l'operatore ha scritto i 22 contesti e li ha passati in
  `source_text_verbatim`. Il payload continua a dichiarare `model:
  gemma4:e2b`, ma il modello non ha riscritto quei testi: il risultato del job
  non espone questa provenienza.
- La stessa classe di errore colpisce qualsiasi segmento con un massimo
  esplicito stretto (contesti, micro-descrizioni, card).

## Causa

Il budget è un contratto di validazione (`segment[0] clip introduction
words=... exceeds explicit maximum=...`), ma l'unico meccanismo per farlo
rispettare è il prompt. Su un modello piccolo la richiesta "una sola frase
densa di 15–35 parole, attribuita alle fonti" produce sistematicamente 50–60
parole; il retry ripete lo stesso prompt senza correzione deterministica
(nessun troncamento, nessuna compressione, nessun budget di token più stretto).

## Criteri di accettazione

1. Un segmento `min_words: 15` / `max_words: 35` su `gemma4:e2b` produce testo
   accettato, oppure fallisce con un errore tipizzato e azionabile che non
   consuma tre tentativi identici e non porta in dead letter l'intero run.
2. Se il modello non può rispettare il massimo, il sistema applica una
   correzione deterministica (compressione/riscrittura a budget) o rifiuta il
   payload in preflight indicando il modello inadeguato.
3. Il job espone per ogni scena se il testo è generato o fornito
   dall'operatore (`source_text_verbatim`), così un payload con `model`
   impostato non può far sembrare generato un testo scritto a mano.
4. Test di regressione: fixture con `min_words: 15`, `max_words: 35` e modello
   `gemma*e2b` che non produce nessuna scena oltre il massimo accettato.

## Implementazione (2026-12-06)

1. **Trim deterministico.** `usecase/gencore/segment_text_trim.go` taglia un draft
   sopra `max_words` alle prime frasi complete che stanno nel budget; se nemmeno
   la prima frase sta, taglia al confine di parola e chiude la frase. Non taglia
   mai via una `required_fact`/`required_anchor`: se l'ancora cadrebbe nel testo
   rimosso, il trim viene rifiutato e resta la riparazione bounded.
   `generateSegment` applica il trim prima della validazione, incrementa
   `ScriptFallbackUsedTotal{segment_trimmed_to_max}` e logga il nuovo conteggio.
2. **Riparazione direzionale.** `segmentRepairSuffix` aveva già il ramo di
   compressione per `actualWords > max_words` (chiede di comprimere il draft
   esistente nel range, non «short by 0 words»). Il trim lo rende quasi sempre
   inutile, ma resta come secondo strato quando le ancore impediscono il taglio.
3. **Provenienza per scena.** `contract.Scene.TextSource` espone
   `generated` / `source_text_verbatim` (`generated_trimmed` è definito come
   costante per i consumer futuri). Il valore è impostato in
   `materializeGeneratedScenes`, `materializeVerbatimSourceTextScenes`, nel
   percorso streaming e in `convertScenes`: un payload che dichiara
   `model: gemma4:e2b` ma usa `source_text_verbatim` non può più sembrare
   generato.
4. **Test.** `segment_text_trim_test.go` copre il taglio a 35 parole, il taglio
   per frasi, il rifiuto quando l'ancora andrebbe persa e il caso di regressione
   `min_words: 15` / `max_words: 35` su `gemma4:e2b` (62 parole → accettato in
   **una** chiamata, ancora conservata). `runner_scene_text_source_test.go`
   copre le due provenienze.

Limite dichiarato: la scena espone `generated` anche quando il testo è stato
accorciato; il trim resta auditabile dal contatore e dal log, non dal valore
per scena (il criterio 3 chiedeva generated vs operator). Il livello
`generated_trimmed` richiede di propagare la provenienza attraverso
`ports.GenerationResult` → `SpecScene`; non è necessario per il contratto qui.

## Note

Collegati:
`../2026-12-03-gemma-clip-intro-word-limit.md` (il caso opposto: output sopra
il massimo accettato senza gate) e
`../structural-fixes-2026-12-03/06-GEMMA-WORD-BUDGET-SSOT-AND-REQUIRED-ANCHORS.md`
(budget word come SSOT). Questo ticket documenta la conseguenza nuova: con il
gate attivo il modello piccolo non produce più nulla e il run muore.
