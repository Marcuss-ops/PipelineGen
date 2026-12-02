# Italian narration voice selection was changed against the user's preference

**Type:** audio localization / configuration defect  
**Observed:** 2026-12-02  
**Affected render:** Gratteri longform, revision r4  
**Evidence:** the user requested Italian narration with the existing `fr-FR-RemyMultilingualNeural` voice. A prior correction replaced that mapping with `it-IT-DiegoNeural` without authorization. The repository's multilingual voice defaults test already pins Remy for both `it` and `fr`.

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
- A regenerated sample confirms Italian speech while retaining Remy's voice.
