# Maria De Filippi runtime canary — implementation checklist

Goal: close every reachable acceptance criterion from MD-01 through MD-13, deploy the exact Go/Rust artifacts under test, and produce a canary whose sealed plan and rendered output satisfy the requested editorial contract.

Status key: `[x]` complete with repository evidence; `[ ]` open; `[!]` blocked with the blocker recorded below.

## Baseline and deploy identity

- [x] Record R5/R6/R7 evidence and current defects in the ticket index and MD-01…MD-13.
- [x] Confirm repository checkout is `d165b105c430` and runtime is `ec5e47bec`; capture `make deploy-status` output in the task log.
- [x] Make the installed BrainRust artifact fresh for the current `source=worktree` checkout and record release manifest digest: `BrainRust 1d25c651a3618a2b18f1a674f26611934614687a`, semantic-engine SHA-256 `8416ecdf5097927c74ea84341d122043022e4fc9b60b2f3f6b54ed2a386de4db`, pipelinegen-muscles SHA-256 `5d2dc9b6ac9957265c21a4e3516ce83552c61468c64324b5a952b97607f14a08`.
- [x] Build and deploy the matching PipelineGen binary using the repository deploy script; runtime `d165b105c`, binary SHA-256 `87b3f750ae2f47dcc7aeacf46ed40de69643e372ee37eb7ae87c68d83371b159`, Rust manifest matches.
- [x] Run R24 preflight against the matching runtime and save its response beside the payload after the false warning fix was deployed. The only remaining warning is the intended entity-image-only lane.

## Verification completed

- [x] `go test ./internal/capabilities/scripts/overlayplan ./internal/capabilities/scripts -count=1` passed.
- [x] `make verify-agent` passed, including changed-component and architecture checks.
- [x] `scripts/deploy/pipelinegen_deploy.sh --dry-run` passed its deploy preflight, including `sudo -n` permission and disk checks.
- [x] `go test ./internal/capabilities/scripts/payloadcheck -count=1` and `make verify-agent` passed after fixing the false missing-stock-source warning for direct asset and Drive-file bindings.
- [x] `go test ./internal/capabilities/scripts/overlayplan ./internal/kernel/script -count=1` and `make verify-agent` passed after fixing zero-valued exact-chain sequence serialization.
- [x] R28 reached the post-directive editorial gate: the exact ordered date chain no longer failed after preserving `sequence_index: 0` on the Go → Rust wire.
- [x] R29 forced a fresh portrait search and produced two distinct person-image SHA-256 digests; R30+ no longer reported missing font leaves after styling text-only entity cards inside chains.
- [x] R32–R37 used the strict profile report to locate and close the coverage deficit; R40 reached render with the editorial profile no longer reporting coverage, font, portrait, phrase, chapter/bullet or exact-directive violations.
- [x] `go test ./internal/capabilities/scripts/renderqueue -count=1` passed after adding a dedicated validator for `renderinggen.overlay-import.v1` map-import jobs.
- [x] `make verify-agent` passed after the map-import validation change; commit `983c46ce0` has a clean build and package-level pre-commit checks.
- [x] Deploy `983c46ce0` with the official deploy script after the user authorized a forced restart. Runtime SHA-256 `2d8f6abf64cdce3abe1a6e6576a1cf9d1261c06d7037f14ee94d977da1c87985`; `/health` and `/ready` returned 200 and BrainRust manifest matched.
- [x] `go test ./internal/platform/geocoding ./internal/capabilities/scripts/geography -count=1`, `make verify-agent`, and `git diff --check` passed after the MD-01/02 regression fixes.

## Structural acceptance criteria

- [x] MD-01/02 repository regressions: Pavia Italy wins over Pavia, Iloilo in either provider order and heals a prewarmed Philippines cache; Pavia, Iloilo remains valid with Philippines/Iloilo context; Uomini e donne and C’è/C'e posta per te title spans are protected; Amici is protected with a programme cue/full title but remains eligible as a standalone place name; Milano beside a title is still geocoded. Verified by `go test ./internal/platform/geocoding ./internal/capabilities/scripts/geography -count=1`.
- [ ] MD-01/02 runtime proof: exercise these cases through annotation, geography, and sealed-plan generation in a canary; the Roma-only R41 map does not cover them.
- [ ] MD-03/09: entity identity is stable and portrait reuse/variety constraints are enforced with distinct asset hashes where required.
- [ ] MD-04/06/07: phrase/title selection uses complete source-grounded spans, honors zero/disabled controls, and retains required phrase overlays.
- [ ] MD-05: one resolved font family is applied to every editorial text role and missing glyph/font failures are explicit.
- [ ] MD-08: image-search telemetry distinguishes not-run, empty, and insufficient-history states; unrelated non-person entities do not produce false `SEARCH_EMPTY` failures.
- [ ] MD-10/11/12: date/number extraction is normalized; exact directives create exactly the requested visible events and an ordered chain, with deterministic missing/ambiguous failures.
- [ ] MD-13: editorial conformance is checked on flattened visible leaves after transformations and is tied to the sealed plan and rendered file hash.
- [x] Existing positive/negative component fixtures and the new zero-index wire regression fixture pass under `make verify-agent`.

## Canary and handoff

