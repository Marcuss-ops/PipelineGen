package script

import (
	"strings"
	"testing"
)

// A payload that POST /api/script/preflight accepts must also survive the
// worker's envelope decoder. These fields were missing from the hand-written
// whitelist, so the preflight said ok:true and the job failed one second later
// with "unknown field (accepted schema: ...)".
func TestDecodeEnvelopeV2AcceptsEveryDeclaredField(t *testing.T) {
	const item = `{"source":{"type":"text","topic":"t"},"script_params":{"target_words":800}}`
	cases := []struct {
		name string
		raw  string
	}{
		{
			name: "allow_script_overlap",
			raw:  `{"version":3,"correlation_id":"c1","allow_script_overlap":true,"script_overlap_authorization":{"operator":"ops","reference":"job-1","reason":"remake"},"items":[` + item + `]}`,
		},
		{
			name: "publishing_targets",
			raw:  `{"version":3,"correlation_id":"c1","final_job":true,"publishing_targets":[{"platform":"youtube"}],"items":[` + item + `]}`,
		},
		{
			name: "publication_metadata",
			raw:  `{"version":3,"correlation_id":"c1","final_job":true,"publication_metadata":{"title":"T"},"items":[` + item + `]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeEnvelopeV2([]byte(tc.raw))
			if err != nil && strings.Contains(err.Error(), "unknown field") {
				t.Fatalf("%s: declared field rejected as unknown: %v", tc.name, err)
			}
		})
	}
}

// The accepted-schema list is derived from the struct, so it must name every
// JSON field of the envelope: a new field is accepted by construction, and a
// field removed from the struct is no longer advertised.
func TestGenerationEnvelopeFieldsMatchStruct(t *testing.T) {
	want := map[string]bool{
		"version": true, "preset": true, "correlation_id": true,
		"force_refresh": true, "invalidation_scope": true, "allow_script_overlap": true, "script_overlap_authorization": true, "final_job": true,
		"publishing_targets": true, "publication_metadata": true, "items": true,
	}
	got := make(map[string]bool, len(generationEnvelopeFields))
	for _, name := range generationEnvelopeFields {
		got[name] = true
	}
	if len(got) != len(want) {
		t.Fatalf("accepted fields = %v, want %v", generationEnvelopeFields, want)
	}
	for name := range want {
		if !got[name] {
			t.Fatalf("accepted fields = %v, missing %q", generationEnvelopeFields, name)
		}
	}
}

// The override must survive decoding; silently dropping it would leave the
// preflight override in effect but the field absent from the persisted plan.
func TestDecodeEnvelopeV2KeepsAllowScriptOverlap(t *testing.T) {
	env, err := DecodeEnvelopeV2([]byte(`{"version":3,"correlation_id":"c1","allow_script_overlap":true,"script_overlap_authorization":{"operator":"ops","reference":"job-1","reason":"remake"},"items":[{"source":{"type":"text","topic":"t"},"script_params":{"target_words":800}}]}`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !env.AllowScriptOverlap {
		t.Fatal("allow_script_overlap was dropped during decode")
	}
	if env.ScriptOverlapAuthorization == nil || env.ScriptOverlapAuthorization.Operator != "ops" {
		t.Fatalf("script_overlap_authorization was dropped during decode: %+v", env.ScriptOverlapAuthorization)
	}
}
