package render

import (
	"github.com/Marcuss-ops/PipelineGen/internal/platform/fontface"
)

// Canonical font assets the queue producer stages into the render payload.
//
// RenderingGen's worker preflights the preset-owned font before applying a
// layer's explicit font_asset override, so the producer keeps both
// content-addressed fonts in the queue payload: the explicit PipelineGen font
// stays authoritative for the layer, while the preset font satisfies the
// registry dependency during plan preparation.
//
// Every path and SHA-256 is derived from the single fontface registry: only the
// family-to-face binding lives here, so a file swap or digest change is made in
// one place only.
var (
	// CanonicalTextFontPath is the workspace-relative path of the canonical
	// PipelineGen text font.
	CanonicalTextFontPath = fontfaceFile("font-dejavu-sans")
	// CanonicalPresetFontPath is the workspace-relative path of the font the
	// Chronon visual presets reference.
	CanonicalPresetFontPath = fontfaceFile("font-poppins-bold")
	// CanonicalInterFontPath is the optional payload-selected Inter family.
	CanonicalInterFontPath                 = fontfaceFile("font-inter")
	CanonicalPlayfairDisplayItalicFontPath = fontfaceFile("font-playfair-display-italic")
	// CanonicalInterBoldFontPath is the payload-selected Inter Bold family.
	CanonicalInterBoldFontPath = fontfaceFile("font-inter-bold")
	// CanonicalBricolageGrotesqueFontPath is the payload-selected Bricolage family.
	CanonicalBricolageGrotesqueFontPath = fontfaceFile("font-bricolage-grotesque")
	CanonicalGoogleSansFontPath         = fontfaceFile("font-google-sans")
	CanonicalChangaOneFontPath          = fontfaceFile("font-changa-one")
	CanonicalDMSerifDisplayFontPath     = fontfaceFile("font-dm-serif-display")
	// GoldenFontHash is the SHA-256 of CanonicalTextFontPath.
	GoldenFontHash = fontfaceSHA("font-dejavu-sans")
	// GoldenPresetFontHash is the SHA-256 of CanonicalPresetFontPath.
	GoldenPresetFontHash = fontfaceSHA("font-poppins-bold")
	// CanonicalInterFontHash is the SHA-256 of CanonicalInterFontPath.
	CanonicalInterFontHash                 = fontfaceSHA("font-inter")
	CanonicalPlayfairDisplayItalicFontHash = fontfaceSHA("font-playfair-display-italic")
	// CanonicalInterBoldFontHash is the SHA-256 of CanonicalInterBoldFontPath.
	CanonicalInterBoldFontHash = fontfaceSHA("font-inter-bold")
	// CanonicalBricolageGrotesqueFontHash is the SHA-256 of CanonicalBricolageGrotesqueFontPath.
	CanonicalBricolageGrotesqueFontHash = fontfaceSHA("font-bricolage-grotesque")
	// CanonicalOswaldFontPath is the payload-selected Oswald family.
	CanonicalOswaldFontPath = fontfaceFile("font-oswald")
	// CanonicalOswaldFontHash is the SHA-256 of CanonicalOswaldFontPath.
	CanonicalOswaldFontHash = fontfaceSHA("font-oswald")
	// CanonicalAbrilFatfaceFontPath is the payload-selected Abril Fatface family.
	CanonicalAbrilFatfaceFontPath = fontfaceFile("font-abril-fatface")
	// CanonicalAbrilFatfaceFontHash is the SHA-256 of CanonicalAbrilFatfaceFontPath.
	CanonicalAbrilFatfaceFontHash = fontfaceSHA("font-abril-fatface")
)

func fontfaceFile(id string) string {
	if face, ok := fontface.LookupID(id); ok {
		return face.File
	}
	return ""
}

func fontfaceSHA(id string) string {
	if face, ok := fontface.LookupID(id); ok {
		return face.SHA256
	}
	return ""
}

// CanonicalFontAsset binds a payload-selectable font family ID to the exact
// workspace path and content hash the render queue stages. This map is the
// single source of truth for which families the queue producer can stage:
// SupportedFontFamilies, runtimeFontAssets and the RenderingGen bundle gate
// must all agree with it (pinned by TestCanonicalFontAssetsParity), so adding
// a family is one map entry, never a switch case in three files.
type CanonicalFontAsset struct {
	Path   string
	SHA256 string
}

// canonicalFamilyFaceIDs binds the payload family vocabulary to the single
// fontface registry face it stages. Paths and hashes come from the registry.
var canonicalFamilyFaceIDs = map[string]string{
	"poppins":                 "font-poppins-bold",
	"inter":                   "font-inter",
	"inter_bold":              "font-inter-bold",
	"dejavu_sans":             "font-dejavu-sans",
	"playfair_display_italic": "font-playfair-display-italic",
	"bricolage_grotesque":     "font-bricolage-grotesque",
	"oswald":                  "font-oswald",
	"abril_fatface":           "font-abril-fatface",
}

// CanonicalFontAssetsByFamily owns every payload-selectable font family.
// Keys are the exact IDs accepted by OverlayStyleSpec.FontFamily.
var CanonicalFontAssetsByFamily = buildCanonicalFontAssets()

func buildCanonicalFontAssets() map[string]CanonicalFontAsset {
	out := make(map[string]CanonicalFontAsset, len(canonicalFamilyFaceIDs))
	for family, id := range canonicalFamilyFaceIDs {
		face, ok := fontface.LookupID(id)
		if !ok {
			continue
		}
		out[family] = CanonicalFontAsset{Path: face.File, SHA256: face.SHA256}
	}
	return out
}
