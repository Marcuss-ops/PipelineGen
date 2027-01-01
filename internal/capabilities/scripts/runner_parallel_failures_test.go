package scriptgeneration

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRenderFailureSummaryPreservesPrimary(t *testing.T) {
	root := errors.New("localized render variant covers 623 frames, want at least 624")
	secondary := errors.New("ipc render prepared stall")
	e := summarizeRenderFailures([]error{root, secondary})
	if !errors.Is(e, root) || strings.Count(e.Error(), root.Error()) != 1 || !strings.Contains(e.Error(), secondary.Error()) || deriveErrorCode(e, StageRenderingVideo) != "RENDER_FRAME_SHORTFALL" {
		t.Fatal(e)
	}
	failures := []error{secondary}
	for i := 0; i < 136; i++ {
		failures = append(failures, errors.New(strings.Repeat("à", 1100)))
	}
	e = summarizeRenderFailures(failures)
	if len(e.Error()) > 4096 || !utf8.ValidString(e.Error()) || deriveErrorCode(e, StageRenderingVideo) != "RENDER_PREPARED_STALL" {
		t.Fatal("lost stall or exceeded limit")
	}
	huge := errors.New(strings.Repeat("è", 4096) + " MISSING_RENDER_DETAIL")
	e = summarizeRenderFailures([]error{huge, root})
	if !errors.Is(e, huge) || len(e.Error()) > 4096 || !utf8.ValidString(e.Error()) || deriveErrorCode(e, StageRenderingVideo) != "RENDER_DETAIL_MISSING" {
		t.Fatal("lost truncated detail")
	}
}

func TestRenderCodesSurviveGenericWrapper(t *testing.T) {
	for detail, code := range map[string]string{
		"overlay: ASS cue 336..336 has a zero/negative frame duration": "SUBTITLE_EMPTY_FRAME_RANGE",
		"render job X stalled in frames 0 for 10m2s":                   "RENDER_PROGRESS_STALLED",
		"ipc dial /run/x: connection refused":                          "RENDER_ENDPOINT_UNAVAILABLE",
		"native telemetry timing sidecar missing":                      "RENDER_NATIVE_TIMING_MISSING",
	} {
		err := errors.Join(ErrLocalizedRenderFailure, errors.New(detail))
		if got := deriveErrorCode(err, StageRenderingVideo); got != code {
			t.Errorf("%s: got %s, want %s", detail, got, code)
		}
	}
}
