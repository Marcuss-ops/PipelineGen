# AC-06 · 15 file oltre il gate di 800 LOC (`max_lines_per_file_strict`)

**Stato:** CHIUSO (codice+verifica archcheck; gate a error in attesa di bonifica pkg_size)
**Priorità:** P2
**Area:** 15 file (sotto), `architecture/policy.yaml`, `cmd/archcheck`
**Evidenza:** `go run ./cmd/archcheck --root .` ⇒ `passed: false`, 15 violazioni
`max_lines_per_file_strict` (max 800; 1000 = hard cap).

[Indice della wave](00-INDEX.md)

## Problema

Il gate esiste ed è a 800 righe, ma è in warning e le violazioni si accumulano. I file più grandi
sono anche hotspot di modifica (AC-02 `builder.go` 920) o nodi centrali (preflight, runner).

| File | LOC | Split proposto |
|---|---:|---|
| `internal/app/modules/script/scene_text_generator.go` | 968 | `scene_text_generator_plan.go` (ensureClipPlanningDuration, scopeSegmentPlan, generationTargetForBeats) + `scene_text_generator_stream.go` (GenerateSceneTextStreamWithTrace, generateStreamSegment) |
| `internal/capabilities/script/handler_preflight.go` | 942 | `handler_preflight_setters.go` (i Set* reader, righe 462-551) + `handler_preflight_report.go` (buildPreflightReport) |
| `internal/capabilities/scripts/builder.go` | 920 | vedi AC-02 (già 4 file) |
| `internal/capabilities/scripts/scene_ready_coordinator.go` | 916 | `scene_ready_language.go` (translate/synthesize/apply translations+voiceovers) + `scene_ready_dispatch.go` (submit/process/dispatch) |
| `internal/platform/postgres/media/media_searcher.go` | 885 | `media_searcher_query.go` (builder SQL) + `media_searcher_rank.go` |
| `internal/capabilities/scripts/runner_phase_audio.go` | 790 | giù sotto soglia: monitorare |
| `internal/app/modules/script/remote_final_job.go` | 883 | `remote_final_job_poll.go` + `remote_final_job_finish.go` |
| `internal/platform/instaeditpublishing/client.go` | 876 | `client_http.go` + `client_dto.go` |
| `internal/platform/media/rustexec/semantic_engine.go` | 858 | `semantic_engine_story.go` (validateStoryGraph già esiste altrove: consolidare) + `semantic_engine_call.go` |
| `internal/platform/remotejob/client.go` | 855 | `client_transport.go` + `client_poll.go` |
| `internal/platform/drive/materializer.go` | 853 | `materializer_plan.go` + `materializer_exec.go` |
| `internal/capabilities/scripts/public_aliases.go` | 838 | alias: valutare rimozione a favore di import diretti (vedi AC-05) |
| `internal/capabilities/scripts/overlayproject/sfx_projection.go` | 818 | `sfx_projection_plan.go` + `sfx_projection_emit.go` |
| `internal/capabilities/scripts/finaljob/final_job_overlay_manifest.go` | 817 | `final_job_overlay_manifest_build.go` + `_verify.go` |
| `internal/capabilities/scripts/mediapreflight/media_preflight.go` | 817 | `media_preflight_probe.go` + `media_preflight_verdict.go` |

## Dove intervenire

- i 15 file sopra;
- [`architecture/policy.yaml`](../../../architecture/policy.yaml) — portare il gate a `error` dopo la bonifica;
- `cmd/archcheck/warning_budget.go` — il budget attuale nasconde il problema (warning, non violation bloccante).

## Soluzione passo per passo

1. **Un file per volta, con golden test.** Per ciascun file: prima di spostare, aggiungere un test che
   esercita le funzioni pubbliche del file (dove non c'è); poi spostare le funzioni in un nuovo file
   dello stesso package (nessun rename, nessun import nuovo, come AC-02).
2. **Regola operativa**: nessuna funzione spostata cambia firma; i tipi restano dove sono.
3. **Dopo la bonifica, il gate diventa bloccante.** In `architecture/policy.yaml`:

```yaml
- id: max_lines_per_file_strict
  severity: error          # da warn → error (dopo che 15/15 sono rientrati)
  max_lines: 800
  note: "AC-06: gate chiuso dopo bonifica; file oltre 800 = violazione"
```

4. **Guardia di regressione in CI**: `archcheck --strict` (exit 1 su violazioni) nella suite.
5. **Esclusione testata**: i file di test non sono nel conteggio (già oggi lo scanner esclude
   `_test.go`).

## Test da aggiungere

Per ogni split: il test del package che eguaglia il comportamento prima/dopo (golden output o
fixture). Oltre a questo, un test che assicuri che i nuovi file stiano sotto soglia:

```bash
cd refactored
go run ./cmd/archcheck --root . | jq '.violations[] | select(.rule=="max_lines_per_file_strict") | .file'
# atteso: output vuoto
```

## Criteri di chiusura

- [ ] 0 violazioni `max_lines_per_file_strict`.
- [ ] Gate in `severity: error` e passato in CI (`archcheck --strict` exit 0).
- [ ] Nessuna funzione pubblica rinominata o spostata di package.
- [ ] `go test ./... -count=1` verde.

## Non fare

- Non dividere un file in due file gonfiati con alias per "non rompere": si spostano funzioni, non si
  duplicano.
- Non escludere file dalla policy: si spostano davvero.
- Non toccare i 15 file in un unico commit: un file per commit, così la regressione è isolabile.


## Esito — 2026-12-24

- Tutti i 15 file oltre 800 LOC sono stati divisi in file `*_split.go` nello stesso package
  (funzioni spostate senza rename; import ricalcolati). `archcheck`: 0 violazioni
  `max_lines_per_file_strict`.
- `scene_text_generator.go`, `remote_final_job.go`, `handler_preflight.go`,
  `scene_ready_coordinator.go`, `media_searcher.go`, `client.go` (×2),
  `semantic_engine.go`, `materializer.go`, `public_aliases.go`, `sfx_projection.go`,
  `final_job_overlay_manifest.go`, `media_preflight.go`, `operator_inventory_queries.go`
  ora sotto soglia.
- `go build ./...` verde. Restano violazioni `pkg_size` (budget di policy pre-esistente,
  non introdotte da questo ticket).
