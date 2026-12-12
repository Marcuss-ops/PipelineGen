
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 02 — Certifying a clip without Drive (assembly facts + Drive binding)

Status: RESOLVED (2026-12-12T10:24Z)
Date: 2026-12-12
Area: `rehydrate-clip`, `assemblyready`, script preflight

## Symptom

`/api/script/preflight` refused every clip with
`SOURCE_CERTIFICATION_UNMEASURED`, because the catalog had **zero** assets with
`video_assembly_ready=true`. The only writer that measured bitstream facts was
`index-drive-clip`, which downloads from Drive — a blocked path on this host
(ticket 01). `rehydrate-clip` committed duration and SHA-256 but wrote no video
facts, so a clip restored from local media stayed uncertified forever.

A second failure appeared after certification: the runtime resolves script
clips with `RequireDriveLink` **hardcoded to true**
(`internal/capabilities/scripts/usecase/gencore/plan_resolution.go:201`), and
`--from-local` deliberately omits the Drive location. The job failed in
`NORMALIZING` with `clip source builder: no clips found for the provided IDs`.

## What was fixed

1. `rehydrate-clip` now probes the local file with the canonical
   `assemblyready.ProbeVideo` and writes the measured facts (PTS known/time,
   B-frames, extradata SHA-256, codec, geometry) in the same commit
   (`ab6e3d6b6`). `import-clip-manifest` uses the same path.
2. `rehydrate-clip --keep-drive-binding` keeps the asset's Drive location when
   the published copy still exists but this host cannot download it. The id is
   read from the asset metadata, and when that was already lost, from the
   canonical `asset_locations` row (`eade1c75c`).

Verified on `yt_J7GpwFrGsiU_105_157_v1`:

```text
state=DISCOVERED index=INDEXED dur=52000
video_first_packet_pts_known=true video_first_packet_pts_time=0
video_codec=h264 video_extradata_sha256=7201ce80… video_has_b_frames=0
drive_file_id=1QBsM5AfpN0SM2sEa6Rj6w7lbi1lrzOeT
asset_locations: drive primary, local secondary
```

`POST /api/script/preflight` then returned `ok:true` for a clip payload.

## Residual problem

`asset_state` is `DISCOVERED`, not `READY`. Preflight accepts the asset because
`AssemblyReady()` is derived from the facts, but downstream consumers that
filter on `asset_state='READY'` will not see it. Also, the repair is manual per
clip: there is no bulk path that certifies a directory of local clips without
Drive.

## Resolution (step by step)

1. Certify the clip you care about:
   ```bash
   refactored/scripts/with-velox-media-env refactored/bin/admin rehydrate-clip \
     -clip-ids <CLIP_ID> -from-local -force -keep-drive-binding -apply
   ```
   Drop `-keep-drive-binding` only when the Drive copy is genuinely gone; in
   that case the generation job will fail the hardcoded Drive-link gate and the
   payload must use a source that does not require it.
2. Inspect the committed facts:
   ```bash
   docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -Atc "
   SELECT id, asset_state, index_state,
          NULLIF(metadata_json,'')::jsonb->>'video_first_packet_pts_known',
          NULLIF(metadata_json,'')::jsonb->>'video_extradata_sha256'
   FROM media_assets WHERE id='<CLIP_ID>'"
   ```
3. Promote `asset_state` to `READY` through the canonical indexing path (the
   outbox event emitted by the commit), not with a raw SQL update. Check the
   worker is draining:
   ```bash
   docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -Atc "
   SELECT status, count(*) FROM media_index_outbox GROUP BY 1"
   ```
   If the row stays `DISCOVERED`, capture the indexer error and open a follow-up
   ticket with the outbox id.
4. For a bulk local directory, either:
   - run `index-drive-clip` once Drive auth is restored (ticket 01), or
   - add a `--scan-dir` mode to `rehydrate-clip` that iterates candidate ids
     from the catalog, probes each file, and commits with
     `--keep-drive-binding`. This is the missing feature; it is deliberately not
     invented here.
5. Verify the end-to-end gate:
   ```bash
   VELOX_SKIP_LOCAL_PREFLIGHT=1 VELOX_PREFLIGHT_ONLY=1 \
     refactored/scripts/with-velox-auth bash -c \
     'refactored/scripts/submit-and-poll.sh <payload>.json <project> <key> 30'
   ```
   Expected: `"ok":true` and no `SOURCE_CERTIFICATION_UNMEASURED`.

## Closure evidence (2026-12-12T10:24Z)

`asset_state` is a **read-only compatibility projection**, not the
authoritative state: `operatorAssetStateProjectionSQL` derives it from
`(lifecycle_state, index_state)`. The physical column stays `DISCOVERED` by
design and must not be written by hand. The canonical projection for the
certified clip is:

```text
id=yt_J7GpwFrGsiU_105_157_v1
physical=DISCOVERED index=INDEXED lifecycle=ACTIVE
projected=READY
```

So downstream readers that filter on the projected `asset_state` already see
`READY`; only a raw `SELECT asset_state` on the legacy column shows
`DISCOVERED`. This is documented in
`internal/platform/postgres/media/operator_inventory_queries.go`.

Bulk certification without Drive (documented manual loop, no new flag):

```bash
# 1. candidate ids: local clips that still lack measured video facts
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -Atc "
SELECT id FROM media_assets
WHERE media_type='video'
  AND COALESCE(NULLIF(metadata_json,'')::jsonb->>'video_first_packet_pts_known','')=''
ORDER BY id" > /tmp/uncertified-clips.txt

# 2. probe + commit facts and keep the Drive binding, in small batches
mapfile -t IDS < /tmp/uncertified-clips.txt
for ((i=0; i<${#IDS[@]}; i+=25)); do
  batch=$(IFS=,; echo "${IDS[*]:i:25}")
  VELOX_CREDENTIALS_FILE=/home/pierone/.config/velox/credentials.json \
  VELOX_TOKEN_FILE=/home/pierone/.config/velox/token.json \
    scripts/with-velox-media-env bin/admin rehydrate-clip \
      -clip-ids "$batch" -from-local -force -keep-drive-binding -apply || break
done
```

Now that Drive is reachable, the alternative canonical path is
`index-drive-clip` per manifest (or `ingest-stock-folder` for a whole video
library), documented in `scripts/batch_index_drive_clips.md`.

## Acceptance criteria

- [x] Every clip used by a job has measured video facts in `metadata_json`.
      (`yt_J7GpwFrGsiU_105_157_v1`: PTS known/time, codec, extradata SHA-256,
      B-frames, duration 52000.)
- [x] `asset_state='READY'` for certified clips (via the indexer, not SQL).
      (`INDEXED` + `ACTIVE` projects to `READY`; the physical legacy column is
      intentionally not authoritative.)
- [x] A clip-only script job passes `NORMALIZING` and reaches the overlay plan.
      (`items: 2`, `effective_visual_moments: 4`, `sfx_cues: 2` on
      `run_6a705a3b-e3e9-4092-9f6e-ac2e60b5f6a5`.)
- [x] Bulk certification exists for local-only hosts (feature or documented
      manual loop): the batch loop above, plus `index-drive-clip` /
      `ingest-stock-folder` once Drive is reachable.
