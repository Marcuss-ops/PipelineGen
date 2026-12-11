package cliprender

// style_catalog.go owns the versioned ClipRender style catalog.
//
// One style is a CONFIGURATION, not a new execution path: the JSON files in
// clip_styles/ expand into the existing typed request blocks, and everything
// downstream (validation, fingerprint, sealed plan, renderer, cache) is
// unchanged. Adding a style made of existing primitives is a JSON edit.
//
// The catalog is EMBEDDED in the binary (go:embed). Deployment therefore does
// not depend on the working directory or on a mounted assets folder, which is
// the same reason the renderer embeds its asset root discovery.
//
// Versioning contract:
//   - every file is named <id>.v<version>.json and declares the same id/version;
//   - a request pins style_id + optional style_version (0 = current);
//   - the handler expands the preset BEFORE normalization/enqueue and stores
//     StyleRef{id, version, digest} on the persisted payload, so editing the
//     catalog never changes a queued job;
//   - the fingerprint hashes the EXPANDED parameters, not the style id: two
//     presets that describe the same pixels share one cache entry.

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

//go:embed clip_styles/*.json
var embeddedClipStyles embed.FS

// StyleRef is the audit provenance of a resolved catalog style. It is
// server-populated and deliberately absent from the render fingerprint.
type StyleRef struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Digest  string `json:"digest"`
}

// ClipStyle is one catalog entry. The blocks reuse the wire types of the
// request, so a preset can express exactly what a caller can and validation is
// the same code path.
type ClipStyle struct {
	ID          string               `json:"id"`
	Version     int                  `json:"version"`
	Description string               `json:"description,omitempty"`
	Background  *ClipStyleBackground `json:"background,omitempty"`
	Output      *ClipStyleOutput     `json:"output,omitempty"`
	Subtitles   *ClipStyleSubtitles  `json:"subtitles,omitempty"`

	// Digest is the SHA-256 of the canonical preset bytes. Not part of the
	// JSON document: it is computed at load time.
	Digest string `json:"-"`
}

// ClipStyleBackground declares the background treatment. Only the derived
// blur_source plate is configurable from a style; an asset plate needs a
// caller-chosen asset id and stays request-level.
type ClipStyleBackground struct {
	Mode   string  `json:"mode"`
	BlurPX float64 `json:"blur_px,omitempty"`
	Zoom   float64 `json:"zoom,omitempty"`
}

// ClipStyleOutput declares the foreground/canvas treatment. Pointers preserve
// "the preset does not decide this field" (nil) versus an explicit 0/false.
type ClipStyleOutput struct {
	ForegroundScalePercent *int             `json:"foreground_scale_percent,omitempty"`
	SourceFrame            *PlanSourceFrame `json:"source_frame,omitempty"`
	Grid                   *ClipGridSpec    `json:"grid,omitempty"`
	Effects                []ClipEffectSpec `json:"effects,omitempty"`
	// LightLeak selects the asset-less tail light leak. A style can ship it
	// because the block is a closed motion id plus a duration, not an asset
	// choice: the renderer draws the glow itself from light_leak_v1. The
	// request-level light_leak always wins; the preset only fills an absent one.
	LightLeak *LightLeakSpec `json:"light_leak,omitempty"`
}

// ClipStyleSubtitles declares the subtitle treatment. Enabled defaults to true
// when the block is present; an explicit false disables subtitles.
type ClipStyleSubtitles struct {
	Enabled *bool                           `json:"enabled,omitempty"`
	Mode    string                          `json:"mode,omitempty"`
	StyleID string                          `json:"style_id,omitempty"`
	Style   *scriptpkg.VideoVisualStyleSpec `json:"style,omitempty"`
}

// StyleCatalog is an immutable, validated set of styles.
type StyleCatalog struct {
	byID map[string][]ClipStyle
}

