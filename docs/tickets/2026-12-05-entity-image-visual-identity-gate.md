# Entity-image verification accepts group photos, sibling photos and text-heavy thumbnails

**Stato:** DEFERRED (2026-12-05) — VLM fuori dal serving path per decisione operativa; rischio residuo accettato.
**Evidenza:** decisione e residuo nel §“Decision (2026-12-05)”; richiede un valutatore offline, non un modello in `script.generate`.

**Priority:** P0  
**Area:** Entity image semantic/visual verification (RT-005/RT-006)  
**Reproduced:** 2026-12-05, RT-001 contact-sheet review  
**Evidence:** `ops/jobs/runtime_editorial_certification/results/rt001-final-20261205T144232Z-25032/` (`result.json`, `contact-sheet.html`, `images/`); job `job_1796481752916973221_a05f227e`

## Problem

All 17 selected entity images were marked `semantic_status: accepted`,
`semantic_score: 0.75`, `technical_quality_score: 1`,
`quality_reason: "deterministic identity verification confirmed (vlm disabled)"`.
Visual inspection of the contact sheet shows that the gate does not actually
check who is in the frame:

| Entity | Bound image (source) | What the image shows | Verdict |
|---|---|---|---|
| Romina Jr. Jolanda | `https://www.donnapop.it/wp-content/uploads/2021/07/ylenia-carrisi-1-1024x738.jpg` | a family group, and the URL is explicitly a Ylenia Carrisi photo | accepted as Romina Jr. |
| Ylenia Maria Sole | `https://i.ytimg.com/vi/eV5f5sRsEf8/maxresdefault.jpg` | YouTube disappearance thumbnail with two faces and title text | accepted for the birth scene |
| Al Bano | `https://www.enikos.gr/wp-content/uploads/2023/06/al-bano-Romina-Power-2.jpeg` | a couple photo, not a solo portrait | accepted as Al Bano |
| Ylenia Carrisi | `Privatdetektiv behauptet: Er hat Al Banos Tochter gefunden` (article image) | article lead image, identity not independently checked | accepted |

The result is the exact failure mode RT-005 is meant to catch: the sister /
group photo is attached to the wrong person, and a text-heavy thumbnail is
treated as a portrait. The `semantic_score` is a constant, not a measurement.

The catalog audit shows this is not three unlucky picks. Every one of the 225
DuckDuckGo materializations is `accepted` with `semantic_score=0.75` and
`quality_reason` "deterministic identity verification confirmed (vlm
disabled)". The `person:al-bano` pool alone contains 23 materializations,
including concert photos, a couple photo, an album/CD listing, a winery page
and a news article; the pool is a web-image dump, not a portrait library.

## Root cause / owner

`internal/capabilities/scripts/vidrush/entity_image_resolver.go`,
`OptionalEntityImageScorer.ScoreImageCandidates`:

```go
if s.mode == EntityImageVLMOff || s.vlm == nil {
    reason := "deterministic identity verification confirmed (vlm disabled)"
    for i := range out {
        acceptDeterministically(&out[i], 0.75, reason)
    }
}
```

With VLM off, every candidate that passes the deterministic name/metadata
checks is accepted with the same score. There is no face count, portrait
classification, OCR/text-density check or cross-image identity comparison.
The entity catalog then persists the accepted verdict and reuses it.

## Impact

- A wrong person (sibling, parent, namesake) can be rendered as the subject.
- Group photos and article thumbnails win because they are technically large
  and easy to verify as "related to the name".
- RT-005 (semantic relevance) and RT-006 (entity vs contextual) cannot pass;
  the image is accepted before either question is asked.
- The same wrong asset can be uploaded to Drive and reused across jobs, so the
  error is durable.

## Acceptance criteria

1. For an individual PERSON portrait, reject if the image contains more than
   one dominant face / is a group photo, unless the scene explicitly asks for
   a group.
2. Reject text-heavy thumbnails (video thumbnails, article cards) for
   portrait slots; keep them only as contextual candidates.
3. Verify the face against the canonical entity (VLM or embedding), or mark
   the image `unverified` and do not persist it as a reusable portrait.
4. `semantic_score` must vary with the evidence; a constant 0.75 for every
   accepted image is not a score.
5. RT-005 fixture: Al Bano vs local toponyms, Romina vs other women, Ylenia vs
   sisters, Tyrone Power vs Romina, family group vs individual portrait — all
   must select the correct subject or return no image.

## Notes

No code was changed while opening this ticket. The contact sheet is the
review artifact requested by the suite; the visual findings above are from
that sheet. RT-005/RT-006 dedicated payloads are still NOT_RUN.

## Decision (2026-12-05): the VLM is not part of the serving path

The operator removed the vision model from the runtime: an image verdict costs
~20 s per candidate (the model is reloaded for almost every call) and holds a
large resident model on a host that must stay within the editorial job budget.
`entity-image-vision.conf` was removed from the service and
`OLLAMA_VISION_*`/`VELOX_ENTITY_IMAGE_VLM_MODE` are no longer set, so
`OptionalEntityImageScorer` runs in `off` mode and never calls a model.

Deterministic verification is therefore the accepted runtime verdict, with
score 0.75 and reason `deterministic identity verification confirmed (vlm
disabled)`. The deterministic gates remain in force:

- the candidate must name a PERSON and agree with the canonical/source identity;
- noisy sources are rejected;
- video-thumbnail hosts (`ytimg.com`, `youtube.com`, `vimeocdn.com`) are
  rejected for portrait slots while staying available as contextual images.

The VLM code path is retained but dormant: it only runs when an operator
explicitly configures a vision endpoint, and in that mode an absent verdict is
still `unknown`/unverified (never a metadata acceptance).

## Residual risk (accepted)

- Group photos, siblings and text-heavy article cards can still be accepted:
  the runtime no longer has any pixel-level evidence to reject them.
- `semantic_score` is a constant 0.75 for deterministic acceptances.
- Acceptance criteria 1, 3, 4 and 5 above remain unmet by design. RT-005 stays
  `NOT_RUN` without a dedicated fixture; closing it requires an **offline**
  evaluator (batch VLM or a face-embedding comparison) whose verdict is
  persisted in the catalog, not a model call inside `script.generate`.

Runtime evidence for the rest of the editorial path: run
`rt001-maps-on9-20261205T174032Z-7624` is 20 PASS / 0 FAIL / 0 NOT_RUN with
18/18 verified images, so this decision does not block RT-001…RT-004/RT-007.
