package adapters

// subtitle_concurrency_test.go pins the 2026-12-06 fix: the same source clip can
// appear in several scenes with different speech cues, and those scenes compile
// in parallel. A filename keyed only by (clip, language) let one compile
// overwrite the other between hashing and upload, so the renderer received bytes
// that no longer matched the declared digest. Content-addressed names must give
// every distinct cue set its own file and its own hash.

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/localization"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func TestSubtitleCompilerIsolatesConcurrentScenesOfTheSameClip(t *testing.T) {
	ctx := context.Background()
	compiler := NewSubtitleCompiler()
	outDir := t.TempDir()
	const clipID = "yt_pR91fQFxIy8_2108_2161_v1"

	variants := map[string]string{
		"scene-a": "Prima scena, primo testo.",
		"scene-b": "Seconda scena, testo completamente diverso.",
	}

	type result struct {
		variant string
		asset   *localization.SubtitleAsset
		err     error
	}
	const workers = 16
	results := make([]result, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		// Odd/even workers compile the two cue sets for the same clip in
		// parallel, which is exactly the production fan-out that raced.
		variant := "scene-a"
		if i%2 == 1 {
			variant = "scene-b"
		}
		wg.Add(1)
		go func(i int, variant string) {
			defer wg.Done()
			asset, err := compiler.Compile(ctx, localization.SubtitleCompileInput{
				ClipID:         clipID,
				Language:       "it",
				StyleHash:      "style-it",
				TrackID:        int64(i + 1),
				ClipDurationMS: 60_000,
				OutputDir:      outDir,
				Cues: []detail.TimedCue{{
					StartMs: 0, EndMs: 3_000, Text: variants[variant],
				}},
			})
			results[i] = result{variant: variant, asset: asset, err: err}
		}(i, variant)
	}
	wg.Wait()

	paths := map[string]string{}
	hashes := map[string]string{}
	for i, res := range results {
		if res.err != nil {
			t.Fatalf("worker %d (%s): %v", i, res.variant, res.err)
		}
		if res.asset == nil || res.asset.LocalPath == "" || res.asset.SHA256 == "" {
			t.Fatalf("worker %d (%s): incomplete artifact %+v", i, res.variant, res.asset)
		}
		if prior, seen := paths[res.variant]; seen && prior != res.asset.LocalPath {
			t.Fatalf("%s produced two paths: %q and %q", res.variant, prior, res.asset.LocalPath)
		}
		if prior, seen := hashes[res.variant]; seen && prior != res.asset.SHA256 {
			t.Fatalf("%s produced two hashes: %q and %q", res.variant, prior, res.asset.SHA256)
		}
		paths[res.variant] = res.asset.LocalPath
		hashes[res.variant] = res.asset.SHA256
	}
	if paths["scene-a"] == paths["scene-b"] {
		t.Fatalf("both cue sets share one artifact path %q", paths["scene-a"])
	}
	if hashes["scene-a"] == hashes["scene-b"] {
		t.Fatalf("both cue sets share one hash %q", hashes["scene-a"])
	}

	for variant, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s artifact %q: %v", variant, path, err)
		}
		// The ASS compiler wraps long cues with a literal \N; normalize the
		// line break before asserting the cue text survived.
		flattened := strings.ReplaceAll(strings.ReplaceAll(string(content), `\N`, " "), "\n", " ")
		if !strings.Contains(flattened, variants[variant]) {
			t.Fatalf("%s artifact %q does not contain its own cue text:\n%s", variant, path, content)
		}
		sha, _, err := digest.SHA256File(path)
		if err != nil {
			t.Fatalf("hash %s artifact: %v", variant, err)
		}
		if !strings.EqualFold(sha, hashes[variant]) {
			t.Fatalf("%s artifact declared %s but hashes to %s", variant, hashes[variant], sha)
		}
	}
}
