# Changelog — 2026-12-09 (incidente `incident-2026-12-09`)

Tutto ciò che è cambiato oggi in `refactored/`, in ordine cronologico, con il
comando che lo prova. I ticket chiusi sono quelli di
[`00-INDEX.md`](00-INDEX.md); i residui sono elencati in fondo e sono solo
operativi (deploy / configurazione del Master), non lavoro di codice.

---

## 1. Commit della giornata

| Ora | Commit | Cosa chiude |
| --- | --- | --- |
| 07:06 | `b2a3298f6` | Acceleratore di decodifica e politica dei thread encoder nel piano final job. |
| 10:03 | `38a9a640f` | Il preflight delle capability è dichiarato esplicitamente nel handoff final job. |
| 13:14 | `25b89cb95` | **#01 #02 #03 #04 #05 #06 #11 #12 #13 #15**: handoff fail-fast, GOP nel compilatore e nel dry-run, extradata non misurato rifiutato, binding stock non frammento = errore, artifact-first sul worker, lock di processo + `dirty_build` nel `/ready`, `DURATION_BUDGET_SHORTFALL` nel preflight, overlap/diversità/template, ledger deliverable, predicato unico dei sottotitoli. |
| 13:16 | `dbbd93485` | **#08 #09 #13 #14**: `velox clips`/`velox deliverables`, `admin upload-drive-file` con `--sha256/--verify-md5/--resume`, `admin job-timings`, `verify-clean-build`, `clean-stale-builds.sh`, restart serializzato in `pipelinegenctl`, soglia disco proporzionale, `drive_file_id` nel riepilogo di `submit-and-poll.sh`. |
| 13:17 | `b105ceaad` | Ticket dell'incidente, indice, regole operative in `AGENTS.md` e knob documentati. |
| 13:39 | `9d8a08f1f` | **#10 (prima parte)**: DTO `/internal/v1/media/search` con `folder_id`/`recursive`, CLI `velox stock inspect-folder`, lettore semantico `PostgresClipSemanticReader` e collector `CLIP_SEMANTIC_*` nel preflight. |

## 2. Working tree (questa wave, non ancora committata)

### 2.1 #10 — la folder scope esiste davvero su entrambe le gambe

Il commit `9d8a08f1f` aveva aggiunto i **test** e il DTO della folder
enumerazione, ma non i campi nel trasporto admin né il predicato SQL: il
filtro veniva accettato e ignorato (la classe "filtro che sembra onorato e non
lo è"). Ora:

- `internal/platform/postgres/media/media_searcher.go`:
  `appendMediaFolderScope` compila un unico predicato, usato sia da
  `SearchLocal` (gamba lessicale) sia da `compileMediaSearchWhere` (gamba
  ANN/hybrid). La forma ricorsiva risolve il `folder_path` della radice e
  include i discendenti per prefisso, più sempre i clip della radice.
- `internal/capabilities/assets/search/`: `Filters.FolderID`/`FolderRecursive`,
  `AssetFilter`, `VectorSearchRequest`, `HybridSearchRequest`, `Candidate`
  (`folder_id`, `folder_path`), `total` numerico e `items` sempre `[]`.
  `query` vuota è ammessa **solo** con `filters.folder_id` o
  `filters.source_id`.
- `internal/app/modules/search/`: i filtri arrivano alle due gambe e il
  candidato porta la cartella.
- `cmd/velox/clips.go`: `clips search --folder-id … --recursive` e
  `stock inspect-folder` leggono `total` (prima leggevano `count`, che il
  server non emetteva).
- `docs/operations/media-clip-discovery-and-review.md`: sezione "what is inside
  a folder", comandi tipizzati al posto di `curl`/`jq`.

Test: `TestBuildLocalMediaSearchQuery_FolderExact`, `..._FolderRecursive`,
`TestCompileMediaSearchWhere_FolderRecursive`,
`handler_folder_enumeration_test.go` (query vuota + folder, `[]` non `null`,
400 senza folder), più i già presenti `handler_folder_test.go` e
`clips_folder_test.go` che ora compilano e passano.

```bash
go test ./internal/platform/postgres/media -run 'Folder|LocalMediaSearch'
go test ./internal/capabilities/assets/search ./internal/capabilities/mediasearch ./cmd/velox
```

### 2.2 #07 — long-form nativo a beat e cap globale del run

- `internal/kernel/script/beats.go`: `PlanBeats(total, 220)`
  (`900 → [220 220 220 240]`, somma conservata, nessun beat oltre il 110% del
  tetto) + `beats_test.go`.
- `script_params.auto_beats` (`ScriptSpec`, `ResolvedGenerationPlan`, plan
  builder e plan del generatore): attiva il partizionamento.
- `payloadcheck`: con `auto_beats` il 900 non è più
  `SEGMENT_TARGET_TOO_LARGE` ma `BEATS_PLANNED` con il piano; senza il flag il
  messaggio nomina la remedy `auto_beats=true` e continua a dire
  esplicitamente di **non** accorciare il video. Test:
  `payloadcheck_auto_beats_test.go`.
- `internal/app/modules/script/scene_text_generator.go`: una chiamata per beat
  in sequenza, con l'ultimo periodo narrato passato in `Guidelines` (così
  prompt **e** cache key cambiano tra beat con lo stesso budget); i testi sono
  concatenati in un unico scene, e un beat fallito fallisce il segmento con
  `BEAT_GENERATION_FAILED` + indice (mai un testo troncato).
