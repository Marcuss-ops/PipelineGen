# Belén live 2026-12-12 — sblocco canary, prefetch e qualità

> **ARCHIVIATO 2026-12-12** — il ticket 01 è chiuso con `/ready` 200 e preflight
> exit 0; si trova in [`archive/`](archive/).

**Data:** 2026-12-12
**Ambito:** Producer 77 (`refactored/`), payload
`ops/jobs/belen_stefano_20261211/01-belen-stefano-storia-completa.generate.json`,
Master 51 / Worker 57 solo come consumatori.
**HEAD verificato:** `414575b42` (2026-12-12 10:46Z); revisione distribuita
`b059f17d1` (2026-12-12 10:52Z, branch `codex/belen-canonical-canary`).
**Stato live verificato:** `GET /ready` → HTTP 200, `release_sha=b059f17d1`,
`build.git_dirty=false`, tutti i check funzionali `ok:true`.

Questa wave non riapre i ticket già chiusi nelle wave precedenti. Registra i
problemi **nuovi o ancora osservabili** dopo i fix del 2026-12-12, con la
procedura esatta per chiuderli. Un ticket è `RISOLTO` solo con il comando e
l'output incollati; un fix solo committato resta `CHIUSO-CODICE`; un fix che
richiede deploy resta `APERTO` finché `/ready` non riporta lo SHA distribuito.

> **Aggiornamento 2026-12-12 19:41Z** — il Producer gira ora `8317b62b7`
> (build 18:23:55Z, avvio 18:27:13Z, `/ready` 200, `git_dirty=false`, PID
> 288282), quindi `414575b42`/`b059f17d1` non sono più la revisione live.
> `HEAD` è `8ea41e9a5`: il binario è 5 commit dietro. **Il ticket 02 resta il
> blocco del canary** e non richiede accessi esterni. Dettaglio per ticket in
> [APERTI-20261212-COSA-MANCA.md](../APERTI-20261212-COSA-MANCA.md).

## Cosa è già chiuso e non va riaperto

| Voce | Prova | Ticket di riferimento |
|---|---|---|
| CAS immagini immutabile e path sharded corretto | `059cb69aa`; `TestVerifyVidRushImageFileDoesNotMutateCAS`, `TestIsCASContentAddressPath...` verdi | `entity-image-runtime-20261211/09` |
| `scope` entity opzionale non spegne più la lane | `207195c7a` | `entity-image-runtime-20261211/06` |
| Ritratti per scena + seed con identità del video | `e61ad3498`; `media_resolver_entity_binding.go:133` usa `runSeed` | `entity-image-runtime-20261211/08` |
| `required:false` non uccide il job al 70% | `final_job_image_preflight.go:391` esige `imageRequested && imageRequired` | `semantic-benchmark-20261212/00-INDEX` |
| Motion delle card-anno corretto | `38df7e741` (2026-12-12 09:08Z), test `overlay_plan_finalize_test.go` | questo indice, §"Non è un bug" |
| SFX pool completo (344/344) e fallback famiglia | `f796185a5`; indice `sfx-20261212` | `sfx-20261212/01` |
| Intro senza durata hardcoded nel payload | il payload 01 ora ha solo `asset_id`; `builder.go:160` usa la durata catalogo con `duration_ms:0` | ticket 04 (guardia mancante) |

## Cosa è stato osservato oggi (evidenza)

| Ora UTC | Evento | Dettaglio |
|---|---|---|
| 09:02–09:05 | `job_1797066163183750615_60d7bb4e` FAILED 70% | `metric_didone_column_rise` su item `number`. **Già corretto** da `38df7e741` alle 09:08: il fix non era nel run. |
| 09:12–09:14 | `job_1797066737163157846_2fea26d5` FAILED 70% | zero image overlay con `images=enabled` e `required:false`; gate corretto il 2026-12-11. |
| 09:32–09:42 | `job_1797067955008239962_0c089af4` SUCCEEDED | run breve (2m37s), non è il longform definitivo. |
| 10:07–10:10 | `job_1797070069299884676_4ab19ef4` FAILED 40% | `ASSET_CONTENT_MISMATCH`: asset `d21f7ff…` atteso sul Drive ID `1Iu-b…`, contenuto `dec99e24…`. È il ticket 02. |
| 10:16–10:24 | `job_1797070591763452457_becc6fe3` CANCELLED 70% | `context canceled` dopo cancel locale; non è un difetto del Master. Vedi §"Non è un bug". |
| 10:46 | commit `414575b42` | commit di soli docs; il working tree resta sporco. |
| 11:24 | avvio servizio | binario `414575b42` con `git_dirty=true` → `/ready` 503. È il ticket 01. |
| 11:53 | deploy `b059f17d1` | worktree pulita; `/ready` 200, `git_dirty=false`; preflight payload 01 exit 0. Ticket 01 RISOLTO. |

