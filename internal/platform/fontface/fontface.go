// Package fontface owns the single font registry used by the Producer.
//
// Every burnable subtitle/watermark font is one entry: the real TTF/OTF file
// under assets/fonts, its family label, weight/style, script coverage and the
// content SHA-256 read from the file itself. Nothing here aliases one family
// onto another face: a family that is not shipped fails closed instead of
// silently rendering Montserrat.
//
// The package also measures text with the REAL glyph advances (via
// golang.org/x/image/font/sfnt) so subtitle line wrapping and the worker
// frame gate can budget pixels instead of guessing a fixed character count.
package fontface

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// AssetRootEnv overrides the configured asset root. When unset the root is
// discovered once by walking up from the executable (then the CWD) to the
// directory that carries the checked-in asset bundle.
const AssetRootEnv = "PIPELINEGEN_ASSET_ROOT"

// Script names the writing systems coverage is declared for.
type Script string

const (
	ScriptLatin    Script = "latin"
	ScriptCyrillic Script = "cyrillic"
)

// Face is one immutable font entry in the registry.
type Face struct {
	// ID is the canonical asset id (also the staged asset directory name).
	ID string
	// Family is the human family label burned in the ASS header.
	Family string
	// Weight is the CSS-style weight of the shipped face (400, 700, ...).
	Weight int
	// Italic reports an italic/oblique face.
	Italic bool
	// File is the asset-root-relative path of the real font file.
	File string
	// SHA256 pins the exact file bytes of the shipped face: a swapped or
	// truncated file makes Resolve fail closed instead of rendering with an
	// uncertified face.
	SHA256 string
	// Scripts is the declared glyph coverage, verified against the real cmap
	// by fontface_test.go.
	Scripts map[Script]bool
	// Aliases are additional family spellings accepted by the mapper.
	Aliases []string
}

