# r15 short EN: densità effettiva sotto il minimo di dieci

**Stato:** OPEN
**Priorità:** P0
**Rilevato:** 2026-11-30, job short EN r15

## Evidenza

Il job `job_1796030788102117417_930db3f4` è `SUCCEEDED` e Drive è
`published`, ma il piano v2 contiene questi momenti effettivi per scena:

| Scena | Momenti pianificati |
| --- | ---: |
| `short-brooklyn` | 7 |
| `short-champion` | 7 |
| `short-tokyo` | 8 |

Il conteggio espande i segmenti delle chain; non conta ogni chain top-level
come un singolo momento. Il risultato non soddisfa il minimo di 10 per scena.

## Risultato richiesto

- Produrre almeno 10 momenti distinti e renderizzati in ogni scena short.
- Evitare di soddisfare il conteggio duplicando lo stesso contenuto o
  contando gli item chain come un solo contenuto multiplo.
- Applicare il gate per-job `strict` e verificare che sotto 10 il job fallisca
  prima del render; dopo il fix, certificare ogni scena e Drive.

## Impatto

Lo short EN non è certificato e non può essere usato come smoke positivo né
come autorizzazione al rollout delle altre 19 varianti.

## Avanzamento fix — 2026-11-30

- Corretto il calcolo dei limiti chain: `window_us()` restituisce inizio/fine,
  non inizio/durata. Il planner ora cerca immagini negli intervalli liberi di
  tutta la scena (prefisso, spazi interni e suffisso) e accorcia solo gli slot
  stretti, fino al minimo leggibile di 1,2 s.
- Aggiunte regressioni per chain con timestamp non zero e immagini nel suffisso.
  `cargo test -p overlay-compiler` passa nel worktree pulito (272 unit, 5 composition contract e 34 overlay-plan contract).
- Aggiornati tutti i dieci payload short: 75 parole obiettivo per scena, mappe
  abilitate dove il segmento le disabilitava, animazione compatibile con pin e
  titoli authored localizzati per i tre capitoli.
- Ticket ancora aperto fino allo smoke short EN strict con almeno dieci momenti
  renderizzati per scena e Drive `published`.

## Nuova evidenza smoke — 2026-11-30

Il retry `job_1796040952601030722_3756f06e` è fallito in `COMPILING_AUDIO`,
prima del quality gate. Il coalescer conservava la mappa risolta, ma il piano
non era valido: la chain `[0, 4.5 s)` intersecava la mappa
`[3.316, 11.316 s)`. Quindi la sola eccezione che impedisce di scartare le
mappe non basta: il resolver deve spostare la mappa in una finestra libera
della scena, mantenendone la durata e rispettando il limite reale della scena.

Il fix aggiunge questo riposizionamento e una regressione con fine scena
esplicita. Il retry `job_1796041855012895712_b5548661` ha riprodotto lo stesso
errore, perché la mappa del resolver aveva una finestra valida in
`start_ms/end_ms` ma `duration_us == 0`; il primo fit controllava il campo
sbagliato e non la spostava. Il fit ora usa `window_us()` e la regressione
copre anche questa rappresentazione in millisecondi.

Ticket aperto fino a un nuovo smoke strict valido.

Il retry `job_1796042861793469291_ce4bd59d` ha superato il conflitto chain/map,
poi la sigillatura Go ha rilevato `segment 0 escapes the chain window` nella
mixed chain di Tokyo. La causa è il sentinel `first == 0` in
`reanchorPhrasePlanItems`: uno start legittimo a zero veniva scambiato per
“nessuna finestra”, e il segmento successivo spostava in avanti l'inizio del
contenitore. La funzione usa ora un flag separato `hasWindow`; il test
regressione valida la chain con il primo segmento a 0 µs. Ticket ancora aperto
fino a nuovo smoke strict.

Il retry `job_1796043831740067959_4ba3e305` ha poi superato compilazione e
sigillatura, ma il gate strict ha rilevato `maps`, `numbers` e `titles` a zero;
i momenti per scena erano Brooklyn=6, champion=9, Tokyo=8. Coverage (59,76%),
max gap (9.494 ms), overlap (0), durata minima (601 ms), alpha e source
directives hanno passato. I trace VidRush mostrano che Brooklyn, New York e
Catskill sono state risolte dal map resolver, ma lo status persistito non
includeva il piano per localizzare la perdita.

Il percorso di errore editoriale ora salva anche il dump diagnostico del piano
compilato in `/tmp/pipelinegen-overlay-gate-<plan-id>.json` e registra il
riepilogo del piano nello status prima di applicare il gate. Il prossimo smoke
deve identificare quali mappe, date e titoli arrivano al piano e quali vengono
scartati. Ticket ancora aperto; questo retry non certifica il payload.

Il run diagnostico `job_1796044935984190672_2e7541b9` non è arrivato al gate:
la sigillatura ha rifiutato `static__tokyo-defeat__phrase-chain__01` con
`segment 0 escapes the chain window`. La causa riprodotta nel test era il
fallback per frasi chain non presenti nel voiceover rigenerato: il codice
conservava il timing planner del segmento ma lo saltava nel calcolo dei limiti
della chain, lasciando senza envelope il parent legacy in millisecondi. Il fix
considera i segmenti conservati e riallinea il parent al min/max dei figli.
`go test ./internal/capabilities/scripts/overlayplan` passa con la regressione
aggiunta. Il run fallito non è certificato e non ha prodotto Drive.

Il retry `job_1796045703460752301_4fc0e256` ha superato la sigillatura e ha
raggiunto il gate. Gate: `maps` vuoto e momenti Brooklyn=7, champion=9,
Tokyo=7; le altre metriche editoriali non risultano violate. Il dump
`/tmp/pipelinegen-overlay-gate-run_3befd6f6-4c18-4e07-aa13-0fe0ce334603.json`
mostra zero map nel piano, mentre i log dello stesso job confermano che New
York, Catskill e Tokyo hanno ciascuna una plate risolta e coperta. La perdita
avviene in `resolveReanchoredPhraseOverlaps`: le mappe erano trattate come
card testuali in conflitto con titoli/frasi. Il pass ora preserva mappe e
immagini come layer visuali sotto il testo; una regressione copre la mappa
sovrapposta a un titolo. Il run resta non certificato e senza Drive.
