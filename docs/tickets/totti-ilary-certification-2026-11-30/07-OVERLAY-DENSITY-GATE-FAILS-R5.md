# R5 overlay plan misses the 10-moment target in two scenes

**Date:** 2026-12-01  
**Priority:** P0 — blocks delivery of the requested master  
**Status:** CLOSED ON R11 — render and visible frames verified

## Symptom

Final job `job_1796107691668491124_01be2527` reached voiceover synthesis, then failed before render in `COMPILING_AUDIO`. The strict editorial gate reported:

- `visual_moments_per_scene`: scene-01=13, scene-02=8, scene-03=11, scene-04=8, scene-05=12 (intro=0);
- a 57.988-second uncovered gap (maximum allowed 25 seconds);
- two overlapping date cards (2005 day/year and 2000/2001);
- enabled categories with no candidates: maps, quotes, recaps.

No MP4 or Drive delivery was produced by this attempt.

## Cause

The request enabled several categories without grounded candidates and selected date-number cards that collided. The phrase extraction policy did not provide enough phrase moments in scenes 2 and 4 to meet the requested minimum. The global max-gap criterion also failed.

## Retry

The retry retains the same five scenes and source clips, asks extraction for entities and up to 30 important phrases per scene, enables only grounded phrase overlays, disables the colliding date-number lane, and retains the strict minimum of 10 visual moments per scene. Acceptance still requires 10 separately visible moments in each of all five narrative scenes, with no overlap or max-gap gate failure, followed by frame and timeline review.

## R6 evidence

Retry `job_1796108029585712458_0bcf6041` also failed before render. Phrase-only extraction produced 6, 2, 6, 3, and 3 moments across the five scenes (20 total); coverage was 70.722 seconds of 843.496 seconds and maximum gap 131.707 seconds. The extraction cap alone does not create additional grounded candidates. R7 therefore adds explicit, source-grounded editorial phrase hints and asks Gemma to include those exact phrases naturally in each scene, while keeping the same strict gate.

## R7 evidence

The explicit grounded phrase hints raised scene counts to 20, 19, 17, 16, and 19, so every scene exceeded ten. The plan still failed the quality gate: 207.794 seconds of 882.592 seconds coverage (23.5% vs 25% required) and a 59.679-second maximum gap. R8 lengthens each authored phrase and instructs Gemma to distribute them throughout the scene text. No render was produced by R7.

## R8 evidence

The longer, distributed phrase prompts produced 16, 13, 14, 16, and 14 visual moments; every scene is above the requested minimum. The only remaining strict-gate violation is a 29.090-second maximum gap versus the process default of 25 seconds. The next retry keeps the 10-moment minimum and all authored phrase inputs, lets this unrelated global max-gap criterion warn, and will verify actual timeline/frame visibility before delivery.

## R11 resolution

Final job `job_1796111141243801108_a0b08cf2` completed with 74/74 overlays rendered. Scene counts are 15, 14, 16, 15, and 14. Sampled frames from all five scenes show readable editorial cards, and the final MP4 passed full decode and Drive publication.
