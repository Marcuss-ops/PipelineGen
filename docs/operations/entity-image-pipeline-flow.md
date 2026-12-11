# Entity image pipeline: one live flow, explicit hit → bindable contract

**Status:** canonical for the live Go path (2026-11-14).
**Owner:** `internal/capabilities/scripts/adapters` + `internal/capabilities/images/entitycatalog`.

## One live flow

PipelineGen has exactly one live entity-image flow:

```text
provider search
  → discovery candidate (URL, provider, query, rank)
  → acquisition (download bytes)
  → content identity (content_sha256)
  → visual verdict (accepted/rejected + verifier_version)
  → selection (only current, accepted, usable rows)
  → materialization (durable Drive/content-addressed asset)
  → binding (annotation/overlay carries the verified asset)
```

The durable catalog is the replay projection between discovery and selection.
It is not a second planner and it does not own pixels.

The reviewed local asset registry (`VELOX_ENTITY_ASSET_REGISTRY`) follows the
same ownership rule: `internal/capabilities/images/entitycatalog` loads and
re-hashes it in `verified_asset_registry.go`, and the overlay presentation
layer only binds the verified entries to cards. A malformed or unsupported
registry is an error, not a silent empty catalog.

`BrainRust/imagecatalog` was **retired on 2026-11-18** (TICKET-28): it was an
offline experiment with no Go consumer and a second catalog-policy
implementation. The live path above is the only flow that may claim to produce
a bound image; the shared policy fixture now lives in
`internal/capabilities/images/entitycatalog/testdata/catalog_policy_contract_rust.json`
and the Go contract test is the single policy gate.

## Operator seeding of the durable catalog

`admin entity-images-import` is the sanctioned entry point for filling the
catalog outside a `script.generate` job. It runs in two explicit steps because
identity is not decidable from a file name:

