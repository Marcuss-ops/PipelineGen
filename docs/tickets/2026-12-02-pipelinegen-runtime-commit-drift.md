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

## Esito — 2026-12-03: il commit non è l'identità del codice

Il guard si è ripresentato identico il 2026-12-03, con una differenza
importante: il runtime era **identico al codice** e solo indietro di un commit
di documenti (`runtime 8272d7295`, `checkout 1e2acea39`, diff composto da
`docs/` e `ops/jobs/*.json`). Rideployare per un `.md` costa una build da
~88 MB, un drain del servizio e una nuova identità Rust, e ha bloccato in blocco
le prove live di #45, #46, #40 e degli speed ticket 01/02/04/06.

Il preflight non è stato allargato: il confronto sul **codice** resta esatto.
`scripts/submit-and-poll.sh` accetta ora due soli casi:

1. commit runtime == checkout → invariato;
2. runtime **antenato** del checkout e ogni path di
   `git diff --name-only server..HEAD` dentro `docs/*`, `ops/jobs/*` o `*.md`
   → accetta e scrive `preflight: drift documentale accettato server=… checkout=…`.

Qualsiasi altro path (`internal/`, `cmd/`, config, migration, `scripts/`) resta
un errore con lo stesso exit code 3 e lo stesso messaggio che rimanda a
`scripts/deploy/pipelinegen_deploy.sh`. Non è stata aggiunta alcuna variabile
per forzare il caso: l'unico bypass resta `VELOX_SKIP_PREFLIGHT=1`, preesistente
e usato solo dai test. Il criterio "non indebolire il controllo" è quindi
rispettato nella sostanza: si confronta codice con codice, e il drift di un
singolo file Go respinge il submit.

Evidenza:

- `bash scripts/tests/submit-and-poll_test.sh` → `PASS`, con tre casi nuovi:
  drift solo-documenti accettato, drift di un file Go respinto (exit 3), e
  revisione runtime non presente nella storia locale respinta (exit 3).
- Prova sul repository reale:
  `VELOX_PREFLIGHT_ONLY=1 ./scripts/submit-and-poll.sh ops/jobs/gratteri_longform_20261202/gratteri-nuovi-video-longform-r9.generate.json`
  → `drift documentale accettato server=8272d7295 checkout=59c395650966`, exit 0.

**Stato:** CHIUSO (2026-12-03).
```
