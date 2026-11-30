# Overlay join temporary storage

The segmented overlay join writes compressed canonical H.264 MP4 segments and
packet-concatenates them into the final video. When a real background asset is
provided, it is normalized once into a short 15-second loop; black/color
backgrounds are generated per segment and do not create a full-length
intermediate. The join does not stage FFV1 video.

Before starting FFmpeg, the join estimates two compressed video copies at
6 Mbit/s, adds 20% headroom and a fixed 64 MiB for audio/container overhead,
then compares that estimate with free space. This is a conservative planning
estimate, not a codec guarantee: the actual bitrate may vary with content.
Errors report the selected work root, required bytes and available bytes.

The server and worker use one persistent root from `StorageConfig.TempPath()`.
The repository systemd drop-ins configure both `VELOX_TEMP_DIR` (the
application contract) and `TMPDIR` (legacy Go callers) as
`/var/tmp/pipelinegen`. `OVERLAYJOIN_TEMP_DIR` remains an explicit override for
isolated operations; application wiring passes the configured root directly.

Each render owns a unique `.overlayjoin-parts-*` directory under the run's
join workspace, which is removed on success or ordinary errors. The runner
removes its run directory after a join failure and removes abandoned run
workspaces older than 24 hours. The `OVERLAYJOIN_KEEP_PARTS` debug switch
deliberately disables intermediate cleanup and should remain unset for
production jobs.
