# Saviano: epilogo sotto il target di 150 parole per parte

**Status:** RESOLVED (codice) — espansione soft-target + background fattuale; la consegna 36:02 resta valida
**Priority:** P2 (qualità editoriale; la durata resta nella forbice 35–50)
**Area:** Script generation / epilogo / modello piccolo
**Observed:** 2026-12-04
**Job:** `job_1796416392025426393_5e7290f1`
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/saviano-reagisce-contorno-de-gennaro-20261204.generate.json`
**Video:** [1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H](https://drive.google.com/file/d/1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H/view)

## Evidenza

Il payload dichiara per le 18 parti `target_words: 150`, `min_words: 80`,
`max_words: 200`. Il job ha prodotto:

| Parte | Parole | Durata |
|---|---:|---:|
| epilogo-finale-01 | 100 | 43,896 ms |
| epilogo-finale-02 | 100 | 43,296 ms |
| epilogo-finale-03 | 83 | 33,240 ms |
| epilogo-finale-04 | 91 | 39,960 ms |
| epilogo-finale-05 | 90 | 36,288 ms |
| epilogo-finale-06 | 88 | 37,392 ms |
| epilogo-finale-07 | 100 | 40,440 ms |
| epilogo-finale-08 | 97 | 40,032 ms |
| epilogo-finale-09 | 87 | 36,984 ms |
| epilogo-finale-10 | 94 | 34,656 ms |
| epilogo-finale-11 | 96 | 37,248 ms |
| epilogo-finale-12 | 88 | 37,632 ms |
| epilogo-finale-13 | 100 | 37,296 ms |
| epilogo-finale-14 | 96 | 41,520 ms |
| epilogo-finale-15 | 109 | 46,128 ms |
| epilogo-finale-16 | 94 | 40,032 ms |
| epilogo-finale-17 | 90 | 35,904 ms |
| epilogo-finale-18 | 94 | 39,480 ms |

Totale **1.697 parole**, media **94,3**; minimo 83, massimo 109. Il target
aggregato era 2.700 parole (18 × 150): mancano circa 1.003 parole (−37%).

La durata finale è **36:02**, quindi dentro la forbice 35–50 minuti; la stima
del builder era 41,8 minuti perché assumeva 150 parole per parte.

## Impatto

- Se il vincolo è **35–50 minuti e 18 parti**, la consegna è valida: la durata
  è dentro la forbice.
- Se il vincolo è **150 parole per parte**, la consegna non lo rispetta: il
  minimo 80 ha accettato testi da 83–109 parole e il target è rimasto solo una
  spinta editoriale.

La durata è sostenuta dalle clip lunghe, non dall'epilogo: l'epilogo è più
corto del previsto. Il testo è anche più povero di contenuto, come mostra il
ticket 53 (meta-commentary).

## Causa

Il modello `gemma4:e4b` produce una coda di 83–109 parole con target 150; la
validazione rifiuta solo sotto `min_words=80`, non sotto il target. È lo stesso
comportamento documentato nel ticket 48 per la trilogia (89 parole su minimo
100). Il target non è un vincolo di validazione.

## Opzioni

1. **Accettare la consegna attuale** (36:02, 18 parti, dentro 35–50) e
   aggiornare la specifica a «target 150, minimo 80»: è la scelta fatta per
   questo video.
2. **Imporre 150**: aggiungere un repair/expansion loop per ogni parte sotto
   target, o un secondo passaggio con un modello più grande. Rischio: più
   latenza, più ripetizioni, possibile superamento dei 50 minuti.
3. **Alzare il numero di parti** per recuperare durata: impossibile con il
   cap di 50 segmenti senza togliere clip dal corpo.
4. **Usare il target aggregato** invece del target per parte: 2.700 parole
   totali distribuite liberamente; il testo attuale è a 1.697, quindi servirebbe
   comunque un expansion loop.

## Raccomandazione

Tenere il video consegnato se i vincoli duri sono 35–50 minuti e 18 parti.
Se il 150 per parte è vincolante, reinviare una v3 con repair loop e
rivalutare la durata; non abbassare il minimo sotto 80. Il ticket 55
(`TARGET_WORDS_WIDE`) e il ticket 53 (eco delle istruzioni) sono collegati.

## Chiusura — 2026-12-05

Scelta l'opzione 1 per la consegna (il video 36:02 resta valido: 18 parti,
dentro 35–50 minuti) e implementata la spinta editoriale per i prossimi giri,
senza alzare `min_words`:

1. **Background fattuale nell'header di segmento.** `planBackgroundSource` in
   `engine_prompt.go` porta la fonte di piano (182 parole per il Saviano) nel
   blocco `Factual background for the whole script`. Nel fan-out batch
   l'header è il prefisso condiviso (KV-cache residente); nel percorso
   **streaming** del runner (`GenerateSceneTextStreamWithTrace`), che è quello
   usato dai job con segmenti espliciti, `scopeSegmentPlan` sostituisce
   `SourceText` col brief per isolare la singola chiamata: la fonte di piano
   viaggia quindi in `ResolvedGenerationPlan.PlanBackground`
   (`internal/kernel/script/resolved_plan.go`), valorizzato in
   `scene_text_generator.go` e consumato con precedenza da
   `planBackgroundSource`. Senza quel campo il background non arrivava al
   modello proprio nel percorso di produzione: prima ogni parte vedeva solo il
   proprio micro-brief e non aveva materiale per arrivare a 150 parole.
2. **Un solo tentativo di espansione.** `needsSoftTargetExpansion`
   (`segment_validation_rules.go`) scatta quando un draft GIÀ VALIDO è sotto il
   75% del target; `segmentSoftTargetSuffix` chiede di arricchire il draft
   esistente, mai di riscriverlo o inventare. Se l'espansione fallisce, il
   segmento pubblica l'ultimo draft valido (`lastValidCandidate`) invece di far
   fallire il job.
3. **Brief più densi.** Le 18 parti dell'epilogo sono passate da istruzioni di
   ~25 parole a fatti dichiarativi (media 39,8 parole) e le direttive sono in
   `style` (ticket 53).

Test: `segment_soft_target_test.go` (espansione, fallback, nessuna espansione
vicino al target), `segment_meta_commentary_test.go` (background nel prompt e
precedenza di `PlanBackground`), `scene_text_generator_test.go`
(`TestSceneTextGeneratorStreamsPlanBackgroundIntoEverySegmentPrompt`: il
prompt reale del percorso streaming contiene il background, mentre
`input.SourceText` resta il brief isolato).
Limite dichiarato: la verifica live richiede un rerun del job; non è stato
eseguito in questa sede per non spendere LLM/TTS/render senza richiesta.
