# Ticket — Stock SauceDatTV (`Stock/Rap/SauceWalka`), 2026-12-11

Contesto operativo:

- Canale: `https://www.youtube.com/@SauceDatTV/videos`
- Selezione: 15 video più popolari per view count (7.4M → 2.6M, durata 111–296 s)
- Richiesta: 30 s per video, 6 clip da 5 s = 90 clip
- Destinazione Drive: `Media/Stock/Rap/SauceWalka`
  (`1GnK8z2-qAoasUrJ0uishXPw-n_btIIvb`)
- Job stock: `job_1796983281291822737_4addc807` (SUCCEEDED, 90 MP4 su Drive)
- Catalogo: 90 asset `planner:*`, durata 5000 ms, `asset_kind=stock_video`,
  `semantic_role=stock`, `source=youtube`

Durante la verifica del risultato sono emersi sei problemi distinti. Questo
indice li elenca in ordine di gravità e indica lo stato al 2026-12-11.

| # | Ticket | Sintomo | Impatto | Stato |
|---|--------|---------|---------|-------|
| 1 | [01 — PTS non-zero e gate di certificazione](01-stock-clip-pts-nonzero.md) | I 90 clip hanno primo packet PTS `0.021 s` → `assembly_ready=false` | `final_job` rifiuta i clip | **Risolto**: normalize nel certifier, hash/size ricalcolati dopo la riparazione, preflight rifiuta un asset misurato non-ready; test verdi |
| 2 | [02 — Facts video persi dal finalize](02-stock-facts-lost-in-finalize.md) | `metadata_json` senza `video_*` dopo il job | Preflight stock: `extradata_sha256 assente` | **Risolto**: `ChunkState.VideoFacts` trasporta i facts nella spine write; test verdi |
| 3 | [03 — Provenienza persa dal commit portabile](03-portable-commit-drops-provenance.md) | `source_provider/source_video_id/start_ms/end_ms` azzerati dal reindex | Filtri `source_id`, provenienza e audit | **Risolto**: campi tipizzati popolati dal builder portabile; test di round-trip verde; 90/90 dati integri |
| 4 | [04 — Binario admin stale](04-stale-admin-binary.md) | `video_first_packet_pts_known` assente pur con PTS misurato | Asset resta `assembly_ready=false` dopo repair | **Risolto**: warning `vcs.revision/modified`, confronto con HEAD del checkout e `--require-clean`; test verdi |
| 5 | [05 — Segmento tclip oltre la durata sorgente](05-tclip-segment-beyond-source.md) | `end` al limite/superiore alla durata misurata → job al 95% | Job finale fallito/retry | **Risolto**: lookup durata obbligatorio, clamp e rifiuto pre-submit; default al parallelismo 5 misurato |
| 6 | [06 — `index_health=STALE` dopo reindex](06-index-health-stale-after-reindex.md) | `INDEXED` + embedding, ma `indexed_content_hash` vuoto | Warning permanente; nessun blocco preflight attuale | **Risolto**: riallineamento nello stesso commit del cambio byte; test unitari verdi; test DB aggiunto, non eseguibile qui senza `TEST_POSTGRES_DSN`; 90/90 live già riallineati |
| 7 | [07 — Deadlock bootstrap admin concorrente](07-admin-concurrent-bootstrap-deadlock.md) | `SQLSTATE 40P01` su `ensure clip_folders schema` con 4 admin | 1 upload fallito su 90 | **Risolto**: advisory lock + retry 40P01/40001; unit test verdi, stress test PostgreSQL aggiunto e gated da `TEST_POSTGRES_DSN` |

## Ordine di lettura consigliato

1. **01** spiega perché i clip sono nati inutilizzabili (causa radice: il gate
   dichiara "certified" anche quando il probe trova deficienze).
2. **02** spiega perché, anche certificandoli, i facts non arrivavano in
   catalogo (secondo scrittore: finalize spine write).
3. **03** e **04** sono regressioni del percorso di repair/reindex.
4. **05** è il problema della lavorazione precedente (job Lil Durk/Sauce Walka).
5. **06** è un'incoerenza di freschezza dell'indice, non bloccante oggi.

## Definition of done globale

- [x] Tutti i 90 asset: `assembly_ready=true`, `video_first_packet_pts_time=0`,
      `video_extradata_sha256` presente, `duration_ms=5000`.
- [x] Provenienza integra: `source_provider=youtube`, `source_video_id` = ID
      del video sorgente, `start_ms/end_ms` coerenti.
- [x] `GET /api/script/preflight` su un payload che usa un clip stock non
      segnala `extradata_sha256 assente in catalogo` (verificato il 2026-12-11
      con `planner:3030316537663739:3`: `resolved=true`, `certified=true`,
      nessun errore stock; l'unico errore del payload è il background plate
      404, estraneo allo stock).
- [x] Nessun asset duplicato: restano i 90 ID `planner:*`, nessuna riga nuova
      con ID Drive (search folder: `total=90`).
- [x] Test di regressione verdi per i punti 1, 2, 3, 4, 5, 6, 7.

