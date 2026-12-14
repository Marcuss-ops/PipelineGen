# PipelineGen: build attribuibile e deploy con drain dei job

**Priorità:** P0  
**Stato:** DEPLOY LIVE VERIFICATO — 2026-12-14
**Area:** build release e deploy Producer

## Problemi riprodotti il 2026-12-14

1. Il comando scripts/deploy/pipelinegen_deploy.sh è arrivato al build, ma
   make build-server ha rifiutato il checkout refactored/: sono presenti
   modifiche locali operative non appartenenti a questa wave, in
   ops/jobs/garlasco_revisione_20261214 e ops/jobs/saggezza_*. Il gate non
   offre un bypass. Nessun file di quei job è stato modificato o committato
   in questa wave.
2. Il primo build pulito (41769eb) è stato superato da un build pulito finale
   del commit PipelineGen 195d2387d11132953a75c9c5b9af9ccecbd3cb8e, eseguito
   nel worktree temporaneo `/var/tmp/pipelinegen-clean-41769eb` aggiornato al
   commit finale. Il gate clean-tree è rimasto attivo. Sono stati costruiti
   `pipelinegen`, `admin` e `velox`; i binari sono stati installati nei path
   locali previsti.
3. pipelinegen_deploy.sh --skip-build ha eseguito preflight, SHA e drain,
   poi pipelinegenctl ha rifiutato il restart perché risultava un job
   Garlasco RUNNING. Il servizio non è stato riavviato.

## Prove del build e del deploy live

- Commit PipelineGen del binario/live: `195d2387d11132953a75c9c5b9af9ccecbd3cb8e`.
- `pipelinegen` SHA-256 on-disk e `/proc/178679/exe`:
  `d8d8f6a1cb77d82491d3bdc04f77af56ec3f1078e190c8b72a2504b299661cca`.
- `admin` SHA-256: `44d39d7849476beb0d40c711e885271c1182fc372fa149c4a8a1b952043edcb9`.
- `velox` SHA-256: `3366fd95cb6371b09b24abdb8550c6c1baebeb5154ee6933450e596951babd7d`.
- BrainRust resta allineato a 3884343f8fdf506784536bdcc5230935f7cd75ee;
  `make verify-rust-binary` passa. `semantic-engine` SHA-256
  `edc495e46e930b8ef79f17c8e698eea40480d4000e73c267b51a28d105dac99b`;
  `pipelinegen-muscles` SHA-256
  `95a3c30b8604f59e65e8606ac44c9c1003858a894920c9be7e34f098b624e14e`.
- `scripts/deploy/pipelinegen_deploy.sh --status`: checkout/runtime
  `195d2387d`, verdict `MATCH`; binario su disco e live `MATCH`; manifest e
  checkout BrainRust `3884343f8fdf`, verdict `MATCH`.
- Servizio PID `178679`: `/health` HTTP 200, `ok=true`, `status=healthy`,
  `git_dirty=false`, build time `2026-12-14T15:24:48Z`; `/ready` HTTP 200.
- `VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh` sul payload Garlasco
  `garlasco-ris-pedali-20261214-r12`: exit 0, `ok=true`, 11 clip,
  `final_job=true`; non è stato inviato alcun job. Il payload segnala
  `EFFECT_NEARLY_INVISIBLE` (glitch 0.150, floor 0.350 a 1080p), senza errori.

## Completamento

1. Lasciare terminare il job corrente; non usare pipelinegenctl restart
   --force, perché interromperebbe lavoro di produzione.
2. Verificare che /api/jobs?status=RUNNING&limit=10 riporti count=0.
3. Fatto: il drain ha raggiunto zero job e `scripts/deploy/pipelinegen_deploy.sh
   --skip-build` ha completato il restart senza `--force`.
4. Fatto: `/health`, `/ready`, MainPID, SHA live/on-disk e manifest BrainRust
   verificati come riportato sopra.
5. Fatto: smoke post-deploy in modalità preflight-only; nessun job inviato.
6. Registrare benchmark identici pre/post separatamente: il deploy dimostra
   provenienza e salute, non un miglioramento dei tempi.

## Criteri di accettazione

- [x] Nessun bypass del gate clean-tree; il build proviene da un commit
  verificabile in checkout pulito.
- [x] I binari locali PipelineGen e BrainRust hanno SHA/commit registrati.
- [x] Il deploy rifiuta il restart con un job attivo e lascia il servizio in
  esecuzione.
- [x] Restart dopo drain completo; i tentativi con job attivo sono stati
  rifiutati senza interrompere il servizio.
- [x] `/health` e `/proc/178679/exe` provano commit e SHA attesi.
- [x] Preflight-only post-deploy passato senza inviare un job di produzione.
- [ ] Benchmark prestazionale live prima/dopo con fixture identica: non
  eseguito, quindi nessun risparmio live dichiarato.
