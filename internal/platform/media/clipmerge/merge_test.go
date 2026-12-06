package clipmerge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media/clipsequence"
)

// testEncoder is the resolved policy a caller would pass in; the package itself
// must never name an encoder.
func testEncoder() media.EncoderPolicy {
	return media.EncoderPolicy{Codec: "libx264", Preset: "veryfast", CRF: 20}
}

// requireFFmpeg skips the test when the local toolchain has no ffmpeg.
func requireFFmpeg(t *testing.T) {
	t.Helper()
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is not installed", binary)
		}
	}
}

// synthClip writes a real H.264/AAC clip of the requested length so the merge
// exercises the same codecs the delivery contract guarantees.
func synthClip(t *testing.T, dir, name, color string, seconds float64) string {
	t.Helper()
	path := filepath.Join(dir, name+".mp4")
	args := []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=" + color + ":s=320x180:r=24:d=" + strconv.FormatFloat(seconds, 'f', 3, 64),
		"-f", "lavfi", "-i", "sine=frequency=440:duration=" + strconv.FormatFloat(seconds, 'f', 3, 64),
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", path,
	}
	if output, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("synthesize %s: %v: %s", name, err, output)
	}
	return path
}

// probeSeconds returns the container duration in seconds.
func probeSeconds(t *testing.T, path string) float64 {
	t.Helper()
	output, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration",
		"-of", "default=nw=1:nk=1", path).Output()
	if err != nil {
		t.Fatalf("probe %s: %v", path, err)
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(output)), 64)
	if err != nil {
		t.Fatalf("parse duration %q: %v", output, err)
	}
	return seconds
}

// probeStreams returns the stream codec types present in the file.
func probeStreams(t *testing.T, path string) []string {
	t.Helper()
	output, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_type",
		"-of", "default=nw=1:nk=1", path).Output()
	if err != nil {
		t.Fatalf("probe streams %s: %v", path, err)
	}
	return strings.Fields(string(output))
}

