# Retry dello stesso episodio bloccato dallo script del tentativo fallito

**Stato** — APERTO — il caso legacy richiede tracciamento  
**Priorità** — P1

## Evidenza

Dopo il fallimento dell’intro, il preflight della stessa Impronta segnala il 96% di overlap con script 347 e mostra `legacy_rows: 10`. Anche con `force_refresh: true` il blocco resta. In seguito la riscrittura ha ridotto l’overlap ma ha accorciato l’epilogo. Il legame script 347 ↔ tentativo va verificato nel database delle run prima di escludere righe.

## Correzione

1. Tracciare il percorso dal writer dello script a `RecentNarratives` chiamato dal [controllo overlap](../../../internal/capabilities/script/preflight_script_overlap.go). Accertare se un testo persistito prima della consegna viene presentato come episodio consegnato. Registrare identità stabile dell’episodio, run, stato consegna e lingua.
2. Per un retry, escludere solo la versione dello stesso episodio dimostrata dalla relazione persistita. Conservare l’antiduplicazione fra episodi differenti. Per righe legacy senza provenienza certa, mantenere la visibilità nel report e impedire esclusioni automatiche basate sul solo titolo.
3. Se l’operatore deve recuperare un remake identico già identificato, il contratto esistente offre `allow_script_overlap` a livello envelope con warning `ALLOWED`. Limitare l’uso a una ripresa motivata con i riferimenti di job e script. Tenere distinti overlap, bypass di cache e chiave di idempotenza.

## Prova di chiusura

Test con retry di failed, retry di consegnato autorizzato, due episodi distinti al 96%, righe legacy senza lineage e progetti/lingue diversi. Riprendere Impronta mantenendo il testo approvato. Verificare coerenza tra preflight e decoder del worker.
