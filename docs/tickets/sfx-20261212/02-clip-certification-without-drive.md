# 02 — Certifying a clip without Drive (assembly facts + Drive binding)

Status: PARTIALLY FIXED — residual steps below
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

## Acceptance criteria

- [ ] Every clip used by a job has measured video facts in `metadata_json`.
- [ ] `asset_state='READY'` for certified clips (via the indexer, not SQL).
- [ ] A clip-only script job passes `NORMALIZING` and reaches the overlay plan.
- [ ] Bulk certification exists for local-only hosts (feature or documented
      manual loop).