## Chiusura codice (2026-12-11)

| Ticket | Modifica | Test |
|--------|----------|------|
| 01 | `core/clip_certifier.go` (normalize+verify), `extract/step_extract_clips_publish.go` (re-hash/re-stat dopo la riparazione), `script/handler_preflight_stock.go` + `scriptpreflight/stock_gate.go` (assembly-ready misurato) | `step_extract_clips_certify_test.go`, `step_extract_clips_certify_rehash_test.go`, `handler_preflight_stock_test.go`, `stock_gate_assembly_test.go` |
| 02 | `core/finalizer_gates.go` (`ChunkState.VideoFacts`), `extract/step_extract_clips_assets.go` (`stockVideoFacts`), `extract/step_extract_clips_{publish,upload}.go`, `finalize/gates.go` (merge `video_*`) | `finalizer_gates_test.go`, `step_extract_clips_certify_test.go` |
| 03 | `platform/sqlite/outbox/dispatcher_index.go` (provider/video id/policy/start/end/url tipizzati) | `dispatcher_portable_test.go` |
| 04 | `cmd/admin/buildinfo.go` + `cmd/admin/main.go` (warning revisione sporca/ignota, `--require-clean`) | `cmd/admin/buildinfo_test.go` |
| 05 | `scripts/tclip.py` (`_clamp_segments`, durata da `/api/clips/info`) | verifica funzioni pure (clamp 27:52→27:33, rifiuto oltre durata, rifiuto end<=start) |
| 06 | `platform/postgres/media/committer.go` + `semantic_digest.go` (stamp riallineato quando cambiano i byte ma non il testo) | `semantic_digest_test.go` |
| 07 | `app/modules/media/database_bootstrap.go` (advisory lock + retry 40P01/40001) | `database_bootstrap_test.go` |

Comandi di verifica eseguiti:

```bash
go build ./internal/... ./cmd/...
go test ./internal/platform/sqlite/outbox/... ./internal/capabilities/assets/providers/stock/stockpipeline/... \
  ./internal/capabilities/script/... ./internal/app/wiring/scriptpreflight/... ./cmd/admin/
```

Tutti verdi. Il backfill di ticket 06 ha riallineato `indexed_content_hash`
su 697 righe `planner:*` (90 SauceDat + 607 preesistenti); nessuna di quelle
righe aveva eventi outbox pendenti, quindi nessun re-embedding è stato
annullato. Verifica sui 90: `index_health=INDEXED` per 90/90.

Verifiche aggiuntive eseguite nel checkout:

```bash
go test ./internal/capabilities/assets/providers/stock/stockpipeline/... \
  ./internal/app/modules/media ./internal/platform/sqlite/outbox \
  ./internal/platform/postgres/media ./internal/app/wiring/scriptpreflight \
  ./internal/capabilities/script ./cmd/admin
python3 -m unittest scripts/test_tclip.py
```

Include il test FFmpeg reale del ticket 01: genera un MP4 canonico, gli
introduce PTS `0.021 s` e verifica che il certifier lo normalizzi e lo
ricertifichi prima della pubblicazione. I test PostgreSQL byte-only e di
bootstrap concorrente sono presenti ma vengono saltati senza
`TEST_POSTGRES_DSN`.

Dettaglio dell'esecuzione: [RUN-20261211.md](RUN-20261211.md).

> **Aggiornamento 2026-12-12 19:41Z** — i passi (3) push `main` e (4)
> build/deploy del Producer sono fatti: `origin/main` era allineato alle 19:39Z
> e il servizio gira `8317b62b7` (18:23:55Z, `/ready` 200,
> `git_dirty=false`). Restano: `/ready` verificato sul binario che contiene i
> fix stock, un job stock controllato e le due integrazioni PostgreSQL
> (`TEST_POSTGRES_DSN` non disponibile da questa shell). Dettaglio in
> [APERTI-20261212-COSA-MANCA.md](../APERTI-20261212-COSA-MANCA.md).

## Stato di chiusura complessivo

I ticket 01–07 sono `CHIUSO-CODICE/TEST`: fix e regressioni sono presenti, i 90 asset sono già certificati e il preflight live non segnala errori stock. Non segnare ancora `RISOLTO` a livello rilascio: i commit stock sono locali, `git push origin main` è stato bloccato dal gate globale (archcheck su debiti del checkout condiviso) e il servizio usa un build dirty con health non pronto. Sequenza residua: (1) ripristinare un worktree pulito senza incorporare WIP altrui; (2) rendere verdi i gate obbligatori senza bypass; (3) pushare `main`; (4) build/deploy pulito con revisione pubblicata; (5) verificare `/ready`, un preflight stock e un job controllato; (6) eseguire le due integrazioni PostgreSQL su DB disposable quando è disponibile `TEST_POSTGRES_DSN`. Fino a quei passaggi, ticket 04 e 01–03 restano chiusi sul codice ma aperti sul rollout, mentre 06–07 hanno anche verifica d'integrazione bloccata dall'ambiente.