- [x] Run R28–R40 only after each payload preflight passed and its required code fix was present in the deployed binary.
- [x] R40 reached the render boundary with the editorial gate clear, including required phrases, two distinct portrait digests, the ordered 1989 → 1995 chain, uniform typography, and no chapter/bullet leaves.
- [x] R41 preflight passed against runtime `983c46ce0`; all 32 overlay items rendered. Dynamic map import/render completed with exit code 0. The map decision report resolved Roma to `41.8933203, 12.4829321` and marked it rendered/presented.
- [ ] Verify the final file. R41 remote job `job_a8de571636873ba7` ended `FAILED` after the Master PREPARE TTL expired before runtime assets were finalized; no final render or Drive delivery artifact exists.
- [ ] Verify the rendered file visually and audibly; record duration, AV sync, report, file hash, and Drive metadata.
- [ ] Update MD-01…MD-13 and this checklist with rendered-output evidence; close only criteria backed by evidence.

## Remaining gates

## R42 · runtime follow-up 2026-12-29

- [x] Deploy the existing PipelineGen checkout containing `507167d13`: runtime `64a1d776c`, binary SHA-256 `b59be76cec83b2734110a51006e7ac9abd1e3ba0fb33c77463aeaffa190597e1`; BrainRust manifest matched at deploy time.
- [x] `go test ./internal/platform/geocoding ./internal/capabilities/scripts/geography -count=1` passed before the R42 run; `make verify-agent` passed. After the R42 finding, the Italian country-name data gained `filippine`; generated Go profile and the Pavia/Iloilo regression test pass targeted tests.
- [x] R42 (`job_1798531354331173474_17970e4b`) passed preflight, the editorial quality gate, and two dynamic map renders. The payload requires place pins only; timing, area glow and pin accent are not acceptance requirements for this canary.
- [x] R42 geographical failure is recorded: the map report resolved `Filippine` to Noceto, Parma, Italy and excluded Pavia from that map window. The Italian exonym fix was added in BrainRust `5f82597` and PipelineGen `ce5c1cac8`.
- [x] Runtime is now deployed at PipelineGen `ce5c1cac8` / BrainRust `5f82597`; `make deploy-status` reports binary, checkout, health and Rust manifest all matching.
- [x] R42 was cancelled at `2026-12-29T08:50:21Z` after remaining in its Master poll for about 42 minutes. Its final local trace ended in `Poll(...?wait=25s): context canceled`; no final render or Drive file was produced. The remote receipt stayed `PREPARED`, with no recorded `finalize_ms` or `execution_ms`.
- [x] R43 preflight ran against the deployed runtime but rejected submission because the Master advertises no `video_source_certification.v1` capability. No R43 job was submitted.
- [x] A second R43 regression was found: document-wide text contains both Pavia contexts, so the first global qualifier could leak into another scene. Enrichment now selects a scene-matching qualifier when the source contains multiple explicit contexts; a two-scene Pavia/Italy and Pavia/Iloilo test passes. Finalize success/failure logging was also added locally.
- [x] R42 image-funnel diagnosis: 349 provider candidates / 15 distinct SHA were reduced to 3 planned slots and 2 unique files; GPEs were not searched in the portrait lane, and R42 had no scene-context `media_plan.searches`. The local R43 payload now requests two contextual image searches per scene, independently of entity portraits. This payload edit is excluded from Git by the checkout’s `ops/jobs/` rule.
- [ ] After the Master capability blocker clears, inspect R43 scene traces for contextual candidates, distinct SHA counts and coverage. The payload query change is not runtime proof and MD-08 remains open until those traces show results.
- [ ] Redeploy those latest local changes after active Cuba jobs finish; rerun R43 preflight after the Master exposes `video_source_certification.v1`.
- [ ] Verify actual sealed-plan traces for `Pavia`, `Iloilo`, program titles and `Milano`, then verify the final MP4, Drive record and hash before updating MD-01…MD-13 from rendered evidence.
- [ ] Review the R42 geocoding cache records: one `Filippine` result used the stale Italy context and five nearby no-result entries used `Italia/Emilia-Romagna`. They remain isolated by their old context keys; do not treat cache cleanup as a substitute for the new context fix.

- R40 (`job_1798490117327053748_0297c25d`) passed the editorial gate and failed rendering item `static__roma__map__02` because the queue validated `renderinggen.overlay-import.v1` as `renderinggen.overlay-plan.v1`. Commit `983c46ce0` added the dedicated strict import validator; R41 passed this render boundary.
- R41’s map report records three unsupported requested details: per-pin spoken timing, the 3.5 km area glow, and the requested pin accent color. The selected `light_beam_drop` composition does not implement them. Keep those presentation requirements open unless the payload is adjusted or the renderer gains support.
- R41 proves a correctly resolved/rendered Roma location for this payload. The MD-01/02 repository regressions now pass, but their propagation through annotation and sealed-plan generation remains unproven in a canary.
- R41 (`job_1798491573081629784_291cc6f0`) got through all 32 overlay renders and dynamic map import/render, then failed in `PUBLISHING_DOCUMENTS`: `remote job job_a8de571636873ba7 ended FAILED: runtime assets were not finalized before the prepare TTL expired`. The Master returned `finalize_ms=608`; its remote execution was 2,724,000 ms. The parent wall time was 3,369,701 ms. No final file or Drive ID was produced. This reproduces the existing P0 Master-contract issue SL-16; its closure requires Master-side expiry/digest/finalize observability, outside the active PipelineGen repository.
- The final artifact, duration, AV sync, file hash, Drive metadata, and visual/audible review remain blocked until the Master-side runtime-asset finalization issue is resolved and a fresh canary succeeds.
