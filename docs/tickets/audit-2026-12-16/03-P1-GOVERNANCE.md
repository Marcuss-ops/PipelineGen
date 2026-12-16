# Cataloghi architetturali e report SHA-bound

Stato: CLOSED — verificato con evidenza
Priorità: P1
SHA auditato: `74f64b647d25e1fb83c37a51f393abb39f5bfacb`
Fonte: https://github.com/Marcuss-ops/PipelineGen/actions/runs/49782482161

## Evidenza e impatto
Governance precedente fallisce su rigenerazione dei cataloghi e upload report assente; esegue go run ./cmd/admin/regen-current-yaml e git diff --exit-code -- architecture/current.yaml architecture/issues.yaml.

## Procedura
1. Riprodurre il diff sullo SHA corrente, verificare ownership e issue esistenti, rigenerare con il generatore senza editing manuale di output.
2. Eseguire python3 scripts/regen_hotspots.py --check e rigenerare eventuali hotspot; go test ./pkg/architecturecatalog ./cmd/archcheck/policy ./cmd/archcheck; go run ./cmd/archcheck --strict.
3. Ristrutturare architecture.yml per generare report anche dopo fallimento di un gate precedente senza mascherarlo; distinguere report non generabile da report valido con violazioni e controllare git_commit_sha.
4. Testare drift intenzionale (rosso con diagnostica) e checkout corretto (diff vuoto).

## Definition of done
- [x] Cataloghi riproducibili, governance verde e report corrispondente al commit.
- [x] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Evidenza chiusura
- SHA codice: `ffc079f1d` (follow-up CI/workflow: `671b8b55c`).
- `architecture/current.yaml` rigenerato dal generatore e `architecture/package_hotspots.json` aggiornato; `go run ./cmd/admin/regen-current-yaml && git diff --exit-code` -> exit 0; `python3 scripts/regen_hotspots.py --check` -> `OK: hotspots fresh`.
- Drift intenzionale su `architecture/catalog.yaml`: regen + `git diff --exit-code` -> exit 1 con diff diagnostico; ripristino -> exit 0. Log: [PG-03-drift.diff](evidence/PG-03-drift.diff).
- `go test ./pkg/architecturecatalog ./cmd/archcheck/policy ./cmd/archcheck`: package verdi (inclusi in clone pulito: `cmd/archcheck` 96.5s, `pkg/architecturecatalog` 0.021s, `policy` 0.023s). Log: [PG-02-verify-main-clean.log](evidence/PG-02-verify-main-clean.log).
- `architecture.yml`: step report con `if: !cancelled()`, report compilato come binario per conservare exit code 2/1, validazione `git_commit_sha`, upload solo con report valido. Tre rami testati: rc=0 `report_status=clean`, rc=1 `report_status=violations`, rc=2 `report could not be generated`. Log: [PG-03-workflow-step-tests.txt](evidence/PG-03-workflow-step-tests.txt).
- `go run ./cmd/archcheck --strict` in clone pulito: exit 0, 0 violazioni bloccanti (12 advisory `max_lines_per_file_strict`), report SHA-bound `ffc079f1d`. Log: [PG-03-archcheck-strict-clean.json](evidence/PG-03-archcheck-strict-clean.json).

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
