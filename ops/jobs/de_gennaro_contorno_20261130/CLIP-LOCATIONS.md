# De Gennaro clips: where to find them

Updated 2026-11-30. This is a case-specific index for agents working on the De Gennaro / Contorno material. For the reusable workflow (search, inspect, preview, download, and review clips), see [`../../../docs/operations/media-clip-discovery-and-review.md`](../../../docs/operations/media-clip-discovery-and-review.md).

## Where the actual clips are

The 141 editorial clips from the 14 YouTube sources are media-catalog assets. Their IDs are normally shaped like `yt_<11-char-YouTube-ID>_<start>_<end>_v1`; use those IDs to find the clip in the live catalog. The MP4s are not stored as a complete set in this Git repository. The inventory snapshot described in the 2026-11-30 report found all 141 clips in Drive and with speech/transcript data; 61 also had a local file at that time. Local availability can change, so resolve the current `asset_locations` from the API instead of relying on that count.

The repository contains working inputs and records, not the complete media collection:

- `ops/jobs/de_gennaro_contorno_20261130/process.json` — segment plan for the long source about De Gennaro and Contorno.
- `ops/jobs/de_gennaro_contorno_20261130/submission.json` and `job-full.latest.json` — submission and latest job snapshot for that extraction.
- `ops/jobs/de_gennaro_followup_20261130/payload.*.json` — extraction payloads for follow-up source videos.
- `ops/jobs/de_gennaro_followup_20261130/reconcile_manifest.json` — asset IDs mapped to Drive file IDs and links for the subset reconciled by that follow-up job. It is not a manifest of all 141 clips.
- `ops/jobs/crime_today_20261130/*.generate.json` — script-generation inputs; their `clip_ids` point back to catalog assets. The final video outputs, when present, are under the matching `artifacts/` job/project directories and may be ignored or untracked; they are not the source clip archive.
- `ops/jobs/giuseppe_calo_20261130/` — separate Contorno / Maxiprocesso context extraction. Its 12 clips are related editorial material, not part of the 141 De Gennaro source-clip count.
- `ops/jobs/de_gennaro_ponte_20261204/` — 53 clip nuove (2026-12-04) da tre fonti aggiunte al catalogo (`xZBdMoRjtKs`, `-poVLlkTLZk`, `YoeiECE9uxA`): 19 hook + 34 clip, tutte `INDEXED` e su Drive. Vedi il `README.md` della cartella per conteggi e job ID.

## Find or resolve a clip in the live catalog

Use the authenticated API. For discovery, follow the workspace rule: short query, ANN mode, and YouTube video filters.

```bash
refactored/scripts/with-velox-auth bash -c '
curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/media/search" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @- <<JSON
{"query":"De Gennaro Contorno","mode":"ann","filters":{"source":"youtube","media_type":"video"},"limit":40}
JSON
'
```

For an exact clip, use its asset ID with the operator asset detail endpoint. The response's `asset_locations` / location projection is the current source of truth for local and Drive locations; the list endpoint can also be filtered by source/search. Do not infer a local pathname from the asset ID or from an old job payload.

```bash
refactored/scripts/with-velox-auth bash -c '
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/assets/operator/assets/yt_R4cvKf7y3e8_1137_1202_v1" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
'
```

## Source-video IDs in the 141-clip count

These 14 YouTube source IDs define the count in the 2026-11-30 inventory. Search by ID or use the `yt_<ID>_` prefix to group their clip assets:

`R4cvKf7y3e8`, `7BVZlFKYz3k`, `3By8Vxp5VXM`, `Jt2DzyqVTw0`, `dd5iRj5Ishs`, `PyWMtUvz2ZI`, `5cRQsL2cbuQ`, `Ex1UOVTg8jE`, `vuqdEtl_gd0`, `FCingV0B0iE`, `4IpB8dN6p9Y`, `yUlPGkr8NiE`, `wQWJVZkNS2k`, `IT3ZbIQHg7U`.

The additional `pv94WD3WSm8_main_03_part01` clip is related Travaglio commentary, counted separately. Planner B-roll/stock assets (`planner:*`) are not editorial speech clips and should be kept separate from this count. The 12 `pR91fQFxIy8` clips in `giuseppe_calo_20261130` are also separate context material.

## Drive references

For the follow-up extraction subset, `reconcile_manifest.json` contains direct Drive links. For any other asset, query its current catalog detail and use the returned Drive location. The catalog location is authoritative if a repo snapshot or old report disagrees.