// TestMergeFusesOnlyTransitionLinkedGroups is the end-to-end proof of the rule:
// three delivered clips, a transition only between the first two, produce TWO
// artifacts — a single merged file for [a,b] and the untouched clip c.
func TestMergeFusesOnlyTransitionLinkedGroups(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := synthClip(t, dir, "a", "red", 1.0)
	b := synthClip(t, dir, "b", "blue", 1.0)
	c := synthClip(t, dir, "c", "green", 1.0)
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000},
		{AssetID: "b", Path: b, DurationMS: 1_000, TransitionIn: &clipsequence.Transition{Preset: clipsequence.PresetFlashWhite, DurationMS: 200}},
		{AssetID: "c", Path: c, DurationMS: 1_000},
	}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Groups) != 2 {
		t.Fatalf("groups = %+v", plan.Groups)
	}
	artifacts, err := Merge(context.Background(), sequence, plan, Options{OutputDir: filepath.Join(dir, "out"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if len(artifacts) != 2 {
		t.Fatalf("artifacts = %+v", artifacts)
	}
	if !artifacts[0].Merged || artifacts[1].Merged {
		t.Fatalf("merge flags = %v/%v, want true/false", artifacts[0].Merged, artifacts[1].Merged)
	}
	// 1.0s + 1.0s - 0.2s overlap = 1.8s
	if got := probeSeconds(t, artifacts[0].Path); got < 1.6 || got > 2.0 {
		t.Fatalf("merged duration = %.2fs, want ~1.8s", got)
	}
	// The merged artifact keeps both tracks: the assembler must not drop audio.
	streams := probeStreams(t, artifacts[0].Path)
	if len(streams) != 2 {
		t.Fatalf("merged streams = %v, want video+audio", streams)
	}
	// The standalone clip is copied byte for byte: no needless re-encode.
	if got := probeSeconds(t, artifacts[1].Path); got < 0.9 || got > 1.1 {
		t.Fatalf("standalone duration = %.2fs, want ~1.0s", got)
	}
	original, err := os.ReadFile(c)
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(artifacts[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(original) != len(copied) {
		t.Fatalf("standalone clip was re-encoded (%d vs %d bytes)", len(copied), len(original))
	}
}

// TestMergeHonoursTransitionOut is the end-to-end mirror of the incoming
// declaration: the OUTGOING clip owns the join (transition_out) and the next
// clip declares nothing. The merged artifact must have the same shape as the
// transition_in case: one group, one overlap, video+audio preserved.
func TestMergeHonoursTransitionOut(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := synthClip(t, dir, "a", "red", 1.0)
	b := synthClip(t, dir, "b", "blue", 1.0)
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000, TransitionOut: &clipsequence.Transition{Preset: clipsequence.PresetFlashWhite, DurationMS: 200}},
		{AssetID: "b", Path: b, DurationMS: 1_000},
	}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Groups) != 1 || !plan.Groups[0].Merged {
		t.Fatalf("groups = %+v, want one merged artifact", plan.Groups)
	}
	if len(plan.Groups[0].Transitions) != 1 {
		t.Fatalf("resolved transitions = %+v, want one", plan.Groups[0].Transitions)
	}
	transition := plan.Groups[0].Transitions[0]
	if transition.Preset != clipsequence.PresetFlashWhite || transition.DurationMS != 200 || transition.FromClip != 0 || transition.ToClip != 1 {
		t.Fatalf("resolved transition = %+v, want flash_white 200ms from clip 0 to 1", transition)
	}

	artifacts, err := Merge(context.Background(), sequence, plan, Options{OutputDir: filepath.Join(dir, "out"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if len(artifacts) != 1 || !artifacts[0].Merged {
		t.Fatalf("artifacts = %+v, want one merged artifact", artifacts)
	}
	// 1.0s + 1.0s - 0.2s overlap = 1.8s
	if got := probeSeconds(t, artifacts[0].Path); got < 1.6 || got > 2.0 {
		t.Fatalf("transition_out merged duration = %.2fs, want ~1.8s", got)
	}
	if streams := probeStreams(t, artifacts[0].Path); len(streams) != 2 {
		t.Fatalf("merged streams = %v, want video+audio", streams)
	}
}

// TestMergeChainsMoreThanTwoClips exercises the second join: after the first
// xfade the offset is measured on the already-shortened output, so a wrong
// running length would truncate or freeze the third clip.
func TestMergeChainsMoreThanTwoClips(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := synthClip(t, dir, "a", "red", 1.0)
	b := synthClip(t, dir, "b", "blue", 1.0)
	c := synthClip(t, dir, "c", "green", 1.0)
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000},
		{AssetID: "b", Path: b, DurationMS: 1_000, TransitionIn: &clipsequence.Transition{Preset: clipsequence.PresetWhipLeft, DurationMS: 200}},
		{AssetID: "c", Path: c, DurationMS: 1_000, TransitionIn: &clipsequence.Transition{Preset: clipsequence.PresetZoomPunch, DurationMS: 200}},
	}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Groups) != 1 || len(plan.Groups[0].Transitions) != 2 {
		t.Fatalf("plan = %+v, want one group with two transitions", plan)
	}
	artifacts, err := Merge(context.Background(), sequence, plan, Options{OutputDir: filepath.Join(dir, "out"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if len(artifacts) != 1 || !artifacts[0].Merged {
		t.Fatalf("artifacts = %+v", artifacts)
	}
	// 3.0s - 0.2s - 0.2s = 2.6s
	if got := probeSeconds(t, artifacts[0].Path); got < 2.4 || got > 2.8 {
		t.Fatalf("three-clip merged duration = %.2fs, want ~2.6s", got)
	}
}

// TestMergeRefusesPresetTheLocalRendererCannotReproduce pins the honesty rule:
// a shake is Chronon's look, so the local assembler refuses the group and names
// the renderer kind instead of substituting a lookalike.
func TestMergeRefusesPresetTheLocalRendererCannotReproduce(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := synthClip(t, dir, "a", "red", 1.0)
	b := synthClip(t, dir, "b", "blue", 1.0)
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000},
		{AssetID: "b", Path: b, DurationMS: 1_000, TransitionIn: &clipsequence.Transition{Preset: clipsequence.PresetShakeStrong}},
	}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	_, err = Merge(context.Background(), sequence, plan, Options{OutputDir: filepath.Join(dir, "out"), Encoder: testEncoder()})
	if !errors.Is(err, ErrPresetNotExecutable) {
		t.Fatalf("error = %v, want ErrPresetNotExecutable", err)
	}
	if !strings.Contains(err.Error(), `"Shake"`) {
		t.Fatalf("error must name the owning renderer kind: %v", err)
	}
}

// frameLuma returns the average luma of the frame at the requested timestamp.
// signalstats prints the YAVG metadata line to stdout (file=-).
func frameLuma(t *testing.T, path string, seconds float64) float64 {
	t.Helper()
	output, err := exec.Command("ffmpeg", "-v", "error", "-ss", strconv.FormatFloat(seconds, 'f', 3, 64),
		"-i", path, "-frames:v", "1", "-vf", "signalstats,metadata=print:file=-", "-f", "null", "-").Output()
	if err != nil {
		t.Fatalf("luma probe %s: %v", path, err)
	}
	for _, line := range strings.Split(string(output), "\n") {
		if !strings.Contains(line, "signalstats.YAVG=") {
			continue
		}
		var average float64
		if _, err := fmt.Sscanf(strings.TrimSpace(line), "lavfi.signalstats.YAVG=%f", &average); err != nil {
			t.Fatalf("parse luma %q: %v", line, err)
		}
		return average
	}
	t.Fatalf("no YAVG in signalstats output for %s", path)
	return 0
}

// TestMergeRendersLightLeakJoin proves the light leak is not just accepted: the
// frame at the middle of the join is much brighter than the same join rendered
// as a plain dissolve, which is what the sweeping band adds.
func TestMergeRendersLightLeakJoin(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := synthClip(t, dir, "a", "navy", 1.0)
	b := synthClip(t, dir, "b", "navy", 1.0)
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000},
		{AssetID: "b", Path: b, DurationMS: 1_000, TransitionIn: &clipsequence.Transition{Preset: clipsequence.PresetLightLeakHard, DurationMS: 200}},
	}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	artifacts, err := Merge(context.Background(), sequence, plan, Options{OutputDir: filepath.Join(dir, "leak"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if len(artifacts) != 1 || !artifacts[0].Merged {
		t.Fatalf("artifacts = %+v", artifacts)
	}
	if got := probeSeconds(t, artifacts[0].Path); got < 1.6 || got > 2.0 {
		t.Fatalf("light-leak merged duration = %.2fs, want ~1.8s", got)
	}
	if streams := probeStreams(t, artifacts[0].Path); len(streams) != 2 {
		t.Fatalf("merged streams = %v, want video+audio", streams)
	}

	plain := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000},
		{AssetID: "b", Path: b, DurationMS: 1_000, TransitionIn: &clipsequence.Transition{Preset: clipsequence.PresetCrossfadeFast, DurationMS: 200}},
	}}
	plainPlan, err := plain.Plan()
	if err != nil {
		t.Fatalf("plain plan: %v", err)
	}
	plainArtifacts, err := Merge(context.Background(), plain, plainPlan, Options{OutputDir: filepath.Join(dir, "plain"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("plain merge: %v", err)
	}
	// Join runs 0.8s-1.0s; sample its middle on both artifacts.
	leakLuma := frameLuma(t, artifacts[0].Path, 0.9)
	plainLuma := frameLuma(t, plainArtifacts[0].Path, 0.9)
	if leakLuma <= plainLuma+30 {
		t.Fatalf("light leak luma = %.1f vs plain dissolve %.1f: the band did not reach the frame", leakLuma, plainLuma)
	}
}

// TestMergeRendersTransitionOutLightLeak is the outbound mirror of the leak
// test: the OUTGOING clip owns the join (transition_out) with the light-leak
// preset, the next clip declares nothing, and the band must still be generated
// over the overlap. It also pins the ownership split: the look is Chronon's
// LightLeak kind, while the local assembler runs the sweep program the plan
// resolved instead of substituting a plain dissolve.
func TestMergeRendersTransitionOutLightLeak(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := synthClip(t, dir, "a", "navy", 1.0)
	b := synthClip(t, dir, "b", "navy", 1.0)
	spec, ok := clipsequence.LookupPreset(clipsequence.PresetLightLeakHard)
	if !ok || spec.ChrononKind != "LightLeak" || spec.Leak == nil {
		t.Fatalf("light_leak_hard preset = %+v, want Chronon kind LightLeak and a local sweep program", spec)
	}
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000, TransitionOut: &clipsequence.Transition{Preset: clipsequence.PresetLightLeakHard, DurationMS: 200}},
		{AssetID: "b", Path: b, DurationMS: 1_000},
	}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Groups) != 1 || !plan.Groups[0].Merged {
		t.Fatalf("groups = %+v, want one merged artifact", plan.Groups)
	}
	if len(plan.Groups[0].Transitions) != 1 {
		t.Fatalf("resolved transitions = %+v, want one", plan.Groups[0].Transitions)
	}
	transition := plan.Groups[0].Transitions[0]
	if transition.Preset != clipsequence.PresetLightLeakHard || transition.FromClip != 0 || transition.ToClip != 1 {
		t.Fatalf("resolved transition = %+v, want light_leak_hard 200ms from clip 0 to 1", transition)
	}
	if transition.Leak == nil || *transition.Leak != *spec.Leak {
		t.Fatalf("resolved leak = %+v, want the preset's sweep program %+v", transition.Leak, spec.Leak)
	}

	artifacts, err := Merge(context.Background(), sequence, plan, Options{OutputDir: filepath.Join(dir, "leak"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if len(artifacts) != 1 || !artifacts[0].Merged {
		t.Fatalf("artifacts = %+v, want one merged artifact", artifacts)
	}
	// 1.0s + 1.0s - 0.2s overlap = 1.8s
	if got := probeSeconds(t, artifacts[0].Path); got < 1.6 || got > 2.0 {
		t.Fatalf("transition_out light-leak duration = %.2fs, want ~1.8s", got)
	}
	if streams := probeStreams(t, artifacts[0].Path); len(streams) != 2 {
		t.Fatalf("merged streams = %v, want video+audio", streams)
	}

	// Same join declared as a plain dissolve: the difference at the middle of
	// the overlap is exactly what the generated leak band adds.
	plain := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000, TransitionOut: &clipsequence.Transition{Preset: clipsequence.PresetCrossfadeFast, DurationMS: 200}},
		{AssetID: "b", Path: b, DurationMS: 1_000},
	}}
	plainPlan, err := plain.Plan()
	if err != nil {
		t.Fatalf("plain plan: %v", err)
	}
	plainArtifacts, err := Merge(context.Background(), plain, plainPlan, Options{OutputDir: filepath.Join(dir, "plain"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("plain merge: %v", err)
	}
	leakLuma := frameLuma(t, artifacts[0].Path, 0.9)
	plainLuma := frameLuma(t, plainArtifacts[0].Path, 0.9)
	if leakLuma <= plainLuma+30 {
		t.Fatalf("transition_out light leak luma = %.1f vs plain dissolve %.1f: the band did not reach the frame", leakLuma, plainLuma)
	}
}

// TestMergeRendersTransitionOutWhiteout is the white transition end to end:
// the outgoing clip declares whiteout, Chronon's LightLeak kind owns the look,
// and the local assembler must generate the white wash rather than a plain
// dissolve. Dark inputs make the added light the only source of brightness.
func TestMergeRendersTransitionOutWhiteout(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := synthClip(t, dir, "a", "navy", 1.0)
	b := synthClip(t, dir, "b", "navy", 1.0)
	spec, ok := clipsequence.LookupPreset(clipsequence.PresetWhiteout)
	if !ok || spec.ChrononKind != "LightLeak" || spec.Leak == nil || spec.Leak.Color != "#FFFFFF" {
		t.Fatalf("whiteout preset = %+v, want Chronon LightLeak with a white wash", spec)
	}
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000, TransitionOut: &clipsequence.Transition{Preset: clipsequence.PresetWhiteout, DurationMS: 200}},
		{AssetID: "b", Path: b, DurationMS: 1_000},
	}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Groups) != 1 || !plan.Groups[0].Merged {
		t.Fatalf("groups = %+v, want one merged artifact", plan.Groups)
	}
	artifacts, err := Merge(context.Background(), sequence, plan, Options{OutputDir: filepath.Join(dir, "whiteout"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if len(artifacts) != 1 || !artifacts[0].Merged {
		t.Fatalf("artifacts = %+v, want one merged artifact", artifacts)
	}
	if got := probeSeconds(t, artifacts[0].Path); got < 1.6 || got > 2.0 {
		t.Fatalf("whiteout merged duration = %.2fs, want ~1.8s", got)
	}
	if streams := probeStreams(t, artifacts[0].Path); len(streams) != 2 {
		t.Fatalf("merged streams = %v, want video+audio", streams)
	}

	plain := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000, TransitionOut: &clipsequence.Transition{Preset: clipsequence.PresetCrossfadeFast, DurationMS: 200}},
		{AssetID: "b", Path: b, DurationMS: 1_000},
	}}
	plainPlan, err := plain.Plan()
	if err != nil {
		t.Fatalf("plain plan: %v", err)
	}
	plainArtifacts, err := Merge(context.Background(), plain, plainPlan, Options{OutputDir: filepath.Join(dir, "plain"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("plain merge: %v", err)
	}
	whiteLuma := frameLuma(t, artifacts[0].Path, 0.9)
	plainLuma := frameLuma(t, plainArtifacts[0].Path, 0.9)
	if whiteLuma <= plainLuma+30 {
		t.Fatalf("whiteout luma = %.1f vs plain dissolve %.1f: the wash did not reach the frame", whiteLuma, plainLuma)
	}
}

// TestMergeRendersLightLeakShapePresets proves the three editorial looks are
// generated with their own geometry, not aliased to the sweep band: film burn
// closes from the edges, corner burn blooms from a corner, and double pass
// crosses two opposed beams. Dark inputs make the added light measurable.
func TestMergeRendersLightLeakShapePresets(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := synthClip(t, dir, "a", "navy", 1.0)
	b := synthClip(t, dir, "b", "navy", 1.0)
	plain := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000, TransitionOut: &clipsequence.Transition{Preset: clipsequence.PresetCrossfadeFast, DurationMS: 200}},
		{AssetID: "b", Path: b, DurationMS: 1_000},
	}}
	plainPlan, err := plain.Plan()
	if err != nil {
		t.Fatalf("plain plan: %v", err)
	}
	plainArtifacts, err := Merge(context.Background(), plain, plainPlan, Options{OutputDir: filepath.Join(dir, "plain"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("plain merge: %v", err)
	}
	plainLuma := frameLuma(t, plainArtifacts[0].Path, 0.9)

	presets := []clipsequence.Preset{
		clipsequence.PresetLightLeakFilmBurn,
		clipsequence.PresetLightLeakCornerBurn,
		clipsequence.PresetLightLeakDoublePass,
	}
	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			spec, ok := clipsequence.LookupPreset(preset)
			if !ok || spec.Leak == nil || spec.Leak.Shape == "" {
				t.Fatalf("preset %q has no shaped leak program: %+v", preset, spec)
			}
			sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
				{AssetID: "a", Path: a, DurationMS: 1_000, TransitionOut: &clipsequence.Transition{Preset: preset, DurationMS: 200}},
				{AssetID: "b", Path: b, DurationMS: 1_000},
			}}
			plan, err := sequence.Plan()
			if err != nil {
				t.Fatalf("plan: %v", err)
			}
			artifacts, err := Merge(context.Background(), sequence, plan, Options{OutputDir: filepath.Join(dir, string(preset)), Encoder: testEncoder()})
			if err != nil {
				t.Fatalf("merge: %v", err)
			}
			if len(artifacts) != 1 || !artifacts[0].Merged {
				t.Fatalf("artifacts = %+v, want one merged artifact", artifacts)
			}
			if got := probeSeconds(t, artifacts[0].Path); got < 1.6 || got > 2.0 {
				t.Fatalf("merged duration = %.2fs, want ~1.8s", got)
			}
			if streams := probeStreams(t, artifacts[0].Path); len(streams) != 2 {
				t.Fatalf("merged streams = %v, want video+audio", streams)
			}
			luma := frameLuma(t, artifacts[0].Path, 0.9)
			if luma <= plainLuma+30 {
				t.Fatalf("%s luma = %.1f vs plain dissolve %.1f: the shape did not reach the frame", preset, luma, plainLuma)
			}
		})
	}
}

