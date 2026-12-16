package localizedrender

import (
	"context"
	"strings"
	"testing"

	scriptgeneration "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func TestLocalizedRenderRejectsWindowLongerThanClip(t *testing.T) {
	a := &localizedRenderEnqueuerAdapter{}
	for _, tc := range []struct {
		name string
		in   scriptgeneration.LocalizedRenderInput
		want string
	}{
		{
			name: "max duration past clip",
			in:   scriptgeneration.LocalizedRenderInput{SceneID: "epilogo", ClipDurationMS: 62_000, MaxDurationMS: 724_000},
			want: "max_duration_ms=724000",
		},
		{
			name: "source out past clip",
			in:   scriptgeneration.LocalizedRenderInput{SceneID: "epilogo", ClipDurationMS: 62_000, SourceOutMS: 724_000},
			want: "source_out_ms=724000",
		},
		{
			name: "max past clip with source in",
			in:   scriptgeneration.LocalizedRenderInput{SceneID: "epilogo", ClipDurationMS: 62_000, SourceInMS: 10_000, MaxDurationMS: 70_000},
			want: "LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := a.buildLocalizedRenderRequest(context.Background(), tc.in)
			if err == nil {
				t.Fatal("expected rejection")
			}
			for _, want := range []string{"LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP", tc.want} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error missing %q: %v", want, err)
				}
			}
		})
	}
}

func TestValidateLocalizedRenderSourceWindowAcceptsWithinClip(t *testing.T) {
	for _, in := range []scriptgeneration.LocalizedRenderInput{
		{ClipDurationMS: 62_000, SourceOutMS: 62_000, MaxDurationMS: 62_000},
		{ClipDurationMS: 62_000, SourceInMS: 10_000, SourceOutMS: 30_000, MaxDurationMS: 20_000},
		{ClipDurationMS: 0, SourceOutMS: 999_000, MaxDurationMS: 999_000},
	} {
		if err := validateLocalizedRenderSourceWindow(in); err != nil {
			t.Fatalf("valid window rejected: %v", err)
		}
	}
}
