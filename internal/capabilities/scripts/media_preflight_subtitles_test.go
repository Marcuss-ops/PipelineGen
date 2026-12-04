package scriptgeneration

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

type subtitleProbeStub struct {
	calls int
	err   error
}

func (p *subtitleProbeStub) ProbeClipSubtitle(_ context.Context, clipID, language string) error {
	p.calls++
	if p.err != nil {
		return fmt.Errorf("%s/%s: %w", clipID, language, p.err)
	}
	return nil
}

func TestRunMediaPreflightSubtitleGateFailsClosedWithoutProber(t *testing.T) {
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		ClipIDs:           []string{"clip-1"},
		ClipProber:        probeStub{ok: map[string]bool{"clip-1": true}},
		SubtitlesEnabled:  true,
		SubtitleLanguages: []string{"it"},
	})
	if !result.HasFailures() {
		t.Fatal("missing subtitle prober must fail the preflight")
	}
	found := false
	for _, failure := range result.Failures {
		if failure.Category == "clip_subtitles" && strings.Contains(failure.Detail, "prober not wired") {
			found = true
		}
	}
	if !found {
		t.Fatalf("failures = %+v, want clip_subtitles/prober not wired", result.Failures)
	}
}

func TestRunMediaPreflightSubtitleGateReportsMissingTrack(t *testing.T) {
	probe := &subtitleProbeStub{err: fmt.Errorf("no READY timed subtitles")}
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		ClipIDs:            []string{"clip-1"},
		ClipProber:         probeStub{ok: map[string]bool{"clip-1": true}},
		SubtitlesEnabled:   true,
		SubtitleLanguages:  []string{"it"},
		ClipSubtitleProber: probe,
	})
	if probe.calls != 1 {
		t.Fatalf("probe calls = %d, want 1", probe.calls)
	}
	if !result.HasFailures() {
		t.Fatal("a missing timed track must fail the preflight")
	}
	joined := fmt.Sprintf("%+v", result.Failures)
	if !strings.Contains(joined, "no burnable") {
		t.Fatalf("failures = %s, want a no-burnable-subtitles failure", joined)
	}
}

func TestRunMediaPreflightSubtitleGateSkipsWhenDisabled(t *testing.T) {
	probe := &subtitleProbeStub{}
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		ClipIDs:            []string{"clip-1"},
		ClipProber:         probeStub{ok: map[string]bool{"clip-1": true}},
		SubtitlesEnabled:   false,
		SubtitleLanguages:  []string{"it"},
		ClipSubtitleProber: probe,
	})
	if result.HasFailures() {
		t.Fatalf("disabled subtitles must not probe: %+v", result.Failures)
	}
	if probe.calls != 0 {
		t.Fatalf("probe calls = %d, want 0", probe.calls)
	}
}
