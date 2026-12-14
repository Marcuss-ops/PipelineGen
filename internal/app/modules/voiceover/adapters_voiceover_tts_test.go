package voiceover

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	voiceoversvc "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/checksum"
	"go.uber.org/zap"
)

type cleanupMediaFake struct {
	duration time.Duration
	edits    []audio.AudioEdit
	probes   int
}

func (f *cleanupMediaFake) RemoveSilence(_ context.Context, _, output string) error {
	return os.WriteFile(output, []byte("cleaned-audio-bytes"), 0o644)
}

func (f *cleanupMediaFake) RemoveSilenceWithEdits(ctx context.Context, _, output string) ([]audio.AudioEdit, error) {
	if err := f.RemoveSilence(ctx, "", output); err != nil {
		return nil, err
	}
	return f.edits, nil
}

func (f *cleanupMediaFake) Probe(_ context.Context, _ string) (*mediaexec.MediaInfo, error) {
	f.probes++
	return &mediaexec.MediaInfo{Duration: f.duration}, nil
}

func (f *cleanupMediaFake) MergeInputs(context.Context, []string, string) error { return nil }

func (f *cleanupMediaFake) RenderAudioPlan(context.Context, audio.CompiledAudioPlan, audio.ResolvedAudioAssets, string) (audio.FinalAudioAsset, error) {
	return audio.FinalAudioAsset{}, nil
}

func TestUseCaseAudioAdapterHashesAndMeasuresCleanedFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	raw := filepath.Join(dir, "raw.mp3")
	if err := os.WriteFile(raw, []byte("raw-audio-bytes"), 0o644); err != nil {
		t.Fatalf("write raw audio: %v", err)
	}

	edits := []audio.AudioEdit{{
		SourceStartUS: 500_000,
		SourceEndUS:   620_000,
		OutputStartUS: 500_000,
		OutputEndUS:   500_000,
	}}
	media := &cleanupMediaFake{
		duration: 1875 * time.Millisecond,
		edits:    edits,
	}
	adapter := NewUseCaseAudioAdapter(zap.NewNop(), media)

	out, err := adapter.Process(context.Background(), voiceoversvc.AudioPostInput{
		LocalPath:          raw,
		OutputDir:          dir,
		Filename:           "voice.mp3",
		OriginalDurationUS: 1_995_000,
	})
	if err != nil {
		t.Fatalf("Process: %v", err)
	}

	cleaned := filepath.Join(dir, "cleaned_voice.m4a")
	if out.CleanedPath != cleaned {
		t.Fatalf("CleanedPath = %q, want %q", out.CleanedPath, cleaned)
	}
	wantHash, err := checksum.LegacyMD5File(cleaned)
	if err != nil {
		t.Fatalf("hash cleaned file: %v", err)
	}
	if out.ContentSHA256 != wantHash {
		t.Fatalf("ContentSHA256 = %q, want cleaned-file digest %q", out.ContentSHA256, wantHash)
	}
	if out.DurationUS != 1_875_000 {
		t.Fatalf("DurationUS = %d, want 1875000 from the encoded file", out.DurationUS)
	}
	// Ticket 08: the edit map remaps speech cues, but the container is the
	// authority for the playable duration. Impronta r6 asked 24051ms of a file
	// measured at 23961ms, so the encoded file is always probed.
	if media.probes != 1 {
		t.Fatalf("Probe called %d times; want exactly 1 probe of the encoded file", media.probes)
	}
	if len(out.EditMap) != 1 || out.EditMap[0] != edits[0] {
		t.Fatalf("EditMap = %+v, want %+v", out.EditMap, edits)
	}
}

// removalEdit is one valid silence cut that removes originalUS-cleanedUS
// microseconds, so the edit map derives cleanedUS while the encoder may write
// fewer playable samples.
func removalEdit(originalUS, cleanedUS int64) []audio.AudioEdit {
	const startUS = int64(1_000_000)
	removedUS := originalUS - cleanedUS
	return []audio.AudioEdit{{
		SourceStartUS: startUS,
		SourceEndUS:   startUS + removedUS,
		OutputStartUS: startUS,
		OutputEndUS:   startUS,
	}}
}

func runAudioPost(t *testing.T, originalUS int64, edits []audio.AudioEdit, probeUS int64) (voiceoversvc.AudioPostOutput, *cleanupMediaFake, error) {
	t.Helper()
	dir := t.TempDir()
	raw := filepath.Join(dir, "raw.mp3")
	if err := os.WriteFile(raw, []byte("raw-audio-bytes"), 0o644); err != nil {
		t.Fatalf("write raw audio: %v", err)
	}
	media := &cleanupMediaFake{duration: time.Duration(probeUS) * time.Microsecond, edits: edits}
	adapter := NewUseCaseAudioAdapter(zap.NewNop(), media)
	out, err := adapter.Process(context.Background(), voiceoversvc.AudioPostInput{
		LocalPath:          raw,
		OutputDir:          dir,
		Filename:           "voice.mp3",
		OriginalDurationUS: originalUS,
	})
	return out, media, err
}

