// Package script — output_spec_fonts.go: the subtitle font/script policy of
// the output spec. Split out of output_spec.go on 2026-10-26 to satisfy the
// archcheck-strict 600-line cap (architecture/policy.yaml#max_lines_per_file_strict);
// same package, no behaviour change.
package script

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/fontface"
)

// ── the preset font must render the language it burns ────────────────
//
// The shipped subtitle fonts do not all cover the same writing systems.
// `Poppins-Bold.ttf` (471 glyphs) carries NO Cyrillic code point at all, while
// `Montserrat-Bold.ttf` (1312 glyphs) carries 222 of them. A preset that asks
// for Poppins therefore produces no glyphs for a Russian subtitle — and with
// the GPU-native text policy (a render plan whose output requires GPU-native
// work, e.g. require_gpu=true) the renderer treats the resulting empty glyph
// run as an UnsupportedCapability error instead of falling back to its software
// text path. That is a whole-run failure, and it landed mid-render (observed at
// frame 283 of a 25 s clip), long after every plan, track and folder had been
// resolved correctly.
//
// The languages of a fan-out are known BEFORE the render, so the font is chosen
// per language where the plan is built, and the swap is explicit: the plan
// carries the font it actually burns, and SubtitleStyleHash (which the ASS
// compiler resolves the preset font from) is derived from that same effective
// style, so the ASS style id and the materialized font cannot disagree.
//
// The declared coverage below is verified against the real font files by
// subtitle_font_coverage_test.go, which parses the shipped cmap tables: a font
// swap in assets/fonts cannot leave this table lying.

// FontScript names a writing system subtitles are rendered in. Only the scripts
// the shipped fonts distinguish are modelled: every declared font covers Latin,
// and Cyrillic is the one script where the presets genuinely differ.
type FontScript string

const (
	ScriptLatin    FontScript = "latin"
	ScriptCyrillic FontScript = "cyrillic"
)

// LocalizationSubtitleStyleHash is the canonical ASS style + generator hash
// prefix. The full style id is this prefix plus the effective font slug
// ("vidrush-default-montserrat"), which is what
// assets/texttracks/ass_materializer.go::ResolveFontPreset resolves the burnt
// font from.
const LocalizationSubtitleStyleHash = "vidrush-default"

// cyrillicLanguages is the BCP-47 base tag of every language the supported set
// writes in Cyrillic. Anything absent is treated as Latin: Latin is the baseline
// the declared fonts all cover, so an unknown language keeps the caller's font
// instead of being swapped on a guess.
var cyrillicLanguages = map[string]bool{
	"ru": true, "uk": true, "be": true, "bg": true, "sr": true, "mk": true,
	"mn": true, "kk": true, "ky": true, "tg": true, "tt": true, "ba": true,
	"cv": true, "ce": true, "os": true, "ab": true, "av": true, "sah": true,
	"udm": true, "kv": true, "kbd": true, "lez": true, "mhr": true, "myv": true,
	"cu": true, "hy": true,
}

// SubtitleFontAsset identifies a font FILE the clip render can burn. Coverage
// belongs to the file, not to the family label the ASS header carries: the
// renderer rasterizes the asset, so a declaration keyed by family name could
// certify a font whose file is never used.
type SubtitleFontAsset string

const (
	// SubtitleFontAssetMontserrat mirrors renderinggen.FontMontserratBold.
	SubtitleFontAssetMontserrat SubtitleFontAsset = "font-montserrat-bold"
	// SubtitleFontAssetPoppins mirrors renderinggen.FontPoppinsBold.
	SubtitleFontAssetPoppins SubtitleFontAsset = "font-poppins-bold"
	// The remaining shipped faces each carry their OWN file: no family is
	// projected onto another face any more.
	SubtitleFontAssetDejaVuSans            SubtitleFontAsset = "font-dejavu-sans"
	SubtitleFontAssetInter                 SubtitleFontAsset = "font-inter"
	SubtitleFontAssetInterBold             SubtitleFontAsset = "font-inter-bold"
	SubtitleFontAssetManrope               SubtitleFontAsset = "font-manrope"
	SubtitleFontAssetDMSans                SubtitleFontAsset = "font-dm-sans"
	SubtitleFontAssetInstrumentSans        SubtitleFontAsset = "font-instrument-sans"
	SubtitleFontAssetPlusJakartaSans       SubtitleFontAsset = "font-plus-jakarta-sans"
	SubtitleFontAssetSora                  SubtitleFontAsset = "font-sora"
	SubtitleFontAssetSpaceGrotesk          SubtitleFontAsset = "font-space-grotesk"
	SubtitleFontAssetOutfit                SubtitleFontAsset = "font-outfit"
	SubtitleFontAssetUrbanist              SubtitleFontAsset = "font-urbanist"
	SubtitleFontAssetBricolageGrotesque    SubtitleFontAsset = "font-bricolage-grotesque"
	SubtitleFontAssetOswald                SubtitleFontAsset = "font-oswald"
	SubtitleFontAssetAbrilFatface          SubtitleFontAsset = "font-abril-fatface"
	SubtitleFontAssetPlayfairDisplayItalic SubtitleFontAsset = "font-playfair-display-italic"
	SubtitleFontAssetGoogleSans            SubtitleFontAsset = "font-google-sans"
	SubtitleFontAssetChangaOne             SubtitleFontAsset = "font-changa-one"
	SubtitleFontAssetDMSerifDisplay        SubtitleFontAsset = "font-dm-serif-display"
	SubtitleFontAssetDMSerifDisplayItalic  SubtitleFontAsset = "font-dm-serif-display-italic"
	SubtitleFontAssetImpact                SubtitleFontAsset = "font-impact"
	SubtitleFontAssetAnton                 SubtitleFontAsset = "font-anton"
	SubtitleFontAssetBebasNeue             SubtitleFontAsset = "font-bebas-neue"
	SubtitleFontAssetRobotoBold            SubtitleFontAsset = "font-roboto-bold"
)

