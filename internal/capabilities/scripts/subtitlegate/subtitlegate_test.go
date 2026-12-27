package subtitlegate

import (
	"errors"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

func readyTrack(lang, text string) *detail.TextTrack {
	return &detail.TextTrack{
		ID: 42, AssetID: "clip-1", LanguageCode: lang, SourceLanguageCode: lang,
		TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady,
		IsCurrent: true, IsOriginal: true, TextContent: text,
		TextHash: "hash-" + text,
	}
}

func TestIssueWindowBoundaryExactPartialAndSourceInNonZero(t *testing.T) {
	track := readyTrack("it", "ciao")
	cues := []detail.TimedCue{{StartMs: 20000, EndMs: 24000, Text: "ciao"}}
	req := Request{SceneID: "s1", AssetID: "clip-1", Language: "IT", StartMS: 0, EndMS: 6917}
	if _, v := Issue(req, track, cues); v == nil || v.Code != "window_empty" || v.CueStartMS != 20000 || v.CueEndMS != 24000 {
		t.Fatalf("out-of-window verdict = %+v, want window_empty naming 20000–24000", v)
	}
	// Exact boundary: cue starting at window start and ending at window end passes.
	req = Request{SceneID: "s2", AssetID: "clip-1", Language: "it", StartMS: 20000, EndMS: 24000}
	cert, v := Issue(req, track, cues)
	if v != nil {
		t.Fatalf("exact boundary rejected: %v", v)
	}
	if cert.Language != "it" || cert.CueCount != 1 {
		t.Fatalf("certificate = %+v, want language it and 1 cue", cert)
	}
	if cert.StartMS != 20000 || cert.EndMS != 24000 {
		t.Fatalf("certificate window = [%d,%d]", cert.StartMS, cert.EndMS)
	}
	// Partial cue clipped by window boundary still certifies.
	req = Request{SceneID: "s3", AssetID: "clip-1", Language: "it", StartMS: 21000, EndMS: 21500}
	cert, v = Issue(req, track, cues)
	if v != nil || cert.CueStartMS != 21000 || cert.CueEndMS != 21500 {
		t.Fatalf("partial cue = cert %+v violation %+v", cert, v)
	}
}

func TestIssueRejectsWrongLanguageAndPromptText(t *testing.T) {
	cues := []detail.TimedCue{{StartMs: 0, EndMs: 1000, Text: "hello"}}
	req := Request{SceneID: "s", AssetID: "clip-1", Language: "it", StartMS: 0, EndMS: 5000}
	if _, v := Issue(req, readyTrack("en", "hello"), cues); v == nil || v.Code != "language_mismatch" {
		t.Fatalf("wrong language = %+v, want language_mismatch", v)
	}
	prompt := readyTrack("it", "Clip description: a man walks")
	if _, v := Issue(req, prompt, cues); v == nil || v.Code != "track_unusable" {
		t.Fatalf("prompt track = %+v, want track_unusable", v)
	}
}

func TestNoSpeechRequiresExplicitPolicy(t *testing.T) {
	req := Request{SceneID: "s", AssetID: "clip-1", Language: "it", StartMS: 0, EndMS: 5000, NoSpeech: true}
	if _, v := Issue(req, nil, nil); v == nil || v.Code != "NO_SPEECH" {
		t.Fatalf("NO_SPEECH without policy = %+v, want NO_SPEECH", v)
	}
	req.AcceptNoSpeech = true
	cert, v := Issue(req, nil, nil)
	if v != nil || !cert.NoSpeech || cert.Digest == "" {
		t.Fatalf("NO_SPEECH accepted = cert %+v violation %+v", cert, v)
	}
	if err := Verify(cert, req, nil, nil); err != nil {
		t.Fatalf("fresh NO_SPEECH certificate rejected: %v", err)
	}
}

func TestVerifyRejectsStaleTrackCuesAndWindow(t *testing.T) {
	track := readyTrack("it", "ciao")
	cues := []detail.TimedCue{{StartMs: 0, EndMs: 2000, Text: "ciao"}}
	req := Request{SceneID: "s", AssetID: "clip-1", Language: "it", StartMS: 0, EndMS: 5000}
	cert, v := Issue(req, track, cues)
	if v != nil {
		t.Fatal(v)
	}
	if err := Verify(cert, req, track, cues); err != nil {
		t.Fatalf("fresh certificate rejected: %v", err)
	}
	// Cues changed after issuance -> cues_changed.
	changedCues := []detail.TimedCue{{StartMs: 0, EndMs: 2000, Text: "ciao!"}}
	var stale *Violation
	if err := Verify(cert, req, track, changedCues); !errors.As(err, &stale) || stale.Code != "cues_changed" {
		t.Fatalf("changed cues err = %v, want cues_changed", err)
	}
	// Track swapped to another language -> track_language_changed.
	other := readyTrack("en", "hello")
	if err := Verify(cert, req, other, cues); !errors.As(err, &stale) || stale.Code != "track_language_changed" {
		t.Fatalf("changed language err = %v, want track_language_changed", err)
	}
	// Window changed -> window_changed.
	req2 := req
	req2.EndMS = 6000
	if err := Verify(cert, req2, track, cues); !errors.As(err, &stale) || stale.Code != "window_changed" {
		t.Fatalf("changed window err = %v, want window_changed", err)
	}
	// Replacement track with same content but different row id -> track_changed.
	replaced := readyTrack("it", "ciao")
	replaced.ID = 99
	if err := Verify(cert, req, replaced, cues); !errors.As(err, &stale) || stale.Code != "track_changed" {
		t.Fatalf("changed track err = %v, want track_changed", err)
	}
}

func TestEffectiveWindowHandlesSourceInNonZeroAndUnbounded(t *testing.T) {
	if s, e, ok := EffectiveWindow(18000, 24000, 6917); !ok || s != 18000 || e != 24000 {
		t.Fatalf("source_in/out window = [%d,%d] bounded=%t", s, e, ok)
	}
	if s, e, ok := EffectiveWindow(1000, 0, 5000); !ok || s != 1000 || e != 6000 {
		t.Fatalf("source_in+max window = [%d,%d] bounded=%t", s, e, ok)
	}
	if s, e, ok := EffectiveWindow(0, 0, 0); ok || s != 0 || e != 0 {
		t.Fatalf("unbounded = [%d,%d] bounded=%t", s, e, ok)
	}
}

func TestViolationShapeAndDigitDeterministic(t *testing.T) {
	track := readyTrack("it", "ciao")
	cues1 := []detail.TimedCue{{StartMs: 0, EndMs: 2000, Text: "b"}, {StartMs: 0, EndMs: 1000, Text: "a"}}
	cues2 := []detail.TimedCue{cues1[1], cues1[0]}
	req := Request{SceneID: "s", AssetID: "clip-1", Language: "it", StartMS: 0, EndMS: 5000}
	c1, v := Issue(req, track, cues1)
	if v != nil {
		t.Fatal(v)
	}
	c2, v := Issue(req, track, cues2)
	if v != nil {
		t.Fatal(v)
	}
	if c1.Digest != c2.Digest {
		t.Fatalf("digest depends on cue order: %s vs %s", c1.Digest, c2.Digest)
	}
	if !strings.Contains(c1.Digest, "") || len(c1.Digest) != 64 {
		t.Fatalf("digest = %q, want sha256 hex", c1.Digest)
	}
}

func TestIssueAllBlocksTheWholeFanOut(t *testing.T) {
	cues := []detail.TimedCue{{StartMs: 0, EndMs: 2000, Text: "ciao"}}
	requests := []Request{
		{SceneID: "valid", AssetID: "clip-1", Language: "it", StartMS: 0, EndMS: 1000},
		{SceneID: "prompt", AssetID: "clip-2", Language: "it", StartMS: 0, EndMS: 1000},
	}
	batch := IssueAll(requests, func(req Request) (*detail.TextTrack, []detail.TimedCue, error) {
		if req.SceneID == "prompt" {
			return readyTrack("it", "Clip description: unauthoritative"), cues, nil
		}
		return readyTrack("it", "ciao"), cues, nil
	})
	if batch.OK() || len(batch.Violations) != 1 || batch.Violations[0].Code != "track_unusable" {
		t.Fatalf("batch must block on the prompt-only track: %+v", batch)
	}
	if _, ok := batch.Certificates["valid"]; !ok {
		t.Fatal("the valid window certificate must still be reported for diagnosis")
	}
	batch = IssueAll(requests[:1], func(Request) (*detail.TextTrack, []detail.TimedCue, error) {
		return readyTrack("it", "ciao"), cues, nil
	})
	if !batch.OK() || len(batch.Certificates) != 1 {
		t.Fatalf("valid batch = %+v", batch)
	}
}
