package payloadcheck

import (
	"strings"
	"testing"
)

func TestEditorialEquivalenceDistinguishesRequiredLossFromExplicitRevision(t *testing.T) {
	requested := []EditorialDecision{
		{Language: "en", SceneID: "s1", Category: "clip", ClipID: "clip-old", StartMS: 0, EndMS: 1000, Revision: "r1"},
		{Language: "en", SceneID: "s1", Category: "phrases", Required: true, Revision: "r1"},
		{Language: "en", SceneID: "s2", Category: "entities", Revision: "r1"},
	}
	delivered := []EditorialDecision{
		{Language: "en", SceneID: "s1", Category: "clip", ClipID: "clip-new", StartMS: 0, EndMS: 1000, Revision: "r1"},
		{Language: "en", SceneID: "s2", Category: "clip", ClipID: "clip-2", Revision: "r1"},
	}
	comparison := CompareEditorialDecisions(requested, delivered, false)
	if comparison.OK() {
		t.Fatal("required phrase loss and unreviewed clip replacement must block")
	}
	codes := map[string]bool{}
	for _, d := range comparison.Differences {
		codes[d.Code] = d.Blocking
	}
	if codes["REQUIRED_OVERLAY_LOST"] != true || codes["OPTIONAL_OVERLAY_ABSENT"] != false || codes["CLIP_REPLACED"] != true {
		t.Fatalf("unexpected verdicts: %+v", codes)
	}
	revised := CompareEditorialDecisions(requested, delivered, true)
	for _, d := range revised.Differences {
		if d.Code == "CLIP_REPLACED" && d.Blocking {
			t.Fatal("an explicit revision must make a clip substitution non-blocking")
		}
	}
	if revised.OK() {
		t.Fatal("an explicit revision never excuses a required overlay that disappeared")
	}
	if !strings.Contains(revised.Summary(), "editorial_equivalence=") {
		t.Fatalf("summary missing: %q", revised.Summary())
	}
}
