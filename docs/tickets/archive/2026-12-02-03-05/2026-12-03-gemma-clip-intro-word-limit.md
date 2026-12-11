# Gemma exceeds the clip-introduction word limit

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-10) — risolto dal contratto word-budget SSOT di `structural-fixes-2026-12-03/06`.
**Evidenza:** `go test ./internal/capabilities/scripts/usecase/gencore/ -run 'ClipIntro|TwentyThree' -count=1` → PASS, incluso il fixture a 23 intro; `TestValidateSegmentTexts_ClipIntroExplicitRangeIsHard`.

**Priority:** P2
**Area:** Gemma scene-text generation and word-budget validation
**Observed:** 2026-12-03
**Job:** `job_1796308028117439827_e657ec50` (v6)

## Problem

The v6 payload required every `contesto-*` introduction to contain 15–24
words. The generated script has 23 introductions; 10 exceed the 24-word
maximum, with the longest at 36 words. This makes the narration slower than
the requested short handoff into the original clip.

## Evidence

Word counts from the delivered v6 `script.json`:

| Scene | Words |
| --- | ---: |
| `contesto-01` | 26 |
| `contesto-03` | 26 |
| `contesto-05` | 27 |
| `contesto-08` | 32 |
| `contesto-09` | 32 |
| `contesto-11` | 25 |
| `contesto-14` | 36 |
| `contesto-15` | 28 |
| `contesto-19` | 32 |
| `contesto-21` | 26 |

The other 13 introductions fit the requested range. Source files:

- `ops/jobs/gratteri_longform_20261203/gratteri-de-gennaro-listenability-chromatic-aberration-v6.generate.json`
- `ops/jobs/gratteri_longform_20261203/gratteri-de-gennaro-listenability-chromatic-aberration-v6.script.json`

## Expected behavior

The model may draft naturally, but the final accepted scene text must meet the
caller-provided `min_words` and `max_words`. Prompt instructions alone are not
a reliable enforcement boundary.

## Acceptance criteria

- Count words with the same normalization used by script generation.
- Before TTS, regenerate or reject any scene outside its explicit word range.
- A 23-scene fixture with `min_words: 15` and `max_words: 24` produces no
  accepted scene outside that range.
- Persisted script JSON and the final video use the same validated scene text.
