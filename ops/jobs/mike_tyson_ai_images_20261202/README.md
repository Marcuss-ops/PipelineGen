# Mike Tyson — AI scene images

## Source extraction

The five scene texts supplied on 2026-12-02 were analyzed with the repository BrainRust `semantic-engine` (`analyze_script`, English). Full response: `brainrust-result.json`; ranked summary: `brainrust-summary.json`; review notes: `brainrust-review.md`.

BrainRust marked all five scenes valid. Its 557 important-segment windows and 275 visual proposals are candidate sets, not approved images. Ten grounded moments were selected, two per scene. Image briefs are in `image-prompts.md`.

## Live catalog indexing

`image-index.json` is the project manifest for ten AI-generated, photorealistic editorial reenactments. Each record ties the local PNG to its canonical live `catalog_asset_id`, SHA-256, Drive location, scene, entity, tags, search text, and index state.

All ten assets were imported through `POST /api/media/import` (`kind=image`) and committed/indexed through the canonical PostgreSQL `AssetMutator` (`PatchAsset` with semantic text, tags, metadata, and `RequestIndex`). The operator inventory confirms `index_state=INDEXED`, `has_embedding=true`, and zero pending outbox events for every asset. They are searchable by “Mike Tyson” in the operator inventory.

The server's dedicated generated-image endpoint accepted a batch but its jobs failed because its Google Slides provider is not wired. These files were instead generated with OpenAI image generation and entered through the generic media import flow with explicit `generated_image` provenance. A first import canary exposed empty search text; the final canonical patch corrected the metadata and emitted a fresh media index request.

All files are AI reenactments, not archival evidence. Their live catalog records are indexed but are not marked render-bound: selection and visual identity verification remain separate pipeline decisions.
