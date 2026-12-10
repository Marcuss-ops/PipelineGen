# 08 — Esecuzione live del 2026-12-10 (sera)

**Scopo:** registrare le prove effettivamente raccolte dopo il commit
`e3eed6f3c`, senza confondere "codice nel repository" con "distribuito".

## Producer

| Campo | Valore |
| --- | --- |
| Commit live | `1d0a19ff9` |
| Versione | `worker-calendar-v1.1.0-857-g1d0a19ff9` |
| `git_dirty` | `false` |
| PID | `1238676` |
| `/ready` | `ready`, `running_jobs=0` |
| `/health` | `healthy`, `ok=true` |
| Build time | 2026-12-10T19:59:24Z |
| SHA-256 binario | `e697d591c9c84c06accd85045c068159f307e6a6d8a4fec1eb385d7dfc57c827` |
| Backup precedente | `bin/pipelinegen.bak-d6a65079d664-1959` |

`1d0a19ff9` è il merge di:

- `main` `223e7f119` (fix ordinal scene, identità Drive, wrapper
  `FinalJobStockPoolFolder`);
- `integration/20261210b` `74cfe071a` (fix asset Codex: Drive size corrente,
  canonical rows, durate runtime).

Il live precedente `d6a65079d664` era sulla linea Codex e **non** conteneva
`e3eed6f3c`: il deploy è la prima prova che le due linee convivono.

### Verifiche eseguite sul binario

```text
go test ./internal/capabilities/scripts/workunits/ \
        ./internal/app/modules/script/ \
        -run 'TestStreamingBodyOrdinal|TestApplyDurableStockBindingToScene|TestSelectDriveAssetIdentity'
→ PASS

go test ./internal/capabilities/scripts/finaljob/ -run TestFinalJobStockPoolFolder
→ PASS

curl /ready  → commit 1d0a19ff9, dirty false, running_jobs 0
curl /health → healthy true
```

## Audit Drive (read-only)

Query eseguite sul PostgreSQL live tramite il DSN del processo Producer, senza
scritture:

| Misura | Valore |
| --- | --- |
| `drive_file_id` con più di una identità SHA | **94** |
| … con una riga canonica (`id = drive_file_id`) | **89** |
| … senza riga canonica | **5** |
| Asset `clip`/`video` senza fatto `video_probe` | **6.965** |

I 5 locator senza canonica:

```text
1eSzAhTgr41FEPmeRtD3r2noLZ_YhufPV  records=13 identities=13
1RW4fgavpEVqd45FFz7K8o7aoKnyfofL_  records=3  identities=3
1V6FC8wRmEshsjXIwZwNrmK_uAmQiQHyo  records=3  identities=3
d58696c09884d1338cc004fd219c072197c363fa072e7b8c03fd6d299201db76  records=2 identities=2
14XGJtS35yzt_hPZUGVDmjqNM2xWfyED3  records=2  identities=2
```

Il quarto valore non è un Drive id: è una stringa SHA-256 usata come locator.
Va corretto nel catalogo prima di qualsiasi riconciliazione automatica.

### Cosa cambia con il deploy

I 94 locator non vengono più risolti per posizione: il consumer preferisce la
riga canonica (89 casi) e rifiuta esplicitamente i 5 senza canonica. Questo
trasforma un potenziale `409` tardivo in un errore immediato e diagnosticabile.
La riconciliazione dei record legacy resta manuale e richiede la verifica dei
byte Drive correnti (procedura nel ticket 01).

## BrainRust

| Campo | Valore |
| --- | --- |
| Commit | `07caec130de7505bdfa321e8bde580f572796884` |
| Worktree dirty | `false` |
| `semantic-engine` SHA-256 | `d19c0b2373ca257e1548aa10e6ab2dced340ee2bacc73521c9d443ad5f585df6` |
| `pipelinegen-muscles` SHA-256 | `0057e6a9f72ebac1f34e2486f9b78023b186b6479e37564bb974cc21a0dcfa54` |
| `make verify-rust-binary` | **PASS** |

La build è stata eseguita da un worktree pulito di `07caec1` con
`scripts/ci/build-semantic-engine.sh`; il manifest `bin/BRAINRUST_RELEASE.json`
è stato riscritto con SHA, digest e `worktree_dirty=false`.

## Test runner-level aggiunto

`internal/capabilities/scripts/runner_scene_streaming_stock_test.go` emette le
scene nell'ordine `scene-2, scene-1, scene-0` e verifica che ognuna conservi il
proprio `Stock.AssetID`. È il test che mancava tra il test unitario
dell'ordinal e il comportamento del runner.

## Cosa resta non certificato

- **E2E 20 clip** dopo il deploy `1d0a19ff9`: non eseguito in questa sessione.
- **Riconciliazione** dei 94 locator: fatta il 2026-12-10 (90/94 risolti; 4
  file Drive 404 lasciati intatti, dettagli nel ticket 01).
- **Backfill PTS** dei 6.965 asset: elenco fatto, re-index no.
- **Master 51 / Worker 57**: deploy non eseguito da qui (SSH non disponibile).
- **`main` non contiene ancora il merge Codex**: il deploy vive nel branch
  locale `deploy/20261210` (`1d0a19ff9`). Il prossimo consolidamento deve
  portare quel merge in `main` quando il working tree concorrente è pulito.
- **Push**: non eseguito; `main` è avanti rispetto a `origin/main` e un push
  pubblicherebbe anche i commit delle sessioni concorrenti.
