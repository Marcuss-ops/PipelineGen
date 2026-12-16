# Recupero degli asset mancanti sul bridge remoto

**Stato** — APERTO — il fail-closed funziona, ma il recupero non è automatico e i tentativi hanno sostituito clip
**Priorità** — P0
**Collegati** — [15 · Locator Master per `video.source.certify.v1`](../garlasco-longform-20261214/15-master-source-certify-locator.md)

## Sintomo

- Episodio RIS e Pedali: asset `c39f75ec…` mancante.
- Episodio 03 della serie: `final-fragment-fa373376ac731c4141ae890eefbef324` non trovato.
- In entrambi i casi l'agente ha fatto nuovi tentativi cambiando contenuto/clip, invece di recuperare l'artifact mancante.

## Cosa è già nel codice

- `internal/capabilities/scripts/finaljob/final_job_objectstore.go`:
  - `ensureCertifiedFinalJobObjectStored` fa HEAD su `/objects/<sha>` prima di firmare un riferimento; fallisce con messaggio che nomina l'oggetto e rimedio ("re-render the artifact or restore the object"), citando l'incidente del 2026-12-09 (overlay riciclato → `asset not found (source=master_asset_bridge)`).
  - `publishFinalJobLocalObject` verifica prima con HEAD; se manca, ri-hasha il file locale, controlla SHA e size, e fa PUT (`publishFinalJobVerifiedObjectAfterMiss`).
  - `publishFinalJobVerifiedObject` pubblica byte appena prodotti senza ri-hash.
  - l'identità canonical dell'oggetto è lo **SHA-256**, non l'asset ID "amichevole": `asset_id = sha` nelle firme.
- `internal/capabilities/scripts/finaljob/final_job_plan_dry_run.go:38`: `DryRunCodeAssetMissing = "MASTER_ASSET_NOT_FOUND"`.
- `VerifyFinalJobRuntimeAssetAvailability` in `final_job_objectstore.go:394` controlla la disponibilità degli asset runtime prima della consegna.
- Test esistenti: `final_job_objectstore_test.go` (`TestFinalJobRenderArtifactRefRefusesAReclaimedObject`).

## Principio da rispettare

Un `asset not found` da solo non dice quale dei quattro componenti è responsabile: receipt del Producer, asset registry del Master, object storage, worker. Il recupero non deve mai sostituire il contenuto editoriale. Va recuperato lo stesso artifact (stessi byte, stesso SHA) e poi ripreso lo stesso job.

## Correzione completa

1. **Fermare la sostituzione delle clip.** Nel flusso operativo e nei retry, un errore `MASTER_ASSET_NOT_FOUND` / `asset not found (source=master_asset_bridge)` non deve cambiare clip, timeline o testo. Il job va messo in stato recuperabile con l'identità originale (job, piano, SHA).
2. **Strumento di correlazione dei quattro stati.** Aggiungere un comando/diagnostica che, dato `job_id` e `asset_id` (o SHA), stampi:
   - receipt del Producer (finalize: `RuntimeAssets`, `asset_id`, `sha256`, `size_bytes`, `storage_key`/`url`);
   - presence nel registry Master (per asset ID e per SHA);
   - HEAD dello storage `/objects/<sha>` con status e size;
   - log del worker (richiesta di download, URL o chiave usata, errore).
   L'output deve concludere con il componente responsabile (es. "receipt presente, registry assente", "registry presente, objectstore 404", "URL firmato scaduto", "sha diverso dal receipt"). Se esiste già un equivalente, aggiungerlo a questo ticket con riferimento.
