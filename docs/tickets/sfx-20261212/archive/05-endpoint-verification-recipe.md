
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 05 — Verifying overlay SFX end-to-end (short, low-cost recipe)

Status: DONE (recipe) — evidence below
Date: 2026-12-12
Area: verification / script.generate

## What the overlay lane must prove

1. Images and entities produce visual moments even with a clip source.
2. Each image/entity moment gets an SFX cue of **300 ms** (policy default and
   hard cap `MaxEntranceSFXDurationMS=300`).
3. A dead catalog row cannot fail the run (substitution path).
4. The cue is audible on the master audio, and silent right after.

## Cheap verification (no long render)

The overlay plan compiles **before** rendering, so the cheapest proof is the
server log line, not a finished MP4:

```bash
journalctl -u pipelinegen --since "10 min ago" --no-pager |
  grep "overlay plan compiled"
```

Evidence from this session (52 s clip, images + entities enabled, fixed SFX on
`images/entities/phrases/clips` pointing at the two live assets):

```text
run_id=run_6a705a3b-… scenes=2 items=2 effective_visual_moments=4 sfx_cues=2
```

That is the end-to-end data path: DB catalog → projection (300 ms) →
resolved live assets → cue attached to each overlay group.

To run the same check on a fresh host:

1. Certify one clip (ticket 02).
2. Preflight the payload:
   ```bash
   VELOX_SKIP_LOCAL_PREFLIGHT=1 VELOX_PREFLIGHT_ONLY=1 \
     scripts/with-velox-auth bash -c \
     'scripts/submit-and-poll.sh /var/tmp/sfx-images-entities.json \
       sfx-images-entities-20261212 preflight-ie-1 30'
   ```
   Expected `"ok":true`.
3. Submit **without** waiting for a full render if the host renders in software:
   the plan line above is written within seconds; stop the render afterwards.
4. Read `sfx_cues` in the log line: it must be > 0 and equal the number of
   overlay moments that have an SFX group enabled.

## Audibility (the part a log cannot prove)

Run the existing audio e2e test (muscles + ffmpeg required):

```bash
cd refactored
go test ./internal/capabilities/scripts/ -run TestListenGateOverlaySFXAudibleOnMaster -count=1 -v
```

Pinned expectations, already green in this session:

- peak of the cue window ≈ **−14 dB** on the master;
- cue length exactly **300 ms**;
- silence in `[2.6, 2.9) s` right after the cue.

## Caveats learned here

- `output.render.enabled=false` short-circuits overlay planning:
  `items: 0`, `sfx_cues: 0`, even with all categories enabled. Use render
  enabled for plan-level verification.
- `render.overlays_only=true` on a 52 s clip costs ~239 frames; on this host the
  software backend stalls (ticket 04). Prefer plan-line verification + the e2e
  audio test for routine checks.
- `media_mode=clip_only` only acquires **entity** images
  (`IMAGES_ENTITY_ONLY_IN_MEDIA_MODE` warning); generic scene images need a
  different media mode.
- `RequireDriveLink` is hardcoded true in the runtime: a clip without a Drive
  binding fails `NORMALIZING` even when local bytes and facts are perfect
  (ticket 02).
