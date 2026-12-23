# Media clip discovery and review runbook

Use this workflow whenever you need to find, inspect, locate, watch, or listen to a clip in the Velox media catalog. The media catalog is the source of truth for asset identity and current locations. A repository job folder usually contains payloads and manifests, not the media bytes themselves.

## 0. Canonical Drive trees (use IDs, never names)

There are two Drive trees named `Rap`. Only tree A contains the real clips.
All clip jobs, audits and operator links MUST use these IDs:

| Folder | ID | Parent |
|---|---|---|
| `Rap` (canonical, tree A) | `1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx` | `1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD` |
| `Tupac Files` (A) | `1LuECuZcd8kSU42_76vARm1b4JoeVt5cH` | `1Csce…` |
| `Sauca Walka` (A) | `1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l` | `1Csce…` |
| `Rap` (legacy, tree B) | `1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY` | `1HiznfBK9OZr_CcvcJRzkBw12_3rL3x7_` |
| `Tupac Files` (B, empty) | `1m3-wKQYrCo55j6NllfdBAZVTUqgjxNgR` | `1X0xT…` |
| `Sauca Walka` (B, empty) | `1X28UnUkx0TaqcvvjowP1Pa2M45wPb4eu` | `1X0xT…` |

The canonical root is configurable as `VELOX_CLIPS_ROOT_ID` (default: Rap A
`1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`). Tree B is quarantined under
`_excluded/duplicates-20261209` and must never be used for new uploads. Run the
read-only audit and destination gate with:

```bash
scripts/with-velox-auth bash -c 'scripts/audit-drive-duplicates.sh /tmp/drive-duplicates.tsv'
# before submitting a clips job, prove the destination is inside the canonical root:
scripts/with-velox-auth scripts/validate-clips-destination.sh <folder_id>
# explicit root (for example the Garlasco subtree under Rap A):
scripts/with-velox-auth scripts/validate-clips-destination.sh --root 1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp 1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp
```

The gate resolves each node through `/api/drive/resolve-by-id`, walks the parent
chain up to the root and rejects the excluded Rap B branch. Exit codes: `0`
resolved/authorized, `2` usage, `3` outside root or excluded branch, `4`
resolution/API error. A folder under `Clips/Saggezza/Garlasco` is authorized
when the root is either Rap A or the Garlasco folder itself.

The same catalog is available in the operator console at `/admin` (Content Library → Asset Inspector). Use the UI when you want to browse or inspect interactively; use the API steps below when you need reproducible searches, exact IDs, transcript text, or machine-readable locations.

## 1. Search for clips

For semantic discovery, use the typed catalog CLI with a short query, ANN mode, and the media filters that fit the task. It loads the admin token through `with-velox-auth`; never read or print the secret file directly.

```bash
velox clips search --query "short topic query" --mode ann \
  --source youtube --limit 40
# the same envelope as the API, for machine consumption:
velox clips search --query "short topic query" --mode ann --limit 40 --json
```

Use a query describing the subject or scene, not a long paragraph. To find an exact source ID or a folder subtree use `--source-id` / `--folder-id` (see §2b and §2c). The raw endpoint remains `POST /api/media/search`; `velox clips search` is the supported operator path because it removes the `curl`/`jq` quoting that broke repeated discovery runs.

The operator inventory (`GET /api/assets/operator/assets`) supports filters such as `source`, `provider`, `media_type`, `lifecycle_state`, `asset_state`, `index_state`, `has_drive_file`, and `has_speech`. Results are paginated; follow `next_cursor` / `has_more` rather than assuming one page is complete. Search is a discovery aid: when a result matters, inspect its exact asset ID.

## 2. Inspect an asset and its text

Fetch the full operator inspection for each candidate. It includes asset identity and state, metadata, known locations, processing history, and current `text_tracks` (transcripts, translations, summaries, with timed cues when present).

```bash
velox clips get 'yt_<source-id>_<start>_<end>_v1' --json
```

For an exact source video, IDs commonly contain the YouTube ID (`yt_<11-character-id>_...`). A planner asset may instead have a `planner:` ID. Keep the full asset ID when moving from search to inspection or download; a source-video ID and a clip asset ID are not interchangeable.

