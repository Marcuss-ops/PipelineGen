# P1-06 — Entity-image variety and scene coverage

**Status:** OPEN  
**Evidence:** R79, job `job_1798578601313151681_cdc71bc7`, run `run_f421c254-f440-52bf-99c9-00cd06849996`  
**Scope:** verified catalog selection, scene binding, sealed-plan audit, and render acceptance

## Observed failure

R79 used the Maria De Filippi catalog lane in `cache_only` mode. It produced six visible `entity_image` placements, but the five Maria placements in scenes 1, 2, 4, 6, and 8 all referenced the same catalog asset, `entity-image-1216`, with SHA-256 `e9544ea7c55b34b8d24a55055adce42a50c824535904c95d436206692bcfbc6d`. The plan therefore repeats one portrait through most of a 163-second story. The run also bound an image to `Fascino PGT`, which requires a separate identity-type check under P0-01/P0-06.

The current documentary profile checks only `distinct_entity_image_digests >= 2`. That threshold can pass with two photos repeated throughout the video and says nothing about unique images, per-scene coverage, or whether selected assets have the correct identity. R75/R76 also showed that the catalog can contain multiple candidates while the sealed plan emits only two distinct portrait digests.

Evidence files:

- Overlay plan: `/var/tmp/pipelinegen/pipelinegen-overlay-gate-run_f421c254-f440-52bf-99c9-00cd06849996.json`
- Gate status: `/var/tmp/pipelinegen/pipelinegen-overlay-status/run_f421c254-f440-52bf-99c9-00cd06849996.json`
- R79 request: `ops/jobs/maria-de-filippi-runtime-canary-20261229/maria-de-filippi-r79-entity-image-video.generate.json`

## Root-cause investigation required

The visible repetition is proven. The exact point where diversity collapses must be established with a fail-before trace across these stages; do not infer that catalog row count equals usable image count.

1. `internal/capabilities/scripts/vidrush/entity_image_catalog.go` — record candidate IDs, content SHA-256, quality verdict, materialization state, and rejection reason after `entityImageCatalogCandidatesPhase`.
2. `internal/capabilities/scripts/vidrush/processor_semantic_catalog_bindings.go` — preserve the complete eligible candidate pool for each semantic person occurrence. Its early semantic binding must not pin every scene to the same top-ranked row before scene-aware assignment.
3. `internal/capabilities/scripts/vidrush/processor_vidrush_materialization.go` — prove that pool rehydration retains more than one eligible SHA per identity after materialization, and log the before/after pool cardinalities.
4. `internal/capabilities/scripts/vidrush/media_resolver_entity_binding.go` — assign distinct eligible SHAs deterministically across scene occurrences. The run ledger must survive every projection pass; a later pass cannot restart selection from the same first candidate.
5. `internal/capabilities/scripts/vidrush/media_resolver_image_segments.go` and every caller of `projectEntityImageBindingsForRun` — ensure a later projection cannot overwrite a diverse prior assignment with the first candidate again.
6. `internal/capabilities/scripts/overlayplan/overlay_audit_images.go` and `internal/capabilities/scripts/editorialgate/editorial_gate.go` — report unique verified SHA count, repeated-placement count, per-scene image count, entity/asset identity, and rejected candidates in the sealed plan. The strict documentary profile must evaluate these values rather than only the global two-digest floor.

## Complete structural fix

Build one run-scoped assignment table keyed by `(canonical_entity_id, scene_id)`. Construct it once from the fully materialized, verified catalog pool, sort eligible candidates deterministically by quality and SHA, and distribute unused SHA values across scenes before projecting annotations. Persist the assignment table through all post-processing calls; a later pass may validate or materialize an assignment, but may not silently replace it with another candidate. Reuse an image only after the eligible distinct pool for that identity is exhausted, and record that reuse explicitly.

Keep entity identity validation independent from image diversity. A different SHA is not proof that the picture depicts the intended person. Every candidate must retain its canonical identity and source provenance through bundle creation; organizations and television programs must not receive person portraits.

Add acceptance settings proportional to the runtime and requested budget. For this 163-second, eight-scene story, require at least 12 unique verified image SHA values across the whole video, at least six scenes with a relevant visible image, no more than two placements per SHA unless the eligible pool is exhausted, and zero identity mismatches. If the catalog has fewer eligible images, strict mode must fail with the exact count and per-identity reason; it must not claim adequate image coverage.

## Regression tests

- Catalog-to-binding test: provide one identity with 15 materialized verified candidates and eight scene occurrences. Assert early occurrences receive distinct SHA values and all candidates retain source/identity provenance.
- Semantic-binding regression: `internal/capabilities/scripts/vidrush/entity_image_run_pool_test.go::TestProjectEntityImageBindingsKeepsDistinctSemanticCatalogVariants` uses three verified per-scene bindings with only one media candidate. It failed before the projection fix with one distinct SHA and passes after the fix with all three catalog bindings preserved.
- Projection idempotence test: run the media projection twice with the same run assignment table. Assert every `(entity, scene)` keeps the same asset ID and the run retains the same distinct-SHA count.
- Insufficient-pool test: provide two verified images for eight scenes. Assert exactly two distinct SHA values, explicit reuse decisions for later scenes, and a strict gate failure with a structured shortfall.
- Identity test: include a PERSON, an ORG, and a WORK_OF_ART with superficially matching names. Assert only confirmed PERSON identities can bind portrait assets and `entity_concordance.mismatched == 0`.
- End-to-end sealed-plan fixture: assert the gate reads the flattened visible plan after chain/coalesce, not only the pre-plan candidate pool.
- Runtime canary: with 15 curated images already materialized and provider fetch disabled, require at least 12 distinct visible image SHA values, six covered scenes, zero stale/retired asset references, zero maps when maps are disabled, and successful final render plus Drive file hash verification.

## Definition of done

- Regression tests fail against the current repeated-`entity-image-1216` behavior and pass after the fix.
- A runtime canary proves the distribution in the sealed plan and decoded final render.
- Audit output shows each scene, entity, asset ID, SHA-256, source, and reuse reason.
- Strict mode fails closed when the curated catalog cannot meet the requested image count.
- The ticket closes only after a successful final video and verified Drive delivery.
