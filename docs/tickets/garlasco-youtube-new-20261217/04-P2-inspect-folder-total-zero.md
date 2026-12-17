# 04 — [P2] `velox clips inspect-folder 1N-Y9…` restituisce `total: 0` nonostante i clip esistano

**Data:** 2026-12-17
**Stato:** RISOLTO (2026-12-17)
**Area:** `velox clips inspect-folder` / `POST /api/media/search` filtro `folder_id` + `recursive`, proiezione `clip_folders.folder_path`

## Evidenza misurata

```text
$ cd refactored
$ ./scripts/with-velox-auth ./scripts/velox clips inspect-folder \
    1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp --recursive --json
{
  "folder_id": "1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp",
  "folders": [],
  "not_ready": 0,
  "ok": true,
  "ready": 0,
  "recursive": true,
  "total": 0,
  "unmeasured": 0
}
```

Nello stesso momento la cartella conteneva i 210 segmenti del batch
`garlasco_interviste_nomi_20261216`, i 90 di
`garlasco_interviste_rovelli_travaglio_20261216`, i 30 di
`garlasco_rai_recenti_20261216`, i 65 di `bugalalla_garlasco_20261216` e
(pochi minuti dopo) gli 82 di questo batch, tutti `folder_id` figli della
stessa `1N-Y9…` (verifica: `clips_verify` per ogni sotto-cartella riporta
`FOLDER <child_id>: search=exp unique=exp ready=exp drive=exp`).