Check `lifecycle_state` before use, then examine `locations` to understand whether the asset currently has a local file, Drive location, or another storage location. `has_local_file` and `has_drive_file` in the inventory are useful filters, but the detailed `locations` list is how to see the current recorded paths/URIs and Drive references. These can change after cleanup or reconciliation; do not rely on an old transcript, report, or guessed filesystem path.

To read the transcript, inspect `text_tracks` and choose the current track with the needed `text_kind` and language. The full text is in `text_content`; timestamped `cues` help locate a passage without first downloading the video. If the track is absent, the clip may not have a ready transcript; `has_speech=true` is a convenient inventory filter for transcript coverage.

## 2b. Which clips are assembly-ready

Every search hit carries the measured bitstream facts as top-level fields: `assembly_ready` (true/false; `null` means never measured), `assembly_ready_reason` (the same vocabulary as the final-job preflight: `off_gop_grid`, `source_gop_not_closed`, …), `extradata_sha256`, `has_b_frames`, `width`, `height`, `fps` and `duration_ms`. The facts come from the catalog row written at ingest time, not from a probe per request.

Filter without `ffprobe`:

```bash
velox clips search --query "matrimonio" --assembly-ready --limit 40
velox clips search --query "x" --source-id '<youtube_or_drive_id>' --json
velox clips search --folder-id '<drive_folder_id>' --recursive --assembly-ready --json
```

`assembly_ready=true` returns only certified rows; `false` returns measured non-ready rows; omitting the flag returns all. Unmeasured rows match neither boolean — unknown is not ready.

## 2c. What is inside a folder (and can I copy it?)

A folder enumeration is a filter, not a text search: `filters.folder_id` is accepted with an empty `query`, and `filters.recursive=true` returns the folder's own clips plus every descendant Drive folder. The hierarchy is stored in PostgreSQL as `media_folder_edges` (migration `022_media_folder_edges.sql`, folder ID → parent ID, with path as a readable label), written by the canonical clip commit and the destination resolver. The recursive predicate uses a cycle-safe `WITH RECURSIVE` CTE over non-trashed edges and keeps the legacy `clip_folders.folder_path` prefix fallback for rows that predate the edge table, so both new leaf folders and historical paths match. Both the lexical leg and the pgvector ANN/hybrid leg apply the same SQL predicate, so a hybrid answer cannot mix clips from outside the folder.

```bash
velox clips inspect-folder '<drive_folder_id>'
velox clips inspect-folder '<drive_folder_id>' --recursive --json
velox stock inspect-folder '<drive_folder_id>' --recursive --json
```

The command pages the same `POST /api/media/search` contract the render consumes (`limit 200`, `next_cursor`) and prints per-folder counts of certified / measured-non-ready / unmeasured clips plus the non-ready files with their actual reason (for example `off_gop_grid`). Pagination excludes the cumulative set of asset IDs already served in SQL before `LIMIT`, so a folder larger than the per-page maximum (`100` rows) still enumerates every asset without duplicates. The same membership holds with `mode=lexical`, `ann`, or `hybrid` and with `filters.assembly_ready=true`; the readiness filter scans forward past non-matching rows until the page is full.

Backfill/repair of the edge table is a repeatable operator command (dry-run by default):

```bash
./scripts/with-velox-auth ./scripts/velox ... # API path
# CLI backfill (preview then --apply):
./scripts/with-velox-auth env VELOX_MEDIA_POSTGRES_DSN=... bin/folderhierarchy --root 1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp
./scripts/with-velox-auth env VELOX_MEDIA_POSTGRES_DSN=... bin/folderhierarchy --root 1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp --apply
```

Every maintenance command that patches asset metadata must run through
`scripts/with-velox-media-env <command>` and must use the canonical PostgreSQL
writer. `bin/admin` enforces the same rule in Go (`cli.RequireMediaPostgres`):
a direct invocation with media PostgreSQL disabled or without a DSN fails
closed. `bin/admin media-backend-status` prints the selected backend and the
DSN host only — never credentials or a full DSN.

