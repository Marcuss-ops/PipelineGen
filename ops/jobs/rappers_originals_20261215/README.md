# Rappers originals 2026-12-15 — clip extraction batch

Source list: original interviews from the user's pasted text (Rap clips subfolder, Rap root `1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`).
Per video: 1 subfolder `20261215-clips-<video_id> - <title>` in the artist folder, 3 main clips (max 40s) + 2 hooks (max 15s) + 1 micro clip = 6 segments.
Transcripts: English (`en`) fetched first, 12/12 ok. First fetch returned Italian auto-translations; those files were deleted and refetched in English.
Jobs submitted one at a time with poll to terminal state. Final poll: 12/12 SUCCEEDED. Drive verify: 72/72 mp4 found (6 per artist folder).

| group | video_id | job_id | status | mp4 in Drive |
|---|---|---|---|---|
| thfbayzoo | VW1ENt8HNtE | job_1797362090152805371_683cd4cc | SUCCEEDED | 6 |
| fbgduck | Kb-gzTMoTG8 | job_1797364221412064098_e70052ad | SUCCEEDED | 6 |
| liljeff | oB3-VjWWIc0 | job_1797364557090246837_ca4f20c4 | SUCCEEDED | 6 |
| lilscoom | 5XKxBaGJBWs | job_1797364937443821963_3c7076ea | SUCCEEDED | 6 |
| tj800 | p5hzpRqBz-w | job_1797365264849113965_1db90da0 | SUCCEEDED | 6 |
| q50 | TN8FUl2pXXI | job_1797365469270689254_14e93f87 | SUCCEEDED | 6 |
| breezy600 | AIc-V6pUPVA | job_1797365898668193021_af187832 | SUCCEEDED | 6 |
| kanye | zOHhaMvk-XM | job_1797366353811490155_50346c8b | SUCCEEDED | 6 |
| dmx | pkvBf5Gh8J0 | job_1797366607580467496_57654490 | SUCCEEDED | 6 |
| mo3 | _lj85CFDLPE | job_1797366708411976120_ff4bb7d4 | SUCCEEDED | 6 |
| foolio | GbHqF-pxBOg | job_1797367088492437656_00066bc5 | SUCCEEDED | 6 |
| kingvon | 3pwR26nP97Y | job_1797367620123216350_a3aaeb7d | SUCCEEDED | 6 |

## Artist folders (under Rap root)

New folders created 2026-12-15: THF Bayzoo `1H1hJmkHvgfYeXE2ZGd_XXhDDr-AOBkMd`, FBG Duck `1CR_ODNwoJ0AqZ6_OwN4YIzH_cVNeQzRI`, Bloodhound Lil Jeff `1kyqOEbnwe-CGbMVR0Dw30WdSIk61Hsyw`, Lil Scoom89 `1vsfSlLT0rP-wYS_agnVk0tb71IOxZ3v8`, 800 TJ `1Caluo7y-bZSo5dRIh87lfV9m0-vI4Xai`, Bloodhound Q50 `10Cs-buoulbWoX2R6esasO3COkOIYzuI_`, 600 Breezy `1O4Ik1iufhDj5tKhSj8Ms5UJc9GnrD2Wx`, Mo3 `1eAkE8DbFMEYAWWBzB246Ujdqm_EwSBon`, Julio Foolio `1dlaRq2xmVZ99LrnhjyojDhB5LAN1xFLl`, King Von `14Eec-sgnO9i83svQr2TGHTusKhs7NB6b`.
Existing folders reused: Kanye West `1C6W6-wGV-nAgdA_Hwsazaa-4FQ1bYlNx`, DMX `1bArLbjiDy_taAJ4QfaA5xjxEDXYcR1Sb`.

## Notes and exclusions

- Kanye Sway video `S78tT_YxF_c` excluded: no transcript available (HTTP 404). Replaced with Breakfast Club classic `zOHhaMvk-XM`.
- THF Bayzoo video is 3h13m (2 GB download); its poll timed out in the runner script (not a failure). A later server check showed SUCCEEDED, 6 mp4 in Drive.
- Rico Recklezz folder `1G7pIit0WxnCPwvHwQi17nDnisTWIA7IY` and Takeoff folder `1xlbPPx0E7s5zGyBi3AgqxhrEC4vJr9m1` were created, but no video was processed for them in this batch. Process later only if requested.
- Builder warnings were only hook trims inside the 15s limit.
- Payload recheck before submit: 12 payloads, 72 segments, 0 out of limit.
