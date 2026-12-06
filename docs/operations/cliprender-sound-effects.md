# ClipRender — sound effects (`audio.sound_effects`)

ClipRender accepts short foley cues in the render request and mixes them into
the clip audio before rendering. Before this field the renderer only copied the
source audio stream, so SFX could only be added with a post-render ffmpeg pass
(the v2 demo files `23_sfx_whoosh_on_leak` / `24_sfx_wind_on_leak`).

## Payload

```json
{
  "source_asset_id": "clip:...",
  "audio": {
    "mode": "copy_if_compatible",
    "sound_effects": [
      { "asset_id": "1T7TJuqrwtvR3se1nlvY2k19lA5zAOODs", "at_ms": 8000, "duration_ms": 300, "gain_db": -3 },
      { "at_ms": 500, "duration_ms": 300, "gain_db": -6 }
    ]
  }
}
```

| Field | Meaning |
| --- | --- |
| `asset_id` | Indexed `sound_effect` media asset. Omit it to let ClipRender pick a deterministic random entry from the indexed library. |
| `at_ms` | Cue start on the clip timeline. Default `0`. |
| `duration_ms` | Cue length. Default `300`; values above `300` are rejected, not clamped. |
| `gain_db` | Cue gain in `[-60, 0]`; `0` is unity. |

At most `8` cues per request. A cue window must fit inside the clip duration
(`at_ms + duration_ms <= duration_ms` of the source), otherwise the job fails
before rendering.

## Random selection

An omitted `asset_id` is resolved during `Normalize()` from a curated pool of
indexed whoosh/SFX assets. The pick is a SHA-256 of
`source_asset_id | cue_index | at_ms | duration_ms | gain_db`, so:

- the same request always renders the same cue;
- the cache/render fingerprint is stable (the resolved id is part of the
  request identity);
- two cues in the same request can select different assets.

The pool is intentionally explicit (`internal/capabilities/cliprender/sound_effect.go`)
rather than a live search query, so a retry never depends on which rows the
search ranked first at render time.

## How the mix is applied

The worker materializes each cue, mixes it into a derived source file with
ffmpeg (`amix`, `adelay`, `volume`, `alimiter`), then uploads that artifact to
the object store under its SHA-256. The sealed plan names the derived source,
so RenderingGen fetches exactly the mixed bytes and still copies the audio
stream. No post-render remux or second certification pass is involved; video is
copied unchanged.

The derived source is sealed with the plan, and the plan's `audio.sound_effects`
block records the resolved asset ids, digests, windows and gains, so an auditor
can prove which cues were mixed.

## Failure modes

- Unknown/absent SFX asset → the job fails while materializing the cue.
- `duration_ms > 300`, negative `at_ms`, positive/NaN gain, or more than 8
  cues → `400` at the request boundary.
- Cue window outside the clip → the job fails before compiling the plan.
- Source without an audio stream → ffmpeg fails the mix; the render is never
  certified.
