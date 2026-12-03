# Remy Edge TTS can return French for Italian narration

**Type:** TTS language validation / cache isolation defect  
**Observed:** 2026-12-02  
**Affected renders:** Gratteri r4 and r6; the prepared extended payload is r7

## Evidence

- The r6 voiceover rows are labelled `language=it` and use the requested `fr-FR-RemyMultilingualNeural` voice, but offline Whisper analysis of the delivered audio found French in 23 of 65 inspected windows (35.4%). Nine of 21 narration scenes contained at least one French window.
- A controlled set of 32 identical Edge requests was reported as 18 Italian and 14 French. This matches the mixed-language chunks seen in the render; the Edge voice can no longer be treated as deterministic for Italian.
- The voiceover pipeline synthesizes long narration in separate chunks. A wrong-language response can therefore appear inside a scene even when adjacent chunks are Italian.
- Existing Italian cache rows can contain French audio while still carrying the requested Italian language and Remy voice metadata. Reusing those rows would bypass any provider-side fix.
- The bridge's SSML experiments did not provide a reliable language control: `<lang xml:lang="it-IT">` yielded no audio, while setting only the root language remained nondeterministic.

## Mitigation

- Keep `fr-FR-RemyMultilingualNeural` for Italian, as requested.
- For a multilingual voice whose primary locale differs from the requested language, transcribe each synthesized chunk with the repository's local faster-whisper `tiny` model. Accept it only when the detected base language matches the requested language with probability at least `0.60`.
- Retry mismatched or low-confidence output up to twelve synthesis attempts. Long episodes contain many independent chunks, so this bounded retry budget reduces the chance that one chunk exhausts its retries and fails the entire job. If verification is unavailable or all attempts fail, fail the chunk and do not publish unverified audio.
- Change only the Italian Edge provider identity to `edge-tts:it-language-gate-v1`. This makes old Italian chunks miss the cache without deleting historical media rows or invalidating other language caches.

## Implementation references

- `scripts/bridges/edge_tts_bridge/language_gate.py` — mismatch detection policy and confidence threshold.
- `scripts/bridges/edge_tts_bridge/server.py` — local Whisper verification, retry loop, and fail-closed response.
- `scripts/bridges/tests/test_tts_language_gate.py` — language matching and retry-budget coverage.
- `internal/app/modules/voiceover/local_tts_router.go` — Italian-only cache identity revision.

## Acceptance

- A short Remy Italian sample is accepted only when Whisper detects Italian.
- French and uncertain chunks are discarded and retried; twelve failed attempts return an error.
- Unavailable local language verification returns an error rather than an unverified MP3.
- Italian cache rows from before the gate cannot be reused; other language cache identities remain unchanged.
- Re-render r7 with the existing Remy voice, then verify its generated narration windows and published master before delivery.

## Status

**CHIUSO (2026-12-02).** Mitigation implementata e deployata; r9 è il master
verificato dopo il gate.

- **Deploy:** fix `03165f47a` / build `b581b9578`, identità cache
  `edge-tts:it-language-gate-v1` attiva. r7, r8 e r9 sono `SUCCEEDED` con
  render intro localizzate.
- **Audit narrazione r9** (`job_1796238377430963940_e846be36`, audio finale
  2.227.167 ms): 13 finestre da 20 s distribuite su tutta la durata
  (45 s → 2.150 s) analizzate con faster-whisper `tiny`; tutte rilevate
  `it` con probabilità 0.95–1.00. Nessuna finestra francese.
- **Suite gate:** 7/7 test in `scripts/bridges/tests/test_tts_language_gate.py`
  passati (retry limitato, fail-closed su detection mancante, chunk francese
  scartato e retry italiano pubblicato).
- **Cache identity:** test Go del router voiceover passati.
- **Residuo:** l'esaurimento del budget di retry su episodi molto lunghi resta
  tracciato come problema 1 del ticket
  [de-gennaro-viral-video-generation-blockers](2026-12-02-de-gennaro-viral-video-generation-blockers.md);
  non riguarda la correttezza della lingua, che resta fail-closed.
