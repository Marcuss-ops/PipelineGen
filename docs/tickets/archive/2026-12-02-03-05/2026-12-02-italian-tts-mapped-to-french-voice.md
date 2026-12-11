# Italian narration voice selection was changed against the user's preference

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-02) — voce Remy ripristinata per `it`; r6 ha 21 voiceover `language=it`.
**Evidenza:** `go test ./internal/platform/config/ -run MultilingualVoice -count=1` → 1 PASS; r6: 21 voiceover `generated`, voce `fr-FR-RemyMultilingualNeural`, master 39:46.

**Type:** audio localization / configuration defect  
**Observed:** 2026-12-02  
**Affected renders:** Gratteri longform, revisions r4–r5  
**Evidence:** the user requested Italian narration with the existing `fr-FR-RemyMultilingualNeural` voice. A prior correction replaced that mapping with `it-IT-DiegoNeural` without authorization. The repository's multilingual voice defaults test already pins Remy for both `it` and `fr`.

**R6 resolution evidence:** the runtime registry maps `it` to Remy again. The voiceover database records 21 generated rows with `language=it` and `voice=fr-FR-RemyMultilingualNeural`; the final script is Italian and the audio stage reports 21 TTS calls.

## Problem

The voice ID is a user-selected voice preference, distinct from the requested
speech language. Changing the voice to Diego changed the voiceover identity
instead of fixing language selection. Italian narration must retain Remy while
the job and generated voiceover metadata remain explicitly in Italian.

## Correction

Restore `fr-FR-RemyMultilingualNeural` for `it` in the runtime configuration
and all tracked templates. Restart the service so it loads the restored
registry, then verify the generated narration language and listen to a sample.

## Acceptance criteria

- The `it` and `fr` registry entries retain the user's requested Remy voice.
- The narration text and voiceover language metadata are Italian.
- A regenerated job dispatches Italian text to Remy's multilingual voice and records `language=it` for every generated voiceover.

## Stato implementazione

I file `config.yaml`, `config/multilingual.yaml`, `config.example.yaml` e
`config.production.example.yaml` riportano Remy per `it` e `fr`. La revisione
r6 è stata rigenerata: il database registra 21 voiceover `generated` con
lingua `it` e voce `fr-FR-RemyMultilingualNeural`; il master dura 39:46.
