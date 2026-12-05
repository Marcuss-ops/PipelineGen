# Inheritance headline stories — 2026-12-02

Four English-language, five-scene scripts and 20 photorealistic AI editorial reenactment images. Titles are retained as supplied; narration is written as a lively account of the people, family, business, and public records behind each story.

## Scripts

- [Floyd Mayweather](floyd_mayweather.md)
- [Michael Jackson](michael_jackson.md)
- [Warren Buffett](warren_buffett.md)
- [Vince McMahon](vince_mcmahon.md)

Each scene is 400–700 words. The research trail is in [research-notes.md](research-notes.md) and [sources.md](sources.md).

## Images and indexing

- 20 generated PNGs in `assets/`, one per scene.
- [image-index.json](image-index.json) maps each image to its script, scene, asset ID, SHA-256, dimensions, Drive file, and live index/embedding status.
- [visual-plan.json](visual-plan.json) and [image-prompts.md](image-prompts.md) record the selected scene anchors and prompts.
- Images are editorial reenactments, not archival photographs. Individual visual and identity review has not been performed.
- All 20 assets were imported into the media catalog, copied to Drive, and verified as `INDEXED` with embeddings. An ANN query for Warren Buffett and charitable foundations retrieved all five Buffett scene images among its top results.
- The images are indexed and searchable; they are not attached to a render job.

## BrainRust extraction

[brainrust-review.md](brainrust-review.md) summarizes the extraction per scene. All 20 scenes passed schema validation; the raw extraction returned overlapping candidate segments and visual proposals, which were reviewed to select one visual anchor per scene.
