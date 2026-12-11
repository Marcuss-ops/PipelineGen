# Audit ecosistema Velox — 10 dicembre 2026 (sera)

**Perimetro:** audit esterno di 2.982 righe confrontato con i quattro repository
attivi del workspace (`refactored`, `VeloxEditiingg`, `RenderingGen`,
`BrainRust`) e con i ticket già esistenti. Questo indice distingue tre stati che
non vanno confusi:

| Stato | Significato |
| --- | --- |
| **codice** | il fix è nel repository, con test eseguibile |
| **live** | il fix è distribuito e verificato sul servizio |
| **bloccato** | richiede un host, una credenziale o una sessione concorrente |

Nessuna riga di questo audit è stata marcata `live` senza una prova: dove la
prova manca, il ticket dice esattamente quale comando la produce.

## Cosa è stato chiuso in questa sessione

| Area | Ticket | Prova |
| --- | --- | --- |
| Ordinal deterministico delle scene in streaming | [02](02-streaming-scene-ordinal.md) | `go test ./internal/capabilities/scripts/workunits/`, `go test ./internal/capabilities/scripts/ -run TestSceneTextStreaming` |
| Rifiuto delle identità Drive ambigue nel consumer | [01](01-drive-identity.md) | `go test ./internal/app/modules/script/ -run TestSelectDriveAssetIdentity` |
| Scelta per Drive id indipendente dall'ordine SQL nel preflight stock | [01](01-drive-identity.md) | `go test ./internal/app/wiring/scriptpreflight/` |
| Audit read-only delle identità Drive | [01](01-drive-identity.md) | 94 locator ambigui, 89 con canonica, 5 senza |
| Commit del prewarm Producer | [04](04-prewarm-delivery.md) | `6738fb956`: client, proiezione, batcher, overlay publisher e hook |
| Deploy Producer con entrambe le linee | [08](08-live-execution-20261210.md) | `/ready` `1d0a19ff9`, dirty false, health ok |
| Manifest BrainRust completo | [08](08-live-execution-20261210.md) | `make verify-rust-binary` PASS |
| Test runner-level out-of-order | [02](02-streaming-scene-ordinal.md) | `TestSceneTextStreaming_OutOfOrderScenesKeepTheirStockBindings` |
| Build delle code di codice | — | `go build ./cmd/... ./internal/... ./pkg/...` |

`go build ./...` non è utilizzabile in questa checkout: `data/finalize-staging`
è una directory runtime di proprietà `root` con mode `700`, quindi il pattern
`./...` si ferma con `permission denied` prima di compilare. Non è un errore di
codice; la build delle tre code di codice è verde.

## Registro delle 24 attività dell'audit

Le attività sono quelle del piano consolidato dell'audit. `codice` significa
che il comportamento è implementato e testato nel checkout; `live` richiede il
deploy descritto in [04](04-prewarm-delivery.md) e [07](07-release-acceptance.md).

### P0 — Integrità e affidabilità

| # | Attività | Stato | Dove |
| --- | --- | --- | --- |
| 1 | Riconciliare Drive ID, SHA e record PostgreSQL obsoleti | **codice + audit e riconciliazione eseguiti** (94 → 4 locator ambigui; 90 risolti, 4 file 404) | [01](01-drive-identity.md) |
| 2 | Correggere il `bodyOrdinal` concorrente | **codice** | [02](02-streaming-scene-ordinal.md) |
| 3 | Certificare VideoFacts e PTS durante l'ingest stock | **codice committato** (`d177b02c1`); backfill delle 6.965 righe da eseguire | [03](03-stock-lease.md) |
| 4 | Completare lifecycle e rinnovo lease remoto | **codice**; test d'integrazione da eseguire | [03](03-stock-lease.md) |
| 5 | Certificare i tre fix del delivery al 95% | **codice**; replay bloccato dal deploy | [04](04-prewarm-delivery.md) |
| 6 | Consolidare release e commit locali | **deploy `1d0a19ff9`**; `main` senza merge Codex; push non autorizzato | [08](08-live-execution-20261210.md) |

