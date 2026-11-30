# Overlay join temporary storage

The segmented overlay join writes lossless FFV1 segments before the final
encode. A real video background is normalized once; a color/black background
is generated per segment and does not need a full-length intermediate. Before
starting FFmpeg, the join estimates staging as 10% of raw YUV420 bytes plus 25%
headroom, then compares that estimate with free space. This is a planning
estimate, not a codec guarantee: actual FFV1 size depends on motion and detail.

The PipelineGen systemd drop-in moves both Go temporary paths and overlay join
intermediates to `/var/tmp`:

```ini
Environment=TMPDIR=/var/tmp
Environment=OVERLAYJOIN_TEMP_DIR=/var/tmp/pipelinegen-overlayjoin
```

The repository's `scripts/systemd/install.sh` installs this drop-in. The
intermediate directory is created if needed. Each render owns a unique
`.overlayjoin-parts-*` subdirectory, which is removed on success or ordinary
errors. A later run also removes abandoned owned directories older than 24
hours. The `OVERLAYJOIN_KEEP_PARTS` debug switch deliberately disables cleanup
and should remain unset for production jobs.
