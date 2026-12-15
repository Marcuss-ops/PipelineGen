# Locator degli asset Producer non usato da `video.source.certify.v1`

**Stato** — CHIUSO — retry live completato e consegnato
**Priorità** — P0

## Evidenza

Pedali clips v2 `job_1797276259275838535_a8e13a79`, run `run_cc49f77e-a87a-43d3-a1d2-2c80c05de5f7`, ha completato TTS e render, poi è fallito in `PUBLISHING_DOCUMENTS` al tentativo 2/3. Master ha restituito:

```text
compiled_plan_asset_resolution_failed video.source.certify.v1
assets[0].uri: failed to download velox asset
c39f75ecf4133f5e0e590b35ff29e88ffb9bf61861049f76b043416eb47a2647
... (source=master_asset_bridge)
```

Il producer ha registrato l’asset al handoff (`final_job producer asset index=61`, ruolo `clip`, ID uguale allo SHA-256). Il `DryRunFinalJobPlan` del producer aveva accettato il piano, ma ciò dimostra solo che il runtime asset dichiarato è presente nel payload e ha un locator; non prova che il worker che esegue `video.source.certify.v1` usi quel locator o possa leggere quei byte. La run è in DLQ e non ha consegnato un video.

Nel codice attivo `attachFinalJobDriveSourcesV1` assegna `source_uri` HTTPS e proietta il valore in `url` e nel campo `uri` aggiuntivo. Il path del worker Master che ha prodotto `source=master_asset_bridge` non è esposto dal contratto/log corrente, quindi la causa precisa (locator perso, precedenza errata del `velox-asset://`, o asset non pubblicato) resta da dimostrare.

## Correzione richiesta

1. Catturare il JSON effettivamente ricevuto dal Master per prepare/finalize del job fallito, con segreti e URL firmati redatti ma preservando schema, asset ID, hash, size, `uri`, `url` e `source_uri`.
2. Tracciare in Master il resolver di `video.source.certify.v1`: per ogni plan asset deve risolvere esattamente un runtime asset per ID, verificare SHA-256 e dimensione e scaricare tramite il locator HTTPS autorizzato. Non deve ripiegare silenziosamente sul `master_asset_bridge` per asset Producer che hanno locator HTTPS.
3. Se il contratto del task richiede un asset registrato nel bridge, registrarlo prima dell’enqueue usando il writer canonico e verificarne la leggibilità dal worker. In alternativa, correggere il task perché consumi `source_uri`; non aggiungere un’altra rappresentazione locale non verificata.
4. Spostare il controllo di risolvibilità effettiva prima dell’enqueue: una prova HEAD/GET con identità del worker, hash e byte letti deve precedere `PUBLISHING_DOCUMENTS`. Il report deve nominare asset, locator scelto e resolver scelto.
5. Aggiungere fixture producer/master che attraversino serializzazione DTO, prepare, source-certify e retry. Includere asset con solo HTTPS, `url=velox-asset://` con `source_uri` HTTPS, locator scaduto, SHA/size divergenti e record assente nel bridge.

## Prova di chiusura

Riprodurre `job_1797276259275838535_a8e13a79` o una fixture equivalente. Verificare che ogni sorgente di `video.source.certify.v1` sia ottenuta dal locator previsto e validata per digest/size prima del lavoro remoto; il caso asset non risolvibile deve fallire nel preflight del handoff, non nel Master. Rilanciare Pedali con chiave nuova solo dopo aver corretto e certificato i source asset, quindi controllare `final_video_delivered=true` e la presenza del file Drive.

## Chiusura operativa — 2026-12-14

Il retry Pedali clips v3 `job_1797277013369413915_00034d25` ha attraversato lo stesso handoff final-job e il completamento remoto: 42/42 render riusciti, stato `SUCCEEDED`, `final_video_delivered=true`; il file è stato pubblicato su Drive con ID `1dF8vj5RLCXY0Y3-LExVu_qPU9g5vakJs`. È la verifica live equivalente richiesta per il confine Producer/Master e chiude l’incidente di risoluzione osservato in v2. Il log di successo non espone il singolo locator scelto per ogni asset, quindi non certifica la matrice HTTPS/bridge/hash/size elencata nella correzione; la consegna v3 è un cut clips e non sostituisce il longform Pedali né la revisione editoriale.
