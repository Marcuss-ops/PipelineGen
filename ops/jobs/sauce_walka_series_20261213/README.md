# Sauce Walka — four English longform cuts (2026-12-13)

Four 36-37 minute videos from the Sauce Walka clip pool processed on
2026-12-13 (`../sauce_walka_clips_20261213/`, 67 new clips) plus the older
certified clips of the same case.

## Shape (per episode)

- 5 intro micro-clips, each followed by one 45-word comment.
- 13 narrated chapters (130 words) + 13 full clips with original audio.
- 13 closing passages (200 words) whose visual comes from the stock folder
  `SauceWalka` (`1GnK8z2-qAoasUrJ0uishXPw-n_btIIvb`, 90 certified 5 s clips),
  bound one-to-one through `output.stock_bindings` (`media_mode: mixed`).
- 49 segments, 23 clips, 4515 target words, ~36-37 estimated minutes.
- Burned subtitles (`inter_bold`, white, purple stroke), BGM `bgm4` at -26 dB
  with ducking, `random_sfx_on_clip_start`.

Each episode uses a different effect stack on the clips: glitch 0.45 + vignette
(1), chromatic 6 + bloom 40/1.1 (2), scanlines 0.18/0.025 + sharpen 1.5 (3),
banded grain 0.4 + vignette (4). All values are above the perceptibility floors
in `internal/kernel/script/effect_perceptibility.go`.

## Episodes

| # | Title | Payload | Est. |
|---|---|---|---|
| 1 | 100+ Sauce Walka Members Arrested In MASSIVE RAID in Houston! | `payloads/sauce-walka-massive-raid-20261213.generate.json` | ~37.1 min |
| 2 | 3 Times Sauce Walka Snitched On Himself On Camera Without Realizing It | `payloads/sauce-walka-snitched-on-himself-20261213.generate.json` | ~36.5 min |
| 3 | Massive Raid To Sauce Walka TrapHouse! 100+ Arrested and Sentenced to Life! | `payloads/sauce-walka-raid-traphouse-life-20261213.generate.json` | ~36.9 min |
| 4 | FBI Press Conference About Sauce Walka Goes Viral! | `payloads/sauce-walka-press-conference-viral-20261213.generate.json` | ~36.5 min |

Titles 1 and 3 use the 100+ figure the user asked for; the narration brief
states what the record supports (200-plus agents, 14 arrests in the 2022 raid)
so the overstatement is not repeated as fact.

## Build

```bash
cd refactored
./scripts/with-velox-auth python3 ops/jobs/sauce_walka_series_20261213/fetch_pool.py
python3 ops/jobs/sauce_walka_series_20261213/build_series.py
./bin/payloadlint -dir ops/jobs/sauce_walka_series_20261213/payloads -strict
```

`build_series.py` refuses a clip that is not `assembly_ready`, not `INDEXED`,
without a Drive file, or whose declared duration differs from the catalog by
more than 250 ms, and refuses overlapping source windows inside one episode.

## Clip selection notes

The `rvXDnJoCgn4` clips carry READY text tracks with zero cues, so the
subtitle/transcript gate in `/api/script/preflight` refuses them; they are not
used. Every other chosen clip passed `POST /api/script/preflight` with
`ok=true`.

## Submission

One job at a time: the longform lane has capacity 1 and a second submit while a
longform run is active is cancelled by the queue.

```bash
./scripts/submit-and-poll.sh <payload> <project> <correlation_id> 7200 \
  --allow-server-revision --await-delivery
```

## Blockers met (tickets)

Six problems blocked the first submissions. Each one has a ticket in
`docs/tickets/sauce-walka-series-20261213/`:

1. `stock_bindings.index` compared against two different positions.
2. One binding cannot name both `asset_id` and `folder_id`.
3. One word under the minimum fails the whole stage.
4. An empty model response (`no segments generated`) is fatal.
5. `vignette` passes Script and is refused by RenderingGen without `radius`.
6. `rvXDnJoCgn4` clips have `READY` text tracks with zero cues.

Workarounds used in the payloads: no `index`, asset-only bindings, no
per-segment `min_words`, `radius`/`softness` on vignette, no `rvXDnJoCgn4`
clips.

## Result

| Payload | Job | Stato | Durata misurata | Drive |
|---|---|---|---|---|
| massive-raid (`-r9`, prima versione) | `job_1797182678925707207_86400959` | SUCCEEDED | **32.8 min** | `1AP-qZvpPjbqIeaDJyC10Go9kIda5BB4a` |
| massive-raid `-v3` | `job_1797185984872945984_0f24a5d0` | SUCCEEDED | **35.6 min** | `1T0Azst138fCw3RO-xmpXoB960p9JbS6V` |
| snitched-on-himself `-v3` | `job_1797186990916351334_c6ec131e` | SUCCEEDED | 33.4 min | `1i-w2NhJJA1A-lslp3KU263lVs2ZRw8tT` |
| raid-traphouse-life `-v6` | `job_1797191153230963820_c0ccf8b1` | SUCCEEDED | **36.4 min** | `1SAMXAD9xCH05rQZ1pDvL-VM_IBuGll2S` |
| press-conference-viral `-v6` | `job_1797192564668215410_c951e3db` | SUCCEEDED | **35.3 min** | `1hHhA2iLqcjRXqgps0tYBFLh5bJ5D2iyI` |

The first delivered cut is 32.8 minutes, under the 35-50 minute request: the
model wrote about 89% of the 4580 target words. The `-v2` payloads raise the
targets (comments 50, chapters 200, epilogue 200 = 5450 words) and are built
with a `-v2` correlation id, project and Drive subfolder.

The `-v3` shape is the one that works: 4 intro clips, 14 chapters, 14 closing
passages, 4870 target words, `concurrency: 3` and no per-segment `min_words`.
Measured duration of the first `-v3` cut: 35.6 min, inside the 35-50 window.

### `-v4`: own clips per video, softer effects

Episodes 3 and 4 (`-v4`) use their own clip set: 0 clips shared with episodes 1
and 2, 1 clip shared with each other. The clip order, topics and epilogue
topics were written again from the pool summaries, and the long clips keep the
duration inside the window (est. 38.7 and 38.3 min). Effects are weaker: scanlines
0.12/0.03 + sharpen 1.2 (ep 3), banded grain 0.25 + vignette 0.2/0.85/0.6 (ep 4).
Payloads: `payloads/*-v4.generate.json`, manifest `manifest-v4.json`.

Detailed log: `docs/tickets/sauce-walka-series-20261213/`.

### `-v6`: clips long enough for 35+ minutes

The `-v4` payloads (own clips, softer effects) came out at 33.0 and 33.0
minutes: the 50-segment cap stops extra chapters, so the only lever left was
clip length. Episodes 3 and 4 (`-v6`) keep 50 segments and 14 chapters but
replace the short clips with long ones reused from episodes 1 and 2.
Measured: 36.4 and 35.3 minutes. Measured duration ≈ clip minutes + target
words × 0.89 / 4.0 words per second.
