package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestUpgradePayloadV2ToV3MovesRetiredFields(t *testing.T) {
	input := []byte(`{
  "version": 2,
  "preset": "custom",
  "items": [{
    "id": "item-1",
    "script_params": {"force_refresh": true, "voiceover_group": "narration", "target_words": 200},
    "output": {"audio": {"mode": "original"}, "keep": true},
    "audio": {"mode": "original"},
    "map_type": "chronon_editorial",
    "map_camera_animation": "push_in",
    "map_label_animation": "fade",
    "map_presentation": {"style": "chronon_editorial", "camera": "push_in"}
  }]
}`)

	got, err := upgradePayloadV2ToV3(input)
	if err != nil {
		t.Fatalf("upgradePayloadV2ToV3: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if doc["version"] != float64(3) || doc["force_refresh"] != true {
		t.Fatalf("envelope = %#v", doc)
	}
	items := doc["items"].([]any)
	item := items[0].(map[string]any)
	params := item["script_params"].(map[string]any)
	output := item["output"].(map[string]any)
	presentation := item["map_presentation"].(map[string]any)
	if params["voiceover_group"] != nil || params["force_refresh"] != nil || params["target_words"] != float64(200) {
		t.Fatalf("script_params = %#v", params)
	}
	if output["voiceover_group"] != "narration" || output["keep"] != true || output["audio"] != nil {
		t.Fatalf("output = %#v", output)
	}
	if item["audio"] == nil || item["map_type"] != nil || item["map_camera_animation"] != nil || item["map_label_animation"] != nil {
		t.Fatalf("item = %#v", item)
	}
	if presentation["style"] != "chronon_editorial" || presentation["camera"] != "push_in" {
		t.Fatalf("map_presentation = %#v", presentation)
	}
	if !json.Valid(got) || !strings.HasSuffix(string(got), "\n") {
		t.Fatalf("output is not valid newline-terminated JSON: %q", got)
	}
}

func TestUpgradePayloadV2ToV3RejectsConflictsWithoutWritingOutput(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "v2.json")
	outPath := filepath.Join(dir, "v3.json")
	input := `{"version":2,"force_refresh":false,"items":[{"script_params":{"force_refresh":true}}]}`
	if err := os.WriteFile(inPath, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := capture(t, func() int {
		return run([]string{"payload", "upgrade-v3", "--in", inPath, "--out", outPath})
	})
	if code != exitFailure || !strings.Contains(errOut, "conflicts with envelope force_refresh") {
		t.Fatalf("exit=%d err=%q", code, errOut)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("output exists after conflicting migration (stat err=%v)", err)
	}
	gotInput, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotInput) != input {
		t.Fatalf("input changed after failed migration: %q", gotInput)
	}
}

func TestUpgradePayloadV2ToV3RejectsVersionThree(t *testing.T) {
	if _, err := upgradePayloadV2ToV3([]byte(`{"version":3,"items":[]}`)); err == nil || !strings.Contains(err.Error(), "expected envelope version 2") {
		t.Fatalf("error = %v", err)
	}
}

func TestUpgradePayloadV2ToV3ProducesAcceptedEnvelopeFromArchivedFixture(t *testing.T) {
	path := filepath.Join("..", "..", "tests", "fixtures", "script-generation", "v2", "margot-robbie-10-correct.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read archived V2 fixture: %v", err)
	}
	upgraded, err := upgradePayloadV2ToV3(raw)
	if err != nil {
		t.Fatalf("upgrade archived fixture: %v", err)
	}
	env, err := scriptpkg.DecodeGenerationEnvelopeStrict(upgraded)
	if err != nil {
		t.Fatalf("decode upgraded fixture: %v", err)
	}
	if env.Version != 3 {
		t.Fatalf("upgraded version = %d, want 3", env.Version)
	}
	if err := env.Validate(); err != nil {
		t.Fatalf("upgraded fixture fails V3 validation: %v", err)
	}
}

func TestUpgradePayloadV2ToV3RejectsEveryConflictingAlias(t *testing.T) {
	cases := []struct {
		name, payload, want string
	}{
		{
			name:    "voiceover group",
			payload: `{"version":2,"items":[{"script_params":{"voiceover_group":"old"},"output":{"voiceover_group":"new"}}]}`,
			want:    "script_params.voiceover_group conflicts with items[0].output.voiceover_group",
		},
		{
			name:    "audio",
			payload: `{"version":2,"items":[{"audio":{"mode":"original"},"output":{"audio":{"mode":"music"}}}]}`,
			want:    "items[0].output.audio conflicts with items[0].audio",
		},
		{
			name:    "map style",
			payload: `{"version":2,"items":[{"map_type":"road","map_presentation":{"style":"satellite"}}]}`,
			want:    "items[0].map_type conflicts with items[0].map_presentation.style",
		},
		{
			name:    "map camera",
			payload: `{"version":2,"items":[{"map_camera_animation":"push_in","map_presentation":{"camera":"orbit"}}]}`,
			want:    "items[0].map_camera_animation conflicts with items[0].map_presentation.camera",
		},
		{
			name:    "per-item refresh",
			payload: `{"version":2,"items":[{"script_params":{"force_refresh":true}},{"script_params":{"force_refresh":false}}]}`,
			want:    "items[1].script_params.force_refresh conflicts with envelope force_refresh",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := upgradePayloadV2ToV3([]byte(tc.payload)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
