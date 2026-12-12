package dto

import (
	"encoding/json"
	"strings"
	"testing"
)

// write_summary was a decoded-but-never-read field: every payload builder set
// it, but no consumer existed. It was removed on 2026-12-10. The DTO decode is
// now STRICT (ticket rossella-izzo-clips-20261212/04: a permissive decode made
// `campo_inventato` a silent 200), so a historical payload is accepted only
// after StripToleratedExtractFields removes the known-dead key. This test pins
// both halves: strictness for anything unknown, and wire-compatibility for the
// documented removal.
func TestExtractRequestDecodeIsStrict(t *testing.T) {
	raw := []byte(`{"url":"https://example.test/watch?v=legacy","campo_inventato":1}`)

	var req ExtractRequest
	err := json.Unmarshal(raw, &req)
	if err == nil {
		t.Fatal("an unknown field must fail the decode, not be ignored")
	}
	if !strings.Contains(err.Error(), `unknown field "campo_inventato"`) {
		t.Fatalf("error does not name the field: %v", err)
	}
}

func TestStripToleratedExtractFieldsKeepsLegacyPayloadWorking(t *testing.T) {
	raw := []byte(`{
		"url": "https://example.test/watch?v=legacy",
		"strategy": "verify",
		"keep_audio": true,
		"write_summary": true,
		"concurrency": 6,
		"segments": [{"start": "00:00:01", "end": "00:00:05", "name": "legacy"}]
	}`)

	stripped, err := StripToleratedExtractFields(raw)
	if err != nil {
		t.Fatalf("strip tolerated fields: %v", err)
	}
	var req ExtractRequest
	if err := json.Unmarshal(stripped, &req); err != nil {
		t.Fatalf("legacy payload with write_summary must still decode after stripping: %v", err)
	}
	if req.URL != "https://example.test/watch?v=legacy" {
		t.Fatalf("url = %q, want the legacy value", req.URL)
	}
	if req.KeepAudio == nil || !*req.KeepAudio {
		t.Fatalf("keep_audio was not decoded: %v", req.KeepAudio)
	}
	if req.Concurrency != 6 {
		t.Fatalf("concurrency = %d, want 6", req.Concurrency)
	}
	if len(req.Segments) != 1 || req.Segments[0].Name != "legacy" {
		t.Fatalf("segments were not decoded: %+v", req.Segments)
	}

	encoded, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal decoded request: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("decode re-encoded request: %v", err)
	}
	if _, present := fields["write_summary"]; present {
		t.Fatal("write_summary must not be re-emitted: the field no longer exists in the DTO")
	}
}

func TestStripToleratedExtractFieldsLeavesCleanPayloadByteIdentical(t *testing.T) {
	raw := []byte(`{"url":"https://example.test/watch?v=clean"}`)

	got, err := StripToleratedExtractFields(raw)
	if err != nil {
		t.Fatalf("strip tolerated fields: %v", err)
	}
	if string(got) != string(raw) {
		t.Fatalf("clean payload was rewritten: %s", got)
	}
}
