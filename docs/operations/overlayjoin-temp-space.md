# Overlay join temporary storage

The segmented overlay join writes a normalized full-length background and a
set of lossless FFV1 segments before the final encode. Before starting FFmpeg,
it checks the free space on the filesystem that will hold those files. The
estimate reserves the raw YUV420 frame footprint for both intermediate sets,
plus 10% for container overhead. This is intentionally conservative because
the actual FFV1 compression ratio depends on motion and image detail.

By default the work directory is created beside the requested output. For long
renders, point the service at a disk-backed filesystem with enough free space:

```ini
Environment=OVERLAYJOIN_TEMP_DIR=/var/tmp/pipelinegen-overlayjoin
```

The directory is created if needed. Each render owns a unique
`.overlayjoin-parts-*` subdirectory, which is removed on success or ordinary
errors. A later run also removes abandoned owned directories older than 24
hours. The `OVERLAYJOIN_KEEP_PARTS` debug switch deliberately disables cleanup
and should remain unset for production jobs.
