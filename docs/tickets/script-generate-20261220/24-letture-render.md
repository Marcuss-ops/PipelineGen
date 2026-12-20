# P2 — Doppia lettura completa del file nel recupero verso Drive

**Aperto** · [Indice audit](AUDIT-DOPPI-PROCESSI.md)

Nel solo percorso checkpoint RENDERED su disco con pubblicazione Drive, [loadLocalizedRenderCheckpoint](../../../internal/capabilities/scripts/artifact_checkpoint_resume.go#L179-L185) calcola SHA256File alla riga 229, poi [UploadRendered](../../../internal/app/wiring/localizedrender/localized_render_recovery.go#L43-L53) calcola di nuovo il digest prima dell'upload. SkipDrivePublication e UPLOADED escono prima del secondo hash. Lo staged diretto può non aver ricevuto la prima verifica. Non eliminare globalmente una delle due protezioni.

## Correzione
1. Misurare byte letti e CPU separatamente su staged, checkpoint locale, uploaded e object store. Contare letture logiche e I/O fisico separatamente.
2. Riutilizzare una sola verifica completa esclusivamente su artefatto immutabile vincolato a digest e dimensione con accesso protetto dalle modifiche fino al consumo. In alternativa verificare durante upload in staging con promozione solo dopo checksum. Conservare la seconda verifica se il percorso può cambiare.
3. Testare file sostituito o mutato in-place tra verifica e invio, corruzione, upload interrotto e resume. Vietare pubblicazione di byte diversi da quelli certificati. Verificare una sola lettura di hash sul percorso immutabile, nessuna nuova sintesi o render e nessuna regressione nella modalità senza Drive.
