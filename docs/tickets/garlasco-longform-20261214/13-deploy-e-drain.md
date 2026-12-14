# Readiness, drift e riavvii che interrompono job

**Stato** — APERTO — verifica operativa del deploy già tracciato  
**Priorità** — P1

## Evidenza

Il runtime riportato esponeva `/health` 200 e `/ready` 503 con `dirty_build`. Pedali r12 risulta interrotto da shutdown. Altri job riportano `context canceled` senza prova della causa per ciascuno. Alcuni submit hanno saltato la guardia locale, lasciando obbligatorio il preflight HTTP.

## Correzione

1. Rilevare checkout, SHA effettivo, dirty bit, stato handoff e numero di job attivi tramite `scripts/deploy/pipelinegen_deploy.sh --status` e readiness. Seguire il [deploy con drain](../perf-waste-20261214/16-deploy-clean-build-e-drain.md). Preparare un worktree pulito della revisione approvata preservando il lavoro locale.
2. Drenare la lane e completare i job o registrare il checkpoint recuperabile prima del restart. Verificare la ripartenza dei job previsti e l’idempotenza del publish dopo riavvio. La scelta di rollback deve riportare alla precedente release pulita con readiness verde.
3. Dopo il cambio controllare SHA, `/ready` 200 e handoff cablato. Eseguire uno smoke preflight-only usando lo script canonico prima di riaprire le submission. Registrare il motivo effettivo per shutdown, annullamento manuale e tentativo rinviato per lane occupata.

## Prova di chiusura

Canarino dimostra il rifiuto del restart con un job attivo, consegna durante il drain e deploy verde a lane libera. Simulazione di shutdown non pianificato dimostra ripresa da checkpoint senza perdita o duplicazione di consegna. Collegamento [incident drift e disco](../incident-2026-12-09/08-release-tree-drift-ready-disco.md).
