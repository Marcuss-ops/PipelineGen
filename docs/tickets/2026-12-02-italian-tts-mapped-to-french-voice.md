# Italian narration used a French TTS voice

**Type:** audio localization / configuration defect  
**Observed:** 2026-12-02  
**Affected render:** Gratteri longform, revision r4  
**Evidence:** runtime `config.yaml` mapped `code: it` to `fr-FR-RemyMultilingualNeural`; narration was heard in French.

## Problem

The Italian language entry in the runtime multilingual voice registry selected a
French voice. The same incorrect mapping was present in the example and
multilingual configuration templates, so new deployments could inherit it.
The request correctly selected language `it`; changing the script text would
not fix the voice registry mismatch.

## Correction

Set the `it` voice to `it-IT-DiegoNeural` in the runtime configuration and all
tracked configuration templates. Restart the service so it loads the corrected
registry, then explicitly verify the selected locale for Italian narration.

## Acceptance criteria

- Every Italian voice registry entry uses an `it-IT-*` voice.
- French entries remain mapped to French voices.
- An Italian script request produces Italian speech from the configured Italian
  voice after service restart.
- Add a configuration validation check that rejects a voice whose locale does
  not match the configured language.
