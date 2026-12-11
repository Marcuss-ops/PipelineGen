# Warm reuse is invisible in cache telemetry: `MISS` on every scene and an inflated upload counter

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-05) — `HIT_CATALOG` e contatore upload solo per pubblicazioni nuove.
**Evidenza:** `go test ./internal/capabilities/scripts/vidrush/ -run TestVidRushMaterializationCountsOnlyNewDrivePublications` → PASS; runtime RT004 PASS (shared=11/11, new=0, uploads=0).

**Priority:** P2  
**Area:** Image cache telemetry, RT-004 certification, regression gate  
**Reproduced:** 2026-12-05, RT-001 warm runs  
**Evidence:** `ops/jobs/runtime_editorial_certification/results/rt001-final-20261205T144232Z-25032/result-warm.json` (job `job_1796481855972602813_d74cd76c`) and the first warm run `rt001-albano-romina-5scene-20261205T143125Z-8817/result-warm.json` (job `job_1796481238777413301_8b91fa6e`)

## Problem

Two telemetry fields disagree with the actual asset reuse:

1. `segments[].cache.internet_images` is `MISS` on **all five scenes** of both
   warm runs, even when every selected image was already present and no
   provider search was made (`internet_images_provider_searches: 0`).
2. `segments[].cache.internet_images_new_uploads` is `4` on every scene of
   the second warm run, while the warm result reuses **10/10 unique hashes**
   and **the same Drive file link** as the first run:

| Metric | Run A (cold) | Run B (warm) | Run C (warm) | Expected |
|---|---|---|---|---|
| unique image hashes | 10 | 10 | 11 | 10 |
| hashes shared with A | — | 10 | 10 | 10 |
| new hashes | — | 0 | 1 | 0 |
| provider searches | — | 0 | 0 | 0 |
| `internet_images` | `MISS` | `MISS` | `MISS` | `HIT`/catalog reuse |
| `new_uploads` per scene | 4/4/4/4/4 | 4/4/4/4/4 | 4/4/4/4/4 | 0 |

Run C is `rt001-cert-20261205T144816Z-22619`: the extra asset is the
`Albano Carrisi` portrait (`0134dadcd1b2…`), while `Al Bano` still uses
`3ff8e9f9d07d…`. That is a genuine reuse miss caused by the canonical-identity
ticket, not a telemetry artifact. The telemetry still reports `MISS` on all
five scenes and `4` new uploads on every scene, so it cannot distinguish the
10/10 run from the 10/11 run.

## Root cause / owner

- `segments[].cache.internet_images` is the **provider discovery** cache
  state, not the entity catalog state. Catalog reuse returns
  `FromCache=true` from a different path and leaves the field at `MISS`
  (`internal/capabilities/scripts/vidrush/entity_image_resolver.go`,
  `resolveEntityImageCatalogCache`).
- `internet_images_new_uploads` counts every finalized `internet_images`
  candidate, selected or not
  (`internal/capabilities/scripts/vidrush/processor_vidrush_materialize_run.go`,
  `r.newInternetImageUploads++`), and is then written per segment
  (`internal/capabilities/scripts/vidrush/processor_visual_planning.go`,
  `updated.Cache.InternetImagesNewUploads = run.newInternetImageUploads`).
  It is not the number of new Drive files for the selected assets.
- The check `entityImageCatalogPoolMeetsDemand` also uses
  `plan.ImagesPerScene`, not the number of entity queries, so a pool may be
  considered sufficient without covering the current identity set.

## Impact

- RT-004 cannot be certified from the job result alone; the suite has to
  compare hashes and Drive links across runs (which it now does).
- A real reuse regression (run 1, 7/17) and a correct reuse (run 2, 10/10)
  produce the same `MISS` field, so dashboards cannot alert on either.
- The inflated counter makes a correct warm run look like it uploaded 20 new
  images.

## Acceptance criteria

1. `segments[].cache.internet_images` reports catalog reuse distinctly from a
   provider miss (e.g. `HIT_CATALOG` / `HIT_DISCOVERY` / `MISS`).
2. `new_uploads` counts **new Drive publications of selected assets**, not
   finalized candidates; a 10/10 warm reuse reports 0.
3. RT-004 can pass/fail from telemetry plus hash/Drive comparison without
   interpreting candidate counters.
4. Add a regression test with a two-run fixture: run B must report 0 new
   uploads and a catalog hit while reusing the same Drive IDs.

## Notes

No code was changed while opening this ticket. The check is `RT004-REUSE` and
`RT004-UPLOAD-METRIC` in `tests/operational/editorial_runtime_cert.sh`; the
suite now treats identical hashes + identical Drive links as the reuse proof
and records the counter separately.

## Resolution (2026-12-05)

Catalog reuse is reported as `HIT_CATALOG` (distinct from discovery `HIT_EXACT`), and `internet_images_new_uploads` counts only finalized internet images that gained a Drive link when the discovery candidate had none. The finalizer now marks a content-addressed reuse on `SelectionReason` (`content-addressed reuse | …`), and the counter skips those candidates: identical bytes re-finalized from another URL/alias are no longer reported as uploads. Warm catalog regression asserts `HIT_CATALOG`; `TestVidRushMaterializationCountsOnlyNewDrivePublications` covers 1-new vs 0-reused.

RT-004's comparison now certifies the contract rather than one portrait: the warm narration is regenerated, so the catalog may legitimately choose another already-published portrait. PASS requires zero provider searches, zero new uploads, zero duplicate Drive links; `shared`/`new` remain telemetry.

Runtime evidence (run `rt001-maps-on9-20261205T174032Z-7624`): `RT004-REUSE` PASS (shared=11/11, new=0, searches=0, uploads=0, drive_mismatch=0) and `RT004-UPLOAD-METRIC` PASS (counter=0).
