package scriptgeneration

import (
	"context"
	"fmt"
	"strings"
	"sync"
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

// windowSubtitleProbeStub implements both the plain and the window-aware port;
// it records the window the preflight forwarded.
type windowSubtitleProbeStub struct {
	mu          sync.Mutex
	calls       int
	inMS, outMS int64
	windows     []FixedClipPreflight
	err         error
	windowErrs  map[FixedClipPreflight]error
}

func (p *windowSubtitleProbeStub) ProbeClipSubtitle(_ context.Context, clipID, language string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return p.err
}

func (p *windowSubtitleProbeStub) ProbeClipSubtitleWindow(_ context.Context, _ string, _ string, sourceInMS, sourceOutMS int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	p.inMS, p.outMS = sourceInMS, sourceOutMS
	window := FixedClipPreflight{SourceInMS: sourceInMS, SourceOutMS: sourceOutMS}
	p.windows = append(p.windows, window)
	if err := p.windowErrs[window]; err != nil {
		return err
	}
	return p.err
}

func TestRunMediaPreflightForwardsTheDeclaredMediaWindowToTheSubtitleProbe(t *testing.T) {
	probe := &windowSubtitleProbeStub{err: fmt.Errorf("SOURCE_SUBTITLES_OUT_OF_WINDOW")}
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		ClipIDs:            []string{"clip-1"},
		FixedClips:         []FixedClipPreflight{{ClipID: "clip-1", SourceOutMS: 6917}},
		ClipProber:         probeStub{ok: map[string]bool{"clip-1": true}},
		SubtitlesEnabled:   true,
		SubtitleLanguages:  []string{"it"},
		ClipSubtitleProber: probe,
	})
	if probe.calls != 1 {
		t.Fatalf("probe calls = %d, want 1", probe.calls)
	}
	// The window is taken from the segment contract, not invented by the probe.
	if probe.inMS != 0 || probe.outMS != 6917 {
		t.Fatalf("window forwarded = [%d,%d], want [0,6917]", probe.inMS, probe.outMS)
	}
	if !result.HasFailures() {
		t.Fatal("an out-of-window subtitle source must fail the preflight")
	}
	joined := fmt.Sprintf("%+v", result.Failures)
	if !strings.Contains(joined, "0–6917 ms window") {
		t.Fatalf("failures = %s, want the window in the failure detail", joined)
	}
}

func TestRunMediaPreflightChecksEveryDistinctDeclaredWindow(t *testing.T) {
	shortWindow := FixedClipPreflight{ClipID: "clip-1", SourceInMS: 0, SourceOutMS: 6917}
	longWindow := FixedClipPreflight{ClipID: "clip-1", SourceInMS: 0, SourceOutMS: 60000}
	probe := &windowSubtitleProbeStub{windowErrs: map[FixedClipPreflight]error{
		{SourceInMS: shortWindow.SourceInMS, SourceOutMS: shortWindow.SourceOutMS}: fmt.Errorf("SOURCE_SUBTITLES_OUT_OF_WINDOW"),
	}}
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		ClipIDs:            []string{"clip-1"},
		FixedClips:         []FixedClipPreflight{shortWindow, longWindow, shortWindow},
		ClipProber:         probeStub{ok: map[string]bool{"clip-1": true}},
		SubtitlesEnabled:   true,
		SubtitleLanguages:  []string{"it"},
		ClipSubtitleProber: probe,
	})
	if !result.HasFailures() || !strings.Contains(result.Error(), "0–6917 ms window") {
		t.Fatalf("preflight = %s, want the narrow out-of-window failure", result.Error())
	}
	if probe.calls != 2 || len(probe.windows) != 2 {
		t.Fatalf("window probe calls = %d, windows = %+v; want both distinct windows once", probe.calls, probe.windows)
	}
	seen := map[FixedClipPreflight]bool{}
	for _, window := range probe.windows {
		seen[window] = true
	}
	for _, want := range []FixedClipPreflight{shortWindow, longWindow} {
		key := FixedClipPreflight{SourceInMS: want.SourceInMS, SourceOutMS: want.SourceOutMS}
		if !seen[key] {
			t.Errorf("effective window [%d,%d] was not probed", want.SourceInMS, want.SourceOutMS)
		}
	}
}

func TestRunMediaPreflightFailsClosedWithoutWindowAwareSubtitleProber(t *testing.T) {
	probe := &subtitleProbeStub{}
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		ClipIDs:            []string{"clip-1"},
		FixedClips:         []FixedClipPreflight{{ClipID: "clip-1", SourceInMS: 1000, SourceOutMS: 4000}},
		ClipProber:         probeStub{ok: map[string]bool{"clip-1": true}},
		SubtitlesEnabled:   true,
		SubtitleLanguages:  []string{"it"},
		ClipSubtitleProber: probe,
	})
	if probe.calls != 0 {
		t.Fatalf("unbounded subtitle probes = %d, want 0 when an effective window is known", probe.calls)
	}
	if !result.HasFailures() || !strings.Contains(result.Error(), "window-aware subtitle prober not wired") {
		t.Fatalf("preflight = %s, want a fail-closed window-aware prober error", result.Error())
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
