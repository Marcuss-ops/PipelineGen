# PipelineGen: build attribuibile e deploy con drain dei job

**Priorità:** P0  
**Stato:** BUILD COMPLETATO — restart rifiutato in sicurezza finché un job è RUNNING  
**Area:** build release e deploy Producer

## Problemi riprodotti il 2026-12-14

1. Il comando scripts/deploy/pipelinegen_deploy.sh è arrivato al build, ma
   make build-server ha rifiutato il checkout refactored/: sono presenti
   modifiche locali operative non appartenenti a questa wave, in
   ops/jobs/garlasco_revisione_20261214 e ops/jobs/saggezza_*. Il gate non
   offre un bypass. Nessun file di quei job è stato modificato o committato
   in questa wave.
2. Il build pulito è stato completato in un worktree temporaneo detached alla
   revisione PipelineGen 41769eb4596db2e2f3a9ca6793d15c5daa3e95c0, copiando
   nella sua bin/ i binari BrainRust già verificati. Sono stati costruiti
   pipelinegen, admin e velox con il gate clean-tree attivo; i tre binari
   sono stati installati nei path locali previsti.
3. pipelinegen_deploy.sh --skip-build ha eseguito preflight, SHA e drain,
   poi pipelinegenctl ha rifiutato il restart perché risultava un job
   Garlasco RUNNING. Il servizio non è stato riavviato.

## Prove del build

- Commit PipelineGen del binario: 41769eb4596db2e2f3a9ca6793d15c5daa3e95c0
- pipelinegen SHA-256: d96c11994d276a82bbd28fa981b15ad9c5772c25b21ffa5b610347c10ae8951f
- admin SHA-256: 10d32aab56eec500d32bc4d99a2acae5b11aeda7be7f77786982d43ee51989a8
- velox SHA-256: f0cadbb024fa0c10263269110eba6540f8b2de0fc91a4be695801cdb7212058b
- BrainRust resta allineato a 3884343f8fdf506784536bdcc5230935f7cd75ee;
  make verify-rust-binary passa.

## Completamento

1. Lasciare terminare il job corrente; non usare pipelinegenctl restart
   --force, perché interromperebbe lavoro di produzione.
2. Verificare che /api/jobs?status=RUNNING&limit=10 riporti count=0.
3. Rieseguire scripts/deploy/pipelinegen_deploy.sh --skip-build. Il comando
   verifica salute /health, identità MainPID e uguaglianza SHA tra binario
   live e refactored/bin/pipelinegen.
4. Verificare che /health dichiari git_commit=41769eb45, git_dirty=false, che
   l'hash live sia quello sopra e che il manifest BrainRust resti fresco.
5. Aggiornare questo ticket e il piano con output grezzo del deploy; non
   dichiarare benchmark o risparmi live in base al solo deploy.

## Criteri di accettazione

- [x] Nessun bypass del gate clean-tree; il build proviene da un commit
  verificabile in checkout pulito.
- [x] I binari locali PipelineGen e BrainRust hanno SHA/commit registrati.
- [x] Il deploy rifiuta il restart con un job attivo e lascia il servizio in
  esecuzione.
- [ ] Restart dopo drain completo.
- [ ] /health e /proc/<MainPID>/exe provano commit e SHA attesi.
- [ ] Canary/preflight post-deploy, senza inviare un nuovo job di produzione.
