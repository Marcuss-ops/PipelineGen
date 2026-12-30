# R61 acceptance checklist

Scope: tickets #49–#61 in `Marcuss-ops/VeloxEditiingg`. Check an item only when its evidence is recorded below and on the matching ticket.

## Repository and test gates

- [x] Confirm active PipelineGen tree, ticket repository, current service, and issue acceptance criteria. Evidence: active repo is `refactored/`; all 13 issues require tests plus integrated output/canary before closure.
- [x] Run initial Go verification and fix the reachable failures found in PipelineGen. Evidence: `verify-agent` and `verify-fast` passed in the prior work session; full Go suite still needs rerun against the final candidate.
- [x] Run the initial BrainRust semantic suite and identify blockers. Evidence: Rust semantic cases exposed missing UDPipe models; repository README and installer confirm the setup requirement.
- [x] Provision required UDPipe models using `BrainRust/visualner/tools/install_udpipe_models.sh`. Evidence: installer reports 13 declared models ready.
- [x] Rerun `entity_attributes_52`: 15/15 pass after model provisioning.
- [x] Complete full `cargo test -p semantic-engine` with all declared models. Evidence: exit 0; 241 library tests and all integration/doc tests passed; 5 manual probes ignored.
- [x] Run relevant BrainRust crate gates: `semantic-engine`, `visualner`, and `overlay-compiler` all pass with the documented model setup. `visualner` has 3 optional GLiNER tests ignored; `overlay-compiler` has 5 ignored/manual probes.
- [x] Run `rustfmt --check` on all changed Rust source and test files.
- [x] Rebuild the R61 BrainRust semantic binary, verify its manifest/hash, and regenerate Rust-produced PipelineGen fixtures. Evidence: BrainRust source identity `f1185650da82ec6e753eeb1f943a0a4b3a3bbe59` (dirty R61 tree), semantic-engine SHA-256 `557f52b740f3f8389b13478218a6785a83a7829411a618554f1a51784f48d08d`; `make verify-rust-binary` and fixture regeneration passed.
- [x] Run full Go tests: `go test ./...` exits 0. Evidence: `/tmp/pipelinegen-r61-go-test-final.log` contains no failing packages; archcheck and cross-repo semantic fixtures pass.
- [x] Run PipelineGen static gate: `GIT_DIR=$PWD/.git GIT_WORK_TREE=$PWD make verify-fast` passed (foundation, `go vet ./...`, `go build ./...`).
- [x] Run PipelineGen agent gate with `BRAINRUST_ROOT` set: `make verify-agent` passed; changed-component matrix final PASS and lexicon parity reports 0 drift across 11 shared languages.
- [x] Run BrainRust workspace gate: `cargo test --workspace --locked` exited 0 across all crates; optional GLiNER/manual probes remain ignored by their documented requirements.
- [ ] Prepare a clean release candidate and update ticket evidence.

## Ticket and deployment gates

- [ ] Map each #49–#61 acceptance criterion to a passing test or mark the specific external evidence still required.
- [ ] Post an evidence update to each of the 13 GitHub tickets; leave open tickets whose live replay/canary criteria are not met.
- [ ] Deploy only a clean, attributable release candidate that passed the required gates.
- [ ] Verify deployed binary identity, service health, and readiness; record exact SHAs and results here and on tickets.

## Run evidence

- Date: 2026-12-30
- PipelineGen source HEAD: `fd145d631` (working tree contains R61 changes; not yet a release candidate).
- BrainRust source: dirty working tree with R61 semantic fixes; final commit/release identity not yet established.
- Deployed BrainRust/PG baseline: `bfdf69b28` (healthy before these changes).
- Deployment status: not yet performed for this R61 work.
