# Il deploy canonico non può consegnare una hotfix: `clean-tree gate` rifiuta la build su working tree dirty

**Status:** RESOLVED (2026-12-06) — `make build-server-sha` da revisione esplicita
**Priority:** P2 (la correzione non arriva in produzione con la procedura documentata)
**Area:** Build / deploy / gate pre-commit
**Observed:** 2026-12-06, deploy della patch TTS
**Comando:** `DEPLOY_SKIP_RUST_FRESHNESS=1 bash scripts/deploy/pipelinegen_deploy.sh`

## Problema

Il percorso di deploy canonico si ferma:

```text
[deploy] build: make build-server
make: Entering directory '…/refactored'
ERROR: clean-tree gate: refusing a release build from a dirty tree
 M internal/app/modules/voiceover/build_voiceover_tts.go
 M scripts/bridges/edge_tts_bridge/server.py
 ?? ops/jobs/albano_romina_power_20261204/drive-listing-after.err
 ?? ops/jobs/inheritance_claims_20261202/inheritance-claims-images-20261202.zip
Commit or stash the changes, then rebuild. This gate has no bypass.
make: *** [make/build.mk:155: check-clean-tree] Error 1
```

Lo stesso albero contiene decine di modifiche legittime (payload, spec
operative, file di lavoro) già presenti prima dell'intervento. Non sono
committabili come parte della hotfix.

## Impatto

- La hotfix TTS è stata consegnata compilando in un worktree separato
  (`/tmp/pipelinegen-overlay-v7`) sul commit `eaf18ef83` con
  `make build-server RUST_BIN_DIR=…/refactored/bin`.
- Procedura nota solo all'operatore: chi segue il runbook non riesce a
  distribuire la correzione.
- `deploy-status` continua a segnalare disallineamenti (`BrainRust`, commit)
  che non corrispondono allo stato reale del binario.

## Correzione richiesta

1. Consentire una build esplicita da SHA (`make build-server SHA=<commit>`),
   che materializzi automaticamente un worktree pulito senza chiedere all'uomo
   di inventarsi `/tmp/pipelinegen-overlay-v7`.
2. Registrare nel binario `git_commit`, `git_dirty` e l'elenco dei file esterni
   al commit usato, così `/health` distingue "dirty per payload" da "dirty per
   codice".
3. Allineare `deploy-status` al binario effettivamente installato invece di
   confrontare il checkout.

## Criteri di accettazione

- [x] Una hotfix su due file Go può essere distribuita senza stash né worktree
      manuale: `make build-server-sha SHA=...` crea e rimuove da solo il
      worktree detached sulla revisione richiesta.
- [x] `/health` riporta commit e `git_dirty` del binario in esecuzione:
      `identity.GitCommit`/`GitDirty` sono emessi in `build`
      (`health_build_identity_test.go`).
- [x] `deploy-status` confronta il `build.git_commit` restituito da `/health`
      (binario in esecuzione), non il checkout
      (`scripts/deploy/pipelinegen_deploy_status.sh`).

## Correzione applicata il 2026-12-06

- Nuovo target `build-server-sha SHA=<sha-o-tag> [OUT=...]` e script
  `scripts/ci/build-server-from-sha.sh`: crea un worktree detached sulla
  revisione richiesta, esegue `make build-server` (il gate clean-tree resta
  attivo e passa perché il checkout è pulito), installa il binario in modo
  atomico e rimuove il worktree.
- Nessun bypass: la build non parte mai dall'albero sporco.
- Verifica: build reale da `HEAD` (`9d1d767f9`) completata, binario da 88 MB
  installato in `/tmp/pg-sha-build/pipelinegen`.