Il motivo è nel runbook §2c: la ricorsione usa il prefisso di
`media_assets.folder_path`, ma le sottocartelle dei clip jobs vengono ingestite
con `folder_path` = solo nome cartella (`"20261217-clips-<vid>"`, vedi
metadata dell'asset `yt_TXHrtibkGfs_0_9_v1`: `folder_path:
"20261217-clips-TXHrtibkGfs"`), senza il path dei parent. Quindi il filtro
sul root `Clips/Saggezza/Garlasco` non matcha nulla e `inspect-folder`
riporta 0.

## Impatto

- Impossibile usare `velox clips inspect-folder` / `velox stock inspect-folder`
  per inventariare una cartella di batch (`Clips/Saggezza/<tema>`) prima o
  dopo un job: il conteggio è 0 e sembra che i clip non esistano.
- Rischio di decidere "video già/non già processato" guardando lo strumento
  sbagliato; nel batch 2026-12-17 la verifica "non in DB" è stata fatta con
  `velox clips search --query "" --source-id <vid>` (funziona: total=0 per i
  10 candidati scelti).

## Soluzione passo-passo

1. Rappresentare la gerarchia Drive con ID stabili nel catalogo PostgreSQL.
   La [proiezione attuale](../../../migrations/postgres/007_media_clip_folders.sql)
   registra cartelle per job con `folder_id` e `folder_path`. Valutare una
   relazione ID→ID indicizzata e univoca per Drive per rappresentare anche
   antenati senza clip e cartelle servite da più job. Il path resta
   un'etichetta leggibile. Verificare durante la progettazione quali flussi
   valorizzano `media_assets.parent_folder_id`, che da solo copre
   al massimo un livello.
2. Scrivere o aggiornare gli archi dalla destinazione effettiva nella
   [risoluzione del job](../../../internal/capabilities/youtube/usecase/extraction_service.go)
   e tramite il publisher canonico. Registrare sia il genitore autorizzato
   sia la leaf materializzata. Gestire gli spostamenti del catalogo come
   aggiornamenti dell'arco e sincronizzare gli altri cambi di gerarchia
   rilevati su Drive con la riconciliazione prevista. Mantenere questo
   lookup sul piano PostgreSQL per le richieste di ricerca.
3. Fare un backfill ripetibile. Estrarre gli ID unici dal catalogo e dai
   risultati dei job, risolvere batched leaf e antenati con
   `/api/drive/resolve-by-id`, confrontare con il genitore atteso e
   produrre una preview degli archi. Registrare separatamente cartelle
   mancanti, cestinate, senza permesso o con relazioni divergenti.
   Applicare tramite il writer della gerarchia e verificare il sottoalbero
   Garlasco prima di abilitare il nuovo lookup. Preservare asset ID e
   locazioni esistenti.
4. In [`media_searcher.go`](../../../internal/platform/postgres/media/media_searcher.go)
   condividere il predicato per ricerca locale, ANN e hybrid.
   `recursive=false` continua a filtrare per ID esatto.
   `recursive=true` include root e discendenti tramite la relazione
   in PostgreSQL, con protezione da cicli e senza moltiplicare righe per
   più record della stessa cartella. Durante il cutover mantenere il
   contratto path delle fonti che usano quel modello e rendere esplicita
   l'indisponibilità o la copertura parziale della gerarchia Drive. Uno
   zero è affidabile quando la cartella è conosciuta e risolta.
5. Aggiornare il runbook §2c e l'output di `inspect-folder`, che pagina
   la stessa API. Verificare l'associazione dei contatori ai folder ID e
   preservare la distinzione fra certificato, non ready e non misurato.

## Verifica che chiude il ticket

- Test PostgreSQL e API con asset direttamente sulla root, leaf legacy
  con path corto, nipote, ramo omonimo estraneo, root vuota,
  cartella spostata e più pagine. Controllare la stessa appartenenza
  con query vuota e nei modi lexical/ANN/hybrid, anche con filtro
  `assembly_ready`, e controllare il caso senza ricorsione.
- Confrontare gli insiemi di asset ID ottenuti dalla scansione separata
  delle leaf note e dalla scansione ricorsiva. I 477 segmenti indicati
  nell'evidenza sono il minimo storico, subordinato alla presenza
  degli asset, e il totale attuale può crescere. La chiusura richiede
  l'inclusione di tutti gli ID ancora consegnati nell'inventario di
  riferimento, assenza di duplicati ed esclusione dei rami estranei.

```bash
./scripts/with-velox-auth ./scripts/velox clips inspect-folder \
  1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp --recursive --json
```

## Chiusura (2026-12-17) — RISOLTO

Commit: `90890c8cf`. Runbook aggiornato: `docs/operations/media-clip-discovery-and-review.md` §2c.

- Nuova tabella `media_folder_edges` (migrazione
  `migrations/postgres/022_media_folder_edges.sql`): archi folder_id→parent_id
  con path come etichetta; writer canonico `UpsertClipDriveEdgesTx` e
  risoluzione della destinazione registrano genitore autorizzato + leaf.
- `media_searcher.go` usa un CTE ricorsivo cycle-safe su `media_folder_edges`
  (con fallback legacy `clip_folders.folder_path`) condiviso da ricerca locale,
  ANN e hybrid; `recursive=false` filtra per folder_id esatto.
- Paginazione: `CursorAssetIDs` e `EncodeCursorFromItemsCumulative` passano
  l'insieme cumulativo degli asset già serviti a `ExcludeIDs` in SQL prima del
  `LIMIT`; il filtro `assembly_ready` scansiona in avanti oltre le righe non
  corrispondenti. `inspect-folder` pagina correttamente anche oltre 100 righe.
- Backfill ripetibile `cmd/folderhierarchy` (dry-run default) e report
  `ops/jobs/garlasco_youtube_new_20261217/folderhierarchy-backfill.json`:
  `catalog_leaves=2060, job_expectations=267, edges=2099, missing=365, trashed=3`,
  `applied=2099`, subtree Garlasco `109` folder.
- Test nuovi/aggiornati: `folder_hierarchy_test.go`,
  `folder_hierarchy_live_test.go`, `aggregator_cursor_test.go`,
  `media_local_search_test.go`, `search_backend_pg_test.go`.

Verifica live (dopo rebuild/restart server):

```text
$ ./scripts/with-velox-auth ./scripts/velox clips inspect-folder \
    1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp --recursive --json
{"total":1018,"ready":870,"not_ready":16,"unmeasured":132,"recursive":true,"ok":true,"folders":107}
$ POST /api/media/search folder_id=root recursive=true (limit=100, tutti i cursori)
lexical/ann/hybrid: 12 pagine, 1018 item, 1018 unici; assembly_ready=true: 10 pagine, 870 unici
$ leaf scan separata (107 folder non vuote) vs recursive scan
leaf=1018 unici, recursive=1018 unici, only_recursive=[], only_leaves=[], ok=true
```
Dati di verifica salvati in `ops/jobs/garlasco_youtube_new_20261217/folder-inspection-verification.json`.
