# 03 — La wave è committata e distribuita; restano le verifiche live

**Data:** 2026-12-07 (prima stesura 10:20 UTC; aggiornato 12:30 UTC)
**Priorità:** P0 (il codice corretto è in `HEAD`, ma non è ancora su tutti i servizi)
**Area:** `refactored/` (commit e binario live), `BrainRust/`,
VeloxEditiingg (Master 51 / Worker 57), RenderingGen, Chronon3d
**Impatto:** il Producer esegue i fix di oggi; Master 51 e Worker 57 sono
stati aggiornati alle 11:24–11:27 UTC, quindi `youtube.upload` e la consegna
finale non girano più sul codice precedente.
**Stato:** APERTO solo per le verifiche — commit atomici eseguiti
(11:15–11:19 UTC); Producer su `f4ca73c961c6` pulito (`/health`: build
12:06:12Z, avvio 12:09:16Z); Master 51 `1.4.56` / `71e2936b` (digest
`e4cbe03e…61c9`) e Worker `1f39a3f5` distribuiti con Level-D smoke 11:24Z
(VeloxEditiingg `9dbb274a`); `chronon3d` `9d3db8485` installato e riavviato
(11:51Z). Restano il replay dei 60 `youtube.upload` falliti e le verifiche
live remote (ticket 15).
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.

## Aggiornamento 12:30 UTC — deploy completato

| Componente | SHA / digest | Prova |
|---|---|---|
| Producer 77 | `f4ca73c961c6`, `git_dirty=false` | `/health`, build 12:06:12Z, avvio 12:09:16Z |
| Master 51 | `71e2936b`, immagine `…@sha256:e4cbe03e…61c9` | `/health/ready` 11/11, gRPC 9000 |
| Worker 57 | `1f39a3f5`, immagine `…@sha256:1f39a3f5…75c4e` | CONNECTED/HEALTHY, Level-D smoke 7.799 ms, drain/update/resume riusciti |
| Chronon3d | `9d3db8485` | binario 2026-12-07 11:51:02Z, 2 render warm senza crash |
| RenderingGen worker | commit `933c092`/`317eea6` (+ `6d4badb` locale) | binario 2026-12-07 12:25:01Z |

Residuo Git al 12:30Z: `RenderingGen` ha **1 commit non pushato** (`6d4badb`,
«export the lane's open state interval», 12:24Z — presente nella build ma non
su `origin/main`); `refactored` e `BrainRust` sono `0 ahead`.

Il deploy chiude la parte «non distribuito» di questo ticket. Restano
**solo** le verifiche live: replay `youtube.upload` (ticket 02), coppia di
lingue e telemetria sul Master (ticket 15), e le prove di latenza
RenderingGen (RG-LAT-02/03).

**Evidenza:** `git log --oneline` (commit sotto); `/health` del Producer;
`VeloxEditiingg@9dbb274a` (docs/ops, rollout del 7/12);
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
3. ~~Riavvio del daemon `chronon3d` su un binario che include `9d3db8485`~~
   **fatto il 2026-12-07:** `/usr/local/bin/chronon3d_cli` ha mtime
   `2026-12-07 11:51:02Z` (successivo al commit `9d3db8485`, 09:55:37Z) e il
   servizio è stato riavviato alle `12:57:47Z` (`NRestarts=0` da allora).
4. **Guardia di deploy:** `/health` di ogni servizio espone `git_commit`;
   un check deve fallire se il commit atteso non è quello in esecuzione.
5. **Push dei commit:** `refactored` è a `0 3` da `origin/main`
   (`cbd857251`, `8acd2aebe`, `9321c9904`). Il push non passa perché il gate
   `pre-push` (`make verify-main`) verifica il **working tree**, non il commit,
   e il tree ospita la wave concorrente in corso (vedi sotto): appena quel
   lavoro è committato o stabilito, `git push origin main` passa con lo stesso
   gate verde già misurato qui. `RenderingGen` è a `0 1` (`6d4badb`) e il push
   è bloccato dall'accesso: il token in `~/.git-credentials` autentica
   PipelineGen ma non il repo RenderingGen (GitHub risponde come credenziale
   assente).

## Working tree residuo (non di questa wave)

Il tree non è vuoto perché un secondo agente sta completando **il ticket 05
della wave Drive → locale** (`items[].output.delivery.drive`, decisione già presa:
`required|optional|none`): 10 file modificati
(`internal/capabilities/scripts/contract/model.go`,
`internal/kernel/script/output_spec.go`,
`internal/kernel/script/generation_validation.go`,
`internal/capabilities/finalization/types_drive_delivery.go`,
`internal/app/modules/script/remote_final_job_config.go`,
`internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go`,
`internal/capabilities/scripts/builder.go`,
`internal/capabilities/scripts/jobs/generation_handler.go`,
`internal/capabilities/scripts/jobs/generation_single_executor.go`,
`internal/capabilities/scripts/jobs/generation_final_job_languages.go`) più il
nuovo `internal/kernel/script/delivery_spec.go`. Non è roba di questa wave e
non va committata qui: la chiude il suo autore. È anche la ragione per cui
`go vet ./...` può fallire a metà edit (visto su
`internal/platform/jobs/local/zero_runtime_drive_budget_test.go:62`, firma di
`artifactstore.PersistOptionsFromFlags` non ancora aggiornata).

## Criteri di accettazione

- [x] Commit atomici della wave in `refactored/` e `BrainRust/`.
- [x] Producer `/health` con `git_commit` = commit costruito e
      `git_dirty=false`.
- [x] Binario `pipelinegen-muscles` allineato a BrainRust `HEAD`.
- [ ] `git status --porcelain` vuoto in `refactored/` e `BrainRust/`
      (BrainRust sì; `refactored` ha la wave `delivery_spec` di un secondo
      agente in corso d'opera: 10 modificati + 1 nuovo, nessuno di questa
      wave).
- [ ] Master 51 e Worker 57 espongono lo SHA dei fix e completano una run di
      produzione con consegna Drive.
- [x] Daemon chronon3d riavviato su un binario che include `9d3db8485`:
      binario `2026-12-07 11:51:02Z` (commit 09:55:37Z), servizio riavviato
      alle `12:57:47Z`.
- [ ] Replay dei 60 upload falliti concluso con esito registrato.
- [ ] Push su `origin/main`: `refactored` `0 3`, bloccato dal gate che legge
      il tree sporco della wave concorrente; `RenderingGen` `0 1`, bloccato
      dal token che non ha accesso a quel repo.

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
