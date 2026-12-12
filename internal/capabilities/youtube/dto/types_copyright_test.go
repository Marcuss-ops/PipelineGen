package dto

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// TestCopyrightTransformValidateMatchesContract pins the bounds of
// mediaexec.v2 (zoom_percent 0..25) — the same limits
// BrainRust/pipelinegen-muscles/src/config.rs enforces at cut time.
func TestCopyrightTransformValidateMatchesContract(t *testing.T) {
	for _, ok := range []float64{0, 0.5, 5, 25} {
		c := &CopyrightTransform{ZoomPercent: ok, Mirror: true}
		if err := c.Validate(); err != nil {
			t.Fatalf("zoom=%v rejected: %v", ok, err)
		}
	}
	for _, bad := range []float64{-1, 25.5, 100, math.NaN(), math.Inf(1)} {
		if err := (&CopyrightTransform{ZoomPercent: bad}).Validate(); err == nil {
			t.Fatalf("zoom=%v accepted", bad)
		}
	}
	if err := (*CopyrightTransform)(nil).Validate(); err != nil {
		t.Fatalf("nil transform must be a no-op, got %v", err)
	}
}

// TestExtractRequestCarriesCopyright proves the field survives the wire shape
// the endpoint enqueues (the handler marshals the whole request into the job
// payload).
func TestExtractRequestCarriesCopyright(t *testing.T) {
	raw := `{"url":"https://www.youtube.com/watch?v=Fh1Ug7_8qoo","copyright":{"zoom_percent":5,"mirror":true,"old_tv_audio":true}}`
	var req ExtractRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if req.Copyright == nil || req.Copyright.ZoomPercent != 5 || !req.Copyright.Mirror || !req.Copyright.OldTVAudio {
		t.Fatalf("copyright not decoded: %+v", req.Copyright)
	}
	out, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !strings.Contains(string(out), `"copyright":{"zoom_percent":5,"mirror":true,"old_tv_audio":true}`) {
		t.Fatalf("copyright lost on re-encode: %s", out)
	}
}
