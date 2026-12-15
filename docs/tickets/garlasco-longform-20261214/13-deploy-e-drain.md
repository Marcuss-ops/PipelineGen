# Readiness, drift e riavvii che interrompono job

**Stato** — PARZIALE — binario aggiornato e readiness verde; smoke del payload bloccato da overlap editoriale
**Priorità** — P1

## Evidenza

Il runtime riportato esponeva `/health` 200 e `/ready` 503 con `dirty_build`. Pedali r12 risulta interrotto da shutdown. Altri job riportano `context canceled` senza prova della causa per ciascuno. Alcuni submit hanno saltato la guardia locale, lasciando obbligatorio il preflight HTTP.

## Correzione

1. Rilevare checkout, SHA effettivo, dirty bit, stato handoff e numero di job attivi tramite `scripts/deploy/pipelinegen_deploy.sh --status` e readiness. Seguire il [deploy con drain](../perf-waste-20261214/16-deploy-clean-build-e-drain.md). Preparare un worktree pulito della revisione approvata preservando il lavoro locale.
2. Drenare la lane e completare i job o registrare il checkpoint recuperabile prima del restart. Verificare la ripartenza dei job previsti e l’idempotenza del publish dopo riavvio. La scelta di rollback deve riportare alla precedente release pulita con readiness verde.
3. Dopo il cambio controllare SHA, `/ready` 200 e handoff cablato. Eseguire uno smoke preflight-only usando lo script canonico prima di riaprire le submission. Registrare il motivo effettivo per shutdown, annullamento manuale e tentativo rinviato per lane occupata.

## Prova di chiusura

Canarino dimostra il rifiuto del restart con un job attivo, consegna durante il drain e deploy verde a lane libera. Simulazione di shutdown non pianificato dimostra ripresa da checkpoint senza perdita o duplicazione di consegna. Collegamento [incident drift e disco](../incident-2026-12-09/08-release-tree-drift-ready-disco.md).

## Deploy verificato — 2026-12-14 19:08 UTC

- Build pulito dal commit `77f41c1277e69c00267df459fad05d44d487357b` in
  `/var/tmp/pipelinegen-clean-77f41c1`; binari Go `pipelinegen`, `admin` e
  `velox` installati nei path del checkout attivo. Il worktree temporaneo è
  stato rimosso dopo l'installazione.
- `scripts/deploy/pipelinegen_deploy.sh --skip-build`: PASS. Drain di 15 s;
  `pipelinegenctl` ha verificato zero job RUNNING prima del restart. MainPID
  `221353`; SHA-256 del binario su disco e di `/proc/221353/exe`:
  `faff1d8c4994cfcce3e6334c2daa5466accf9aa202be8ec35e14b8ca709b11ed`.
- `/health` HTTP 200, `git_dirty=false`; `/ready` HTTP 200. Checkout e runtime
  `77f41c127` MATCH; BrainRust HEAD e manifest `3884343f8fdf` MATCH.
- Il gate disco ha richiesto la pulizia prevista: `velox gc --older-than 24h
  --apply` ha rimosso solo scratch scaduto (429 frammenti final-job, un file
  final-audio e un file final temporaneo), senza includere `data/cas`.
- Preflight-only sul payload impronta-33 non ha inviato job, ma è stato
  respinto da `SCRIPT_DUPLICATE_OVERLAP` (95% con episodio 348); ha inoltre
  segnalato il riuso di una cartella Drive già associata a un job SUCCEEDED.
  Questo resta da correggere prima del canarino editoriale.

La prova dimostra il deploy pulito e la readiness verde. In seguito i canarini Impronta e Archiviazione clips v2 hanno completato la consegna Drive. Il controllo dimostra che il binario installato completa il final handoff, ma non prova il rifiuto del restart con job attivo né il resume dopo shutdown. Inoltre il cut Archiviazione consegnato è editorialmente fuori tema (vedi ticket 05). Il canarino di drain/ripresa e un cut editoriale corretto restano aperti.

## Deploy successivo — 2026-12-14 19:47 UTC

- Installato il commit pulito `c2a6551fe` (`worker-calendar-v1.1.0-968-gc2a6551fe`), binario SHA-256 `89bb57b2d19f8b346aca1e6461a0cc7e536f026fb575d1b96d515c0b9045ad15`, MainPID `324750`.
- `/health` e `/ready` HTTP 200, `git_dirty=false`, checkout/runtime `c2a6551fe` MATCH. Al controllo: zero job attivi.
- Il preflight-only sulla release installata ha eseguito i controlli locali e remoti senza inviare un job; ha rifiutato il payload Impronta storico per `SCRIPT_DUPLICATE_OVERLAP` (85,4%) e ha segnalato che il subfolder Drive era già associato a una consegna riuscita. Il rifiuto è corretto per questa ripetizione non autorizzata e dimostra che le guardie sono attive.
- Resta da provare il comportamento del deploy durante un job attivo e il resume idempotente dopo shutdown; perciò il ticket rimane PARZIALE.
