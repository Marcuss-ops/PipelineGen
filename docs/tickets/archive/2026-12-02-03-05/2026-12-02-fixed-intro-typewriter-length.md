# Fixed intro: typewriter motion rejects long display text

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-10) — l'hook intro sceglie una motion `long_phrase` per testi ≥ 6 parole.
**Evidenza:** `go test ./internal/capabilities/scripts/overlayplan/ -run TestAppendFixedIntroHookUsesLongPhraseMotionForLongDisplayText -count=1` → 1 PASS.

**Type:** rendering reliability  
**Observed:** 2026-12-02  
**Job:** `job_1796220308320840602_06ab9d6c`

## Problem

A fixed intro hook used the `typewriter_word_step_short` motion for a display
phrase of six or more words. The motion is short-phrase-only, so the render
failed during `COMPILING_AUDIO` at 85% with `ENQUEUE_FAILED`, after the other
render work had completed.

## Workaround used

The next payload removed the intro `display_text` and disabled all overlay
categories. The requested subtitles, scanlines, and blurred source background
remained enabled; the final video rendered successfully with zero overlays.

## Requested change

Make fixed-intro hook motion selection safe for arbitrary display text. Either
validate the word limit before accepting the payload with a clear preflight
error, or choose a motion that supports longer text. Keep the hook optional
when the caller requests no overlays.

## Acceptance criteria

- A fixed intro with a six-or-more-word display line does not fail late during
  rendering.
- A request with all overlay categories disabled and no display text produces
  zero overlay items while retaining subtitle burn-in.
- Any unsupported phrase length is reported before render work is queued.

## Stato implementazione

L'hook sceglie ora una motion certificata per `long_phrase` quando il testo ha
almeno sei parole. Se la categoria frasi è disabilitata, non aggiunge l'hook;
così un piano senza overlay resta senza elementi introduttivi automatici.
