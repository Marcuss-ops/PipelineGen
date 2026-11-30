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
esplicita. Ticket aperto fino a un nuovo smoke strict valido.
