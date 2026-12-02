# Main push is blocked by existing architecture gate findings

**Type:** CI / release gate  
**Observed:** 2026-12-02  
**Affected commit:** `93d4d6a47b144ce159b6d25982a7e2c22c89617b`

## Problem

The repository pre-push hook runs `make verify-main` and rejects the push when
`verify-architecture` fails. The attempted push stopped in
`target-tree-dry-run` with `passed: false` and hard-gate findings across Go
files outside the video/configuration changes in the commit. Other gate stages
reported success, but `verify-main` ended with exit code 2.

The commit remains local on `main`; no hook bypass was used.

## Acceptance criteria

- The architecture findings are triaged into actionable issues and resolved
  without weakening the hard gate.
- `make verify-main` passes on the intended main commit.
- The same commit can then be pushed with the normal pre-push hook enabled.
