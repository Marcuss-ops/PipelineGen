# Added runtime fonts

Google Fonts added from the official `google/fonts` repository:

- `font-google-sans` — `Google-Sans.ttf`
- `font-dm-sans` — existing `DM-Sans.ttf` (identical to the fetched official variable font)
- `font-changa-one` — `Changa-One.ttf`
- `font-dm-serif-display` and `font-dm-serif-display-italic`

The Google Fonts families include their OFL license files. SF Pro Display was removed from the repository: it carries no redistribution license and RenderingGen never embedded the `.otf` files, so it was not a burnable face.

The fonts are indexed in `internal/capabilities/overlays/font_assets.go` and `internal/platform/renderinggen/font_assets.go`. They are staged in both PipelineGen and Chronon3D asset bundles.