// LoadStyleCatalog parses and validates every embedded style file. It is
// fail-closed: a malformed preset, a duplicate (id, version) or a filename
// that disagrees with its document aborts the load with the file name.
func LoadStyleCatalog() (*StyleCatalog, error) {
	entries, err := embeddedClipStyles.ReadDir("clip_styles")
	if err != nil {
		return nil, fmt.Errorf("clip style catalog: read embedded directory: %w", err)
	}
	catalog := &StyleCatalog{byID: make(map[string][]ClipStyle)}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := embeddedClipStyles.ReadFile(path.Join("clip_styles", entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("clip style catalog: read %s: %w", entry.Name(), err)
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		var style ClipStyle
		if err := decoder.Decode(&style); err != nil {
			return nil, fmt.Errorf("clip style catalog: decode %s: %w", entry.Name(), err)
		}
		// A leak without an explicit duration gets the shared default (900ms)
		// before validation, so a preset may omit it like a request does.
		if style.Output != nil {
			style.Output.LightLeak.Normalize()
		}
		if err := style.validate(entry.Name()); err != nil {
			return nil, err
		}
		style.Digest = digest.SHA256Bytes(raw)
		catalog.byID[style.ID] = append(catalog.byID[style.ID], style)
	}
	if len(catalog.byID) == 0 {
		return nil, fmt.Errorf("clip style catalog: no styles embedded")
	}
	for id := range catalog.byID {
		versions := catalog.byID[id]
		sort.Slice(versions, func(i, j int) bool { return versions[i].Version < versions[j].Version })
		for i := 1; i < len(versions); i++ {
			if versions[i].Version == versions[i-1].Version {
				return nil, fmt.Errorf("clip style catalog: duplicate style %q version %d", id, versions[i].Version)
			}
		}
		catalog.byID[id] = versions
	}
	return catalog, nil
}

// validate is the catalog's own gate, run once at load. Runtime request
// validation still runs on the EXPANDED request, so a preset can never smuggle
// an invalid value past the normal boundary.
func (s ClipStyle) validate(filename string) error {
	if strings.TrimSpace(s.ID) == "" {
		return fmt.Errorf("clip style catalog: %s has no id", filename)
	}
	if !isStyleSlug(s.ID) {
		return fmt.Errorf("clip style catalog: %s: id %q must be lower-case kebab-case", filename, s.ID)
	}
	if s.Version < 1 {
		return fmt.Errorf("clip style catalog: %s: version must be >= 1 (got %d)", filename, s.Version)
	}
	want := fmt.Sprintf("%s.v%d.json", s.ID, s.Version)
	if filename != want {
		return fmt.Errorf("clip style catalog: file %s must be named %s", filename, want)
	}
	if s.Background != nil {
		background := &BackgroundSpec{
			Mode:   s.Background.Mode,
			BlurPX: s.Background.BlurPX,
			Zoom:   s.Background.Zoom,
		}
		if err := validateBackgroundSpec(background); err != nil {
			return fmt.Errorf("clip style catalog: %s: %w", filename, err)
		}
	}
	if s.Output != nil {
		scale := 100
		if s.Output.ForegroundScalePercent != nil {
			scale = *s.Output.ForegroundScalePercent
		}
		if scale < 0 || scale > 100 {
			return fmt.Errorf("clip style catalog: %s: output.foreground_scale_percent must be within [0,100]", filename)
		}
		if err := ValidatePlanSourceFrame(s.Output.SourceFrame, scale); err != nil {
			return fmt.Errorf("clip style catalog: %s: output.source_frame: %w", filename, err)
		}
		if err := ValidateClipEffects(s.Output.Effects, s.Output.Grid); err != nil {
			return fmt.Errorf("clip style catalog: %s: output: %w", filename, err)
		}
		if err := ValidateLightLeakSpec(s.Output.LightLeak, 0); err != nil {
			return fmt.Errorf("clip style catalog: %s: output.light_leak: %w", filename, err)
		}
	}
	if s.Subtitles != nil {
		if err := scriptpkg.ValidateSubtitlePresetID(s.Subtitles.StyleID); err != nil {
			return fmt.Errorf("clip style catalog: %s: subtitles.style_id: %w", filename, err)
		}
		if s.Subtitles.Style != nil {
			if err := scriptpkg.ValidateSubtitleFontResolvable(s.Subtitles.Style.Font); err != nil {
				return fmt.Errorf("clip style catalog: %s: subtitles.style.font: %w", filename, err)
			}
			if err := validateTextBackground(s.Subtitles.Style, "subtitles.style.background"); err != nil {
				return fmt.Errorf("clip style catalog: %s: %w", filename, err)
			}
		}
		if s.Subtitles.Mode != "" && s.Subtitles.Mode != SubtitlesModeBurn && s.Subtitles.Mode != SubtitlesModeSidecar {
			return fmt.Errorf("clip style catalog: %s: subtitles.mode must be burn or sidecar", filename)
		}
	}
	return nil
}

func isStyleSlug(id string) bool {
	for i, r := range id {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-' && i > 0 && i < len(id)-1:
		default:
			return false
		}
	}
	return id != ""
}

