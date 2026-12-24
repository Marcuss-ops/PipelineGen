# Wave ST — Indice · 2026-12-23

**Stato:** 3/5 CHIUSI (ST-01, ST-02, ST-03) · 2/5 PRONTI (ST-04, ST-05) · chiusura live da certificare
**Obiettivo:** [GOAL.md](GOAL.md)

| ID | Ticket | Priorità | Stato | File principali |
|---|---|---|---|---|
| [ST-01](ST-01-lane-verbatim-separata.md) | Lane verbatim separata dalla lane longform | P0 | CHIUSO (live 24/12 07:55) | `internal/capabilities/scripts/jobs/{longform_lane,generation_handler}.go`, `internal/platform/config/jobs.go`, `config.yaml`, `internal/app/wiring/wire_script_usecases.go` |
| [ST-02](ST-02-finalizzatore-locale-clip-only.md) | Finalizzatore locale ufficiale clip-only (`finalization.mode`) | P0 | CHIUSO (live 23/12 19:06) | `internal/capabilities/scripts/finaljob/local_clip_submitter.go`, `internal/app/modules/script/finalization_mode_submitter.go`, `internal/platform/config/types.go`, `internal/app/wiring/wire_script.go` |
| [ST-03](ST-03-preflight-runtime-allineati.md) | Preflight allineato al runtime (clip primaria + durata code) | P0 | CHIUSO (live 23/12 17:55) | `internal/capabilities/script/handler_preflight_visual_coverage.go`, `handler_preflight_editorial.go` |
| [ST-04](ST-04-coalescing-fixed-media.md) | Coalescing render fixed-media burn-in identici | P1 | PRONTO (codice+test) | `internal/capabilities/scripts/runner_localized_render_coalesce.go` |
| [ST-05](ST-05-prewarm-clip-only-inutile.md) | prewarm asset: pool speculativo inutile in clip_only (262 MB sprecati in v21) | P1 | PRONTO (test offline) |

## Evidenze che hanno originato la wave

- Job `job_1798027050542567980_a84b354f` (whack v3, `final_job=true`):
  wall 1.542 s = `localized_render` 591 s + `remote_final_job` 925 s (coda Master 590 s,
  esecuzione 224 s, handoff 49 s, download 62 s), 188 render locali.
- Ondata 02:12Z (9 longform): coda 3–4 h per job, 94–96% del tempo totale.
- `job_1798045843127062932_08abd628` (v18): preflight OK → `TTS_DURATION_EXCEEDS_CLIP_SOURCE`
  su chapter-05 (47.1 s di narrazione vs clip primaria 38 s).
- `job_1798046255091804821_ef016a1a` (v20): preflight OK → `DURATION_SHORTFALL_AT_RUNTIME`
  (audio 1.014 s vs min 1.800 s) perché le code con `duration_ms=0` erano scartate dal
  builder final-job.

## Verifica complessiva wave

```bash
cd refactored
go build ./...
go test ./internal/capabilities/scripts/jobs -run 'Longform|Verbatim' -count=1
go test ./internal/capabilities/script -run 'Preflight|SceneVisualCoverage' -count=1
go test ./internal/platform/config -count=1
go test ./internal/capabilities/scripts/finaljob -count=1
go test ./internal/app/modules/script -run 'FinalizationMode' -count=1
go test ./internal/capabilities/scripts -run 'LocalizedRenderCoalescerSharesExactFixedMediaBurnIn' -count=1
```

Risultato 2026-12-23: tutti verdi (`ok`), `go build ./...` OK.

## Deploy verificato — 2026-12-23 17:55 UTC

- Binario: `st-wave-99bdeee73` (commit `99bdeee73` + wave ST), servizio `pipelinegen.service` attivo.
- `/ready`: **ready**, `ready_blocked_by` assente, tutti i check verdi.
- Preflight live: v18 → 422 (`PRIMARY_CLIP_TTS_EXCEEDS_SOURCE`), v21 → `ok:true`.
- Job v21 (`job_1798046380330001976_80c4cd52`): **SUCCEEDED**, 42,85 min, Drive
  `1_ge4qJ17XCtnujMYOZLSMV5T2wSnO8Wx`, filmato pubblicato.

## Verifica 2026-12-24 (Producer `d4daf1113`)

- Il binario in esercizio (`/health`: `release_sha=d4daf1113`, `git_dirty=false`, `/ready` 200) contiene la wave ST completa.
- Preflight live riprodotto oggi: `…-finaljob-v18` → `ok:false` (`PRIMARY_CLIP_TTS_EXCEEDS_SOURCE`); `…-finaljob-v21` e `whack100_arrested_v23` → `ok:true` (ST-03 resta confermato).
- `go build ./...` OK, `go test ./... -count=1` → 382 pacchetti ok, 0 FAIL.
- Resta identica la chiusura live di ST-01, ST-02, ST-04, ST-05: serve un job reale con lane verbatim, finalizzatore locale, coalescing fixed-media e prewarm mirato.
