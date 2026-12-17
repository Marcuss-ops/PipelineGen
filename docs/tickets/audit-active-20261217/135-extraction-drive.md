# [P2] Estrazione e materialize: dedup per finestra e Drive fuori dal critical path

**Baseline:** c7c399c2d. **Stato:** aperto; verifica runtime necessaria.
**Issue:** [#135](https://github.com/Marcuss-ops/PipelineGen/issues/135)

## Evidenza
Risoluzione 12 al commit c7c399c2d: 777 cut x 25 s, 772 finestre uniche (quindi non attribuire il costo a duplicati); 3.079 upload Drive sincroni riportati; 183 materialize x35 s, max 542 s. `YouTubeClipExistencePort.FindExistingClipID` segnalato come URL-only. Questo ticket riguarda residui del 16/12 non coperti dal #125 (completezza tracce).
## Soluzione
1. Profilo per operazione e source revision su lotto fisso: cut/encode, stage, upload, ASR/fetch, DB. Confermare i call site nel codice corrente e la policy effettiva di Drive prima di modificare.
2. Lookup canonico `(video_id, source_revision, start/end normalizzati, extraction_profile)` e unicità transazionale; singleflight per finestra, retry idempotente, compatibilità per asset storici; mai riusare una finestra diversa solo perché stesso URL. Asset non certificato non entra in assembly-ready.
3. Per intermedio overlay valutare cut-copy/NVENC su fixture, ma conservare source window esatta e certificare output; per delivery mantenere profilo canonico. Nessun fallback automatico CPU o degrado qualità per inseguire numeri.
4. Spostare solo upload intermedi non necessari alla consegna sulla outbox esistente se policy lo consente; CAS verificato, intent durable, retry/backpressure e drain; non perdere metadata né dichiarare pubblicato prima di Drive ID verificato.
5. Materialize: distinguere fetch per video/lingua/versione da binding per asset/placement; batch o singleflight solo se identità identica. Profilare prima l'outlier da 542s.
## Test/DoD
go test sui pacchetti youtube/mediaexec/asset realmente modificati; concorrenza 10 caller, stesso URL finestre diverse, crash prima/dopo upload, Drive indisponibile, track stale, canary ≥20 asset. Misurare p95 e upload sincroni before/after; target indicativi 5s/cut e p95 materialize 10s solo se verificati. Collegare docs/tickets/risoluzione-20261216/12-P2-estrazione-drive-materialize.md.
