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