// TestUseCaseAudioAdapterUsesTheEncodedDurationOverTheEditMap replays the real
// drift from ticket 08: the edit map derives 24051ms while the encoded AAC file
// is 23961ms. The file the worker plays must win, not the derived window.
func TestUseCaseAudioAdapterUsesTheEncodedDurationOverTheEditMap(t *testing.T) {
	const originalUS = 30_000_000
	cases := []struct {
		name       string
		mapUS      int64
		probeUS    int64
		deltaLabel string
	}{
		{"impronta-r6", 24_051_000, 23_961_000, "90ms"},
		{"archiviazione-r9", 22_051_000, 22_000_000, "51ms"},
		{"pedali-r15", 18_041_000, 18_000_000, "41ms"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out, media, err := runAudioPost(t, originalUS, removalEdit(originalUS, tc.mapUS), tc.probeUS)
			if err != nil {
				t.Fatalf("Process: %v", err)
			}
			if out.DurationUS != tc.probeUS {
				t.Fatalf("DurationUS = %d, want the encoded file duration %d (%s drift)", out.DurationUS, tc.probeUS, tc.deltaLabel)
			}
			if media.probes != 1 {
				t.Fatalf("Probe called %d times; want exactly 1", media.probes)
			}
		})
	}
}

// TestUseCaseAudioAdapterNormalizesATerminalRoundingMicrosecond pins the ticket
// 08 rule: only the final edit may be one microsecond past the probed source
// duration, and only its trailing edge is normalized.
func TestUseCaseAudioAdapterNormalizesATerminalRoundingMicrosecond(t *testing.T) {
	const originalUS = 1_995_000
	edits := []audio.AudioEdit{{
		SourceStartUS: 1_700_000,
		SourceEndUS:   1_995_001,
		OutputStartUS: 1_700_000,
		OutputEndUS:   1_700_000,
	}}
	out, _, err := runAudioPost(t, originalUS, edits, 1_778_000)
	if err != nil {
		t.Fatalf("a one-microsecond terminal rounding excess must be normalized: %v", err)
	}
	if len(out.EditMap) != 1 {
		t.Fatalf("EditMap = %+v, want one edit", out.EditMap)
	}
	if got := out.EditMap[0]; got.SourceEndUS != originalUS || got.OutputEndUS != got.OutputStartUS {
		t.Fatalf("normalized edit = %+v, want source end %d and a degenerate trailing edge", got, originalUS)
	}
}

// TestUseCaseAudioAdapterRejectsAnEditBeyondTheSourceDuration keeps the
// protective half of the rule: more than one microsecond, or a start past the
// source, is a contract error that names the scene measurement.
func TestUseCaseAudioAdapterRejectsAnEditBeyondTheSourceDuration(t *testing.T) {
	const originalUS = 1_995_000
	edits := []audio.AudioEdit{{
		SourceStartUS: 1_700_000,
		SourceEndUS:   1_996_000,
		OutputStartUS: 1_700_000,
		OutputEndUS:   1_700_000,
	}}
	_, _, err := runAudioPost(t, originalUS-1_000, edits, 1_777_000)
	if err == nil || !strings.Contains(err.Error(), "trailing edit exceeds source duration") {
		t.Fatalf("error = %v, want an explicit trailing-edit contract error", err)
	}
}

// TestUseCaseAudioAdapterIsDeterministicOnRepeat verifies the second run from
// the same inputs keeps the same duration and digest.
func TestUseCaseAudioAdapterIsDeterministicOnRepeat(t *testing.T) {
	const originalUS = 30_000_000
	edits := removalEdit(originalUS, 24_051_000)
	first, firstMedia, err := runAudioPost(t, originalUS, edits, 23_961_000)
	if err != nil {
		t.Fatalf("first Process: %v", err)
	}
	second, _, err := runAudioPost(t, originalUS, edits, 23_961_000)
	if err != nil {
		t.Fatalf("second Process: %v", err)
	}
	if firstMedia.probes != 1 {
		t.Fatalf("Probe called %d times on the first run; want 1", firstMedia.probes)
	}
	if first.DurationUS != second.DurationUS || first.ContentSHA256 != second.ContentSHA256 {
		t.Fatalf("repeat run drifted: duration %d/%d digest %s/%s", first.DurationUS, second.DurationUS, first.ContentSHA256, second.ContentSHA256)
	}
}

func TestUseCaseAudioAdapterProbesWhenSourceDurationIsUnavailable(t *testing.T) {
	dir := t.TempDir()
	raw := filepath.Join(dir, "raw.mp3")
	if err := os.WriteFile(raw, []byte("raw-audio-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	media := &cleanupMediaFake{duration: 1500 * time.Millisecond}
	adapter := NewUseCaseAudioAdapter(zap.NewNop(), media)
	out, err := adapter.Process(context.Background(), voiceoversvc.AudioPostInput{
		LocalPath: raw, OutputDir: dir, Filename: "voice.mp3",
	})
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if out.DurationUS != 1_500_000 || media.probes != 1 {
		t.Fatalf("duration=%d probes=%d, want duration=1500000 probes=1", out.DurationUS, media.probes)
	}
}
