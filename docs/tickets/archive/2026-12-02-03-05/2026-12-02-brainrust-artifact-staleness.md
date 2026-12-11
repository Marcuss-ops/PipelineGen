# Locally built semantic engine did not match BrainRust HEAD

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-10) — il deploy rifiuta un manifest Rust stantio e offre `--refresh-rust`.
**Evidenza:** `scripts/deploy/pipelinegen_deploy.sh` righe 34, 77, 87; `bash -n scripts/deploy/pipelinegen_deploy.sh` → exit 0.

**Type:** build and deployment reliability  
**Observed:** 2026-12-02

## Problem

The first deploy preflight rejected the checked-in local semantic-engine
manifest: it recorded BrainRust commit `07cd124d`, while the sibling BrainRust
checkout was at `78be68dd`. A release build could not proceed with a stale
semantic-engine binary.

## Workaround used

Ran `make build-rust-local`, which rebuilt the release artifacts and stamped
the manifest with BrainRust `78be68dd`; the official PipelineGen deploy then
passed its freshness and binary-identity checks.

## Requested change

Make stale local semantic-engine artifacts easier to refresh before an
operator deployment, with the required build command and mismatch shown in the
deployment preflight summary.

## Acceptance criteria

- A stale BrainRust manifest is reported before the Go server build begins.
- The error names the recorded and current commits and gives the canonical
  `make build-rust-local` remedy.
- After rebuilding, deploy verifies the Rust binaries and manifest against the
  current BrainRust HEAD.

## Stato implementazione

Il deploy accetta `--refresh-rust`: esegue `make build-rust-local`, verifica
manifest e binario prima della build Go e ripete il controllo dopo il deploy.
`--status` mostra anche il commit del manifest e quello del checkout BrainRust.