// Resolve returns the catalog entry for id at version, or the newest version
// when version is 0. Unknown id/version fails closed.
func (c *StyleCatalog) Resolve(id string, version int) (ClipStyle, error) {
	if c == nil {
		return ClipStyle{}, fmt.Errorf("%w: clip style catalog is not loaded", ErrInvalidRequest)
	}
	key := strings.ToLower(strings.TrimSpace(id))
	versions, ok := c.byID[key]
	if !ok {
		return ClipStyle{}, fmt.Errorf("%w: unknown style_id %q (known: %s)", ErrInvalidRequest, id, strings.Join(c.IDs(), ", "))
	}
	if version <= 0 {
		return versions[len(versions)-1], nil
	}
	for _, style := range versions {
		if style.Version == version {
			return style, nil
		}
	}
	return ClipStyle{}, fmt.Errorf("%w: style %q has no version %d (available: %s)", ErrInvalidRequest, id, version, c.versions(key))
}

// IDs lists canonical ids sorted.
func (c *StyleCatalog) IDs() []string {
	if c == nil {
		return nil
	}
	ids := make([]string, 0, len(c.byID))
	for id := range c.byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// List returns one entry per style (newest version) sorted by id. The result is
// a copy the caller may serialize without touching the catalog.
func (c *StyleCatalog) List() []ClipStyle {
	if c == nil {
		return nil
	}
	out := make([]ClipStyle, 0, len(c.byID))
	for _, id := range c.IDs() {
		versions := c.byID[id]
		out = append(out, versions[len(versions)-1])
	}
	return out
}

// Versions lists the available versions for an id, newest last.
func (c *StyleCatalog) Versions(id string) []int {
	if c == nil {
		return nil
	}
	versions := c.byID[strings.ToLower(strings.TrimSpace(id))]
	out := make([]int, 0, len(versions))
	for _, style := range versions {
		out = append(out, style.Version)
	}
	return out
}

func (c *StyleCatalog) versions(id string) string {
	versions := c.Versions(id)
	parts := make([]string, 0, len(versions))
	for _, version := range versions {
		parts = append(parts, fmt.Sprintf("%d", version))
	}
	return strings.Join(parts, ", ")
}

// defaultStyleCatalog is the process-wide embedded catalog. Loading is lazy
// once; a load error is reported to every caller instead of being hidden.
var (
	defaultStyleCatalogOnce sync.Once
	defaultStyleCatalog     *StyleCatalog
	defaultStyleCatalogErr  error
)

// DefaultStyleCatalog returns the embedded catalog (loaded once).
func DefaultStyleCatalog() (*StyleCatalog, error) {
	defaultStyleCatalogOnce.Do(func() {
		defaultStyleCatalog, defaultStyleCatalogErr = LoadStyleCatalog()
	})
	return defaultStyleCatalog, defaultStyleCatalogErr
}
