# Gemma returns an epilogue below its minimum word count

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-10) — minimo esplicito hard e `required_facts` verificati pre-TTS.
**Evidenza:** `go test ./internal/capabilities/scripts/usecase/gencore/ -run 'Epilogue|RequiredFacts' -count=1` → PASS; `TestValidateSegmentTexts_EpilogueExplicitMinimumIsHard`, `TestValidateSegmentTexts_RequiredFactsMustAppear`.

**Priority:** P2
**Area:** Gemma scene-text generation and word-budget validation
**Observed:** 2026-12-03
**Job:** `job_1796308028117439827_e657ec50` (v6)

## Reproduction on the long-coda retry (2026-12-03)

- Contorno long-coda v2 (`job_1796329227693643665_877ec052`) requested 750
  words per epilogue scene, with a requested minimum of 700. After the first
  attempt's TTS language-gate failure, retry attempt 2 failed at
  `epilogo-finale-1`: Gemma did not produce a valid paragraph even at the
  validator's effective 450-word floor. The job terminated before render.
- This confirms the model cannot be relied on to produce a 700–850-word
  paragraph for a single epilogue scene. The editorial duration should be
  achieved with multiple shorter scenes at the end, each with a validated
  range the model can satisfy.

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