### P0 — Parallelismo distribuito

| # | Attività | Stato | Dove |
| --- | --- | --- | --- |
| 7 | Collegare `PrewarmAssets` al Producer | **codice** (`6738fb956`) | [04](04-prewarm-delivery.md) |
| 8 | Prewarm dopo `MEDIA_PREFLIGHT` con snapshot canonico | **codice** (`6738fb956`) | [04](04-prewarm-delivery.md) |
| 9 | Streaming clip e overlay certificati | **codice** (`6738fb956`) per gli overlay pubblicati | [04](04-prewarm-delivery.md) |
| 10 | Canary con nuovo certificato persistito | **bloccato**: serve il deploy Master/Worker | [04](04-prewarm-delivery.md) |
| 11 | Attivare split `PREPARE` dopo verifica capability | **default `on`** (`6738fb956`) con fallback seriale se manca `overlay_projection_finalize`; canary ancora da fare | [04](04-prewarm-delivery.md) |
| 12 | Esporre esiti anticipati per asset obbligatori | **progettato**, non implementato | [04](04-prewarm-delivery.md) |

### P1 — Demolizione del lavoro inutile

| # | Attività | Stato | Dove |
| --- | --- | --- | --- |
| 13 | Eliminare `PlacementTag` dopo canary cross-repo | **pianificato** | [05](05-placement-renderinggen.md) |
| 14 | Consolidare il fix Drive stream relay | **codice** (`59bbdd19`, `*Session`) | [05](05-placement-renderinggen.md) |
| 15 | Pubblicare e distribuire il notifier RenderingGen | **codice locale** (`4c52768`), non pushato | [05](05-placement-renderinggen.md) |
| 16 | Completare il warm L2 nei percorsi generici | **codice locale** (`ce607a6`, `a0c414e`) | [05](05-placement-renderinggen.md) |
| 17 | Pubblicare hashing Rust in-process e cache hwaccel | **codice + manifest verde** (`6b0409e`, `c1504f4`, `07caec1`) | [06](06-brainrust-gpu.md) |
| 18 | Misurare seek, AAC, lane GPU e contesa | **protocollo pronto** | [06](06-brainrust-gpu.md) |

### P2 — Chiusura strutturale

| # | Attività | Stato | Dove |
| --- | --- | --- | --- |
| 19 | Ritirare V2 dopo la migrazione dei consumer | **pianificato** | [07](07-release-acceptance.md) |
| 20 | Ritirare il fallback SQLite delle identità | **pianificato** | [07](07-release-acceptance.md) |
| 21 | Ridurre il re-index ai cambiamenti semantici | **pianificato** | [07](07-release-acceptance.md) |
| 22 | Proiezione `DEFERRED` e polling compatto | **pianificato** | [07](07-release-acceptance.md) |
| 23 | Aggiornare i pin del superproject | **pianificato** | [07](07-release-acceptance.md) |
| 24 | Benchmark e fault injection finali | **protocollo pronto** | [06](06-brainrust-gpu.md) |

## Ordine di esecuzione consigliato

1. Eseguire l'audit SQL di [01](01-drive-identity.md); riconciliare solo i
   locator ambigui.
2. Distribuire il Producer con *sia* il fix dell'ordinal *sia* il fix
   dell'identità; rifare il job che ha prodotto i due `409`.
3. Distribuire Master/Worker e RenderingGen secondo [04](04-prewarm-delivery.md);
   canary su tre artefatti prima di `enforce`.
4. Rifare l'E2E da 20 clip e misurare `completed_at`, non `updated_at`.
5. Solo dopo: placement, seek 27.3, contesa GPU.

## Regole di igiene

- Un commit di un'altra sessione non viene pushato da qui: il push pubblica
  tutto ciò che sta sopra `origin/main`, non solo il proprio commit.
- Un ticket non si chiude con un commit: serve la prova nel ticket.
- Un residuo di correttezza (split `PREPARE`, seek 27.3, SigLIP su GPU) resta
  scritto come guardia, non nascosto come "lavoro finito".
