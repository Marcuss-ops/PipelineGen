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

## Structural acceptance criteria

- [ ] MD-01/02: wrong or ambiguous geography and program-title geocoding fail closed; valid place identity and coordinates survive into the sealed plan.
- [ ] MD-03/09: entity identity is stable and portrait reuse/variety constraints are enforced with distinct asset hashes where required.
- [ ] MD-04/06/07: phrase/title selection uses complete source-grounded spans, honors zero/disabled controls, and retains required phrase overlays.
- [ ] MD-05: one resolved font family is applied to every editorial text role and missing glyph/font failures are explicit.
- [ ] MD-08: image-search telemetry distinguishes not-run, empty, and insufficient-history states; unrelated non-person entities do not produce false `SEARCH_EMPTY` failures.
- [ ] MD-10/11/12: date/number extraction is normalized; exact directives create exactly the requested visible events and an ordered chain, with deterministic missing/ambiguous failures.
- [ ] MD-13: editorial conformance is checked on flattened visible leaves after transformations and is tied to the sealed plan and rendered file hash.
- [x] Existing positive/negative component fixtures and the new zero-index wire regression fixture pass under `make verify-agent`.

## Canary and handoff

- [ ] Run the canary only after preflight passes and the deployed binary identities match the source under test.
- [ ] Verify the sealed plan: required phrases, two distinct portraits, correct geography, exact two-date chain, uniform typography, and no chapter/bullet metadata.
- [ ] Verify the rendered file visually and audibly; record duration, AV sync, report, file hash, and Drive metadata.
- [ ] Update MD-01…MD-13 and this checklist with observed results; close only criteria backed by evidence.

## Current blocker

- R24 (`job_1798487000051467751_255bcf46`) failed exact-directive validation because the first sequence member was absent from the Rust chain. R25 (`job_1798487235665806583_07343c05`) and R26 (`job_1798487324449993154_65c2e424`) had visible dates but no exact chain; R27 (`job_1798487450746306700_532ee46c`) still lost the second member. The common cause is now fixed in Go: `sequence_index: 0` was omitted at the Go → Rust JSON boundary. The regression test proves index zero remains present. This fix still needs commit, deployment, and a fresh R28 canary before the timeline criterion can be marked complete.