A zero result is reliable only when the folder is known and resolved; an unknown/uncovered hierarchy is reported as such. `velox clips inspect-folder 1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp --recursive --json` on the Garlasco subtree returns the root and all 107 non-empty leaf folders (for example `total: 1018` on 2026-12-17, `ready: 870`, `not_ready: 16`, `unmeasured: 132`).

## 2d. Is this clip about the episode?

A `final_job` preflight compares every intro/coda clip with the item title (`media_plan.intro`, `media_plan.post_segments`, `intro.clip_ids`, `outro.clip_ids`). The verdict is advisory by default and explicit when it cannot be measured:

- `CLIP_SEMANTIC_OFF_THEME` — warning with clip id, cosine similarity and theme when the similarity is below `VELOX_CLIP_SEMANTIC_MIN_SIMILARITY` (default `0.30`, clamped to `[0,1]`).
- `CLIP_SEMANTIC_NEGATIVE_TOPIC` — error when the clip's `metadata_json.negative_topics` (or legacy `negative_constraints`) names a topic the episode title mentions.
- `CLIP_SEMANTIC_UNMEASURED` — warning when the media PostgreSQL plane, the clip indexer embedding service, the clip text or the clip's text embedding is missing. A gate that cannot see the clip never reports a pass.
- `CLIP_SEMANTIC_THEME_MISSING` — warning when clips are bound but `item.title` is empty.

The similarity uses the clip's pinned `text` row in `media_embeddings` and the same embedding service that indexed it; results are cached per `(asset_id, brief hash)` and the check adds no probe. Warnings appear in the preflight JSON and in the `submit-and-poll.sh` summary; only negative topics block the submit.

```bash
VELOX_CLIP_SEMANTIC_MIN_SIMILARITY=0.35 refactored/scripts/submit-and-poll.sh payload.json progetto
```

## 3. Watch or listen to a clip

If the inspection shows a local file, the operator preview route streams that local file and supports byte ranges. It returns `no local file available` when only a remote location exists.

```bash
refactored/scripts/with-velox-auth bash -c '
ASSET_ID="yt_<source-id>_<start>_<end>_v1"
curl -fL "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/assets/operator/assets/${ASSET_ID}/preview" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -o /tmp/clip-preview.mp4
'
```

For a remote asset, download through the supported media download command when M2M credentials are configured:

```bash
velox download '<asset_id>' --m2m -o /tmp/clip-review.mp4
```

The equivalent M2M route is `GET /api/v1/media/assets/{id}/download` with a bearer token that has `media.read`. That route streams an ACTIVE asset from an available local, object-storage, or Drive location. Keep credentials in the existing M2M environment; do not put tokens in command history or documentation. The admin-token wrapper is for the operator endpoints above and should not be assumed to authorize M2M routes.

Inspect or play the downloaded file with the tools available on the host:

```bash
ffprobe -v error -show_format -show_streams /tmp/clip-review.mp4
ffplay -autoexit /tmp/clip-review.mp4
```

Use the transcript and cue times to seek to a passage, for example `ffplay -ss 00:01:23 /tmp/clip-review.mp4`. If `ffplay` is unavailable or no GUI/audio device is attached, use `ffprobe` for stream/duration checks and the transcript cues for content review, or pass the file to an available media viewer. Do not claim to have visually or audibly reviewed a clip based only on its title or transcript.

## 4. Keep locations and counts straight

- **Catalog asset:** a media record and stable asset ID. It may have one or more physical locations.
- **Local file:** a copy available on the service host or a configured workspace. A location URI may not exist on the agent's machine.
- **Drive file:** a remote copy. Use the Drive location returned by asset inspection, or the supported download route; do not construct a Drive URL from a filename.
- **Job input:** a payload or manifest under `ops/jobs/`. It names source URLs, segments, or asset IDs; it is not proof that a corresponding MP4 is in the repository.
- **Derived output:** a rendered episode or localized render, separate from its source clips. Check its owning job's `artifacts/` directory or job response.

When reporting clip totals, define the scope (source videos, asset IDs, B-roll, derived renders) and deduplicate by full asset ID. A search result count is not necessarily a complete inventory. For a full inventory, page through the operator list with explicit filters and record the query and time of the snapshot.

### 4b. "How many clips do we have for subject X?" — one command

