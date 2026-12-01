# Il gate clean-tree blocca il rilascio del checkout di lavoro

**Data:** 2026-12-01  
**Priorità:** P1 — rilascio non attribuibile  
**Stato:** CHIUSO — rilascio allineato e verificato live il 2026-12-01

## Sintomo

La prima build PipelineGen incorporava `git_dirty=true`; `/ready` rispondeva 503 con `ready_blocked_by=dirty_build`. Il servizio restava diagnostico su `/health`, ma non doveva ricevere job. Il checkout condiviso conteneva modifiche precedenti oltre ai fix R15, quindi il gate `check-clean-tree` impediva correttamente il build standard.

## Correzione applicata

- Creati worktree temporanei separati dal checkout condiviso, applicando in PipelineGen e BrainRust tutte le modifiche di codice tracciate necessarie.
- I commit isolati sono PipelineGen `8f7b30c70` e BrainRust `19358d929706544057954f5c4bbc2bb93ed99c5c`; i worktree temporanei risultano puliti.
- I binari sono stati costruiti/installati nei percorsi runtime. SHA PipelineGen: `024f65fcea415c62d49932d1505c5ed3d398d0d7cd6b298dee7b3a524ba19365`. SHA semantic-engine: `aa3030638bba6f434ca397ff942adac2eac4b574db2649fdeb169162c6db3e8f`.
- Il servizio è stato riavviato a job zero. `pipelinegen_deploy_status.sh --json` ha confermato `verdict=MATCH`, `health_code=200`, `ready_code=200`; `/health` dichiara `git_dirty=false`.
- Nessun commit o reset è stato eseguito nel checkout condiviso.

## Nota operativa

## Riallineamento successivo — 2026-12-01

Il fix di geocodifica e i guard audio sono stati consolidati nel commit `8e4183bf26259ad5dbd75333ad468fe3cad4e347`, build `worker-calendar-v1.1.0-522-g8e4183bf2`.

Verifica live: `/health=200`, `/ready=200`, `git_dirty=false`, commit `8e4183bf2`, PID `519043`; SHA-256 processo e file `refactored/bin/pipelinegen`: `a6ce1de324692dc84b7bb55be836cf35ef2cdd68e677f141a19254a850f5c72a`.

Il job produttivo `job_1796119250232742232_3932e0ba` era ancora attivo al controllo e non è stato interrotto. Le modifiche test audio rimaste nel checkout non sono state eliminate. Prima di nuovi submit il checkout usato dal wrapper deve corrispondere al commit live e superare il controllo clean-tree.