// registry is the single source of truth for burnable font faces.
var registry = []Face{
	{ID: "font-montserrat-bold", Family: "Montserrat", Weight: 700, SHA256: "80395c1ec9eaca58eef2294830c944519aafeeb0ed0c7a5c4fe7826ab31f3834", File: "assets/fonts/Montserrat-Bold.ttf", Aliases: []string{"Montserrat Bold", "montserrat_bold"}, Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-poppins-bold", Family: "Poppins", Weight: 700, SHA256: "983676516167748b74de6f4771fb384c664fd913acb8b471122ecacf5da5ea6c", File: "assets/fonts/Poppins-Bold.ttf", Aliases: []string{"Poppins Bold", "poppins_bold"}, Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-dejavu-sans", Family: "DejaVu Sans", Weight: 400, SHA256: "690243adfefe0ce154b547db6205794bd30ac4277275179517a90994f4980648", File: "assets/fonts/DejaVuSans.ttf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-inter", Family: "Inter", Weight: 400, SHA256: "29160a80ff49ddcab2c97711247e08b1fab27a484a329ce8b813d820dc559031", File: "assets/fonts/Inter.ttf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-inter-bold", Family: "Inter Bold", Weight: 700, SHA256: "deb990e241954e1af87c6033d40a76cf0f48e0d112541794526051ac4a3ee2c8", File: "assets/fonts/Inter-Bold.ttf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-manrope", Family: "Manrope", Weight: 400, SHA256: "3ae11c49db0455a3cc33e37d380f20fdb8c7f8b41dc07625c177e3d87a9d6ae6", File: "assets/fonts/Manrope.ttf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-dm-sans", Family: "DM Sans", Weight: 400, SHA256: "8cd08d97e89c24d0aa92edd2f0f4c8ee6195eee9b7c9f154865a58b02f0c1c0d", File: "assets/fonts/DM-Sans.ttf", Aliases: []string{"DMSans", "dm_sans"}, Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-instrument-sans", Family: "Instrument Sans", Weight: 400, SHA256: "b24f1812584816958afcf22e22d08e44318c5e51651e25d2438efdde389b33b1", File: "assets/fonts/Instrument-Sans.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-plus-jakarta-sans", Family: "Plus Jakarta Sans", Weight: 400, SHA256: "89b3fb38aa0d275d7a731d0d817a4f1622b316b4d7fbdedcf02ee9099ff68bc8", File: "assets/fonts/Plus-Jakarta-Sans.ttf", Aliases: []string{"Jakarta"}, Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-sora", Family: "Sora", Weight: 400, SHA256: "84ff7096ae3ec6c8be47d906d1a0ba4de7f2ce78c615275c77301964a316e16c", File: "assets/fonts/Sora.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-space-grotesk", Family: "Space Grotesk", Weight: 400, SHA256: "acad6de1fc93436f5c0f1f4137751ef04f1aea3063e7036535970ffcfbd79f72", File: "assets/fonts/Space-Grotesk.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-outfit", Family: "Outfit", Weight: 400, SHA256: "fc7287273e66929776e2ba54f144fe699080bec29f61bf649d70d871468aeade", File: "assets/fonts/Outfit.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-urbanist", Family: "Urbanist", Weight: 400, SHA256: "748362d51eb276840e9f0023cd2d98299bf709a95fb3a5ae4ffcb624c638ebb9", File: "assets/fonts/Urbanist.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-bricolage-grotesque", Family: "Bricolage Grotesque", Weight: 400, SHA256: "413e7357809ddd12fd80a96a8a396de0e401638d4acd3cb3e37532f0472ac682", File: "assets/fonts/Bricolage-Grotesque.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-oswald", Family: "Oswald", Weight: 400, SHA256: "5b38c246e255a12f5712d640d56bcced0472466fc68983d2d0410ec0457c2817", File: "assets/fonts/Oswald.ttf", Aliases: []string{"Oswald Bold", "oswald_bold"}, Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-abril-fatface", Family: "Abril Fatface", Weight: 400, SHA256: "5971d4a3758a922a9fedc7f6fb825a96341a2e718c45a4b2c9a6b417c8c4dbe9", File: "assets/fonts/AbrilFatface-Regular.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-playfair-display-italic", Family: "Playfair Display Italic", Weight: 400, Italic: true, SHA256: "a5e26dc5e2e77fb2803a0bf02fd4f81ee136ec8dea863ccdb0c59a263b21378b", File: "assets/fonts/PlayfairDisplay-Italic.ttf", Aliases: []string{"Playfair Display"}, Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-google-sans", Family: "Google Sans", Weight: 400, SHA256: "d0a87d835a944b8b40d0e82a5651bb59ab97b936a2aeed5946eb57e7b2a3a90a", File: "assets/fonts/Google-Sans.ttf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-changa-one", Family: "Changa One", Weight: 400, SHA256: "7ac4d26a3a45b4731904b59cbb8a9cc15b7b70d447fc2b5dda40ef17c5d2e16d", File: "assets/fonts/Changa-One.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-dm-serif-display", Family: "DM Serif Display", Weight: 400, SHA256: "8cc3643535edf039aa5d95440a8542735e9197e4f4b8d9303e980fefbf5ab616", File: "assets/fonts/DM-Serif-Display.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-dm-serif-display-italic", Family: "DM Serif Display Italic", Weight: 400, Italic: true, SHA256: "df74c0ac387baeaeb0fe4f2324e1668e6a3ed8c09cd9796fe162c71753e19e45", File: "assets/fonts/DM-Serif-Display-Italic.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-impact", Family: "Impact", Weight: 400, SHA256: "d8bbdb72e3f930157824b2e59677d3a912d4512c14a948e6656a2e3fb0c935ad", File: "assets/fonts/Impact.ttf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-anton", Family: "Anton", Weight: 400, SHA256: "a4ba3a92350ebb031da0cb47630ac49eb265082ca1bc0450442f4a83ab947cab", File: "assets/fonts/Anton-Regular.ttf", Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-bebas-neue", Family: "Bebas Neue", Weight: 400, SHA256: "08e4623805102d819f58601e46e345648846075e363b2ceb23313c2d1c83ec73", File: "assets/fonts/BebasNeue-Regular.ttf", Aliases: []string{"Bebas"}, Scripts: map[Script]bool{ScriptLatin: true}},
	{ID: "font-roboto-bold", Family: "Roboto", Weight: 700, SHA256: "61f89f8db49261c2f6106e8dccc35df7b2f7ed909020db40a3fc905e95f99334", File: "assets/fonts/Roboto-Bold.ttf", Aliases: []string{"Roboto Bold", "roboto_bold"}, Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display", Family: "SF Pro Display", Weight: 400, SHA256: "71a2162c852e87baa6440c983e406283391646778c8bc74e57b00613a3412f80", File: "assets/fonts/SF-Pro-Display-Regular.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-ultralight", Family: "SF Pro Display Ultralight", Weight: 100, SHA256: "bb2188be1b59521eebe3bdf5ae8e4035d35b89b4bdb070b6a4452731645454a0", File: "assets/fonts/SF-Pro-Display-Ultralight.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-ultralight-italic", Family: "SF Pro Display Ultralight Italic", Weight: 100, Italic: true, SHA256: "39e355a9ead10608f1d60e9b5236de1cd24a6ee9882398341244d97bbd5b99e5", File: "assets/fonts/SF-Pro-Display-UltralightItalic.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-thin", Family: "SF Pro Display Thin", Weight: 200, SHA256: "618192aa9741cce204ca8f38ed1c923a35e3061496cab9fae580e4e7ef3daefc", File: "assets/fonts/SF-Pro-Display-Thin.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-thin-italic", Family: "SF Pro Display Thin Italic", Weight: 200, Italic: true, SHA256: "75134a2ad2c6e016b225078d00fd9c2eaed7bf5af950742ca6735a01f7015302", File: "assets/fonts/SF-Pro-Display-ThinItalic.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-light", Family: "SF Pro Display Light", Weight: 300, SHA256: "a32100917fe2828bff593f5e946c2b97e53a0597b54b4c212484f7a214c53868", File: "assets/fonts/SF-Pro-Display-Light.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-light-italic", Family: "SF Pro Display Light Italic", Weight: 300, Italic: true, SHA256: "2f1425b4648b772af07cb996ec9ac80aec1e61db5a388f2d0f29ea21aaa49755", File: "assets/fonts/SF-Pro-Display-LightItalic.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-regular-italic", Family: "SF Pro Display Regular Italic", Weight: 400, Italic: true, SHA256: "f52ec6b2889632cc2880fb1c6bd2794ada6ab7946e1f7c458abe0d59732c485c", File: "assets/fonts/SF-Pro-Display-RegularItalic.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-medium", Family: "SF Pro Display Medium", Weight: 500, SHA256: "cbfd17919856efcedabdd73781dad2984326928ae7c9635bef6227b1a7d71d21", File: "assets/fonts/SF-Pro-Display-Medium.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-medium-italic", Family: "SF Pro Display Medium Italic", Weight: 500, Italic: true, SHA256: "976a99e5c5d80c2b60e880e1fbbc5792537f467013e4d113e222826d9786bad6", File: "assets/fonts/SF-Pro-Display-MediumItalic.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-semibold", Family: "SF Pro Display Semibold", Weight: 600, SHA256: "53a55ec7e0a90c0e1980b9d95e3cb93851b4e473b575693813a1b150066661ff", File: "assets/fonts/SF-Pro-Display-Semibold.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-semibold-italic", Family: "SF Pro Display Semibold Italic", Weight: 600, Italic: true, SHA256: "4181aac0f0a4758e1c8fef0caeedebc1709319644043131556d68ef60621c4b7", File: "assets/fonts/SF-Pro-Display-SemiboldItalic.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-bold", Family: "SF Pro Display Bold", Weight: 700, SHA256: "a981001f6d4e70292fd26fa8e05437c4a9f0f8c5981027ff0ceead01bb30311f", File: "assets/fonts/SF-Pro-Display-Bold.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-bold-italic", Family: "SF Pro Display Bold Italic", Weight: 700, Italic: true, SHA256: "5be77a9e7e02857913f509d33e151c64dad8d98a433751b73bcef4eb2a4c2617", File: "assets/fonts/SF-Pro-Display-BoldItalic.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-heavy", Family: "SF Pro Display Heavy", Weight: 800, SHA256: "1a346f2afd5296905dcf2944ba2d489d8583faf887ef0acc30e71da644b55102", File: "assets/fonts/SF-Pro-Display-Heavy.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-heavy-italic", Family: "SF Pro Display Heavy Italic", Weight: 800, Italic: true, SHA256: "f7143bcd5352283896bb041fb478fe47dcfb1f0bd7cccd5bbdf932a3c1869596", File: "assets/fonts/SF-Pro-Display-HeavyItalic.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-black", Family: "SF Pro Display Black", Weight: 900, SHA256: "eccd8347dba11c04134bb7abb597f69c061d17c99151c0ba2791d7ca4db45f73", File: "assets/fonts/SF-Pro-Display-Black.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
	{ID: "font-sf-pro-display-black-italic", Family: "SF Pro Display Black Italic", Weight: 900, Italic: true, SHA256: "51ecfd9445e49b86495a62bf5dfcf7f6e6cacd64c4638a39f7d189fbf707b284", File: "assets/fonts/SF-Pro-Display-BlackItalic.otf", Scripts: map[Script]bool{ScriptLatin: true, ScriptCyrillic: true}},
}

var (
	faceByID     = map[string]Face{}
	faceByFamily = map[string]Face{}
	faceByFile   = map[string]Face{}

	rootMu  sync.Mutex
	rootVal string
	rootSet bool

	cacheMu     sync.Mutex
	resolvedMem = map[string]Resolved{}
	parsedMem   = map[string]*sfnt.Font{}
	parseFailed = map[string]bool{}
)

func init() {
	for _, face := range registry {
		faceByID[face.ID] = face
		keys := append([]string{face.Family}, face.Aliases...)
		for _, key := range keys {
			if norm := NormalizeName(key); norm != "" {
				faceByFamily[norm] = face
			}
		}
		faceByFile[face.File] = face
	}
}

// NormalizeName folds the separators payloads use for the same face
// (`inter_bold`, `inter-bold`, `Inter Bold`) onto one lookup key.
func NormalizeName(name string) string {
	folded := strings.ToLower(strings.TrimSpace(name))
	folded = strings.NewReplacer("_", " ", "-", " ").Replace(folded)
	return strings.Join(strings.Fields(folded), " ")
}

// All returns every registered face (copy slice; faces are immutable).
func All() []Face {
	out := make([]Face, len(registry))
	copy(out, registry)
	return out
}

// LookupID resolves a canonical font asset id.
func LookupID(id string) (Face, bool) {
	face, ok := faceByID[strings.TrimSpace(id)]
	return face, ok
}

// LookupFamily resolves a family label or alias to a shipped face.
func LookupFamily(family string) (Face, bool) {
	face, ok := faceByFamily[NormalizeName(family)]
	return face, ok
}

// LookupFile resolves an asset-root-relative file path to its face.
func LookupFile(rel string) (Face, bool) {
	cleaned := strings.TrimSpace(filepath.Clean(rel))
	face, ok := faceByFile[cleaned]
	return face, ok
}

// Reset clears the discovered asset root and every memoized font descriptor.
// Production code resolves once per process; tests call it when switching roots.
func Reset() {
	cacheMu.Lock()
	resolvedMem = map[string]Resolved{}
	parsedMem = map[string]*sfnt.Font{}
	parseFailed = map[string]bool{}
	cacheMu.Unlock()
	rootMu.Lock()
	rootVal = ""
	rootSet = false
	rootMu.Unlock()
}

// Root returns the configured asset root (absolute when resolvable), or an
// empty string when no root could be discovered.
func Root() string {
	rootMu.Lock()
	defer rootMu.Unlock()
	if !rootSet {
		rootVal = discoverRoot()
		rootSet = true
	}
	return rootVal
}

func discoverRoot() string {
	if env := strings.TrimSpace(os.Getenv(AssetRootEnv)); env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			return abs
		}
		return env
	}
	if exe, err := os.Executable(); err == nil {
		if root := findRoot(filepath.Dir(exe)); root != "" {
			return root
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		if root := findRoot(cwd); root != "" {
			return root
		}
	}
	return ""
}

func findRoot(dir string) string {
	for {
		if info, err := os.Stat(filepath.Join(dir, "assets", "fonts")); err == nil && info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// Resolved is the immutable descriptor of one font face on disk.
type Resolved struct {
	Face
	LocalPath string
	SHA256    string
	SizeBytes int64
}

// Resolve returns the immutable descriptor for a font id: the SHA-256 of the
// real file is the asset identity, LocalPath is absolute, and the descriptor
// is computed at most once per process. Fail-closed: unknown id or missing
// file is a typed error, never an empty descriptor.
func Resolve(id string) (Resolved, error) {
	face, ok := LookupID(id)
	if !ok {
		return Resolved{}, fmt.Errorf("unknown font asset id %q", id)
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if cached, ok := resolvedMem[face.ID]; ok {
		return cached, nil
	}
	root := Root()
	if root == "" {
		return Resolved{}, fmt.Errorf("fontface: asset root not found for %s (set %s)", face.File, AssetRootEnv)
	}
	localPath := filepath.Join(root, face.File)
	data, err := os.ReadFile(localPath)
	if err != nil {
		return Resolved{}, fmt.Errorf("fontface: read %s: %w", localPath, err)
	}
	actual := sha256Hex(data)
	if face.SHA256 != "" && actual != face.SHA256 {
		return Resolved{}, fmt.Errorf("fontface: %s digest drift: registry pins %s, file is %s", face.File, face.SHA256, actual)
	}
	res := Resolved{Face: face, LocalPath: localPath, SHA256: actual, SizeBytes: int64(len(data))}
	resolvedMem[face.ID] = res
	return res, nil
}

// ZeroGlyphs lists the runes of text the face has no glyph for. This is the
// renderer-availability check: a cue that asks for a rune the file lacks must
// fail closed instead of burning a tofu box.
func ZeroGlyphs(id, text string) ([]rune, error) {
	f, err := parsedFont(id)
	if err != nil {
		return nil, err
	}
	var buf sfnt.Buffer
	var missing []rune
	seen := map[rune]bool{}
	for _, r := range text {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || seen[r] {
			continue
		}
		seen[r] = true
		index, err := f.GlyphIndex(&buf, r)
		if err != nil || index == 0 {
			missing = append(missing, r)
		}
	}
	return missing, nil
}

// Coverage reports whether the real font file carries every probe rune of
// the script.
func Coverage(id string, script Script) (bool, error) {
	probes := map[Script][]rune{
		ScriptLatin:    {'A', 'z', '0', 'é'},
		ScriptCyrillic: {'А', 'я', 'Ы', 'ё'},
	}
	f, err := parsedFont(id)
	if err != nil {
		return false, err
	}
	var buf sfnt.Buffer
	for _, r := range probes[script] {
		index, err := f.GlyphIndex(&buf, r)
		if err != nil || index == 0 {
			return false, nil
		}
	}
	return true, nil
}

// MeasureLine returns the real advance width of line in pixels at fontSize.
// It uses the shipped font file (hmtx advances via sfnt); a string carrying a
// rune the face does not cover reports ok=false so callers fail closed.
func MeasureLine(id string, fontSize float64, line string) (float64, bool) {
	if line == "" || fontSize <= 0 {
		return 0, true
	}
	f, err := parsedFont(id)
	if err != nil {
		return 0, false
	}
	ppem := fixed.Int26_6(math.Round(fontSize * 64))
	var buf sfnt.Buffer
	var total fixed.Int26_6
	for _, r := range line {
		index, err := f.GlyphIndex(&buf, r)
		if err != nil || index == 0 {
			return 0, false
		}
		advance, err := f.GlyphAdvance(&buf, index, ppem, font.HintingNone)
		if err != nil {
			return 0, false
		}
		total += advance
	}
	return float64(total) / 64, true
}

// WrapToWidth greedily wraps text into at most maxLines lines so every line
// measures no wider than maxWidth pixels with the real font. Words are never
// split or dropped: a single word wider than maxWidth is kept whole on its
// line and reported as overflow so the caller can split the cue instead of
// letting the renderer wrap it further.
func WrapToWidth(id string, fontSize, maxWidth float64, text string, maxLines int) (lines []string, overflow bool) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return nil, false
	}
	words := strings.Fields(text)
	spaceW, spaceOK := MeasureLine(id, fontSize, " ")
	if !spaceOK {
		spaceW = 0
	}
	current := ""
	var out []string
	lineWidth := 0.0
	for _, word := range words {
		wordW, ok := MeasureLine(id, fontSize, word)
		if !ok {
			// Missing glyph: measure what is drawable so the caller can still
			// error out deterministically on glyph coverage separately.
			wordW, _ = estimatedWidth(word, fontSize)
		}
		if current == "" {
			current, lineWidth = word, wordW
			if wordW > maxWidth {
				overflow = true
			}
			continue
		}
		if lineWidth+spaceW+wordW <= maxWidth {
			current += " " + word
			lineWidth += spaceW + wordW
			continue
		}
		out = append(out, current)
		current, lineWidth = word, wordW
		if wordW > maxWidth {
			overflow = true
		}
	}
	if current != "" {
		out = append(out, current)
	}
	if maxLines > 0 && len(out) > maxLines {
		overflow = true
	}
	return out, overflow
}

// Width returns the measured width when the font parses, otherwise a
// conservative estimate (used only to keep diagnostics non-empty).
func Width(id string, fontSize float64, line string) (float64, bool) {
	return MeasureLine(id, fontSize, line)
}

func estimatedWidth(text string, fontSize float64) (float64, bool) {
	return float64(len([]rune(text))) * 0.54 * fontSize, false
}

func parsedFont(id string) (*sfnt.Font, error) {
	face, ok := LookupID(id)
	if !ok {
		return nil, fmt.Errorf("unknown font asset id %q", id)
	}
	cacheMu.Lock()
	if f, ok := parsedMem[face.ID]; ok {
		cacheMu.Unlock()
		return f, nil
	}
	if parseFailed[face.ID] {
		cacheMu.Unlock()
		return nil, fmt.Errorf("fontface: %s is not a parseable TTF/OTF", face.File)
	}
	cacheMu.Unlock()
	res, err := Resolve(face.ID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(res.LocalPath)
	if err != nil {
		return nil, fmt.Errorf("fontface: read %s: %w", res.LocalPath, err)
	}
	parsed, err := sfnt.Parse(data)
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if err != nil {
		parseFailed[face.ID] = true
		return nil, fmt.Errorf("fontface: parse %s: %w", face.File, err)
	}
	parsedMem[face.ID] = parsed
	return parsed, nil
}