// SubtitleFontAssetForStyle projects a subtitle style onto the font asset the
// clip-render plan will burn for it. The lookup delegates to the single fontface
// registry, so the style policy and the file/SHA registry cannot drift. An empty
// style keeps the canonical default (Montserrat); an unknown non-empty family is
// rejected earlier by the submit gate.
func SubtitleFontAssetForStyle(style *VideoVisualStyleSpec) SubtitleFontAsset {
	if style == nil || strings.TrimSpace(style.Font) == "" {
		return SubtitleFontAsset(fontface.DefaultID)
	}
	if face, ok := fontface.LookupFamily(style.Font); ok {
		return SubtitleFontAsset(face.ID)
	}
	if strings.Contains(strings.ToLower(style.Font), "poppins") {
		return SubtitleFontAssetPoppins
	}
	return SubtitleFontAsset(fontface.DefaultID)
}

// BurnableSubtitleFontFamilies is every family the clip renderer can resolve to
// a shipped font file. It is the closed vocabulary the submit gate uses,
// derived from the single fontface registry.
var BurnableSubtitleFontFamilies = fontface.Families()

// IsBurnableSubtitleFont reports whether the renderer can resolve the family to
// a shipped font file. An empty value keeps the preset default and is valid;
// an unknown name is rejected at submission instead of failing mid-render.
func IsBurnableSubtitleFont(font string) bool {
	family := normalizeSubtitleFontFamily(font)
	if family == "" {
		return true
	}
	return fontface.HasFamily(family)
}

// ValidateSubtitleFontResolvable is the submit gate for an explicitly chosen
// font family. Empty means "the preset decides" and is valid; an unknown
// family is rejected BEFORE the render instead of failing when the renderer
// tries to resolve a font file it does not ship.
func ValidateSubtitleFontResolvable(font string) error {
	if strings.TrimSpace(font) == "" {
		return nil
	}
	if !IsBurnableSubtitleFont(font) {
		return fmt.Errorf("subtitle font %q is not a shipped, burnable family (see BurnableSubtitleFontFamilies)", strings.TrimSpace(font))
	}
	return nil
}

// normalizeSubtitleFontFamily folds the separators payloads use for one face
// (`inter_bold`, `inter-bold`, `Inter Bold`) onto the renderer's lookup key.
func normalizeSubtitleFontFamily(font string) string {
	return fontface.NormalizeName(font)
}

// subtitleFontsByScript is the preference order used to replace a font that
// cannot render the target script.
var subtitleFontsByScript = map[FontScript][]string{
	ScriptCyrillic: {"Montserrat", "Roboto", "Inter", "DejaVu Sans", "Impact"},
	ScriptLatin:    {"Montserrat", "Poppins"},
}

// LanguageFontScript returns the writing system a language's subtitles are
// rendered in. Region and case variants are folded, so "ru-RU" and "RU" are the
// same script as "ru".
func LanguageFontScript(language string) FontScript {
	base := strings.ToLower(strings.TrimSpace(language))
	if i := strings.IndexAny(base, "-_"); i > 0 {
		base = base[:i]
	}
	if cyrillicLanguages[base] {
		return ScriptCyrillic
	}
	return ScriptLatin
}

// FontCoversScript reports whether the file a font name projects to can render
// a script.
func FontCoversScript(font string, script FontScript) (covers bool, known bool) {
	asset := SubtitleFontAssetForStyle(&VideoVisualStyleSpec{Font: font})
	face, ok := fontface.LookupID(string(asset))
	if !ok {
		return false, false
	}
	return face.Scripts[fontface.Script(script)], true
}

// SubtitleStyleHash is the canonical ASS style id for a subtitle style: the
// base hash plus the effective font slug. A style with no font keeps the bare
// base hash. This is the only owner of that rule; the localization wiring and
// the per-language plan builder both derive the id through it.
func SubtitleStyleHash(style *VideoVisualStyleSpec) string {
	if style == nil || strings.TrimSpace(style.Font) == "" {
		return LocalizationSubtitleStyleHash
	}
	return fmt.Sprintf("%s-%s", LocalizationSubtitleStyleHash, strings.ToLower(strings.TrimSpace(style.Font)))
}

// EnsureSubtitleFontForLanguage returns the subtitle style to burn for a
// language: the caller's style when its font can render the language, else a
// copy of it whose font is the first declared font that covers the script. The
// second result reports whether a swap happened, so the caller can record the
// substitution. A nil/absent font is never swapped (the preset default fills it
// in downstream), and a language whose script no shipped font covers fails
// closed with a typed error instead of reaching the renderer with no glyphs.
func EnsureSubtitleFontForLanguage(style *VideoVisualStyleSpec, language string) (*VideoVisualStyleSpec, bool, error) {
	if style == nil || strings.TrimSpace(style.Font) == "" {
		return style, false, nil
	}
	script := LanguageFontScript(language)
	covers, known := FontCoversScript(style.Font, script)
	if !known || covers {
		return style, false, nil
	}
	for _, font := range subtitleFontsByScript[script] {
		if covers, known := FontCoversScript(font, script); known && covers {
			swapped := *style
			swapped.Font = font
			return &swapped, true, nil
		}
	}
	return nil, false, fmt.Errorf(
		"subtitle font %q cannot render the %s script required by language %q and no shipped font covers it",
		style.Font, script, language)
}
