# Epilogo: il modello ecoa le istruzioni del `source_text` (meta-commentary)

**Status:** RESOLVED — payload a fatti + filtri deterministici e regola di prompt; il video consegnato resta valido
**Priority:** P1 (qualità editoriale: il testo parla della narrazione, non dei fatti)
**Area:** Script generation / epilogo / prompt
**Observed:** 2026-12-04
**Job:** `job_1796416392025426393_5e7290f1`
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/saviano-reagisce-contorno-de-gennaro-20261204.generate.json`
**Video:** [1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H](https://drive.google.com/file/d/1Z86dDS616GFr6gtcmwSZmJa5HGtTMB0H/view)

## Evidenza

17 delle 18 parti dell'epilogo contengono frasi che sono istruzioni del
prompt, non contenuto documentario:

- epilogo 3: «La narrazione deve rimanere strettamente ancorata a ciò che le
  fonti documentano in modo inequivocabile.»
- epilogo 5: «Le ricostruzioni devono basarsi su fatti accertati… Non si deve
  mai attribuire un ruolo che la documentazione non supporta.»
- epilogo 18: «Non si deve mai lanciare un nuovo gancio narrativo in chiusura.
  L'obiettivo è offrire una conclusione sobria…»

Le formule ricorrenti sono «È fondamentale…», «È cruciale…», «La narrazione
deve…», «Non si deve…», «Le ricostruzioni devono…». Le micro-descrizioni del
corpo (`contesto-*`) non mostrano lo stesso fenomeno: 0 su 16.

## Impatto

- L'epilogo suona come una guida di stile, non come un racconto: ripete
  cautele e metadiscorso invece di aggiungere fatti.
- Contribuisce a riempire il target senza contenuto e nasconde il deficit di
  parole del ticket 51.
- Lo spettatore ascolta le istruzioni di produzione, non la storia.

## Causa

- I 18 `source_text` sono **istruzioni imperative**: «Scrivi circa 150
  parole», «Non inventare…», «Attribuisci…», «Non collocare la morte in
  ospedale…».
- Il modello piccolo le segue letteralmente e, quando il target è alto, le
  riproduce come prosa.
- Il `style` contiene altre istruzioni imperative; non c'è un post-filtro per
  le frasi meta.
- Il generatore non distingue tra «brief fattuale» e «vincoli di stile».

## Correzione proposta

1. **Separare i campi**: lasciare in `source_text` solo il brief fattuale;
   spostare i vincoli editoriali in `style` o in un nuovo campo `constraints`
   che il prompt tratta come sistema, non come contenuto.
2. **Post-filtro/repair**: dopo la generazione, rilevare le frasi meta
   (`Scrivi`, `La narrazione deve`, `È fondamentale`, `Non si deve`, `circa
   150 parole`) e rigenerare il paragrafo o rimuoverle.
3. **Test**: un payload con `source_text` contenente «Scrivi…» non deve
   produrre un output che contiene l'istruzione.
4. **Prompt**: aggiungere una regola esplicita «non citare le istruzioni, non
   parlare della narrazione; scrivi solo il contenuto».

## Raccomandazione

Non rifare il video solo per questo se non viene richiesta una v3. Se si
prepara una v3, applicare 1+2 e ricontrollare le 18 parti; il ticket 51
(target) e il ticket 55 (`TARGET_WORDS_WIDE`) sono collegati.

## Chiusura — 2026-12-05

Applicati i punti 1, 2, 3 e 4 della correzione proposta:

1. **Separazione fatti/vincoli.** `ops/jobs/.../saviano-reazione-20261204/
   build_saviano.py` contiene ora 18 `source_text` dichiarativi (solo fatti,
   media 39,8 parole); i vincoli negativi sono nel `style` del payload, con la
   clausola esplicita «da non citare e non parafrasare nel parlato». Il payload
   è stato rigenerato e `payloadlint -mode=compilation` è verde (2 warning noti).
2. **Filtro deterministico.** `internal/capabilities/scripts/usecase/gencore/
   segment_meta_commentary.go`:
   - `stripSourceInstructionSentences` rimuove dal brief le frasi imperative
     («Scrivi circa 150 parole.», «Non collocare…», «Descrivi…», «Write a…»),
     con pattern ancorati al verbo direttivo: «Non esiste alcun video…» resta
     un fatto e non viene toccato.
   - `stripGeneratedMetaCommentary` rimuove dal draft le frasi che parlano
     della narrazione («La narrazione deve…», «Le ricostruzioni devono…»,
     «Non si deve mai…», «È fondamentale…», «circa N parole», «gancio
     narrativo»). «Le ricostruzioni di Saviano» resta contenuto.
   Il filtro gira prima della validazione del budget: se il testo scende sotto
   il minimo, parte il repair esistente.
3. **Regola nel prompt.** `buildSegmentHeader` aggiunge «Narration rule: write
   only the story. Never mention the narration…». La regola arriva anche al
   percorso streaming per-segmento (verificato dal prompt catturato in
   `scene_text_generator_test.go`).
4. **Test.** `segment_meta_commentary_test.go` copre brief italiani/inglesi,
   frasi meta, falsi positivi e background; il test canonico del brief corrotto
   resta verde (il gate `ValidateSourceText` gira sul testo grezzo, prima del
   filtro).

La consegna 36:02 resta valida; una v3 con il payload rigenerato è pronta per
il rerun quando l'operatore lo richiede.
