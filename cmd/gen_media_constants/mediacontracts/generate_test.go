package mediacontracts

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// repoRoot resolves the PipelineGen repository root from this file's location.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve the repository root")
	}
	return filepath.Join(filepath.Dir(source), "..", "..", "..")
}

// TestGeneratedFilesAreCurrent is the guarantee that makes the constants
// shared: the one JSON contract renders both files, so a hand-edited number
// in Go or in Rust fails here instead of drifting until a render disagrees.
func TestGeneratedFilesAreCurrent(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(Source(root))
	if err != nil {
		t.Fatalf("read %s: %v", Source(root), err)
	}
	outputs, err := Render(raw, root)
	if err != nil {
		t.Fatalf("render %s: %v", Source(root), err)
	}
	if len(outputs) != 2 {
		t.Fatalf("outputs = %d, want the Go and Rust files", len(outputs))
	}
	for _, output := range outputs {
		existing, err := os.ReadFile(output.Path)
		if err != nil {
			if output.Path == RustPath(root) && os.IsNotExist(err) {
				// The BrainRust checkout is optional in a partial
				// workspace; the Go file is never optional.
				t.Logf("skipping %s: sibling BrainRust checkout absent", output.Path)
				continue
			}
			t.Fatalf("read %s: %v", output.Path, err)
		}
		if !bytes.Equal(existing, output.Data) {
			t.Fatalf("%s is stale; run go run ./cmd/gen_media_constants from the repository root", output.Path)
		}
	}
}

// TestParseRejectsUnusableContracts keeps the generator honest: a zeroed
// clamp would silently disable the bound it comes from.
func TestParseRejectsUnusableContracts(t *testing.T) {
	valid := `{"version":1,
		"canonical":{"fps_num":24,"fps_den":1},
		"transition":{"min_ms":80,"max_fast_ms":300,"max_fraction_percent":40,
			"preset_default_ms":{"flash_white":180}},
		"light_leak":{"max_duration_us":1200000}}`
	if _, err := Parse([]byte(valid)); err != nil {
		t.Fatalf("valid contract rejected: %v", err)
	}
	cases := []struct {
		name string
		json string
		want string
	}{
		{"zero fps", `{"version":1,"canonical":{"fps_num":0,"fps_den":1},"transition":{"min_ms":80,"max_fast_ms":300,"max_fraction_percent":40,"preset_default_ms":{"a":1}},"light_leak":{"max_duration_us":1200000}}`, "must be positive"},
		{"inverted bounds", `{"version":1,"canonical":{"fps_num":24,"fps_den":1},"transition":{"min_ms":300,"max_fast_ms":80,"max_fraction_percent":40,"preset_default_ms":{"a":1}},"light_leak":{"max_duration_us":1200000}}`, "exceeds max"},
		{"empty presets", `{"version":1,"canonical":{"fps_num":24,"fps_den":1},"transition":{"min_ms":80,"max_fast_ms":300,"max_fraction_percent":40,"preset_default_ms":{}},"light_leak":{"max_duration_us":1200000}}`, "preset_default_ms is empty"},
		{"zero leak cap", `{"version":1,"canonical":{"fps_num":24,"fps_den":1},"transition":{"min_ms":80,"max_fast_ms":300,"max_fraction_percent":40,"preset_default_ms":{"a":1}},"light_leak":{"max_duration_us":0}}`, "must be positive"},
		{"unknown field", `{"version":1,"canonical":{"fps_num":24,"fps_den":1,"extra":1},"transition":{"min_ms":80,"max_fast_ms":300,"max_fraction_percent":40,"preset_default_ms":{"a":1}},"light_leak":{"max_duration_us":1200000}}`, "unknown field"},
	}
	for _, testCase := range cases {
		if _, err := Parse([]byte(testCase.json)); err == nil || !strings.Contains(err.Error(), testCase.want) {
			t.Errorf("%s: err = %v, want %q", testCase.name, err, testCase.want)
		}
	}
}

// TestRenderIsDeterministic keeps the generated files stable: an unordered
// map would rewrite both files on every run.
func TestRenderIsDeterministic(t *testing.T) {
	raw := []byte(`{"version":1,
		"canonical":{"fps_num":24,"fps_den":1},
		"transition":{"min_ms":80,"max_fast_ms":300,"max_fraction_percent":40,
			"preset_default_ms":{"zoom_punch":180,"flash_white":180,"crossfade_fast":150}},
		"light_leak":{"max_duration_us":1200000}}`)
	first, err := Render(raw, ".")
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	second, err := Render(raw, ".")
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for index := range first {
		if !bytes.Equal(first[index].Data, second[index].Data) {
			t.Fatalf("%s is not deterministic", first[index].Path)
		}
	}
	if !bytes.Contains(first[0].Data, []byte("DefaultDurationCrossfadeFastMS = 150")) {
		t.Fatal("Go output must carry the preset constants")
	}
	if !bytes.Contains(first[1].Data, []byte("LIGHT_LEAK_MAX_DURATION_US: i64 = 1200000")) {
		t.Fatal("Rust output must carry the light-leak cap")
	}
}
