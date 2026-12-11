package texttracks

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestResolveFontPresetMatchesTheCanonicalRegistry proves texttracks has no
// local typography table: every canonical id resolves to the kernel registry's
// ASS projection, and the generation projection names the same family.
func TestResolveFontPresetMatchesTheCanonicalRegistry(t *testing.T) {
	for _, id := range scriptpkg.KnownSubtitlePresetIDs() {
		got := ResolveFontPreset(id)
		if want := scriptpkg.ASSFontPresetFor(id); got != want {
			t.Errorf("%q: ResolveFontPreset = %+v, want kernel projection %+v", id, got, want)
		}
		generation, ok := scriptpkg.SubtitlePresetStyle(id)
		if !ok {
			t.Errorf("%q: missing generation projection", id)
			continue
		}
		if got.FontName != generation.Font {
			t.Errorf("%q: burned font %q != plan font %q", id, got.FontName, generation.Font)
		}
		if generation.Position == "" {
			t.Errorf("%q: generation projection has no position", id)
		}
	}
}
