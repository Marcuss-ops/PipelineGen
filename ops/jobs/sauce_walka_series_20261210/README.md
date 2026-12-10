# Sauce Walka trilogy — 2026-12-10

Three English longform cuts in the same visual/audio language as the Totti
r11 job. Episode 1 is the extended arrest cut (r5) and lives in
`../sauce_walka_rappers_react_20261210/`; episodes 2 and 3 are built here.

## Shared shape

- 8 short intro clips, each followed by one 45-word comment
- 17 narrated chapters (100 words) + 17 full clips with original audio
- 17 closing passages at 125 words each (target: at least 10 minutes)
- 67 segments, 25 distinct clips, 4.185 target words per episode
- Glitch `amount 0.12`, `seed 7`; Totti grid `#9B8CD8` 96 px / 1 px / 0.07
- `random_sfx_on_clip_start: true`; BGM `bgm4` at −26 dB with ducking
- Burn-in subtitles `inter_bold`, stroke `#5B2BD9`; voice `Velox Max`, `en`

## Episodes

| # | Title | Payload | Clips | Est. |
|---|---|---|---|---|
| 1 | Rappers React To Sauce Walka's Arrest (Extended) | `../sauce_walka_rappers_react_20261210/payloads/sauce-walka-rappers-react-20261210-r5.generate.json` | 25 | ~42,5 min |
| 2 | Sauce Walka: The Story Before The Arrest | `payloads/sauce-walka-story-before-arrest-20261210.generate.json` | 25 | ~41,8 min |
| 3 | The Sauce Factory: Cases And Fallout | `payloads/sauce-walka-factory-cases-20261210.generate.json` | 25 | ~42,2 min |

Episode 1 uses the original 20 certified clips plus five new chapters:
the iCloud warrant, the call to another pimp, the TSF criminal-organization
classification, the pink Cybertruck tow, and the lawyer/jail-call segment.
The epilogue moves from 40 to 125 words per passage.

Episode 2 follows the career arc from Houston in 1991 through TSF, the
GoYayo feud, Bran Bran, the FBI episode, OnlyFans, Memphis 2025 and the Drake
tension. Episode 3 is the case file: indictment, evidence, witnesses, the
Sauce Lean/Cash Out comparisons, the arrest and the fallout.

## Clip certification

Every clip was checked against
`GET /api/assets/operator/assets/{id}`: `assembly_ready=true`,
`index_state=INDEXED`, `has_drive_file=true`, and the declared duration
matches the catalog. The builder also rejects overlapping source windows
inside an episode.

## Build

```bash
scripts/with-velox-auth python3 ops/jobs/sauce_walka_series_20261210/build_series.py --verify
```

## Submission

Use `scripts/submit-and-poll.sh` with `--allow-server-revision` after
`VELOX_PREFLIGHT_ONLY=1`. The longform lane has capacity 1, so the jobs
queue behind each other.
