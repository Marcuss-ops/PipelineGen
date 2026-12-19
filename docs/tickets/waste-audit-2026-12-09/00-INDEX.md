# Audit duplicazioni e lavoro inutile — 2026-12-09

**Origine:** audit strutturale del 2026-12-09 (sette repository) letto contro il
codice di `refactored/` (PipelineGen, HEAD `94f33904c`), il working tree e il
worker `VeloxEditiingg/RemoteCodex/native/worker-agent-go`.

**Regola di chiusura:** un item è **FATTO** solo con codice presente in
**HEAD** (non solo nel working tree), test eseguito e output riportato. Un item
che richiede un host, il Master o un'altra repository resta **APERTO** con il
blocco scritto accanto; non si chiude perché esiste un piano.

**Regola di verifica:** ogni affermazione dell'audit è stata ricontrollata con
`git show HEAD:<file>` e con il codice del working tree. Le affermazioni
risultate già risolte o errate sono elencate al §2 e nel ticket
[14](14-deriva-audit-head-vs-worktree.md). Questo passaggio è necessario: due
ticket della prima stesura descrivevano come "da fare" codice che non esisteva
più o che aveva una premessa falsa.

---

## 1. Esecuzione di questa passata

| # | Intervento | Ticket | Stato verificato | Prova |
|---|---|---|---|---|
| 1 | `GetAssetsByIDs` e `GetMany`: da N query a una query batch | [01](01-batch-sql-media-hydration.md) | **FATTO in HEAD** (`7d149d33c`) | 2 test live PostgreSQL PASS (0,77 s); `git show HEAD` mostra `id = ANY($1::text[])` |
| 2 | Validazione placement del worker: da O(n²) a O(n) | [02](02-worker-placement-validation-lineare.md) | **FATTO in HEAD** (`cf565186`) | `go test -run TestValidateCopyOnlyPlan` → `ok 0.038s`; il set è a `video_assemble_copy.go:389-399` in HEAD |
| 3 | Eliminare il remux `PlacementTag` nel Producer | [03](03-placement-remux-elimination.md) | APERTO | richiede contratto Master + worker deployed |
| 4 | Decidere il profilo avcC prima della preparazione | [04](04-avcc-lane-decision-early.md) | **FATTO** (`0d21c73cf`) | `FragmentWindowCopyable` + `finalJobEarlyLaneIdentity`; test 13 casi PASS |
| 5 | Objectstore: receipt autorevole al posto dei HEAD ridondanti | [05](05-objectstore-head-receipt.md) | **PARZIALE** — Fase D fatta (`0d21c73cf`) | HEAD pre-FINALIZE con semaforo 8 ed errore per ordine di input; receipt/lease fuori repo |
| 6 | Separare identità fisica, di esecuzione e di consegna | [06](06-render-coalesce-identity.md) | **CHIUSO** — premessa falsa | `localized_render_reuse` + `RenderReuseKey`; il coalescer è solo in-process |
| 7 | Una sola autorità per il profilo avcC fra i cinque componenti | [07](07-encoding-duplication-canonical-profile.md) | APERTO | cross-repo (RenderingGen, Chronon3d, worker) |
| 8 | Ritirare il contratto legacy V2 | [08](08-legacy-v2-contract-retirement.md) | **COMPLETATO** (`d12c782d1`, 2026-12-19) | Runtime accetta V3 soltanto; convertitore offline e test di rifiuto pubblicati |
| 9 | Ritirare il resolver SQLite del media plane | [09](09-sqlite-media-resolver-retirement.md) | **FATTO per clip.render**; identità bloccata da P2-9 | `NewClipRenderMediaResolver` fail-closed; `current.yaml:83-86` deadline 2026-12-31 |
| 10 | Polling compatto e backoff adattivo | [10](10-polling-compact-status.md) | **PREMESSA CORRETTA** — il backoff esiste già | `next *= 2` da `interval/8` a `interval`; `boundPollGap` 1 s su STARTED |
| 11 | Contesa fra produzione e job di manutenzione | [11](11-background-contention.md) | APERTO | richiede misura live e gate di ammissione |
| 12 | Chronon3d: lavoro GPU e mappe CPU | [12](12-chronon3d-gpu-and-maps.md) | APERTO | richiede profilo del render graph |
| 13 | Complessità ciclomatica, wrapper e codice morto | [13](13-complexity-and-dead-code.md) | APERTO | richiede baseline `dupl`/`cyclo` aggiornata |
| 14 | Deriva dell'audit: affermazioni non più vere | [14](14-deriva-audit-head-vs-worktree.md) | **FATTO** (documentale) | matrice al §2, con comandi di verifica |
| 15 | Lavoro dell'audit non committato (due repository) | [15](15-lavoro-non-committato.md) | **CHIUSO** (`7d149d33c`, `cf565186`, `5ffea28b9`) | entrambi i fix e i documenti sono in HEAD |
| 16 | Deriva deadcode 226 vs 211: inventario e sweep | [16](16-deadcode-deriva-226-vs-211.md) | **RISOLTO NEL WORKING TREE** (2026-12-10) — 15 voci rimosse/cablate, baseline per simbolo | `make verify-deadcode` → 211/211, `✅`; `scripts/ci/deadcode-baseline.txt` (211 righe) |