Never answer this by eyeballing Drive or by an ANN query (both undercount). Use the
canonical counter, which reconciles every source and returns ONE number:

```bash
cd refactored
./scripts/with-velox-auth python3 ops/tools/clips_subject_count.py \
  --folder-id <DRIVE_ROOT_OF_SUBJECT> --name "Whack 100"
```

It prints, and cross-checks:

| source | what it is |
|---|---|
| **CLIP TOTALI** | indexed assets per source video id (the authoritative number) |
| CLIP in catalogo | rows reachable through `folder_id` (what a folder-scoped search returns) |
| CLIP su Drive | mp4 files under the subject root (recursive `drive-ls`) |
| CLIP indicizzate | operator inventory `index_state=INDEXED` |

Exit code 0 only when all four agree; otherwise it lists the per-video and per-folder
mismatch and the repair command.

Two traps this exists for (both seen in production on 2026-12-23):

1. **Stale folder hierarchy.** `POST /api/media/search` with `filters.folder_id` +
   `recursive` walks `media_folder_edges`. A subfolder created by a clip job without
   its parent edge is invisible to that search even though the rows exist. Fix:

   ```bash
   go run ./cmd/folderhierarchy --jobs-dir ops/jobs --root <ROOT> --apply
   ```

   (preview without `--apply`; it needs `PIPELINEGEN_MEDIA_POSTGRES_DSN`, present in
   `refactored/.env`).
2. **`folder_id` NULL on older batches.** Clips committed before the folder fields were
   threaded are indexed and on Drive but linked to no folder, so every folder-scoped
   count hides them. The counter reports them as "video fuori dalle cartelle". Repair is
   `bin/admin backfill-clip-folder-path --root <Clips root> --apply` (dry-run first).

Do not use `--skip-index` when you are about to quote a number to the user.

For the whole `Clips` tree (every subject at once) use the fleet pass instead of one call
per subject; it walks Drive once and prints a table with the verdict per subject:

```bash
./scripts/with-velox-auth python3 ops/tools/clips_fleet_count.py \
  --json-out /var/tmp/clipsfleet/fleet.json \
  --markdown-out ops/reports/clips-fleet-count-20261223.md
```

Note: `bin/admin drive-ls -recursive` has a hard 5-minute timeout and silently skips
the folders it did not reach (exit code non-zero). Walk the tree one top-level category
at a time in parallel and pass the merged listing with `--drive-ls-file`.

What the counter counts: `yt_*` clips (catalog = indexed = `.mp4` on Drive). Manual
legacy material (`clip_001.mp4` …) and non-clip assets (renders, `clip_drive` ingests,
`qa-*` stubs) are reported on separate lines and never compared. Files renamed by hand to
`<video> - <titolo>.mp4` are verified by Drive file id, so a rename never looks like a
missing clip.

Repair commands (all safe, dry-run first):

```bash
# clips on Drive with no catalog row -> Drive trash (reversible)
bin/admin clip-drive-orphan-cleanup --root <Clips root>          # then --apply
# clip whose published file was trashed while the row stayed ACTIVE
bin/admin restore-drive-files <drive-file-id>[,<drive-file-id>…]
# delete one clip row through the canonical outbox chain
bin/admin delete-clip-by-drive-file --asset-id <yt_…_v1>
```

Never edit `media_assets.folder_id` / Drive state by hand. Every 2026-12-23 divergence
was fixed with these commands; `clip-drive-orphan-cleanup` used to visit only a handful
of folders because `walkDriveTree` reused the BFS slice (`queue[:0]`) — fixed and
covered by a regression test.

## Upload a large artifact (>512 MB) to Drive

Long-form masters are 785–1065 MB and the MCP Drive connector refuses files above ~512 MB. Do not write a `/tmp` script or download the file locally to re-upload it by hand: use the canonical admin command, which streams the file through the same chunked/resumable uploader as the renderer.

```bash
cd refactored
bin/admin upload-drive-file \
  --file /var/tmp/pipelinegen/<artifact>.mp4 \
  --parent <folder_id> \
  --name "titolo.mp4" \
  --sha256 <hex> \
  --resume \
  --verify-md5 \
  --json
```

