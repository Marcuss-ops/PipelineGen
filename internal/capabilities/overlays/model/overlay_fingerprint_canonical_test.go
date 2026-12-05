package model

import (
	"encoding/json"
	"testing"
)

// TestCanonicalJSONBytesPreservesRoundTripIdentity pins the contract that lets
// the generic fast path exist at all: for every input the canonical bytes are
// exactly the bytes a Marshal -> generic decode -> Marshal round trip produces,
// which is what the durable checkpoint writes and what old digests hashed.
func TestCanonicalJSONBytesPreservesRoundTripIdentity(t *testing.T) {
	cases := []struct {
		name  string
		value any
	}{
		{"string", "plain"},
		{"nil", nil},
		{"scalars", map[string]any{"b": true, "i": 3, "f": 1.5, "s": "x"}},
		{"nested generic", map[string]any{"m": map[string]any{"z": 1, "a": []any{1.5, "x", true}}}},
		{"typed chain segments", map[string]any{
			"chain_mode":     "sequential",
			"chain_segments": []ChainSegment{{Text: "primo", StartUS: 0, DurationUS: 10}, {Text: "secondo", StartUS: 10, DurationUS: 10}},
		}},
		{"mixed typed and generic", map[string]any{
			"typed":   []ChainSegment{{GroupID: "g", StartUS: 1, DurationUS: 2}},
			"generic": map[string]any{"k": []any{"v"}},
		}},
		{"typed struct", ChainSegment{Text: "solo", StartUS: 1, DurationUS: 2}},
	}
	want := func(v any) []byte {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var generic any
		if err := json.Unmarshal(raw, &generic); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		out, err := json.Marshal(generic)
		if err != nil {
			t.Fatalf("re-marshal: %v", err)
		}
		return out
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := CanonicalJSONBytes(c.value)
			if err != nil {
				t.Fatalf("CanonicalJSONBytes: %v", err)
			}
			if string(got) != string(want(c.value)) {
				t.Fatalf("canonical bytes drifted from the round trip:\n got: %s\nwant: %s", got, want(c.value))
			}
		})
	}
}

// TestComputeRenderKeyIgnoresInMemoryRepresentation pins that a typed param
// value and its decoded generic equivalent produce the same render key. This is
// the invariant the canonicalisation exists for; the fast path must not break it.
func TestComputeRenderKeyIgnoresInMemoryRepresentation(t *testing.T) {
	plan := OverlayPlan{Width: 1920, Height: 1080, FPSNum: 30, FPSDen: 1, RendererVersion: "chronon"}
	typed := OverlayItem{
		ID: "item", Kind: "text", TemplateID: "phrase_chain", Text: "x",
		StartUS: 0, DurationUS: 3_000_000,
		Params: map[string]any{
			"chain_segments": []ChainSegment{{Text: "a", StartUS: 0, DurationUS: 1_500_000}, {Text: "b", StartUS: 1_500_000, DurationUS: 1_500_000}},
		},
	}
	raw, err := json.Marshal(typed.Params)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	decodedItem := typed
	decodedItem.Params = decoded
	if got, want := ComputeRenderKey(plan, typed), ComputeRenderKey(plan, decodedItem); got != want {
		t.Fatalf("render key depends on in-memory representation: typed=%s decoded=%s", got, want)
	}
}