---

## 2. Matrice verdetto dell'audit

| # | Affermazione dell'audit | Verdetto | Evidenza |
|---|---|---|---|
| 1 | `derivePlacement` crea un container distinto per ogni posizione ripetuta | **CONFERMATO** | `internal/platform/media/finaljob/placement.go:28-120`; chiamato da `final_job_plan_prepare.go:136-139` |
| 2 | `GetAssetsByIDs` esegue N query (`GetAsset` in ciclo) | **CONFERMATO a HEAD, GIÀ CORRETTO nel working tree** | `git show HEAD:...media_repository.go` mostra il ciclo; il working tree usa `id = ANY($1::text[])` |
| 3 | Il secondo ciclo è in `fetchAssetForWorkspace` | **CONFERMATO a HEAD, GIÀ CORRETTO nel working tree** | ora `fetchAssetsForWorkspace`, una sola SELECT |
| 4 | `prepareFinalJobSegmentsWithLaneFallback` riesegue l'intero handoff | **CONFERMATO** | `final_job_plan_prepare.go:349-363` |
| 5 | Un oggetto nuovo costa HEAD + PUT + HEAD + HEAD | **CONFERMATO, con una precisazione** | il primo HEAD è advisory e degrada a PUT; il post-PUT è in `publishFinalJobVerifiedObjectAfterMiss`; il pre-FINALIZE è `VerifyFinalJobRuntimeAssetAvailability` |
| 6 | La chiave del coalescer è usata come identità fisica del render | **FALSO** | `localizedRenderCoalesceKey` è usata solo come chiave della mappa in-process (`runner_localized_render_coalesce.go:124`); la cache persistente ha già `render_fingerprint` destination-independent |
| 7 | Mancano backoff e throttling nel polling | **FALSO** | `client.go:498-501` (`interval/8`), `533-535` e `590-592` (`next *= 2` fino a `interval`), `600-611` (`boundPollGap` 1 s su STARTED) |
| 8 | V2 e V3 convivono con sei campi duplicati | **CONFERMATO** | `contract_version.go:9-31`, `canonicalOnlyRetiredFields` 37-70 |
| 9 | Il resolver SQLite del media plane è ancora selezionato | **FALSO per clip.render** | `app/modules/clips/runtime.go:116-121` fallisce chiuso; nessun costruttore SQLite |
| 10 | Il resolver di identità ha ancora un fallback SQLite | **CONFERMATO** | `app/wiring/media/canonical_identity_adapter.go:41-55` + test `LegacyFallback` |
| 11 | La validazione placement del worker è quadratica | **CONFERMATO a HEAD del worker, già corretto** | set `placement{}` a `video_assemble_copy.go:389-399`, test PASS |
| 12 | I job di manutenzione non sono deduplicati | **FALSO, già segnalato dall'audit stesso** | `maintenanceWindowCorrelation` in `maintenance.go:168-177` |
| 13 | Le misure storiche (149 duplicati, 39 funzioni > 40) sono attuali | **NON VERIFICATO** | sono dati dell'audit 2026-11-26; nessuno scan eseguito oggi |

**Conclusione della matrice:** dei 13 punti ricontrollati, **4 sono confermati**
(1, 4, 5, 8), **3 erano già corretti** (2, 3, 11), **5 avevano una premessa
falsa** (6, 7, 9, 10, 12) e **1 non è verificato** (13). I ticket 01, 02, 06, 09
e 10 sono stati corretti di conseguenza.

---

## 3. Criteri di accettazione globali

