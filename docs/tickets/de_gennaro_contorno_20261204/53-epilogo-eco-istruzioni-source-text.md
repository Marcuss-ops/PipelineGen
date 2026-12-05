# Epilogo: il modello ecoa le istruzioni del `source_text` (meta-commentary)

**Status:** OPEN — 17 parti su 18 contengono frasi da manuale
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