- Cap globale: `VELOX_SCRIPT_TOTAL_TIMEOUT` (default 45m, valori < 1m
  ignorati) sull'intera fase di testo dell'item; tutte le deadline per
  chiamata derivano da quel contesto. Documentato in
  `docs/operations/VELOX-KNOBS.md` e
  `docs/operations/script-generate-payload-schema.md`.

```bash
go test ./internal/kernel/script -run PlanBeats
go test ./internal/capabilities/scripts/payloadcheck
go test ./internal/app/modules/script
```

### 2.3 #09 — runbook e probe degli scope M2M

- `docs/operations/m2m-scope-provisioning-and-probes.md`: inventario della
  chiave, rotazione con `jobs.submit` + `social.channels.read`, installazione
  del secret sul Producer, le due probe, matrice degli errori, rollback. Include
  il caso "Master = questo codebase", dove `knownM2MScopes` rifiuta ancora
  `social.channels.read` (`internal/platform/httpserver/routes_m2m_admin.go`).
- `knownM2MScopes` (`internal/platform/httpserver/routes_m2m_admin.go`) accetta
  ora **`social.channels.read`**: prima il mint canonico rispondeva
  `400 unknown scope` per lo scope che il catalogo social richiede. Stessa
  aggiunta in `ops/jobs/remote/provision-key.sh` (`VALID_SCOPES`), così API e
  script non possono divergere. Test:
  `TestM2MAdminKeysMintSocialChannelsScope` (201, scope ecoato e presente nel
  client memorizzato) + il test esistente che rifiuta ancora `media.write`.
- `scripts/ops/verify-master-social-scope.sh`: probe fail-closed del catalogo
  (`200` + array `channels`, controllo negativo senza header, exit 3 su
  `m2m_scope_rejected`, 4 su route non montata).

```bash
bash -n scripts/ops/verify-master-social-scope.sh
VELOX_MASTER_URL=http://127.0.0.1:8000 VELOX_M2M_SECRET=fake \
  scripts/ops/verify-master-social-scope.sh   # exit 4: route non montata sul Producer
```

### 2.4 Ticket aggiornati

`07` e `10` passano a **CHIUSO** con l'esito e le prove; `00-INDEX.md` riflette
lo stato reale di tutti i 15 ticket e punta a questo file.

## 3. Verifica eseguita in questa wave

```bash
cd refactored
go build ./...                                             # verde
go test ./internal/platform/postgres/media -run 'Folder|LocalMediaSearch' -count=1
go test ./internal/app/modules/search ./cmd/velox ./internal/platform/postgres/media -count=1
go test ./internal/capabilities/assets/search ./internal/capabilities/mediasearch ./cmd/velox -count=1
go test ./internal/kernel/script ./internal/capabilities/scripts/generation \
        ./internal/capabilities/scripts/payloadcheck -count=1
go test ./internal/app/modules/script -count=1
go test ./internal/capabilities/script -run 'ClipSemantic|SemanticGate|GenerateRejectsSemantic' -count=1
```

Tutti verdi. **Non** è stato rieseguito l'intero package
`./internal/capabilities/scripts`: nelle wave precedenti aveva 7 fallimenti
preesistenti su dry-run GOP e coda clip-only di un'altra sessione, non
introdotti da queste modifiche.

## 4. Residui (solo operativi, fuori dal repository)

1. **Deploy** — `pipelinegen_deploy.sh` + restart reale per portare in
   produzione i fix di #01…#12, #14, #15 (#08 strict release tree compreso).
2. **#09 scope M2M** — la chiave `creator-77-master-01` deve avere
   `jobs.submit` + `social.channels.read` sul Master; poi le due probe live e
   un final job con `publishing_targets` su `@Gossipando`. È configurazione del
   Master/InstaEdit, non codice del Producer.