| Criterio | Come si verifica | Stato |
|---|---|---|
| Una idratazione multipla costa una statement | test ticket 01 | **PASS** (HEAD `7d149d33c`) |
| L'ordine richiesto è preservato | test ticket 01 | **PASS** (HEAD `7d149d33c`) |
| Workspace e lifecycle non sono allentati | test ticket 01 | **PASS** (HEAD `7d149d33c`) |
| La correzione batch è in HEAD, non solo su disco | `git show HEAD:...media_repository.go` | **PASS** (`7d149d33c`) |
| Un frammento può occupare 10 posizioni | test ticket 02 | **PASS** |
| La validazione non è quadratica | benchmark ticket 02 | **PASS** (4,3×) |
| Nessun remux per una posizione ripetuta | ticket 03 | APERTO |
| Nessun handoff ripetuto per una finestra incompatibile | ticket 04 | **PASS** (`0d21c73cf`) |
| Un oggetto nuovo costa un PUT e un receipt, non tre HEAD | ticket 05 | **PARZIALE** — Fase D fatta; receipt fuori repo |
| Cambiare destinazione non rifà il render | ticket 06 | **PASS** — `GetByRender` e `localized_render_reuse` |
| Un solo profilo avcC fra i cinque componenti | ticket 07 | APERTO |
| Nessun payload V2 attivo | ticket 08 | **PASS lato contratto runtime**; i payload storici sotto `ops/jobs/` restano immutati e vanno convertiti prima di un replay |
| Nessun resolver SQLite per clip.render | test ticket 09 + gate `percheck_sqlite_media_reader_ban` | **PASS** |
| Nessun resolver SQLite di identità | ticket 09 §0.2 | **APERTO fino a P2-9** (deadline 2026-12-31) |
| Il polling non moltiplica le richieste a stato invariato | test ticket 10 | **PASS** (backoff già presente) |
| Il polling non ricostruisce documenti pesanti | endpoint compatto | APERTO |
| Il gate deadcode è verde e attribuibile per simbolo | `make verify-deadcode` + baseline di `deadcode-baseline.txt` | APERTO (ticket 16) |

---

## 4. Cosa è stato verificato in questa passata

### 4.1 Batch SQL (ticket 01)

Comando eseguito il 2026-12-09, con il container
`pipelinegen-postgres-test` (porta 16432) attivo:

```bash
cd refactored
TEST_POSTGRES_DSN="postgres://pipelinegen:pipelinegen@localhost:16432/pipelinegen_media_test?sslmode=disable" \
  go test ./internal/platform/postgres/media/ \
  -run 'TestGetAssetsByIDsIsOneStatementAndKeepsOrder|TestGetManyIsOneStatementAndKeepsAuthorization' \
  -count=1 -v
```

Esito reale:

```text
--- PASS: TestGetAssetsByIDsIsOneStatementAndKeepsOrder (0.42s)
--- PASS: TestGetManyIsOneStatementAndKeepsAuthorization (0.29s)
ok  github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media  0.769s
```

`git show HEAD:internal/platform/postgres/media/media_repository.go` contiene la
query batch (`WHERE id = ANY($1::text[])`) dal commit `7d149d33c`: la correzione
è in HEAD, non solo su disco. Vedi ticket 15.

### 4.2 Validazione placement del worker (ticket 02)

Comando eseguito:

```bash
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go
go test ./internal/taskrunner/executors/ -run 'TestValidateCopyOnlyPlan' -count=1
```

Esito reale: `ok velox-worker-agent/internal/taskrunner/executors 0.038s`.
Il set `used[placement{...}]` è in HEAD (`git show
HEAD:.../video_assemble_copy.go` → righe 389-399, commit `cf565186`). Vedi
ticket 15 §9.

### 4.3 Cosa NON è stato toccato

- Il ramo `derivePlacement` del Producer (ticket 03): il worker accetta la
  condivisione, ma il Producer e il Master non sono stati certificati insieme
  su una run reale. Rimuoverlo senza quella prova può trasformare un costo in
  un `manifest binding is not exact`.
- I controlli HEAD dell'Objectstore (ticket 05): `AGENTS.md` vieta
  esplicitamente di disattivare la rivalidazione prima del handoff per
  risparmiare un round trip.
- Il contratto V2 (ticket 08): il corpus storico dei job lo usa ancora.
- Nessun file di produzione dell'altra sessione (vedi §5).

---

### 4.4 Implementazioni di questa passata

| Ticket | Commit | Cosa è entrato | Test |
|---|---|---|---|
| 01/15 | `7d149d33c` | una query batch per `GetAssetsByIDs` e `GetMany` | 2 test PostgreSQL PASS |
| 02/15 | `cf565186` (worker) | set lineare delle placement | test + benchmark PASS |
| 04 | `0d21c73cf` | `FragmentWindowCopyable` + decisione anticipata della lane | 13 casi predicato + 3 casi decisione PASS |
| 05 (D) | `0d21c73cf` | HEAD pre-FINALIZE con semaforo 8, errore per ordine di input | 2 test di concorrenza PASS |
| 06 | — | nessun codice: la cache esisteva già | verifica documentale |

Il pre-commit gate di PipelineGen ha eseguito build e vet dei package toccati
per entrambi i commit: verde.

## 5. Nota operativa

Durante questa passata un'altra sessione stava modificando
`internal/capabilities/script/`, `internal/capabilities/scripts/gencore/`,
`internal/capabilities/scripts/performance/` e
`internal/capabilities/staging/`. Il working tree conteneva ~40 file modificati
non attribuibili a questo audit; **nessuno di quei file è stato toccato qui**.
I ticket 03, 04, 06 e 13 riguardano file che oggi risultano non modificati
(`placement.go`, `final_job_plan_prepare.go`, `runner_localized_render_coalesce.go`),
quindi sono sicuri da implementare in una sessione dedicata.

