# Rendere verify-main fail-closed in clone pulito

Stato: CLOSED — verificato con evidenza
Priorità: P1
SHA auditato: `74f64b647d25e1fb83c37a51f393abb39f5bfacb`
Fonte: https://github.com/Marcuss-ops/PipelineGen/actions/runs/49782481598

## Evidenza e impatto
scripts/ci/check_clip_render_cutover.sh: righe 40/56/77/106/127 rg mancante, falsi PASS e FAIL shared RenderingGen clip runtime is missing; make/verify.mk:247 fallisce.

## Procedura
1. Inserire preflight command -v rg e ogni tool; distinguere exit 1 (nessun match) da exit >1 (errore), senza falsi PASS.
2. Installare ripgrep nel job verify-main in ci.yml. Checkout attuale usa submodules:false; leggere il contratto di cutover e rendere disponibile RenderingGen a SHA immutabile dichiarato, oppure verificare il contratto pubblicato e checksum senza saltare la regola.
3. Testare guard con tool mancante, path mancante, pattern proibito presente e fixture valida: primi tre devono fallire.
4. Eseguire make verify-main e go run ./cmd/archcheck --strict in clone pulito; verificare build supplementare non skipped.

## Definition of done
- [x] Nessun falso PASS e parità CI/locale; tutti i test negativi falliscono come previsto.
- [x] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Evidenza chiusura
- SHA codice: `ffc079f1d` (follow-up CI/workflow: `671b8b55c`).
- `scripts/ci/check_clip_render_cutover.sh` reso fail-closed: preflight `command -v rg`, distinzione exit 1 vs exit >1, nessun falso PASS.
- `bash scripts/ci/test-check-clip-render-cutover.sh`: exit 0, 5 test PASS / 0 failure (fixture valida, simbolo proibito, path produzione mancante, runtime RenderingGen mancante, rg mancante). Log: [PG-02-cutover-selftest.log](evidence/PG-02-cutover-selftest.log).
- `ci.yml`: step verify-main installa ripgrep; selftest wired in `make verify-architecture` e `make/verify.mk`.
- Clone pulito `ffc079f1d`: `make verify-main` exit 0 (`verify-foundation`, `verify-static`, `verify-unit-fast`, `verify-architecture`, `verify-clean-build`, `verify-deliverables` verdi; selftest 0 failure). Log: [PG-02-verify-main-clean.log](evidence/PG-02-verify-main-clean.log).
- `go run ./cmd/archcheck --strict`: exit 0, report SHA-bound al commit, 0 violazioni bloccanti. Log: [PG-03-archcheck-strict-clean.json](evidence/PG-03-archcheck-strict-clean.json).

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
