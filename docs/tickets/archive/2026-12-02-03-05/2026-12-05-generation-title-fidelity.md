# Generation drops a proper title from the source brief ("Per tutta la vita" → "la vita")

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-05) — titoli propri preservati e check `RT001-TITLE`.
**Evidenza:** runtime `RT001-TITLE` PASS, 11/11 titoli preservati (già nel ticket).

**Priority:** P2  
**Area:** Script generation prompt / narrative fidelity (RT-001 quality)  
**Reproduced:** 2026-12-05, RT-001 certification run  
**Evidence:** `ops/jobs/runtime_editorial_certification/results/rt001-cert-20261205T144816Z-22619/result.json`, scene-4-ylenia; job `job_1796482096379546451_83ad1810`, script `50`

## Problem

The scene-4 `source_text` says:

> Romina conduce **Per tutta la vita** con Fabrizio Frizzi e si dedica alla pittura.

The generated narration says:

> Romina conduce poi **la vita** con Fabrizio Frizzi, dedicandosi anche alla pittura.

The title of the TV programme is lost and the sentence reads as if she "leads
the life with Fabrizio Frizzi". The model otherwise follows the brief and the
word window, so this is a fidelity/quality defect, not a structural failure.

## Root cause / owner

The generation prompt in
`ops/jobs/runtime_editorial_certification/rt001-albano-romina-5scene.generate.json`
asks for factual prose but has no explicit rule for proper titles, and there
is no post-generation fact/title check. The model is `gemma4:e4b` (small), so
this class of loss is expected without a guard.

## Impact

- A factual detail becomes wrong in the final narration.
- The current RT-001 checks (word count, language, entities, dates) do not
  catch it; a "quality PASS" can coexist with a factual regression.
- The same failure mode can hit song titles, programme titles, place names and
  dates in future briefs.

## Acceptance criteria

1. Proper titles from `source_text` are preserved verbatim (or the model is
   explicitly told to keep them in quotes/caps and not paraphrase them).
2. Add a lightweight title/fact check to the certification: for each quoted
   or capitalised title in `source_text`, assert its presence in the scene
   text; report `NOT_RUN` when the brief has no titles.
3. The RT-001 scene-4 text contains "Per tutta la vita".

## Notes

No code was changed while opening this ticket. This is a narrative-quality
finding from the same run that produced the structural tickets; it is not a
blocker for the image/entity fixes.

## Resolution (2026-12-05)

The RT-001 generation prompt now requires proper titles verbatim and names the `Per tutta la vita` regression; `editorial_runtime_cert.sh` adds `RT001-TITLE`, which checks every known title actually present in the brief and reports NOT_RUN when the brief has none. The style now also requires that, when the brief cites an English title and its Italian version, both titles appear and the English one is verbatim. Runtime evidence (run `rt001-maps-on9-20261205T174032Z-7624`): `RT001-TITLE` PASS, 11/11 titles preserved.
