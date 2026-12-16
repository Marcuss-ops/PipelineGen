# Cataloghi architetturali e report SHA-bound

Stato: OPEN — remediation non implementata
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
- [ ] Cataloghi riproducibili, governance verde e report corrispondente al commit.
- [ ] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
