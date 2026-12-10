# 33 — Mainline `2919eb191` non compila: `FinalJobStockPoolFolder` non committata

**Data:** 2026-12-10
**Priorità:** P0 (blocca il prossimo deploy del Producer da `main`)
**Area:** `refactored/internal/capabilities/scripts` (alias) e
`finaljob/final_job_payload.go`
**Stato:** **CHIUSO** — fix `223e7f119`: un checkout pulito di `main` compila
e il test passa. Il live `d0db500d3` include `223e7f119` e i fix asset Codex.

## Sintomo

Da un checkout pulito di `main` (`2919eb191`):

```text
# github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts
internal/capabilities/scripts/public_aliases.go:425:45:
    undefined: finaljob.FinalJobStockPoolFolder
```

Comando che lo riproduce:

```bash
git -C refactored worktree add /tmp/pg-clean main
cd /tmp/pg-clean
go build ./...
```

## Causa

Il commit `e3eed6f3c` («rendere deterministici scena e identità Drive») ha
aggiunto:

- l'alias `FinalJobStockPoolFolder = finaljob.FinalJobStockPoolFolder` in
  `public_aliases.go`;
- il test `final_job_stock_pool_folder_test.go`;
- il chiamante `remote_final_job_prewarm.go` (oggi **untracked**).

La funzione `FinalJobStockPoolFolder` però esiste solo nella modifica
**non committata** di
`internal/capabilities/scripts/finaljob/final_job_payload.go:205`. Lo stesso
vale per il file untracked `remote_final_job_prewarm.go` che la usa. Quindi
`HEAD` compila solo dal working tree sporco, non da un checkout pulito.

Questo è lo stesso schema del ticket [32](32-brainrust-head-non-compila.md):
un commit referenzia simboli che vivono ancora nel working tree di un'altra
sessione.

## Impatto

- Il live `f7cdd82ac` (build 19:36Z, `/ready` ok) è precedente a
  `e3eed6f3c` e **non** è affetto: resta installato e funzionante.
- Il primo merge `integration/20261210b` **non** era deployabile: il build
  falliva e non produceva `bin/pipelinegen`; è stato rimosso.
- Dopo il fix `223e7f119`, il merge `d0db500d3` (main + fix asset Codex)
  compila ed è il live dal 19:48Z.
- Il prossimo `make build-server` da `main` fallisce il gate `clean-tree` o
  la compilazione, a seconda che il working tree contenga o meno la funzione.

## Fix richiesto

Scegliere **una** delle due strade, non entrambe:

### A. Committare la funzione mancante (preferita se il prewarm va tenuto)

1. Estrarre da `final_job_payload.go` solo il blocco
   `FinalJobStockPoolFolder` (commento + funzione) e il test
   `final_job_stock_pool_folder_test.go`.
2. Verificare che non dipenda da altri simboli non committati.
3. Commit `fix(finaljob): committare FinalJobStockPoolFolder usata dall'alias`.
4. Verifica da checkout pulito:

```bash
git worktree add /tmp/pg-clean main
cd /tmp/pg-clean
go build ./...
go test ./internal/capabilities/scripts/finaljob/ -run TestFinalJobStockPoolFolder -count=1
```

### B. Rimuovere l'alias e il test da `HEAD`

Se il prewarm non è pronto, togliere da `public_aliases.go` la riga
`FinalJobStockPoolFolder` e archiviare il test finché il file prewarm non
viene committato. In questo caso `remote_final_job_prewarm.go` resta
untracked e non entra nel build.

## Verifica di chiusura

- [ ] Un checkout pulito di `main` esegue `go build ./...` senza errori.
- [ ] `go test ./internal/capabilities/scripts/finaljob/ -run TestFinalJobStockPoolFolder`
      passa (se si sceglie A).
- [ ] `make build-server` produce `bin/pipelinegen` da un albero pulito.
- [ ] Il nuovo binario viene deployato solo dopo il merge con i fix asset
      Codex (`f7cdd82ac`) e la verifica `/ready`.

## Riferimenti

- Commit che introduce il riferimento: `e3eed6f3c`.
- Funzione non committata: `finaljob/final_job_payload.go:205`.
- Alias: `internal/capabilities/scripts/public_aliases.go:425`.
- Ticket gemello lato Rust: [32](32-brainrust-head-non-compila.md).