## Ticket

| # | Ticket | Priorità | Stato | Cosa sblocca |
|---|---|---|---|---|
| [01](archive/01-producer-dirty-build-blocca-ready.md) | Producer live costruito da albero sporco: `/ready` 503 e submit bloccati | **P0** | **RISOLTO-ARCHIVIATO** — deploy `b059f17d1`, 11:53Z | Sblocca ogni submit: senza `/ready` 200 il preflight di `submit-and-poll.sh` esce 1. |
| [02](02-prefetch-entity-image-drive-id-stantio.md) | Prefetch immagine entità con Drive ID stantio → `ASSET_CONTENT_MISMATCH` al 40% | **P0** | APERTO — evidenza live | Elimina il fallimento che ha fermato il canary delle 10:07. |
| [03](03-word-budget-e-qualita-narrativa.md) | Target 8.500 parole vs 5.600–6.200 reali; registro burocratico e frasi lunghe | P1 | APERTO — payload aggiornato, misura live mancante | Durata 30–45 min con testo non ripetitivo e frasi compatibili con gli overlay. |
| [04](04-intro-durata-auto-e-guardrail.md) | Intro con `duration_ms`/`start_ms` scritti a mano: nessun avviso in preflight | P2 | APERTO — payload già corretto, guardia mancante | Evita che un test veloce (5 s) finisca in un payload definitivo senza che nessuno lo veda. |
| [05](05-fixture-negative-planlint-dai-5-video.md) | I 5 piani overlay reali violano le invarianti ma il lint non li usa come prova | P1 | APERTO — lint presente, fixture mancanti | Blocca prima del render center/center, short-phrase su frasi lunghe e card < 1 s. |
| [06](06-sfx-overlay-canary-belen.md) | `overlay_group_sfx` è nel payload ma nessun longform l'ha ancora dimostrato | P1 | APERTO — attesa canary | Prova che `sfx_cues > 0` e che l'audio overlay è udibile nel master. |

## Non è un bug

- **`CANCELLED` delle 10:16.** L'errore è
  `persist terminal remote receipt ... context canceled; original failure:
  remote final job ... stopped after local cancel`. Il cancel è partito dal
  Producer, non dal Master. Non aprire un ticket sul fail-fast: quello è già
  coperto da `d65e9ea0` e verificato il 2026-12-11.
- **`metric_didone_column_rise` delle 09:02.** Il motion esiste nel catalogo;
  il fix `38df7e741` (09:08) usa i motion data per le card-anno. Il job era
  partito prima del fix. Se ricompare dopo un deploy pulito, allora è un
  ticket nuovo.
- **`ASSET_CONTENT_MISMATCH` non è corruzione CAS.** La CAS locale è pulita
  (0 corrotti su 2.290 l'11/12 dopo `bb7bd4e49`, oggi `059cb69aa`). Qui il
  prefetch ha usato un **Drive ID vecchio** per lo stesso SHA: il contenuto
  scaricato è diverso, quindi il rifiuto è corretto. Il bug è a monte, nel
  binding SHA → Drive ID.

## Ordine di esecuzione

1. ~~**01** — riportare `/ready` a 200 con una build pulita.~~ Fatto: deploy
   `b059f17d1`, `/ready` 200, preflight exit 0 (ticket archiviato).
2. **02** — riparare il binding dell'asset `entity-image-38745` e rendere il
   prefetch fail-closed sul Drive ID stantio. È il fallimento che ha fermato
   il canary.
3. **05** — estrarre i 5 piani reali e farli diventare fixture negative. Costa
   minuti e impedisce di rifare video con gli stessi glitch.
4. **03, 04, 06** — payload, calibrazione e SFX: si misurano sul canary 01.
5. Solo dopo: lanciare 02–05 e poi il benchmark multilingue
   (`semantic-benchmark-20261212`).

## Regole di questa wave

- Non modificare il payload 01 per far passare un test: se un campo manca, si
  corregge il payload o il codice, non si allenta il gate.
- Non usare `VELOX_SKIP_LOCAL_PREFLIGHT=1` per aggirare `/ready`: salta il
  controllo locale, non il gate API, e lascia il server in uno stato non
  certificato.
- Non fare `git stash`/`git checkout -- .` nel checkout condiviso: le altre
  sessioni hanno 36 file modificati (vedi `consolidation-20261211/01`).
- Ogni ticket chiude con: comando, output, SHA del binario, job ID e, se
  serve, il link Drive.

## Verifica della wave

```bash
cd refactored
bash scripts/ci/check-tickets.sh docs/tickets/belen-live-20261212
```

Atteso: `✅ check-tickets: 7 file(s) OK` (i 6 ticket + questo indice).
