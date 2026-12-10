package config

import (
	"reflect"
	"testing"
)

// TestClipRenderSettleWaitDefaultCoversMeasuredRender pins the 2026-12-10
// policy: the 48h telemetry put the clip.render stage at ~75s on average and
// recorded 550 deferral attempts under the former 60s budget. A default below
// that average makes every common clip pay a deferral plus its re-queue wait.
func TestClipRenderSettleWaitDefaultCoversMeasuredRender(t *testing.T) {
	field, ok := reflect.TypeOf(JobsConfig{}).FieldByName("ClipRenderSettleWaitSeconds")
	if !ok {
		t.Fatal("JobsConfig.ClipRenderSettleWaitSeconds is missing")
	}
	if got := field.Tag.Get("default"); got != "180" {
		t.Fatalf("clip_render_settle_wait_seconds default = %q, want 180", got)
	}
}