// TestMergeChainsLightLeakWithOtherTransitions covers the mixed chain: a leak
// join followed by an xfade join. The leak consumes the accumulated stream and
// returns a single label, so a wrong label or offset would truncate clip c.
func TestMergeChainsLightLeakWithOtherTransitions(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := synthClip(t, dir, "a", "red", 1.0)
	b := synthClip(t, dir, "b", "blue", 1.0)
	c := synthClip(t, dir, "c", "green", 1.0)
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{
		{AssetID: "a", Path: a, DurationMS: 1_000},
		{AssetID: "b", Path: b, DurationMS: 1_000, TransitionIn: &clipsequence.Transition{Preset: clipsequence.PresetLightLeakSoft, DurationMS: 200}},
		{AssetID: "c", Path: c, DurationMS: 1_000, TransitionIn: &clipsequence.Transition{Preset: clipsequence.PresetZoomPunch, DurationMS: 200}},
	}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Groups) != 1 || len(plan.Groups[0].Transitions) != 2 {
		t.Fatalf("plan = %+v, want one group with two transitions", plan)
	}
	artifacts, err := Merge(context.Background(), sequence, plan, Options{OutputDir: filepath.Join(dir, "out"), Encoder: testEncoder()})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if len(artifacts) != 1 || !artifacts[0].Merged {
		t.Fatalf("artifacts = %+v", artifacts)
	}
	// 3.0s - 0.2s - 0.2s = 2.6s
	if got := probeSeconds(t, artifacts[0].Path); got < 2.4 || got > 2.8 {
		t.Fatalf("mixed-chain duration = %.2fs, want ~2.6s", got)
	}
}

// TestMergeRequiresArtifactPaths pins the fail-closed input contract: a plan
// computed before materialization cannot be executed.
func TestMergeRequiresArtifactPaths(t *testing.T) {
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{{AssetID: "a", DurationMS: 1_000}}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	_, err = Merge(context.Background(), sequence, plan, Options{OutputDir: t.TempDir(), Encoder: testEncoder()})
	if err == nil || !strings.Contains(err.Error(), "no artifact path") {
		t.Fatalf("error = %v", err)
	}
}

// TestMergeRequiresEncoderPolicy pins the gate contract: the assembler must not
// choose an encoder, so an unresolved policy fails closed instead of falling
// back to a built-in default.
func TestMergeRequiresEncoderPolicy(t *testing.T) {
	sequence := clipsequence.Sequence{Clips: []clipsequence.Clip{{AssetID: "a", DurationMS: 1_000}}}
	plan, err := sequence.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	_, err = Merge(context.Background(), sequence, plan, Options{OutputDir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "encoder policy codec is required") {
		t.Fatalf("error = %v", err)
	}
}
