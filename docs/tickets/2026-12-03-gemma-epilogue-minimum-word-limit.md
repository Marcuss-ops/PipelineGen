# Gemma returns an epilogue below its minimum word count

**Status:** OPEN  
**Priority:** P2  
**Area:** Gemma scene-text generation and word-budget validation  
**Observed:** 2026-12-03  
**Job:** `job_1796308028117439827_e657ec50` (v6)

## Problem

The v6 payload required each of the three epilogue scenes to contain 55–85
words. The third epilogue contains only 46 words. It also omits the useful
procedural detail in its source brief: the reported 17 December hearing for
the other four positions. The short result is generic and does not fulfill
the requested closing beat.

## Evidence

Word counts from the delivered v6 `script.json`:

| Scene | Required | Actual |
| --- | ---: | ---: |
| `epilogo-finale-1` | 55–85 | 58 |
| `epilogo-finale-2` | 55–85 | 57 |
| `epilogo-finale-3` | 55–85 | 46 |

The third scene's source brief asks for the procedural update attributed to
the 2 December 2026 report. The payload also states that the report gives 17
December as the hearing date for the other four positions.

Source files:

- `ops/jobs/gratteri_longform_20261203/gratteri-de-gennaro-listenability-chromatic-aberration-v6.generate.json`
- `ops/jobs/gratteri_longform_20261203/gratteri-de-gennaro-listenability-chromatic-aberration-v6.script.json`

## Expected behavior

Every generated epilogue must satisfy its explicit word range and preserve the
required factual beat from its source brief with attribution. If the model
cannot do so, generation should retry or fail before TTS and rendering.

## Acceptance criteria

- All three epilogues contain 55–85 words under the canonical word counter.
- The final epilogue states the reported 17 December hearing date and
  attributes it to the cited 2 December report, without implying an outcome.
- The accepted script JSON and rendered voiceover use the same validated text.