3. **Albero di recupero.**
   - **Byte locali disponibili** (file con SHA uguale al receipt): ripubblicare lo stesso artifact con `publishFinalJobLocalObject` (verifica SHA e size, PUT su `/objects/<sha>`), poi riprendere il final job con lo stesso piano. Non rigenerare nulla.
   - **Byte locali assenti, ma artifact su Drive/catalogo**: scaricare, verificare SHA-256 e size, ripubblicare con lo stesso SHA, riprendere.
   - **Byte non disponibili da nessuna parte**: rigenerare **solo il frammento/artifact mancante** (es. l'overlay o il render localizzato specifico) riusando tutti gli input certificati; se i byte rigenerati hanno lo stesso SHA, nulla cambia; se sono diversi, aggiornare l'identità nel piano e nella cache (ticket 08) e riprendere il final job. Non rigenerare l'intero video.
4. **Rendere il recupero automatico quando sicuro.** Nel final job, quando un asset manca ma il file locale certificato esiste (path in `LocalizedRenderResult.LocalPath` o `FinalJobRuntimeAssetV1`), tentare il republish automatico prima di fallire. Aggiungere il test: oggetto rimosso dall'objectstore, file locale presente → il job lo ripubblica e prosegue; file locale assente → errore tipizzato con rimedio.
5. **Prevenire la causa (retention).** Gli artifact referenziati da un job attivo non devono essere reclamati dallo sweeper dell'objectstore. Aggiungere/verificare un lease o una retention legata all'asset registry per tutta la durata del job (e del resume). Se lo sweeper esiste già, includere qui la prova che non rimuove oggetti con referenza attiva; in caso contrario, estendere il controllo di disponibilità già presente prima dell'handoff e al resume (`VerifyFinalJobRuntimeAssetAvailability`).
6. **URL e chiavi.** Verificare che gli URL firmati (`signStoredFinalJobObject`) siano generati al momento dell'handoff con TTL sufficiente e che il loro path usi lo SHA; un URL scaduto non è un asset mancante.
7. **Test.**
   - `TestFinalJobRenderArtifactRefRefusesAReclaimedObject` esistente resta verde;
   - nuovo test: reclaim + byte locali → republish + resume riuscito;
   - nuovo test: reclaim + byte assenti → errore che nomina asset, SHA, componente e rimedio, senza modificare il piano;
   - test dry-run che restituisce `MASTER_ASSET_NOT_FOUND` con il dettaglio dei quattro stati.
8. **Ripresa con identità stabile.** Il retry dopo il recupero deve appartenere allo stesso episodio e allo stesso testo approvato (vedi ticket 07).

## Prova di chiusura

Per ciascun caso reale (RIS/Pedali `c39f75ec…` ed episodio 03 `final-fragment-fa37…`) la diagnostica indica il componente e il recupero ripubblica o rigenera solo l'artifact mancante. Il final job riprende e consegna lo stesso contenuto editoriale, con manifest che mostra lo stesso SHA recuperato. Nessuna clip sostituita.

## Esito implementazione (15 dicembre 2026)

- `ensureCertifiedFinalJobObjectStored` accetta ora il percorso locale certificato: se l'oggetto manca e i byte locali corrispondono a SHA/size, li ripubblica con lo stesso SHA e prosegue; se assenti restituisce errore con SHA, componente `objectstore` e rimedio.
- `contract.RenderArtifact` non porta più `LocalPath` (rimosso in memoria il 2026-12-16, ticket postmortem-sessione-20261215/07 Fase B.2): `finalJobRenderArtifactRef` verifica solo l'identità/StorageKey. Il recupero automatico dei byte locali resta sul confine che possiede il file: `LocalizedRenderResult.LocalPath` → `RenderedClipAssetRef` → `PublishFinalJobLocalObjectVerified`, e `publishFinalJobLocalObject` per i file locali verificati.
- Test: `finaljob/final_job_objectstore_recovery_test.go` (republish da byte locali verificati; assenza byte → errore tipizzato con rimedio) e test esistente reclaimed verde.
- Aggiunta la correlazione a quattro stati in `finaljob/final_job_asset_diagnose.go` (`DiagnoseFinalJobAsset`): receipt Producer, registry, object store, worker con verdetto e componente responsabile; `DryRunReport.AssetDetails` espone lo stato per asset.
- Aggiunto il comando `velox diagnose-asset <evidence.json|->` (`cmd/velox/diagnose_asset.go`) ed esempi/test in `finaljob/final_job_asset_diagnose_test.go` e `final_job_plan_dry_run_test.go` (verdi).
- Residuo operativo: raccolta dell'evidence JSON dal job reale e riconciliazione manuale dell'asset mancante (canary ticket 09).
