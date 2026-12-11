# [P1] Un file Go non tracciato in `ops/` rende `go build ./...` non eseguibile nel worktree e disattiva la guardia dead-code

**Priorità:** P1 (sarebbe P0 se il file fosse committato: in quel caso la CI sarebbe rotta allo stesso modo)
**Stato:** CLOSED (2026-12-05)
**Area:** 1 — codice morto e disallineato / 6 — governance
**Owner suggerito:** ops tooling + architecture-governance
**Rischio regressione:** Basso (rimozione/spostamento), Medio se il programma serve ancora a un operatore

## Evidenze

```text
$ go build ./...
package github.com/Marcuss-ops/PipelineGen/ops/jobs/mike_tyson_ai_images_20261202
    ops/jobs/mike_tyson_ai_images_20261202/canonical-index-patch.go:11:2:
    use of internal package github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli not allowed
build_exit=1

$ go vet ./...
(same error)  vet_exit=1

$ bash scripts/ci/check-deadcode-baseline.sh
dead-code guard: no production packages resolved
```

- `ops/jobs/mike_tyson_ai_images_20261202/canonical-index-patch.go:1` — `package main` collocato dentro l'albero del modulo. La directory è **non tracciata**: `git status --porcelain` la elenca come `?? ops/jobs/mike_tyson_ai_images_20261202/`. Un checkout fresco non la contiene, quindi la CI non è necessariamente rotta; ogni verifica eseguita in questo worktree però lo è.
- `ops/jobs/mike_tyson_ai_images_20261202/canonical-index-patch.go:11` — importa `cmd/admin/internal/cli`, che la regola `internal` di Go consente solo ai package sotto `cmd/admin/`.
- `scripts/ci/check-deadcode-baseline.sh:42` (`go list ./...`) — se `go list` fallisce, `PACKAGES` è vuoto e lo script esce con `no production packages resolved`, **senza** misurare nulla.

## Perché è un problema architetturale

Un singolo file-utility lasciato in un albero di artefatti rende l'intero modulo non compilabile **nel worktree in cui viene eseguita la verifica**. Il danno non è il file: è che **ogni gate che itera `./...` non può più misurare**. La guardia dead-code (ratchet `MAX=214`) non distingue "0 regressioni" da "non ho potuto contare" e termina con un messaggio che sembra un problema di ambiente. Nella stessa sessione la misura diretta su `./internal/... ./cmd/...` dà **230** funzioni irraggiungibili (ticket 03): la regressione reale esiste, e chi esegue i gate qui non può vederla.

Il rischio operativo è quindi di processo, non di produzione: un audit o un agente che lavora su questo worktree riceve un `go build ./...` rosso e può concludere che il repository sia rotto, oppure può ignorare l'errore come "preesistente e non correlato" (è già successo: vedi `docs/tickets/perf_recent_jobs_20261205/00-INDEX.md`, sezione Verifica).

Questo è il classico caso di "falso senso di sicurezza" della governance: il gate è formalmente presente, ma la sua sorgente di verità (l'insieme dei package) non è calcolabile.

## Fatto duplicato / owner

- Il programma una-tantum vive in `ops/jobs/...`, che è una directory di **artefatti** (`indexed-image:*.json`, dump, manifest), non di codice compilato.
- La logica che gli serve (`internal/...`) è già raggiungibile dagli strumenti ufficiali del repo (`cmd/admin`, `cmd/archcheck`).
- Owner attuale: nessuno (file orfano dentro un output directory).

**Owner canonico raccomandato:** nessuno — il codice operativo vive sotto `cmd/`, gli artefatti sotto `ops/`.

## Intervento consigliato

1. Spostare `canonical-index-patch.go` fuori dal percorso di build (`ops/jobs/.../` con nome non `.go`, oppure `tools/` esterno al modulo) **oppure** aggiungerlo a un package `cmd/` dedicato se serve ancora. Poiché è untracked, la decisione va presa prima di un eventuale `git add -A` che lo committerebbe.
2. Aggiungere un check fail-closed che verifichi `go list ./...` sull'intero modulo: oggi nessun gate se ne accorge.
3. Ripristinare `bash scripts/ci/check-deadcode-baseline.sh` come misurabile e allineare `MAX` al numero reale (ticket 03).

## Cosa eliminare dopo la migrazione

- Il file `.go` in `ops/jobs/` (o il suo import `cmd/admin/internal/cli` se il programma resta).
- Qualunque futura tolleranza "ops/ è escluso dal build": l'esclusione deve essere esplicita (build tag), non un errore di risoluzione.

## Verifica

```text
go build ./...                     → atteso exit 0
go vet ./...                       → atteso exit 0
bash scripts/ci/check-deadcode-baseline.sh → deve stampare un conteggio, non "no production packages resolved"
go list ./... | wc -l              → deve elencare tutti i package del modulo senza errori
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** Gli artefatti `.go` non-Go sotto `ops/` sono tornati a essere artefatti: `ops/jobs/mike_tyson_ai_images_20261202/canonical-index-patch.go` → `.go.txt`, e — emerso durante `make verify-agent` — `ops/jobs/inheritance_claims_20261202/canonical-index-patch.go` → `.go.txt`. Nessuno dei due è referenziato dal modulo Go.

**Verifica eseguita.**

```text
go build ./...                                  → exit 0
go vet ./...                                    → exit 0
bash scripts/ci/check-deadcode-baseline.sh      → 211 unreachable (max 211), ✅ passed
```