- `--sha256` is checked against the local bytes; when omitted the command computes and prints it.
- `--resume` uses the deterministic idempotency key (`filename + sha256`) with `ConflictSkip`: if Drive already holds the same bytes the command returns the existing `file_id` with `"reused": true` and performs no PUT.
- `--verify-md5` reads the Drive-side MD5 and fails when it differs from the local one. The JSON output is `{"file_id","name","size_bytes","sha256","md5","web_link","verified","reused"}`.
- The historical spelling `--input/--folder-id/--filename` still works; `--file/--parent/--name` are aliases.

## Visual treatment: extraction cuts are raw

`POST /api/clips/process` (payload `ExtractRequest`) **cuts only**. Its contract
has no effects field, and an `effects` key is rejected by the strict decoder.
The output is a clean cut with the original look.

When a clip needs a look (glitch, chromatic aberration, bloom, grid, plate):

- one existing clip: `POST /api/clips/render` with `{"source_asset_id": "<id>", "style_id": "fx-glitch"}`
  (catalog: `GET /api/clips/render/styles`);
- a long-form video: a `script.generate` payload with `output.render.effects`
  (see `docs/operations/script-generate-payload-schema.md`, section
  `output.render`). Stock-backed narration renders never receive clip effects.

A job folder produced by extraction therefore shows raw clips in Drive. That is
the contract, not a failed effect.

## 5. Batch clip editoriali: strumenti canonici (2026-12-16)

Tutti gli strumenti condivisi vivono in `ops/tools/`; le cartelle job contengono
solo dati (editorial, transcripts, sources, output) e wrapper minimi.