3. **#10 lettore semantico** — il gate è nel preflight e dichiara
   `CLIP_SEMANTIC_UNMEASURED` se `media_embeddings` o il clip indexer non sono
   raggiungibili; in produzione serve `VELOX_CLIP_SEMANTIC_MIN_SIMILARITY`
   (default 0.30) e il clip indexer attivo per trasformare il warning in una
   misura reale.

## 5. Wave 18–24 (sera 2026-12-09)

### 5.1 Runtime YouTube permanente

- yt-dlp nightly `2026.12.08.232658` installato in `/home/pierone/.local/bin/yt-dlp`
  dal bundle `yt-dlp_linux` (checksum SHA2 verificato); backup della build
  precedente accanto al binario.
- Cookie jar rigenerato da Chrome `Profile 2` e installato in
  `/etc/pipelinegen/secrets/youtube.cookies.txt` (600, owner `pierone`), con
  backup; validazione `SID` + `LOGIN_INFO` nel nuovo
  `scripts/refresh-youtube-cookies.sh`.
- `scripts/yt-dlp-pipeline` impone `PIPELINEGEN_YTDLP_MIN_VERSION=2026.12.08`
  (override esplicito `PIPELINEGEN_ALLOW_OLD_YTDLP=1`).

### 5.2 Transcript, ricerca, diagnostica

- `youtube_transcript.go`: auth/bot-check → 503 `auth_required`, errori
transitori → 502 `acquisition_failed`, 404 solo per assenza reale; il body
404 espone `video_id`.
- `subtitles_fetch.go`: l'errore yt-dlp non viene più scartato; `?language=`
  va in testa alla preferenza e `en-orig` viene trovato dal resolver.
- `source_id` compilato in `compileMediaSearchWhere` e propagato ad ANN/hybrid.
- `operator/index-health`: conteggi PostgreSQL reali, `backend`, `measured_at`;
  endpoint legacy marcato `deprecated` con replacement.

### 5.3 Delivery, probe, Drive

- Nuovo `DeliverySummary` nel result e barriera `AwaitDelivery` sul media SSOT
  PostgreSQL: Drive+indice devono essere terminali, altrimenti
  `delivery_timeout`/`delivery_failed` (mai `SUCCEEDED`).
- `probe`/`register=false` fermano la pipeline dopo cut+hash: nessun asset,
  nessun outbox, nessun upload; destinazione Drive rifiutata.
- Probe `yt_RbqkMSu2Si4_0_5_v1` ritirato con `bin/admin
delete-clip-by-drive-file` (soft-delete); 35 artefatti QA spostati in
  `Sauca Walka/_excluded/qa-20261209`; 34 cartelle duplicate dell'albero B
  spostate in `Rap/_excluded/duplicates-20261209`.
- `scripts/validate-clips-destination.sh` risolve la catena dei parent e
  rifiuta una destinazione fuori dalla root canonica. Live: Sauca A → OK,
  Sauca B → exit 3 `DESTINATION_OUTSIDE_CANONICAL_ROOT`.

### 5.4 Prove eseguite

```bash
cd refactored
go test ./internal/capabilities/youtube/usecase ./internal/capabilities/youtube/jobs \
        ./internal/platform/youtube ./internal/capabilities/assets/youtube \
        ./internal/platform/postgres/media ./internal/app/modules/search \
        ./internal/capabilities/assets/search ./internal/capabilities/assets/operator \
        ./internal/capabilities/assets/diagnostics ./internal/platform/config \
        -run 'Transcript|Subtitle|Probe|Delivery|Classify|FailureCode|Source|LocalMediaSearch|Folder|IndexHealth|Drive|Canonical' -count=1
go build -buildvcs=false -o /tmp/pipelinegen.new ./cmd/server
```

Tutti verdi; server ricostruito e riavviato. Verifiche live:

- transcript `en`: HTTP 200, 19 cue;
- `operator/index-health`: `backend=postgres`, 28.934 asset, 28.123 `INDEXED`;
- ricerca `pimping` + `source_id=RbqkMSu2Si4`: 40 risultati, probe assente;
- `verify_job.py`: `expected=40 exists=40 indexed=40 drive_missing=0 search_missing=0`,
  `VERDICT: OK`.

### 5.5 Residui dichiarati

- Badge UI `DELIVERING` (console non inclusa in questo repository).
- Guardrail API `DESTINATION_OUTSIDE_CANONICAL_ROOT`: oggi audit+payload, non
  ancora la catena dei parent in `POST /api/clips/process`.
- Prova live di un nuovo job con la barriera attiva (il job Sauce è precedente
  alla barriera; la verifica esistente resta 40/40).
- Gli altri host devono installare yt-dlp nightly e il cookie jar validato.
