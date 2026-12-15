# Retry dello stesso episodio bloccato dallo script del tentativo fallito

**Stato** — PARZIALE — i nuovi record hanno lineage e il retry dello stesso progetto è escluso; le righe legacy restano conservative
**Priorità** — P1

## Evidenza

Dopo il fallimento dell’intro, il preflight della stessa Impronta segnala il 96% di overlap con script 347 e mostra `legacy_rows: 10`. Anche con `force_refresh: true` il blocco resta. In seguito la riscrittura ha ridotto l’overlap ma ha accorciato l’epilogo. Il legame script 347 ↔ tentativo va verificato nel database delle run prima di escludere righe.

## Correzione

1. Tracciare il percorso dal writer dello script a `RecentNarratives` chiamato dal [controllo overlap](../../../internal/capabilities/script/preflight_script_overlap.go). Accertare se un testo persistito prima della consegna viene presentato come episodio consegnato. Registrare identità stabile dell’episodio, run, stato consegna e lingua.
2. Per un retry, escludere solo la versione dello stesso episodio dimostrata dalla relazione persistita. Conservare l’antiduplicazione fra episodi differenti. Per righe legacy senza provenienza certa, mantenere la visibilità nel report e impedire esclusioni automatiche basate sul solo titolo.
3. Se l’operatore deve recuperare un remake identico già identificato, il contratto esistente offre `allow_script_overlap` a livello envelope con warning `ALLOWED`. Limitare l’uso a una ripresa motivata con i riferimenti di job e script. Tenere distinti overlap, bypass di cache e chiave di idempotenza.

## Prova di chiusura

Test con retry di failed, retry di consegnato autorizzato, due episodi distinti al 96%, righe legacy senza lineage e progetti/lingue diversi. Riprendere Impronta mantenendo il testo approvato. Verificare coerenza tra preflight e decoder del worker.

## Correzione e verifica — 2026-12-14

`RecentNarratives` filtrava le righe di altri progetti e lasciava nel confronto il progetto corrente: esattamente il comportamento opposto a quello necessario per distinguere un retry dello stesso episodio dai duplicati fra episodi diversi. Ora esclude solo le righe con lo stesso `project`, confronta gli altri progetti della stessa lingua e conserva le righe legacy senza progetto.

Il writer canonico registra in `metadata_json` `project`, `generation_item_id`, `language` e `idempotency_key`, anche per la riga sorgente quando c'è una traduzione. Le prove coprono esclusione dello stesso progetto, inclusione di un progetto distinto, mantenimento delle righe legacy, rifiuto di un testo copiato fra episodi e persistenza dei campi di lineage. Verifica: `go test ./internal/platform/sqlite/scripts/... ./internal/capabilities/script/... ./internal/capabilities/scripts/adapters/processor/... -count=1` → PASS.

Il caso segnalato con script legacy 347/348 non ha metadata affidabili che consentano di attribuirlo a un episodio senza ambiguità; rimane quindi confrontato e non viene bypassato automaticamente. Il gate legge ancora il ledger degli script persistiti, non una vista autorevole dei soli job consegnati. Per chiudere il ticket servono migrazione/reconciliation delle righe storiche e lineage verificabile fra script, run e stato di consegna.

## Verifica dopo il deploy — 2026-12-14

Sul binario installato `c2a6551fe`, il preflight-only del payload Pedali clips v3 non ha inviato un job e ha segnalato overlap 82,5% con una riga storica (`script_id=353`, `legacy_rows=10`). Il payload Impronta clips v2 è stato analogamente bloccato all'85,4%. Il comportamento è conservativo e coerente con la regola di non escludere righe legacy prive di provenienza certa; non è ancora possibile riprovare un remake identico senza identificare prima quei record o usare un'autorizzazione esplicita con riferimenti al job già consegnato.