- **Discovery ultimi N video di un canale:** `python3 ops/tools/latest_channel_videos.py --channel <url> --limit N --out sources.json --group <g> --folder-id <id> --celebrity <nome> --path <path> [--lang it] [--require-date-order]`. Usa `--flat-playlist` solo per gli ID e poi i metadati completi per video; `--check sources.json` valida titoli non troncati, date `YYYYMMDD`, durate e ordine. Non usare `--flat-playlist` per titoli/date/durate.
- **Ricerca YouTube testuale (nuovi video non in catalogo):** `python3 ops/tools/youtube_search_videos.py --query "garlasco" --lang it --sort date --limit 40 --exclude-known --group garlasco --folder-id <id> --out sources.json`. Interroga yt-dlp (fallback API), scarta i video già presenti nei manifest dei job e nel catalogo (`velox clips search --source-id`), tiene traccia degli scarti (`rejected`) e scrive un manifest compatibile con il resto della pipeline. Output JSON con statistiche `returned`, `candidates_analyzed`, `known_manifest`, `known_catalog`, `duplicates`, `ignored_entities`, `partial`; exit 0 ok, 1/2/3 per errori/nessun risultato/input.
- **Trascrizioni:** `./scripts/with-velox-auth python3 ops/tools/clips_fetch_transcripts.py --job-dir ops/jobs/<job> [--retry-failed] [--fallback-audio] [--allow-translated]`. Preferisce sempre la traccia originale (`is_original: true`, nessun ordine fisso `it`→`en`); rispetta `expected_language` di `sources.json` (una traccia di lingua diversa viene messa in quarantena `.incompatible.json`, non usata come originale); salva `translated: true` solo con `--allow-translated` o in fallback etichettato; i fallimenti finiscono in `transcripts-index.json` con `error_class`, `attempts`, `http_status`, `retryable`. `--fallback-audio` scarica l'audio e usa il daemon Whisper (`whisper_asr`). Audit: `python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/<job>` (flag `incompatible_language`). Regola: mai selezionare clip da una traduzione se esiste l'originale.
- **Config del batch (CP-08):** i job nuovi hanno `batch.json` (`schema_version:1`, `batch_id`, `editorial`, `discovery`, `limits`, `copyright`, `verification`, `revision`) e **non** copiano `gen.py`/`submit.py` locali. `python3 ops/tools/clips_generate.py --job-dir <job> --dry-run` valida la config e il piano; `python3 ops/tools/clips_generate.py --job-dir <job>` scrive `editorial/plan.json`. I limiti canonici hook/micro sono ≤15 s e la `subfolder_name` del piano è `<prefix><video_id> - <titolo video>` (`limits.subfolder_prefix`), con `/` sostituito da `-`. Sono supportati anche i `sources.json` storici a gruppi con array paralleli `urls`/`titles`.
- **Descrizione vettoriale prima del submit:** `python3 ops/tools/clips_enrich_editorial.py --job-dir <job> [--dry-run] [--min-words 30]`. Riscrive `vector_description` negli editoriali usando canale/titolo del video, riassunto, frase vera della trascrizione e persone nominate; ogni segmento supera 30 parole. Eseguirlo **prima** del payload builder: il testo entra nel payload e viene indicizzato al commit, senza secondo ciclo `enrichclips` + reindex dopo la consegna. Senza trascrizione la frase non viene inventata: il testo dice esplicitamente che il titolo è l'unica fonte.
- **Builder payload/output:** `python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/<job> [--dry-run] [--validate-job]`. Limiti clip 40 s (o `max_clip`), hook/micro 15 s, minimo 4 s, applicati **dopo** l'arrotondamento `MM:SS` in modo fail-closed (nessun payload scritto se un segmento viola i limiti). Con `max_clip` configurato il limite vale per tutte le categorie (clip, hook, micro): un segmento più lungo fallisce la build invece di essere tollerato. `--validate-job` verifica durata dichiarata, limiti per categoria e risoluzione editoriale del payload; `speakers` per-item ha precedenza sul campo legacy di video, anche quando è `[]`. Gate di copertura attivo per i batch nuovi: override solo con `--allow-low-coverage --override-reason "<motivo>"`, registrato in `output/<batch>.coverage-override.json`. I batch già consegnati non vengono bloccati in rebuild.
- **Audit copertura:** `python3 ops/tools/clips_audit_coverage.py --job-dir ops/jobs/<job> --video-id <vid> --editorial <file>` (accetta anche output editoriali). Soglie e buckets documentati nel ticket 05; exit 1 se `COVERAGE_INSUFFICIENT`.
- **Aggiunta clip a video già processato (append):** `python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/<job> --video-id <vid> --append --editorial editorial/<gruppo>-<vid>-more.json --dry-run` (togliere `--dry-run` per scrivere). Numera gli ID da `max+1`, rifiuta sovrapposizioni > 2 s e topic duplicati (override esplicito `--allow-overlap`), scrive `output/<batch>-more.json`, `output/<gruppo>-<vid>.json` unito e `.base.json`. Usare una **nuova** idempotency key per il job append e la stessa `folder_id` + `subfolder_name`; se un job fallisce non risottomettere l'intero batch: contare gli asset già presenti e inviare solo il residuo.
- **Monitor dei job:** `./scripts/with-velox-auth python3 ops/tools/clips_wait.py --jobs-json ops/jobs/<job>/jobs.json --payload-dir ops/jobs/<job>/payloads --json-out wait-result.json [--timeout-s N] [--poll-s 15] [--resume]`. Timeout dinamico (`max(600, 2*(300+segmenti*15))`). Exit 0 = tutti `SUCCEEDED`, 1 = argomenti/errore o job `FAILED/CANCELLED`, 2 = timeout con job pending: riprendere con `--resume`, **non** risottomettere. Il checkpoint viene validato prima di usarlo (identità job/payload); un batch fallito non può diventare verde con `--resume`. L'output è line-buffered e flusha ogni aggiornamento anche quando stdout è rediretto su file.
- **Verifica consegna:** `./scripts/with-velox-auth python3 ops/tools/clips_verify.py --job-dir ops/jobs/<job> --drive --output-json verify-result.json [--inventory-scope batch_subset] [--allow-missing-copyright-receipt]`. Aggrega per cartella i job che condividono `folder_id` + `subfolder_name` (append), controlla job full, `/api/media/search` ricorsivo paginato, inventario `INDEXED`, `assembly_ready`, unicità asset e conteggio file Drive (`SKIPPED_DRIVE` non è verde). Riconcilia ogni segmento per chiave esatta `(video_id, start_sec, end_sec)` contro payload/result/asset (niente verdi per soli conteggi) e verifica la ricevuta copyright (`metadata.copyright_receipt`: profilo `copyright.v1`, policy, filtri video/audio applicati, SHA output == `content_hash`). Exit 0/1/2 (verde/mismatch/errore API). `--allow-missing-copyright-receipt` serve solo per l'audit storico di consegna: riporta gli asset legacy come `indeterminate` in `copyright_indeterminate`; non è un verde di trasformazione. `--inventory-scope batch_subset` separa gli asset circostanti legittimi dagli extra del batch.
- **Submit canonicale (CP-08):** `./scripts/with-velox-auth python3 ops/tools/clips_submit.py --job-dir <job> [--apply]`. Dry-run di default; le chiavi di idempotenza sono `SHA256(batch.json canonico + video + revision)` e i job già presenti non vengono risottomessi. Per `/api/clips/process` usare questo e `clips_wait.py`, **non** `submit-and-poll.sh` (che è per `script.generate` e rifiuta il campo `url`).
- **Finalizzazione ricevute (CP-07):** `./scripts/with-velox-auth python3 ops/tools/clips_finalize.py --job-dir <job> [--allow-reconstructed] [--apply]`. Legge i job result, deduplica gli asset, ricostruisce le ricevute `copyright.v1` usando la policy **reale** dei payload (non valori fissi) e produce `finalize-manifest.json` per `bin/admin patch-asset-metadata-batch`. `--apply` richiede `VELOX_FINALIZE_EXEC_APPLY=1`. Non usare helper Go one-off per ogni job. Se il server gira ancora su una build precedente a `c14b6c7bc` (wave CP), la ricevuta al commit non è garantita: controllare `make deploy-status` e usare il finalizzatore come rete di sicurezza; `--allow-missing-copyright-receipt` resta vietato in produzione.
- **Cue e validazione editoriale:** `python3 ops/tools/clip_cues.py --transcript <file> range MM:SS-MM:SS [--contained]`, `find "frase"`, `around MM:SS --window 15`, `validate-editorial <editorial.json>`. I range usano l'overlap (non serve che la cue sia tutta dentro); senza `:` i valori sono secondi.

