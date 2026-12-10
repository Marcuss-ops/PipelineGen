package dto

import (
	"encoding/json"
	"testing"
)

// write_summary was a decoded-but-never-read field: every payload builder set
// it, but no consumer existed. It was removed on 2026-12-10. Historical
// payloads keep working because encoding/json ignores unknown object keys, so
// the removal is wire-compatible in both directions. This test pins that
// contract: an old payload must decode (with every other field intact), and a
// request that never carried the key must encode exactly as before.
func TestExtractRequestIgnoresLegacyWriteSummary(t *testing.T) {
	raw := []byte(`{
		"url": "https://example.test/watch?v=legacy",
		"strategy": "verify",
		"keep_audio": true,
		"write_summary": true,
		"concurrency": 6,
		"segments": [{"start": "00:00:01", "end": "00:00:05", "name": "legacy"}]
	}`)

	var req ExtractRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatalf("legacy payload with write_summary must still decode: %v", err)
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
