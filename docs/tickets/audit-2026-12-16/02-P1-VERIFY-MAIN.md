# Rendere verify-main fail-closed in clone pulito

Stato: OPEN — remediation non implementata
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
- [ ] Nessun falso PASS e parità CI/locale; tutti i test negativi falliscono come previsto.
- [ ] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