### Quoting sicuro con `with-velox-auth`

- Preferire file di script o comandi diretti: `./scripts/with-velox-auth python3 ops/tools/<tool>.py ...` oppure `./scripts/with-velox-auth bash ops/jobs/<job>/script.sh`.
- Per uno snippet breve usare `python3 -c '...'` con quote singole esterne: `./scripts/with-velox-auth python3 -c 'import os; print(bool(os.environ["VELOX_ADMIN_TOKEN"]))'`.
- **Vietato** il pattern `with-velox-auth bash -c '... python3 - <<'"'"'PY'"'"' ...'` su più livelli, soprattutto con f-string contenenti quote o backslash: il quote stripping e il `SyntaxError: f-string expression part cannot include a backslash` sono già costati debug in sessione. Se serve un heredoc, scrivere un file temporaneo o uno script nel job e invocarlo; non mettere backslash in espressioni f-string dentro heredoc (usare variabili intermedie o `.format()`).

## Endpoint reference

| Task | Endpoint / command | Notes |
| --- | --- | --- |
| Semantic discovery | `POST /api/media/search` | Admin API; short query, `mode: ann`, suitable filters. |
| Typed discovery | `velox clips search --query TEXT --assembly-ready --json` | Same route; adds `assembly_ready`, `assembly_ready_reason`, `extradata_sha256`, `has_b_frames`, `fps`, `duration_ms` at the top level. |
| Inspect one clip | `velox clips get <asset_id> --json` | Flat operator read model; no `jq`/quoting in the operational path. |
| Enumerate a folder | `velox stock inspect-folder <folder_id> [--recursive] [--json]` | `filters.folder_id` (+ `recursive`); per-folder readiness counts, no `ffprobe`. |
| Text/ID inventory | `GET /api/assets/operator/assets` | Admin API; search and filter; cursor-paginated. |
| Inspect one asset | `GET /api/assets/operator/assets/{id}` | Admin API; includes locations and current text tracks. |
| Preview a local file | `GET /api/assets/operator/assets/{id}/preview` | Admin API; local location only. |
| Download an asset | `velox download {id} --m2m -o FILE` | M2M credentials with `media.read`; route is `GET /api/v1/media/assets/{id}/download`. |