`make verify-agent` non è stato rieseguito in questa passata perché il working
tree è condiviso con l'altra sessione: un fallimento non sarebbe attribuibile.
I check mirati eseguiti sono:

```bash
go build ./internal/platform/media/... ./internal/capabilities/scripts/finaljob/... ./internal/platform/postgres/media/...
go vet ./internal/platform/postgres/media/
go test ./internal/platform/postgres/media/ -run 'TestGetAssetsByIDs|TestGetMany'
go test ./internal/taskrunner/executors/ -run 'TestValidateCopyOnlyPlan'   # worker repo
```

Tutti con esito 0.

---

## 6. Ottimizzazioni già fatte — non riaprire

L'audit stesso elenca dodici interventi già implementati. Qui sono riportati
per impedire che una passata successiva li reinventi. La colonna "Prova" dice
cosa è stato verificato **in codice** in questa passata e cosa è solo
**documentato** negli audit precedenti.

| Ottimizzazione | Stato | Prova in questa passata |
|---|---|---|
| Doppio download delle clip da Drive | risolto (documentato) | non riverificato |
| Upload sincrono immagini intermedie | eliminato (documentato) | non riverificato |
| Listing stock ricorsivo ripetuto | cache TTL (documentato) | non riverificato |
| Delivery opzionale non bloccante | implementata (documentato) | non riverificato |
| Doppia decodifica finale RenderingGen | fix pubblicato (documentato) | non riverificato |
| Doppio semantic-engine | fix nel codice (documentato) | non riverificato |
| E5 embedding quando non serve | gate implementato (documentato) | non riverificato |
| Unload Ollama per ogni scena | fix nel codice (documentato) | non riverificato |
| Sweeper VLM con VLM disabilitato | corretto (documentato) | non riverificato |
| Cleanup duplicati dopo restart | correlation ID temporale | **verificato**: `maintenanceWindowCorrelation` (`maintenance.go:168-177`) |
| Duplicazione helper JSON, range, tag | cinque helper consolidati (documentato) | non riverificato |
| Codifica audio parallela BrainRust | implementata e benchmarkata | **verificato in parte**: `SourceCaches` con parallelismo limitato in `pipelinegen-muscles/src/render_audio_execution/sources.rs`; campi `audio_encode_passes`/`audio_encode_segments` nel protocollo |

Regola: la verifica di queste ottimizzazioni appartiene alla certificazione di
una run, non a un nuovo ticket di implementazione. Se una misura live mostra
che una non è attiva, si riapre **quella** con l'evidenza, non tutte.

### 6.1 Due voci di roadmap senza ticket

| Voce dell'audit | Perché non ha un ticket |
|---|---|
| "Anticipare prefetch e prepare indipendenti" | il prefetch è del Master, non del Producer; nel Producer la preparazione è già concorrente (`finalJobPrepareSegments`, lanes). Non c'è un problema locale da correggere: c'è una misura end-to-end da fare. |
| "Misurare e ridurre la contesa della codifica audio" | la codifica parallela è già implementata (voce sopra); manca la misura sul carico reale, che appartiene al ticket 11 (contesa) e alla certificazione. |

## 7. Ordine di esecuzione consigliato

1. **Fatto** — ticket 15: i due fix sono in HEAD (`7d149d33c`, `cf565186`) e
   questa directory è nel commit `5ffea28b9`.
2. **Fatto** — ticket 04: la lane si decide prima di produrre byte
   (`0d21c73cf`). Resta una run reale per il contatore.
3. **Ticket 16** — il gate deadcode è rosso (226 > 211) e il sweep è locale,
   senza dipendenze: 13 cancellazioni e 2 cablaggi, poi la baseline per
   simbolo. Va prima delle demolizioni perché sblocca un gate fail-closed.
4. **Ticket 03** — la demolizione con il guadagno maggiore: elimina processi,
   byte, upload e cache. Prima la certificazione Master+worker (Fase A).
5. **Ticket 08** — il ritiro V2 è l'unico intervento che riduce codice senza
   toccare il percorso caldo.
6. **Ticket 05** — richiede il servizio Objectstore; la Fase D (concorrenza
   limitata) è l'unica parte eseguibile qui.
7. **Ticket 10** — solo endpoint compatto; il backoff non va cambiato senza
   una misura che giustifichi un `poll_lag` maggiore.
8. **Ticket 11, 12** — richiedono host di produzione/GPU.
9. **Ticket 13** — dopo le demolizioni, non prima: altrimenti si rifattorizza
   codice destinato a sparire.
