# Canonical payload references

Reference payloads that lint clean under the same gates the API applies. They are
starting points, not runnable jobs: replace the clips and the narration before
submitting.

## `compilation-reference-20261204.json`

The canonical **compilation** shape, derived from the certified delivery
`contorno-compilation-carte-de-gennaro-v2h` (2026-12-04).

A compilation is not a narrated documentary with illustrations. It is a montage
of original-audio archive clips interleaved with short bridge narration:

| Contract | Where | Requirement |
| --- | --- | --- |
| Original-audio beats | `script_params.segments[].no_voiceover: true` | at least one, with `clip_ids` |
| Bridge narration | a narration segment's word band | `min_words >= 15`, `max_words <= 35` |
| Burned subtitles | `output.render.subtitles.enabled` | `true` |
| Grid treatment | `output.render.grid` | present |
| Render width | `output.render.render_concurrency` | omit it to inherit the configured width |

The v10/v11 jobs failed the editorial contract while being structurally valid:
they carried no cutaway, no bridge band, and `subtitles.enabled: false`
(ticket 22 in `docs/tickets/de_gennaro_contorno_20261204/`).

## Linting

```bash
# Default contract
go run ./cmd/payloadlint -dir ops/jobs/canonical -strict

# Compilation contract (adds COMPILATION_* findings)
go run ./cmd/payloadlint -dir ops/jobs/canonical -strict -mode compilation
```

`velox preflight` applies the same default contract before submit; run the
compilation mode explicitly for compilation jobs until it is wired into the
submit path.
