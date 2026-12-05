# Runtime editorial certification (RT-001…RT-011)

This directory holds the executable payload and the retained evidence for the
runtime certification of the editorial pipeline. The test is **not** a unit
test and does not trust a `SUCCEEDED` job: each run writes the full `/full`
result, the persisted script, the per-check report, the contact sheet and the
materialized image copies.

## Payload

`rt001-albano-romina-5scene.generate.json` — the real RT-001 job:

- 5 Italian scenes in the requested order;
- 80–140 words per scene, target 110; total window 400–700 (the generated runs
  landed at 526–538 words);
- `gemma4:e4b`;
- entity image extraction with `upload_to_drive: true`, materialization
  `selected` + Drive, TTS with word-level timing, `save_to_db`,
  `generate_timeline`.

Validate it before submitting:

```bash
go run ./cmd/payloadlint -dir ops/jobs/runtime_editorial_certification -strict
```

## Runner

```bash
bash tests/operational/editorial_runtime_cert.sh            # RT-001 + RT-002/003/007 checks
bash tests/operational/editorial_runtime_cert.sh --warm     # adds the RT-004 second job
bash tests/operational/editorial_runtime_cert.sh --dry      # print the resolved window, no API
```

The runner calls `/api/script/preflight`, submits `/api/script/generate`,
polls the job, reads `/api/jobs/{id}/full`, and reads the script back through
`GET /api/scripts/{id}`. It writes one directory per run under `results/`:

```
results/<run>/
  payload.json             # the exact payload submitted
  preflight.json           # /api/script/preflight response
  submit.json              # /api/script/generate response
  full.json                # /api/jobs/{id}/full
  result.json              # the editorial result used by every check
  script-<id>.json         # GET /api/scripts/{id}
  checks.ndjson            # one JSON row per check
  report.json              # summary + checks + RT-001…RT-011 suite table + warm diff
  REPORT.md                # the human-readable report
  contact-sheet.html       # scene / entity / query / asset_id / sha / Drive
  images/                  # the selected images, copied from CAS
  catalog-query.sql        # RT-003 read-only catalog audit (SQLite)
  catalog-query.txt        # its output, retained as evidence
```

`results/` is gitignored; the report is retained on disk, not in git.

## Latest certification run (runtime-generated)

- Run: `results/rt001-maps-on9-20261205T174032Z-7624/`
- Main job: `job_1796492433739776135_85e8c508`, `script_id=68`
- Warm job: `job_1796492561686873550_d0965398`
- Text: 5/5 scenes, 566 words, per-scene `[112,119,107,113,115]`, Italian
- Persistence: `GET /api/scripts/68` returns the 5-section document
- Images: 18 selected, 18 verified, 18 decodable, 18 Drive, 18/18 stable
  `asset_id` (content sha)
- Titles: 11/11 preserved, including the English `We'll Live It All Again`
- Timing: 28 entity mentions, all inside their scene, 5/5 voiceovers
- Warm reuse: **11/11 hashes shared, 0 new, 0 provider searches, 0 new
  uploads, 0 Drive link mismatches**
- Catalog audit (read-only, at runtime): 248 materializations, 241 Drive
  links, 191 `drive_file_id`, 7 without any Drive copy (offline pins)

The run is **20 PASS / 0 FAIL / 0 NOT_RUN**. It exercises the overlay/map
planner end to end: no chain/map overlap at `COMPILING_AUDIO` (ticket
`2026-12-05-mixed-chain-map-overlap.md`).

### No vision model in the serving path

The runtime does not call a VLM. A vision verdict costs ~20 s per candidate
(the model is reloaded for almost every call) and keeps a large model
resident, which does not fit the editorial job budget. The systemd drop-in
was removed and `OLLAMA_VISION_*` / `VELOX_ENTITY_IMAGE_VLM_MODE` are unset,
so `OptionalEntityImageScorer` runs in `off` mode. Entity images use the
deterministic gates (identity/source agreement, noisy-source rejection,
video-thumbnail veto) and are accepted with score 0.75 and reason
`deterministic identity verification confirmed (vlm disabled)`. The VLM code
path is dormant and only activates if an operator explicitly configures a
vision endpoint; see `docs/tickets/2026-12-05-entity-image-visual-identity-gate.md`
for the accepted residual risk (group photos/siblings cannot be rejected
without pixel evidence; RT-005 remains NOT_RUN).

### Suite status

| Test | Status | Evidence / next step |
|---|---|---|
| RT-001 Editorial pipeline E2E | **PASS** | 20/20 checks; words 560 `[110,120,102,114,114]`; images 18/18 stable IDs, verified, decodable, Drive; titles 11/11 |
| RT-002 NER + canonical identities | **PASS** | Al Bano / Albano Carrisi → one id; Ylenia Carrisi / Ylenia Maria Sole → one id; `RT002-CANON-ALIAS` PASS |
| RT-003 Image indexing/persistence | **PASS** | `RT003-SQL`: run_images 11/11; 248 materializations, 241 Drive links, 191 `drive_file_id` |
| RT-004 Cache/dedup | **PASS** | 11/11 shared, 0 new, 0 searches, 0 uploads, 0 Drive mismatches |
| RT-005 Semantic relevance | **NOT_RUN** | No dedicated fixture; the VLM is out of the runtime by operator decision, so group/sibling rejection is an accepted risk (see visual-identity ticket) |
| RT-006 Entity vs contextual | **NOT_RUN** | Needs a dedicated payload with event/location queries |
| RT-007 Mention timing | **PASS** | `RT001-TIMING`, 28 events |
| RT-008 Retry/recovery | **NOT_RUN** | Needs isolated fault injection |
| RT-009 Concurrency 1/2/3 | **NOT_RUN** | Needs three runs per configuration |
| RT-010 Cumulative overlays | **NOT_RUN** | Blocked by the runtime map/chain collision (ticket) |
| RT-011 Final render | **NOT_RUN** | Out of scope of this editorial-only run |

## Tickets opened from this run

- `docs/tickets/2026-12-05-canonical-entity-id-scene-local.md`
- `docs/tickets/2026-12-05-entity-image-asset-id-provider-title.md`
- `docs/tickets/2026-12-05-entity-image-drive-publication-gap.md`
- `docs/tickets/2026-12-05-warm-reuse-telemetry.md`
- `docs/tickets/2026-12-05-entity-image-visual-identity-gate.md`
- `docs/tickets/2026-12-05-generation-title-fidelity.md`
- `docs/tickets/2026-12-05-mixed-chain-map-overlap.md`

The payload disables the map lane (`overlay_categories.maps=disabled`,
`overlay_group_limits.maps=0`, `max_map_overlays=0`) because a mixed chain
can overlap a resolved map and fail the whole job at `COMPILING_AUDIO`
(see `docs/tickets/2026-12-05-mixed-chain-map-overlap.md`).

The RT-003 audit runs read-only against `data/media/media.db.sqlite`; no
production code was changed for this certification. The only code added is
the runner plus its README row.
