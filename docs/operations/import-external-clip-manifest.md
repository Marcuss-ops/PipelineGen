# Import an external Drive clip batch

Use `admin import-clip-manifest` when a batch already exists in Drive and its
`clips.json` carries canonical clip IDs, topics, summaries, source timestamps,
speaker data, and timed transcription. The importer lists every Drive page,
requires a one-to-one filename match for the full manifest, downloads and
measures each MP4, computes SHA-256, and commits the asset and Drive location
through the canonical PostgreSQL writer. The commit emits the normal indexing
outbox event, so existing assets are re-indexed as well as missing assets being
created.

The default invocation is a read-only plan. `--apply` is required to download
files and write to the media catalog.

```bash
set -a
. ./.env
set +a
scripts/with-velox-auth go run ./cmd/admin import-clip-manifest \
  --manifest /path/to/clips.json \
  --drive-folder-id DRIVE_FOLDER_ID

scripts/with-velox-auth go run ./cmd/admin import-clip-manifest \
  --manifest /path/to/clips.json \
  --drive-folder-id DRIVE_FOLDER_ID \
  --apply
```

The importer fails before writing if a manifest ID is invalid, a Drive filename
is ambiguous or missing, a file has no measured size, or a source timestamp is
invalid. Re-running an applied import refreshes the local copy, SHA-256, Drive
file size, manifest metadata, and indexing request for each clip.
