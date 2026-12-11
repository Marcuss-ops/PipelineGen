# Entity images can be persisted and indexed without a Drive copy

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-05) — il fast path catalogo richiede Drive e il finalizer fallisce esplicito.
**Evidenza:** `go test ./internal/capabilities/scripts/vidrush/ -run TestVidRushMaterializationPublishesCatalogHitWithoutDriveCopy` → PASS; runtime RT001-IMG-DRIVE 18/18, 191 `drive_file_id` (già nel ticket).

**Priority:** P1  
**Area:** Entity image materialization, catalog reuse, Google Drive publication  
**Reproduced:** 2026-12-05, RT-001 first run (not reproduced in the second run)  
**Evidence:** `ops/jobs/runtime_editorial_certification/results/rt001-albano-romina-5scene-20261205T143125Z-8817/result.json` (job `job_1796481085709764502_de6c1dc8`); comparison run `rt001-final-20261205T144232Z-25032` (job `job_1796481752916973221_a05f227e`)

## Problem

With `media_plan.extraction.entity_images.upload_to_drive: true` and
`media_plan.materialization.upload_to_drive: true`, the first RT-001 run
returned 17 selected entity images. Three of them were persisted, indexed and
decodable locally, but had **no `drive_link`**:

| Scene | Entity | `asset_id` / SHA-256 | Local path | Drive |
|---|---|---|---|---|
| scene-3-sanremo | Riccardo Fogli | `8cf23d2a2a80…` | `data/cas/8c/f2/8cf2…` | missing |
| scene-4-ylenia | Ylenia Carrisi | `0aecb03db84d…` | `data/cas/0a/ec/0aec…` | missing |
| scene-4-ylenia | Fabrizio Frizzi | `bf991704724f…` | `data/cas/bf/99/bf99…` | missing |

All three were catalog hits from `wikimedia_commons` (`selection_reason:
"persistent PERSON entity image catalog candidate"`), with
`persistence_status: persisted` and `index_status: indexed`.

The second RT-001 run returned 17/17 Drive links. In the warm run, the same
three entities were bound to **different** hashes that did have Drive links,
so the gap did not reproduce; the likely trigger is a catalog materialization
row created before the Drive copy existed and then returned through the
catalog fast path.

The read-only catalog-wide audit (`catalog-query.txt`) confirms the durable
gap, not just the three selected rows:

| Metric | Value |
|---|---:|
| materializations | 233 |
| with `drive_link` | 226 |
| with `drive_file_id` | **0** |
| without any Drive copy | 7 |
| Al Bano materializations without Drive | 2 / 23 |
| Ylenia Carrisi materializations without Drive | 1 / 18 |

`drive_file_id` is empty for **every** row, even when `drive_link` is set. The
catalog therefore cannot use the stable Drive file ID for reuse, reconciliation
or idempotent upload; it can only parse a URL.

## Root cause / owner

The catalog fast path returns the pool directly and never enforces the
caller's Drive intent:

- `internal/capabilities/scripts/vidrush/entity_image_resolver.go`
  (`resolveEntityImageCatalogCache`, `entityImageCatalogPoolMeetsDemand`):
  `resolution.Candidates = pool.Candidates; resolution.FromCache = true` —
  no check that a catalog candidate has a Drive link when
  `EntityImages.UploadToDrive` is true.
- `internal/capabilities/scripts/vidrush/entity_image_catalog_persist.go`:
  a materialization can be stored with a local CAS path and no Drive link.
- `internal/capabilities/scripts/vidrush/processor_vidrush_materialize_run.go`:
  `RequireDrivePublication` is only carried when a candidate reaches the
  finalizer; a catalog hit that is returned as ready skips that path.
- The finalizer itself (`internal/app/modules/vidrush/vidrush_materialization.go`)
  is correct when it is called; the problem is the early return.

## Impact

- A downstream renderer that resolves the Drive link (RenderingGen prefetch,
  final job, Drive-based reuse on another host) cannot fetch a selected image.
- The asset exists in CAS and in the catalog, but is invisible to every
  consumer that only has the job result.
- Warm runs may "fix" the gap by downloading and uploading a different
  candidate, which hides the missing publication and adds duplicate work.

## Acceptance criteria

1. When `entity_images.upload_to_drive` is true, every selected entity image
   has a usable `drive_link` and `drive_file_id` (or the job fails with an
   explicit publication error; no silent skip).
2. `drive_file_id` is populated for every materialization, including rows
   created before this fix (backfill or reconcile).
3. A catalog hit without a Drive copy is either published on this run or
   refreshed, never returned as ready with an empty link.
4. RT-001-IMG-DRIVE passes 17/17 on a cold run and on a warm run that starts
   from a catalog row created without Drive.
5. A regression test seeds a catalog materialization with `local_path` but no
   `drive_link` and asserts the upload is attempted once and the result is
   returned with the link.

## Notes

No code was changed while opening this ticket. The check is
`RT001-IMG-DRIVE` in `tests/operational/editorial_runtime_cert.sh`.

## Resolution (2026-12-05)

With `entity_images.upload_to_drive` true, a catalog pool without Drive links no longer satisfies the fast path, CAS-only candidates are not terminal, and a finalize without a `drive_link` fails explicitly. Materializations persist `drive_file_id` derived from the link, and existing rows are backfilled on hydration. Regression test `TestVidRushMaterializationPublishesCatalogHitWithoutDriveCopy` asserts one upload attempt and a returned link.

Runtime evidence (run `rt001-maps-on9-20261205T174032Z-7624`): `RT001-IMG-DRIVE` PASS 18/18; `RT003-SQL` reports 248 materializations, 241 Drive links, **191 `drive_file_id`**, 7 rows without any Drive copy (the known offline pins).
