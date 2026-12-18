// font_assets.go owns the canonical, immutable font asset descriptors used by
// the clip-render plan mapper.
//
// A registered font is a process invariant: for the lifetime of the process
// its absolute path, byte size and SHA-256 content digest never change.
// Resolving them once and caching the descriptor removes a full
// os.ReadFile + SHA-256 pass from EVERY clip render (the previous
// poppinsFontAsset()/watermarkFontAsset() helpers re-read and re-hashed the
// font on each mapper call).
//
// Path resolution is likewise done ONCE against a configured asset root, never
// against the process working directory: the old bare "assets/fonts/..." path
// only resolved when the binary happened to be started from the repository
// root, so a systemd-launched worker silently failed to find its fonts.
package renderinggen

import (
	"fmt"
	"path/filepath"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/fontface"
)

const (
	// FontMontserratBold is the canonical default clip/watermark font.
	FontMontserratBold = "font-montserrat-bold"
	// FontPoppinsBold is the canonical preset font.
	FontPoppinsBold = "font-poppins-bold"
	// FontDejaVuSans is the canonical semantic font for Cyrillic overlays.
	FontDejaVuSans = "font-dejavu-sans"
	// Runtime-selected overlay typography also includes these bundled faces.
	FontInterBold    = "font-inter-bold"
	FontOswald       = "font-oswald"
	FontAbrilFatface = "font-abril-fatface"

	// Modern local font fleet. The files are variable fonts from the
	// Google Fonts source tree and are registered here so callers can resolve
	// them through the same absolute-path + SHA-256 asset contract.
	FontInter                 = "font-inter"
	FontManrope               = "font-manrope"
	FontDMSans                = "font-dm-sans"
	FontInstrumentSans        = "font-instrument-sans"
	FontPlusJakartaSans       = "font-plus-jakarta-sans"
	FontSora                  = "font-sora"
	FontSpaceGrotesk          = "font-space-grotesk"
	FontOutfit                = "font-outfit"
	FontUrbanist              = "font-urbanist"
	FontBricolageGrotesque    = "font-bricolage-grotesque"
	FontPlayfairDisplayItalic = "font-playfair-display-italic"
	FontGoogleSans            = "font-google-sans"
	FontChangaOne             = "font-changa-one"
	FontDMSerifDisplay        = "font-dm-serif-display"
	FontDMSerifDisplayItalic  = "font-dm-serif-display-italic"
	FontSFProDisplay          = "font-sf-pro-display"
	// Real legacy display faces: previously projected onto Montserrat.
	FontImpact     = "font-impact"
	FontAnton      = "font-anton"
	FontBebasNeue  = "font-bebas-neue"
	FontRobotoBold = "font-roboto-bold"
)

// AssetRootEnv is the single owner of the asset-root override env name.
const AssetRootEnv = fontface.AssetRootEnv

// canonicalFonts maps each registered font identity to its asset-root-relative
// path. It is derived from the single fontface registry so the mapper and the
// glyph metrics can never disagree about which file backs a font id.
var canonicalFonts = buildCanonicalFonts()

func buildCanonicalFonts() map[string]string {
	out := make(map[string]string)
	for _, face := range fontface.All() {
		out[face.ID] = face.File
	}
	return out
}

// AssetRoot returns the configured asset root (absolute when resolvable), or
// an empty string when no root could be discovered. Resolution happens once
// per process until resetFontAssetCache is called by a test.
func AssetRoot() string { return fontface.Root() }

// ResolveFontAsset returns the immutable descriptor for a registered font id:
// its content digest is the asset identity, LocalPath is absolute, and the
// descriptor is computed at most once per process. Fail-closed: an unknown id
// or a missing asset is a typed error, never a silently empty ref.
func ResolveFontAsset(id string) (assetRef, error) {
	rel, ok := canonicalFonts[id]
	if !ok {
		return assetRef{}, fmt.Errorf("unknown font asset id %q", id)
	}
	resolved, err := fontface.Resolve(id)
	if err != nil {
		return assetRef{}, err
	}
	return assetRef{
		Hash:        resolved.SHA256,
		LogicalPath: hashAddressedPath(id, filepath.Base(rel)),
		LocalPath:   resolved.LocalPath,
	}, nil
}

// resetFontAssetCache drops the cached descriptors and the discovered asset
// root. It exists for tests that manipulate the asset root / working
// directory; production code resolves the root exactly once.
func resetFontAssetCache() {
	fontface.Reset()
}