For a bulk seed from encyclopedic sources, `--apply --trusted-source`
catalogues only candidates whose identity the source itself proves: the
article lead image, a Wikidata P18 image, a file in the person's own Commons
category (ownership checked through Wikidata P373 or the category's item), a
Commons `depicts` (P180) statement, or a file name that states the full name.
The verdict is `deterministic identity verification confirmed (trusted source)`,
never the manual-review verdict. An article illustration that names neither the
person nor a trusted statement is refused, because a person's article also
illustrates jerseys, awards and other people. A mononym is never proved by a
file name that merely contains it: `File:Fiorello La Guardia.jpg` is another
person, so for a single-token name only the lead image, P18, the owned Commons
category or a `depicts` statement admits a candidate.

```bash
# 0. bulk seed from Wikipedia/Commons (review document approved by provenance)
admin entity-images-import --apply --trusted-source \
  --review ops/entity-image-review.json
# 1. propose: resolve <lang>.wikipedia.org/<person>, archive the article images,
#    write the review document. Nothing is catalogued.
admin entity-images-import --review ops/entity-image-review.json \
  --entities "Mario Mori,Paolo Borsellino"
# 2. apply: catalogue ONLY the candidates an operator marked "approved": true.
admin entity-images-import --apply --review ops/entity-image-review.json
```

An approved candidate is written with `semantic_status=accepted`, the current
`verifier_version`, and `quality_reason="manual visual identity review
confirmed"` — one of the provenance reasons `IsUsableCandidateQuality` accepts.
Proposal deliberately does not pre-filter identity: an article about Giovanni
Falcone also shows the plaque at his birthplace, the wreck of his escort car and
a memorial tree, all named after him, while a real portrait is often named after
the event ("Festival di Open 2024 46.jpg"). The operator's visual check is the
gate, and a homonym file (`Paolo Borsellino.jpg` on Commons is a drawing of a
different man) is only caught there.

The command shares one identity gate with the runtime: the Commons file page
check in `internal/kernel/script/imageverify` (and its VidRush copy) now ignores
the media extension, so `File:Mario_Mori.JPG` is recognised as "Mario Mori"
instead of being rejected on the last token.

## State contract

| State | Owner | Meaning | May bind? |
|---|---|---|---|
| `found` | provider adapter | A search returned a URL for a query. No bytes, no verdict. | No |
| `acquired` | materializer | Bytes were downloaded and hashed. | No |
| `verified` | visual verifier | The bytes depict the requested identity under `verifier_version`. | Only after selection |
| `selected` | selector | This candidate won a slot for a scene/entity. | No |
| `materialized` | finalizer | Durable asset exists with `asset_id`, `content_sha256`, Drive link. | No |
| `bound` | overlay planner | The plan carries the verified, materialized asset for the entity. | Yes |

A catalog row stores:

- `provider`: the concrete retriever (`duckduckgo`, `searxng`,
  `wikimedia_commons`) when known; `internet_images` only when no concrete
  backend was recorded;
- `content_sha256`: the digest of the bytes the URL resolved to, empty until
  acquisition;
- `verifier_version`: the policy that produced `semantic_status`. Empty means
  metadata-only discovery, never a reusable verdict. A changed
  `content_sha256` invalidates the old verdict.

## Report counters

`result.overlay_audit.entity_images.pipeline` exposes:

- `retrieved` — selected image promises with a discovery candidate;
- `verified` — promises with a usable visual verdict;
- `selected` — promises whose plan carries a planned image;
- `materialized` — promises with a durable Drive/content-addressed asset;
- `bound` — promises both planned and verified;
- `skipped` — promises with no planned image.

The per-candidate detail (provider, status, hash, verifier version) remains in
`segments[].assets`. These counters are the summary; they are not a substitute
for the candidate rows.

## The deterministic verdict is one phrase, not one suffix

The runtime writes the deterministic verdict with the reason the model did not
run: `deterministic identity verification confirmed (vlm disabled)`,
`(vlm unconfigured)`, or `(trusted source)` for an encyclopedia-proven
identity. Both consumers — `imagegate.ReusablePersonImageVerdict` and
`entitycatalog.IsUsableCandidateQuality` — match the phrase
`deterministic identity verification confirmed`, never one exact suffix.
Matching only `(trusted source)` rejected every portrait the VLM-off runtime had
just certified: the catalog wrote hundreds of accepted rows and then refused to
reuse any of them. Metadata-only reasons (`query matched the entity name`) do
not carry the phrase and stay fail-closed.

## Failure rules

1. A search hit is never reported as a bound image.
2. A verdict from another `verifier_version` is not reusable.
3. A changed content hash invalidates the old verdict.
4. A catalog lookup never downloads, verifies, or binds; it only replays
   durable state.
5. A plan may degrade to a text card, but it must report the reason
   (`no_verified_asset`, `verified_asset_not_bound`, `unverified_asset_bound`,
   …).

## Reliability fixes (2026-11-18)

The live Go path was tightened without changing the provenance policy:

- `AIBundle.VisionVerdictScorer` is the one scorer instance shared by the
  postprocess and generation wiring; the two sites no longer construct
  independent scorers.
- The scorer calls `ChatOnce` (one model attempt) and owns the per-identity
  attempt budget. `Chat` keeps the documented transient retry policy; the
  vision lane does not inherit it.
- The verified bytes are decoded once and reused for both the collage heuristic
  and the VLM normalization.
- The startup warm step warms the dedicated `VisionVerdictClient`, so a
  separate vision endpoint does not pay a cold model load on the first image.
- The embedding sidecar uses per-family semaphores (text/visual/audio), so a
  SigLIP batch cannot starve text embeddings.

The provenance gate stays fail-closed: accepted rows without a current
visual-identity verifier are not served as verified images. Unknown `0x0`
dimensions are deferred to the materialization probe, not treated as a
permanent rejection. `BrainRust/imagecatalog` remains retired (TICKET-28); the
Rust Phase A plan is not revived because the crate has no live consumer.
