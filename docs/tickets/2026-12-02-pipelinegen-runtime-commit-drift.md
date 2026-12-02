# PipelineGen runtime was behind the active checkout

**Type:** deployment operations  
**Observed:** 2026-12-02

## Problem

The generation preflight compared the active checkout at `d203725ca` with the
running service at `13a26f91b` and refused submission. The guard prevented a
job from running against a different server revision.

## Workaround used

The official `scripts/deploy/pipelinegen_deploy.sh` flow rebuilt and deployed
the active checkout. It drained the service, confirmed there were no running
jobs, restarted `pipelinegen.service`, and verified `/health` plus the running
binary hash.

## Requested change

Keep the operator runtime deployed from the active PipelineGen main revision,
or expose a clear deployment status before media-generation work begins. Do
not weaken the submit preflight commit check.

## Acceptance criteria

- The deployed commit is visible alongside the checkout commit in the normal
  operator workflow.
- A mismatch is detected before payload submission and points to the standard
  deploy command.
- The service and worker revisions are verified after deployment.

## Stato implementazione

`make deploy-status` ora mostra checkout commit, runtime commit, confronto dei
binari e identità Rust; `scripts/deploy/pipelinegen_deploy.sh --status` espone
lo stesso controllo. Il messaggio di preflight del submit indica questi
comandi e la procedura deploy canonica.
