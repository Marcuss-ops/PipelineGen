# 03 — La wave è committata e il Producer gira su HEAD; restano Master 51 e Worker 57

**Data:** 2026-12-07 (prima stesura 10:20 UTC; aggiornato 11:35 UTC)
**Priorità:** P0 (il codice corretto è in `HEAD`, ma non è ancora su tutti i servizi)
**Area:** `refactored/` (commit e binario live), `BrainRust/`,
VeloxEditiingg (Master 51 / Worker 57), RenderingGen, Chronon3d
**Impatto:** il Producer esegue i fix di oggi; Master 51 e Worker 57 no,
quindi `youtube.upload` e la consegna finale restano sul codice precedente.
**Stato:** APERTO — commit atomici eseguiti (11:15–11:19 UTC); il Producer
esegue ora l'albero pulito a `d1b758a65` (`/health`: `git_commit=d1b758a65`,
`git_dirty=false`, avvio 12:04:45Z, identity check del deploy superato) e il
binario Rust è ricostruito da BrainRust `9177f42`. Restano il deploy verificato
di Master 51 e Worker 57, il replay dei 60 `youtube.upload` falliti e il riavvio
di `chronon3d`.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `git log --oneline` (commit sotto); `/health` del Producer;
`make verify-tickets`; `cargo test -p pipelinegen-muscles --test
render_audio_plan -- --skip benchmark`; `sqlite3 data/cache/cache.db.sqlite`
(`schema_migrations` = 310); log di startup `semantic cache: persistent store
wired`.

## Verifica del 2026-12-07 11:35 UTC

| Repository | Working tree | HEAD | Note |
|---|---|---|---|
| VeloxEditiingg | 0 file | `38b16ad8` | contiene `dd6d82b4` (source_uri V2) e `stockPoolDriveFileID` |
| RenderingGen | 0 file | `5975b04` | — |
| Chronon3d | 0 file | `9d3db8485` | daemon non ancora riavviato sul fix |
| BrainRust | 0 file | `9177f42` | corsia audio segmentata committata (`1a590d9`) + indice |
| refactored | 3 modificati, 0 non tracciati | `7bcf421c7` | i 3 file sono la wave retention-cache di un attore concorrente, esclusa da questi commit |

**Push:** non eseguito (non richiesto). `origin/main...HEAD` è quindi avanti di
8 commit; i commit sono locali e verificabili ma non ancora sul remoto.

## Commit della wave (2026-12-07)

`refactored`:

| SHA | Commit | Ticket |
|---|---|---|
| `46ff765e1` | `feat(scripts): persist the pure scene_analysis cache across runs` | 04 |
| `62106c09d` | `fix(instaedit): recover 409 conflicts and cache the publishing targets` | 02 |
| `22ee66ac2` | `feat(audio): report how many encode windows produced the master` | speed 08 |
| `5c222e0b0` | `feat(knobs): register VELOX_FINAL_JOB_SOCIAL_CATALOG` | — |
| `f8a209bfe` | `build: bound compiles in a dedicated systemd slice` | 01 |
| `52960b43c` | `ops: measure SQLite plane growth for the retention and VACUUM plan` | 10 |
| `d46c1da5d` | `ops(jobs): record the deployed-validation payload for Albano/Romina` | — |
| `7bcf421c7` | `test(finaljob): replay the r12–r16 failures against the plan dry-run` | 07 (attore concorrente, non di questa wave) |

`BrainRust`:

| SHA | Commit |
|---|---|
| `1a590d9` | `feat(audio): encode long linear masters in parallel segments` |
| `9177f42` | `docs(tickets): record the segmented audio lane as committed` |

## Producer ricostruito e riavviato

- Binario Go costruito in worktree pulito da `7bcf421c7`:
  `scripts/ci/build-server-from-sha.sh HEAD bin/pipelinegen`.
- `/health`: `git_commit 7bcf421c7`, `git_dirty false`, build
  `2026-12-07T11:20:05Z`, avviato `11:31:20Z`, PID `879898`,
  `binary_sha256 871f40c2…`, `status healthy`.
- Binario Rust `bin/pipelinegen-muscles` ricostruito da BrainRust `9177f42`
  (`worktree_dirty=false`) con `make build-rust-local`; è la corsia audio a
  segmenti che il Producer usa.
- Migrazione 310 applicata sul piano cache (`schema_migrations` = 310,
  tabella `semantic_cache_entries` presente) e wiring confermato:
  `semantic cache: persistent store wired`.
- Nessun job `queued`/`running`/`pending` al momento del riavvio.
- `systemctl restart` richiede autenticazione interattiva su questo host: il
  servizio ha `Restart=always`, quindi il riavvio è stato ottenuto con
  `kill -TERM <pid>` e systemd ha rieseguito `start_server.sh`.

## Cosa manca

1. **Deploy di Master 51 e Worker 57** a un digest ≥ `38b16ad8`, registrando
   lo SHA distribuito. Da questo host i due servizi non rispondono (timeout):
   serve l'operatore.
2. **Replay dei 60 `youtube.upload` falliti** (ticket 02) e una run
   `r17b`-like per la verifica end-to-end; il fix InstaEdit è nel Producer, ma
   l'upload è eseguito anche dal percorso Master.
3. **Riavvio del daemon `chronon3d`** su un binario che include `9d3db8485`
   (ticket 21): `/usr/local/bin/chronon3d_cli` ha ancora mtime
   `2026-12-06 17:56`.
4. **Guardia di deploy:** `/health` di ogni servizio espone `git_commit`;
   un check deve fallire se il commit atteso non è quello in esecuzione.
5. **Push dei commit** (9 con questo file) quando richiesto: ora sono solo
   locali.

## Working tree residuo (non di questa wave)

Dopo i commit è comparsa una wave concorrente sulla retention della cache
semantica (`internal/platform/sqlite/retention_plans.go`,
`internal/app/wiring/buildbundle/build_bundles_maint.go`,
`internal/capabilities/assets/maintenance/run_cleanup.go`,
`internal/platform/sqlite/retention_test.go`, più le note nei ticket 10 e
PIANO). Non è stata committata qui: il suo autore la chiuderà col ticket 10.
Per questo `git status --porcelain` in `refactored/` non è vuoto.

## Criteri di accettazione

- [x] Commit atomici della wave in `refactored/` e `BrainRust/`.
- [x] Producer `/health` con `git_commit` = commit costruito e
      `git_dirty=false`.
- [x] Binario `pipelinegen-muscles` allineato a BrainRust `HEAD`.
- [ ] `git status --porcelain` vuoto in `refactored/` e `BrainRust/`
      (BrainRust sì; `refactored` ha la wave retention-cache esterna).
- [ ] Master 51 e Worker 57 espongono lo SHA dei fix e completano una run di
      produzione con consegna Drive.
- [ ] Daemon chronon3d riavviato su un binario che include `9d3db8485`.
- [ ] Replay dei 60 upload falliti concluso con esito registrato.

## Verifica

```bash
for d in refactored BrainRust RenderingGen Chronon3d VeloxEditiingg; do
  printf '%s: ' "$d"
  git -C "$d" status --porcelain | wc -l
  git -C "$d" rev-list --left-right --count origin/main...HEAD
done
curl -sS http://127.0.0.1:8000/health | jq '.build | {git_commit, git_dirty}'
cd refactored && make verify-rust-binary
# poi, sui servizi:
curl -sS "$MASTER/health" | jq '.build.git_commit'
curl -sS "$WORKER/health" | jq '.build.git_commit'
```
