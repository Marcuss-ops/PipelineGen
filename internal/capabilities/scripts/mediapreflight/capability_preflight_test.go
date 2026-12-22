package mediapreflight

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
)

type translatorStub struct {
	calls int32
	err   error
}

func (s *translatorStub) ProbeTranslation(_ context.Context, _, _ string) error {
	atomic.AddInt32(&s.calls, 1)
	return s.err
}

type fontStub struct{ err error }

func (s *fontStub) ProbeFont(context.Context, string) error { return s.err }

type backendStub struct{ err error }

func (s *backendStub) ProbeRenderBackend(context.Context, string, string) error { return s.err }

type remoteAssetStub struct {
	calls int32
	err   error
}

func (s *remoteAssetStub) ProbeRemoteAsset(context.Context, string, string) error {
	atomic.AddInt32(&s.calls, 1)
	return s.err
}

func categories(result PreflightResult) map[string]struct{} {
	out := make(map[string]struct{}, len(result.Failures))
	for _, f := range result.Failures {
		out[f.Category] = struct{}{}
	}
	return out
}

func TestCapabilityPreflightFailsBeforeFanOut(t *testing.T) {
	translator := &translatorStub{err: errors.New("local Argos translator unavailable")}
	remote := &remoteAssetStub{err: errors.New("asset not in media SSOT")}
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		TranslationProbe: translator,
		TranslationPairs: []LanguagePair{{Source: "en", Target: "it", ClipID: "clip-intro"}},
		FontProbe:        &fontStub{},
		FontIDs:          []string{"Inter"},
		BackendProbe:     &backendStub{},
		ProfileID:        "VELOX_ASSEMBLY_READY_V1",
		RenderBackend:    "vulkan",
		RemoteAssetProbe: remote,
		RemoteAssets:     []RemoteAssetRef{{AssetID: "yt_intro", SHA256: strings.Repeat("a", 64)}},
	})
	got := categories(result)
	for _, want := range []string{"subtitle_translator_unavailable", "asset_not_registered"} {
		if _, ok := got[want]; !ok {
			t.Fatalf("missing %q in %+v", want, result.Failures)
		}
	}
	if atomic.LoadInt32(&translator.calls) != 1 || atomic.LoadInt32(&remote.calls) != 1 {
		t.Fatalf("probe calls = %d/%d, want one each", atomic.LoadInt32(&translator.calls), atomic.LoadInt32(&remote.calls))
	}
}

func TestCapabilityPreflightDeduplicatesPairsAndAssets(t *testing.T) {
	translator := &translatorStub{}
	remote := &remoteAssetStub{}
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		TranslationProbe: translator,
		TranslationPairs: []LanguagePair{
			{Source: "en", Target: "it", ClipID: "c1"},
			{Source: "en", Target: "it", ClipID: "c2"},
			{Source: "en", Target: "en", ClipID: "c3"}, // no translation needed
		},
		RemoteAssetProbe: remote,
		RemoteAssets: []RemoteAssetRef{
			{AssetID: "a1"}, {AssetID: "a1"}, {AssetID: "a2"},
		},
	})
	if len(result.Failures) != 0 {
		t.Fatalf("healthy probes must not fail: %+v", result.Failures)
	}
	if gotT, gotR := atomic.LoadInt32(&translator.calls), atomic.LoadInt32(&remote.calls); gotT != 1 || gotR != 2 {
		t.Fatalf("deduplication broken: translator=%d remote=%d", gotT, gotR)
	}
}

func TestMissingProbeFailsClosed(t *testing.T) {
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		TranslationPairs: []LanguagePair{{Source: "es", Target: "it", ClipID: "c1"}},
		RemoteAssets:     []RemoteAssetRef{{AssetID: "a1"}},
		FontIDs:          []string{"Inter"},
		ProfileID:        "V3",
	})
	got := categories(result)
	for _, want := range []string{"subtitle_translator_unavailable", "asset_not_registered", "font_unavailable", "backend_unavailable"} {
		if _, ok := got[want]; !ok {
			t.Fatalf("missing %q in %+v", want, result.Failures)
		}
	}
}

func TestValidateWindowBudget(t *testing.T) {
	cases := []struct {
		name    string
		budget  *WindowBudget
		wantErr bool
	}{
		{"covered", &WindowBudget{CertifiedCoverageMS: 120000, NarrationEstimateMS: 100000, FixedSectionsMS: 15000}, false},
		{"narration longer than physical coverage", &WindowBudget{CertifiedCoverageMS: 62000, NarrationEstimateMS: 70000}, true},
		{"below minimum", &WindowBudget{CertifiedCoverageMS: 1800000, MinDurationMS: 1920000}, true},
		{"above maximum", &WindowBudget{CertifiedCoverageMS: 3450000, MaxDurationMS: 2520000}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := validateWindowBudget(tc.budget)
			if (f != nil) != tc.wantErr {
				t.Fatalf("failure = %+v, wantErr=%v", f, tc.wantErr)
			}
		})
	}
}

func TestGateBindsVerdictToFrozenPlan(t *testing.T) {
	result := RunMediaPreflight(context.Background(), MediaPreflightInput{
		TranslationPairs: []LanguagePair{{Source: "en", Target: "it", ClipID: "c1"}},
	})
	gate := NewGate("plan-sha-1", result)
	if !gate.Blocks() || gate.ValidFor("plan-sha-1") {
		t.Fatal("a failed preflight must block the fan-out")
	}
	healthy := NewGate("plan-sha-1", PreflightResult{})
	if !healthy.ValidFor("plan-sha-1") {
		t.Fatal("a healthy frozen plan must pass")
	}
	if healthy.ValidFor("plan-sha-2") || healthy.ValidFor("") {
		t.Fatal("a mutated or unhashed plan must be revalidated")
	}
}
