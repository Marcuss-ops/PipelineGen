# FX-LIGHT · Effetti render troppo forti e gap operativi del 27/12/2026

27 dicembre 2026 · 3 ticket CHIUSO-CODICE · LIGHT verificati · [Indice generale](../00-INDEX.md)

## Contesto

I due video finali richiesti dall'operatore il 27/12/2026 sono stati prodotti con
effetti visivi troppo invasivi (`glitch`, `chromatic_aberration`, `gaussian_blur`,
`bloom`). I due job originali sono:

| Video | Job originale | Payload usato |
|---|---|---|
| Why Floyd Mayweather Sued 50 Cent | `job_1798320749869660179_aae0ccdc` | `mayweather_ep02_50cent_passport_lawsuit_20261226.generate.json` |
| Jake Paul vs. KSI After the KO | `job_1798338567443333712_21ec0142` | `jakepaul_ep03_ksi_ring_storm_wembley_20261226.generate.json` |

Per entrambi è stata preparata e lanciata una variante **LIGHT** con il solo
`vignette` leggero e sfondo meno sfocato:

- `ops/jobs/mayweather_debt_trilogy_20261226/payloads/mayweather_ep02_50cent_passport_lawsuit_20261226.light.generate.json`
- `ops/jobs/jake_paul_retirement_trilogy_20261226/payloads/jakepaul_ep03_ksi_ring_storm_wembley_20261226.light.generate.json`
- Job LIGHT: `job_1798360007845103747_310dcae8`, `job_1798360008799979449_7b2ca844`.

## Registro

| Ticket | Priorità | Intervento |
|---|---|---|
| [FX-01](FX-01-effetti-troppo-forti-profilo-light-e-budget-distorsione.md) | P0 | Profilo `light`, tetti di intensità e budget di distorsione nel contratto effetti |
| [FX-02](FX-02-drift-payload-builder-payload-renderizzato.md) | P1 | Eliminare il drift tra `build_payloads.py` e i payload realmente renderizzati |
| [OPS-01](OPS-01-submit-and-poll-manifest-dir-mancante.md) | P1 | `submit-and-poll.sh` perde job id e polling se la cartella del manifest non esiste |

## Stato

Tutti i ticket sono **CHIUSO-CODICE** con test eseguiti il 2026-12-27; restano da certificare live (deploy e/o nuovi job).
Il workaround operativo LIGHT è già stato applicato e i due job sono stati
sottomessi; il ticket FX-01 chiude il problema alla radice nel contratto.


## Esito LIGHT (2026-12-27)

- `job_1798360007845103747_310dcae8` — `SUCCEEDED` alle 09:19:38Z.
- `job_1798360008799979449_7b2ca844` — `SUCCEEDED` alle 09:49:50Z.
- Profilo `light` canonicale e assenza di effetti forti verificati da `ops/tools/tests/test_render_profiles.py`; i due job non certificano il nuovo binario con overlay attivo.
