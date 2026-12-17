# [P0] Impedire contaminazione dello stock tra progetti e template clonati

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#126](https://github.com/Marcuss-ops/PipelineGen/issues/126)

## Evidenza
Una serie ha riutilizzato lo stock dell'epilogo di un progetto precedente; il preflight non ha rilevato l'errore editoriale. Il rimedio è stato re-onboard della cartella corretta e rigenerazione dei payload. La validità tecnica dello stock non dimostra l'appartenenza al progetto.
## Soluzione
1. Separare template di struttura/stile dal binding media; nessun folder ID ereditato da un payload storico senza esplicita sostituzione. Builder con project scope, stock scope e delivery scope tipizzati e obbligatori.
2. Risolvere stock_folder_id/link in un solo ID canonico; se entrambi presenti devono concordare. Controllare binding a livello item, segmento e pool, incluso fallback. Consentire stock condiviso solo con policy esplicita; non confondere input con folder di pubblicazione.
3. Verificare che ogni asset stock espanso sia membro dell'inventario autorizzato, con certificazione tecnica e diritti. In caso di carenza, errore actionable, niente fallback globale. Conservare manifest e fingerprint scope nel render plan.
4. Aggiungere dry-run diff tra nuovo payload e template: mostrare folder per segmento e reject `STOCK_SCOPE_MISMATCH`. UI/CLI riportano risoluzione e provenienza.
## Test e DoD
Template A clonato per B, stock valido ma A, ID/link discordanti, override di segmento, fallback, stock condiviso autorizzato, cartella vuota. Nessuna scena finale fuori scope; canarino con epilogo lungo, manifest per scena e campionamento MP4. Non chiudere solo dopo onboard-folder.
