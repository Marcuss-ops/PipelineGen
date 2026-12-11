# Script generation retries regenerate all scenes after a downstream TTS failure

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-10) — checkpoint pre-TTS e breaker TTS consapevole del cooldown.
**Evidenza:** `go test ./internal/capabilities/scripts/ -run TestPreTTSSceneTextSnapshotReusesTextsOnRetry` → PASS; `go test ./internal/app/modules/voiceover/ -run 'ContentErrors|TTSCircuitBreaker|Chunked'` → 3 PASS. Residuo dichiarato: prova E2E “0 chiamate Gemma”.

**Type:** script pipeline retry / checkpointing defect  
**Observed:** 2026-12-03  
**Runtime:** PipelineGen `0ec6336d0`  
**Affected jobs:** `job_1796325813034013590_e86465ef` (Contorno), `job_1796325835041008637_02579924` (Riina)

## Problem

The streaming scene-text path starts TTS readiness work before the generated
scene set is durably checkpointed. If one downstream voiceover fails,
`runner_phase_script.go` calls `failRunWithRetry` for
`StageGeneratingSceneText`. The retry enters scene-text generation again,
recreating all 53 scenes even though the text generation had already reached
53/53. This wastes model time, can change text between attempts, and makes
TTS failures appear to invalidate successful script work.

## Live evidence

- Contorno reached `script 53/53`, then `scene_ready_wait` failed after 5m29s
  because TTS for `contesto-01` exhausted its retries: Italian was expected,
  while the language gate detected French (`fr`). The job entered retry wait.
- Riina reached `script 53/53`, then `scene_ready_wait` failed on a transient
  Edge TTS HTTP 429. The job was deferred and re-queued; its new attempt began
  `generate_scene_text` at `script 1/53`.
- Both jobs had all 53 scene texts before the downstream readiness failure.
  The new attempt therefore repeats work that was already completed.
- The long-coda v3 reproduction (`job_1796330242631788686_38cb2b67`) then
  received `ErrTTSCircuitBreakerOpen` on `contesto-01`, retried the whole
  script stage, received the same open-breaker response on the next attempt,
  and finally failed on `contesto-02`. Its three attempts regenerated the
  scene set each time and never reached rendering.
- Related provider and language-gate behavior is tracked in
  [the Remy Italian/French ticket](../../2026-12-02-tts-remy-speaks-italian-as-french.md)
  and [the De Gennaro generation blockers](../../2026-12-02-de-gennaro-viral-video-generation-blockers.md).

## Root cause location

`internal/capabilities/scripts/runner_phase_script.go`: the `path.ready.wait`
error path marks `StageGeneratingSceneText` retryable before generated scenes
are persisted as a resumable checkpoint. The retry consequently has no stable
scene set to reuse.

## Required fix

- Persist the generated scene set and its generation metadata before starting
  `scene_ready_wait`.
- On a downstream readiness failure, resume from that exact scene checkpoint
  and retry only failed translation/TTS work; do not call Gemma again.
- When TTS returns `ErrTTSCircuitBreakerOpen`, wait for the remaining breaker
  cooldown before retrying. Repeatedly re-entering the script stage while the
  breaker is still open only burns the job retry budget.
- Keep per-scene TTS errors and retry state visible, with transient provider
  errors separated from language-gate rejection.
- Ensure a resumed job reuses successful voiceover chunks and scene texts by
  stable fingerprints.

## Acceptance

- Reproducing an HTTP 429 or language-gate failure after `script N/N` leaves the
  generated script unchanged on retry.
- The retry starts at the failed downstream scene or TTS chunk, not at scene 1.
- A transient provider failure can recover without consuming a new LLM pass;
  a persistent language mismatch remains fail-closed and names the failed
  scene without regenerating unrelated text.
