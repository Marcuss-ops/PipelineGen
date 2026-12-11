# Entity-image `asset_id` is the provider page title, not a stable asset identity

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-05) — `asset_id` content-addressed, non più il titolo della pagina.
**Evidenza:** `go test ./internal/app/modules/script/ -run TestInternetImageCandidateUsesStableAssetIdentity` → 1 PASS; runtime RT001-IMG-ASSETID 18/18 (già nel ticket).

**Priority:** P0  
**Area:** Image ingestion, asset identity, deduplication, entity image catalog  
**Reproduced:** 2026-12-05, RT-001/RT-003 runtime certification  
**Evidence:** `ops/jobs/runtime_editorial_certification/results/rt001-final-20261205T144232Z-25032/result.json` (job `job_1796481752916973221_a05f227e`); earlier run `rt001-albano-romina-5scene-20261205T143125Z-8817/result.json` (job `job_1796481085709764502_de6c1dc8`)

## Problem

Selected entity images carry an `asset_id` that is the web page / article
title returned by the provider, while the bytes have a perfectly good
`content_sha256`. In the final RT-001 run **0 of 17** selected images had a
stable asset ID; in the first run **3 of 17** did (the Wikimedia candidates,
which already carry a SHA-256).

Examples from the final run:

| Entity | `asset_id` | `content_sha256` |
|---|---|---|
| Tyrone Power | `Tyrone Power was one of Hollywood's most popular heartthrobs, but his ...` | `02d040e2d7c0…` |
| Linda Christian | `Linda Christian: Life Story and Fabulous Photos of the First Bond Girl` | `09de0b4307e1…` |
| Romina Power | `로미나 파워(Romina Power)의 예술적 여정 : 네이버 블로그` | `361ab64715f7…` |
| Al Bano | `«Τέσσερις φορές τα 20» λέει ότι έκλεισε ο 80χρονος πλέον Al Bano Carrisi` | `3ff8e9f9d07d…` |
| Ylenia Carrisi | `Privatdetektiv behauptet: Er hat Al Banos Tochter gefunden` | `0a5efccfacbf…` |

The title is mutable (it depends on the page, language and provider), can be
truncated with `...`, contains non-ASCII text, and is not unique. It cannot be
the dedup key for the entity image catalog, the media index or Drive
idempotency.

The read-only catalog audit makes the two schemes explicit:

| Provider | Materializations | `asset_id == content_sha256` | Missing SHA |
|---|---:|---:|---:|
| duckduckgo | 225 | 0 | 0 |
| wikimedia_commons | 6 | 5 | 0 |
| wikipedia | 2 | 2 | 0 |

All 233 catalog materializations have a content hash, so the asset identity is
already available; the DuckDuckGo path simply does not use it.

## Root cause / owner

`internal/app/modules/script/internet_image_search.go`, `internetImageCandidate`:

```go
assetID := strings.TrimSpace(r.AssetID)
if assetID == "" {
    assetID = strings.TrimSpace(r.Name) // provider page title
}
if assetID == "" {
    assetID = digest.SHA256Bytes([]byte(req.SegmentID + "\x00" + req.Query + "\x00" + r.PreviewURL))
}
```

Live DuckDuckGo results have no stored hash, so the fallback to `r.Name` fires.
The stored-asset mapper (`internal/capabilities/images/search_result_mapper.go`)
already uses `a.Hash`; the live provider path does not.

## Impact

- The same bytes can be inserted under two different IDs when the page title
  changes, or two different images can share an ID when titles collide.
- Catalog/dedup and warm-reuse checks keyed on `asset_id` are unreliable.
- Overlay/rendering code and Drive idempotency receive a human sentence where
  they expect an immutable asset key.
- Makes RT-003 (indexing/persistence) and RT-004 (reuse) unverifiable by ID.

## Acceptance criteria

1. For every selected image, `asset_id` is either the 64-hex `content_sha256`
   or a stable generated ID independent of title, query and scene.
2. The provider title is retained in metadata (`title` / `source_page_url`),
   never in `asset_id`.
3. Re-ingesting the same bytes from a different query/title yields the same
   asset ID.
4. RT-001-IMG-ASSETID passes 17/17 on a fresh run.

## Notes

No code was changed while opening this ticket. The check is
`RT001-IMG-ASSETID` in `tests/operational/editorial_runtime_cert.sh`.

## Resolution (2026-12-05)

Live provider candidates now key `asset_id` by `content_sha256` when present, then by a 64-hex SHA-256 of the immutable image URL; the mutable page title is no longer used. Regression test `TestInternetImageCandidateUsesStableAssetIdentity` covers title changes and content-hash preference.

A second gap surfaced at certification: candidates that reached selection directly from the materialization run still exposed the provider title, because the merge/binding normalizers were not on that path. `withStableImageAssetID` now runs on the final selected set in `processor_visual_planning.go` (and at binding), so every emitted internet image exposes the 64-hex content address. Runtime evidence (run `rt001-maps-on9-20261205T174032Z-7624`): `RT001-IMG-ASSETID` PASS 18/18.
