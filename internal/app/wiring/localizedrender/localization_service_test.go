package localizedrender

// localization_service_test.go — the composition root: NewLocalizationService
// (fail-closed wiring) + Localize (the full fan-out entry) +
// LocalizationConfigFromConfig (deterministic deployment facts).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/localization"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/render"
	scriptgeneration "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

// ── service fakes ───────────────────────────────────────────────────

// fakeServiceSourceResolver returns fixed SourceFacts for the fan-out entry.
type fakeServiceSourceResolver struct {
	facts localization.SourceFacts
	err   error
}

func (f fakeServiceSourceResolver) ResolveSource(_ context.Context, assetID string) (localization.SourceFacts, error) {
	if f.err != nil {
		return localization.SourceFacts{}, f.err
	}
	return f.facts, nil
}

// fakeServiceTrackResolver returns a READY track ref per (asset, language).
type fakeServiceTrackResolver struct{}

func (fakeServiceTrackResolver) ResolveTrack(_ context.Context, _ string, language string, _ detail.TextTrackKind) (*localization.TrackRef, error) {
	if language == "missing" {
		return nil, errors.New("no READY track")
	}
	return &localization.TrackRef{TrackID: int64(len(language) * 10), SHA256: "track-" + language}, nil
}

// fakeServiceSubtitleResolver echoes the plan's expected hash as the text
// hash so the wire always matches a well-formed plan.
type fakeServiceSubtitleResolver struct{}

func (fakeServiceSubtitleResolver) ResolveSubtitleTrack(_ context.Context, trackID int64, expected string) (*localization.ResolvedSubtitleTrack, error) {
	return &localization.ResolvedSubtitleTrack{
		TrackID:  trackID,
		Cues:     []detail.TimedCue{{StartMs: 0, EndMs: 1000, Text: "cue"}},
		TextHash: expected,
	}, nil
}

// fakeServiceSubtitleCompiler produces a deterministic ASS asset.
type fakeServiceSubtitleCompiler struct{}

func (fakeServiceSubtitleCompiler) Compile(_ context.Context, in localization.SubtitleCompileInput) (*localization.SubtitleAsset, error) {
	// The subtitle wire re-hashes the compiled file and fails closed when it is
	// missing or its digest disagrees with the declared value. Materialize the
	// bytes so this fake exercises that contract instead of bypassing it.
	path := "/tmp/ass/" + in.ClipID + "." + in.Language + ".ass"
	payload := []byte("ass-" + in.Language)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(payload)
	return &localization.SubtitleAsset{
		LocalPath: path,
		SHA256:    hex.EncodeToString(sum[:]),
		StyleHash: in.StyleHash,
		TrackID:   in.TrackID,
	}, nil
}

// fakeServiceExecutor executes the sealed render plan and returns verified
// facts without touching Rust.
type fakeServiceExecutor struct{}

func (fakeServiceExecutor) Execute(_ context.Context, plan render.RenderPlan, _ *localization.SubtitleAsset) (localization.RenderFacts, error) {
	return localization.RenderFacts{
		LocalPath:  plan.OutputPath,
		SHA256:     strings.Repeat("a", 64),
		SizeBytes:  1234,
		DurationMS: 10000,
		VideoCodec: "h264",
		AudioCodec: "aac",
	}, nil
}

// fakeServiceUploader records every upload input and returns a Drive result.
type fakeServiceUploader struct {
	mu  sync.Mutex
	got []localization.DriveUploadInput
}

func (f *fakeServiceUploader) Upload(_ context.Context, in localization.DriveUploadInput) (*localization.DriveUploadResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, in)
	return &localization.DriveUploadResult{FileID: "drive-" + in.Language, Link: "https://drive/" + in.Language}, nil
}

func testServiceConfig() LocalizationConfig {
	return LocalizationConfig{
		SourceLanguage:    "en",
		OutputProfileHash: "profile-sha",
		RendererVersion:   "renderer-v1",
		SubtitleStyleHash: "style-sha",
		EncoderPolicyHash: strings.Repeat("b", 64),
		WorkDir:           "/tmp/renders",
	}
}

func newTestLocalizationService(t *testing.T) (*LocalizationService, *fakeServiceUploader) {
	t.Helper()
	uploader := &fakeServiceUploader{}
	svc, err := NewLocalizationService(LocalizationDeps{
		Sources: fakeServiceSourceResolver{facts: localization.SourceFacts{
			AssetID:    "source-asset-1",
			LocalPath:  "/media/source.mp4",
			SHA256:     strings.Repeat("a", 64),
			DurationMS: 10000,
			FrameRate:  audio.IntegerFrameRate(30),
		}},
		TrackResolver:    fakeServiceTrackResolver{},
		SubtitleResolver: fakeServiceSubtitleResolver{},
		SubtitleCompiler: fakeServiceSubtitleCompiler{},
		Executor:         fakeServiceExecutor{},
		Uploader:         uploader,
	}, testServiceConfig())
	if err != nil {
		t.Fatalf("NewLocalizationService: %v", err)
	}
	return svc, uploader
}

// ── NewLocalizationService (fail-closed wiring) ─────────────────────

func TestNewLocalizationService_FailsClosedOnMissingPorts(t *testing.T) {
	base := func() LocalizationDeps {
		return LocalizationDeps{
			Sources:          fakeServiceSourceResolver{},
			TrackResolver:    fakeServiceTrackResolver{},
			SubtitleResolver: fakeServiceSubtitleResolver{},
			SubtitleCompiler: fakeServiceSubtitleCompiler{},
			Executor:         fakeServiceExecutor{},
			Uploader:         &fakeServiceUploader{},
		}
	}
	cases := map[string]func(*LocalizationDeps){
		"nil sources":           func(d *LocalizationDeps) { d.Sources = nil },
		"nil track resolver":    func(d *LocalizationDeps) { d.TrackResolver = nil },
		"nil subtitle resolver": func(d *LocalizationDeps) { d.SubtitleResolver = nil },
		"nil subtitle compiler": func(d *LocalizationDeps) { d.SubtitleCompiler = nil },
		"nil executor":          func(d *LocalizationDeps) { d.Executor = nil },
		"nil uploader":          func(d *LocalizationDeps) { d.Uploader = nil },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			deps := base()
			mutate(&deps)
			if _, err := NewLocalizationService(deps, testServiceConfig()); err == nil {
				t.Fatalf("NewLocalizationService must fail closed on %s", name)
			}
		})
	}
}

// ── Localize (fan-out entry) ────────────────────────────────────────

func localizationRequestFor(langs ...string) localization.LocalizationRequest {
	req := localization.LocalizationRequest{RenderConcurrency: 2}
	for i, l := range langs {
		req.Languages = append(req.Languages, localization.LanguageRequest{Language: l, Priority: i})
	}
	return req
}

func TestLocalize_RunsFullFanOut(t *testing.T) {
	svc, uploader := newTestLocalizationService(t)

	result, err := svc.Localize(context.Background(), LocalizeInput{
		AssetID:  "source-asset-1",
		JobID:    "job-1",
		SceneID:  "scene-1",
		ClipID:   "clip-1",
		Request:  localizationRequestFor("en", "es"),
		FolderID: "folder-1",
	})
	if err != nil {
		t.Fatalf("Localize: %v", err)
	}
	if len(result.Artifacts) != 2 {
		t.Fatalf("artifacts: got %d, want 2", len(result.Artifacts))
	}
	for i, lang := range []string{"en", "es"} {
		if result.Artifacts[i].Language != lang {
			t.Fatalf("artifacts[%d].Language = %q, want %q", i, result.Artifacts[i].Language, lang)
		}
		if result.Artifacts[i].Status != localization.LocalizedClipUploaded {
			t.Fatalf("artifacts[%d].Status = %q, want UPLOADED", i, result.Artifacts[i].Status)
		}
	}
	if len(result.Failures) != 0 {
		t.Fatalf("failures: got %d, want 0", len(result.Failures))
	}
	// The uploader must receive the deterministic regenerated-artifact filename
	// (clip + language + content digest) and the certified content hash.
	if len(uploader.got) != 2 {
		t.Fatalf("uploader calls: got %d, want 2", len(uploader.got))
	}
	byLang := map[string]localization.DriveUploadInput{}
	for _, in := range uploader.got {
		byLang[in.Language] = in
	}
	for _, lang := range []string{"en", "es"} {
		in, ok := byLang[lang]
		if !ok {
			t.Fatalf("uploader never received language %q", lang)
		}
		if in.Filename != "clip-1."+lang+".aaaaaaaaaaaa.mp4" || in.FolderID != "folder-1" {
			t.Fatalf("uploader input for %q = %+v", lang, in)
		}
		if in.ContentHash != strings.Repeat("a", 64) {
			t.Fatalf("uploader content hash for %q = %q", lang, in.ContentHash)
		}
	}
}

func TestLocalize_RejectsInvalidRequest(t *testing.T) {
	svc, _ := newTestLocalizationService(t)
	_, err := svc.Localize(context.Background(), LocalizeInput{
		AssetID: "source-asset-1",
		Request: localization.LocalizationRequest{}, // empty languages
	})
	if err == nil {
		t.Fatal("Localize must reject an invalid request")
	}
}

func TestLocalize_PropagatesSourceResolutionError(t *testing.T) {
	svc, _ := newTestLocalizationService(t)
	svc.sources = fakeServiceSourceResolver{err: errors.New("asset not found")}
	if _, err := svc.Localize(context.Background(), LocalizeInput{
		AssetID: "missing",
		Request: localizationRequestFor("en"),
	}); err == nil {
		t.Fatal("Localize must propagate a source resolution error")
	}
}

func TestLocalize_PropagatesPlanBuildError(t *testing.T) {
	svc, _ := newTestLocalizationService(t)
	// The "missing" language has no READY track → plan build fails.
	req := localizationRequestFor("en", "missing")
	if _, err := svc.Localize(context.Background(), LocalizeInput{
		AssetID: "source-asset-1",
		Request: req,
	}); err == nil {
		t.Fatal("Localize must propagate a plan build error")
	}
}

func TestLocalize_SourceLanguageOverride(t *testing.T) {
	svc, _ := newTestLocalizationService(t)
	// Source language override changes which language burns the transcript;
	// the fan-out must still succeed (both languages resolve to tracks).
	result, err := svc.Localize(context.Background(), LocalizeInput{
		AssetID:        "source-asset-1",
		SourceLanguage: "it",
		Request:        localizationRequestFor("it", "es"),
		FolderID:       "folder-1",
	})
	if err != nil {
		t.Fatalf("Localize: %v", err)
	}
	if len(result.Artifacts) != 2 {
		t.Fatalf("artifacts: got %d, want 2", len(result.Artifacts))
	}
}

func TestLocalize_NilReceiverFailsClosed(t *testing.T) {
	var svc *LocalizationService
	if _, err := svc.Localize(context.Background(), LocalizeInput{AssetID: "x", Request: localizationRequestFor("en")}); err == nil {
		t.Fatal("Localize on a nil service must fail")
	}
}

// ── LocalizationConfigFromConfig ────────────────────────────────────

func TestLocalizationConfigFromConfig_Deterministic(t *testing.T) {
	cfg := &config.Config{}
	c1 := LocalizationConfigFromConfig(cfg)
	c2 := LocalizationConfigFromConfig(cfg)
	if c1.OutputProfileHash != c2.OutputProfileHash || c1.EncoderPolicyHash != c2.EncoderPolicyHash {
		t.Fatalf("config facts must be deterministic: %+v vs %+v", c1, c2)
	}
	if len(c1.OutputProfileHash) != 64 || len(c1.EncoderPolicyHash) != 64 {
		t.Fatalf("profile/policy hashes must be 64-hex: %q / %q", c1.OutputProfileHash, c1.EncoderPolicyHash)
	}
	if c1.RendererVersion != LocalizationRendererVersion || c1.SubtitleStyleHash != LocalizationSubtitleStyleHash {
		t.Fatalf("canonical constants not applied: %+v", c1)
	}
	if c1.SourceLanguage != "en" {
		t.Fatalf("default source language = %q, want en", c1.SourceLanguage)
	}
}

func TestLocalizationConfigFromConfig_ProfileChangeBumpsHash(t *testing.T) {
	cfg := &config.Config{}
	base := LocalizationConfigFromConfig(cfg)
	cfg.Video.Width = 1280
	cfg.Video.Height = 720
	changed := LocalizationConfigFromConfig(cfg)
	if base.OutputProfileHash == changed.OutputProfileHash {
		t.Fatal("profile change must bump the output profile hash")
	}
}

// ── end-to-end: mute intro through the real fan-out ─────────────────

// mustNotResolveTrack is the plan builder's text-track seam. A no-burn plan
// resolves no track at all, so any call here means the mute intro was still
// being asked to prove a transcript it never burns.
type mustNotResolveTrack struct{ t *testing.T }

func (f mustNotResolveTrack) ResolveTrack(context.Context, string, string, detail.TextTrackKind) (*localization.TrackRef, error) {
	f.t.Error("a clean plan resolved a text track; a mute intro must not demand subtitles")
	return nil, errors.New("unexpected text-track resolution")
}

// mustNotResolveSubtitle is the subtitle wire's seam: with burn disabled the
// renderer must not resolve, compile or hash an ASS artifact.
type mustNotResolveSubtitle struct{ t *testing.T }

func (f mustNotResolveSubtitle) ResolveSubtitleTrack(context.Context, int64, string) (*localization.ResolvedSubtitleTrack, error) {
	f.t.Error("a clean render resolved a subtitle track; the ASS wire must not run")
	return nil, errors.New("unexpected subtitle resolution")
}

// cleanClipExecutor is the render boundary of the end-to-end mute-intro test.
// It records the exact render plan + subtitle asset the renderer handed it and
// returns a complete certified fact set. A non-nil subtitle asset fails the
// render, because a certified clean clip has no burned text.
type cleanClipExecutor struct {
	plans          []render.RenderPlan
	subtitleAssets []*localization.SubtitleAsset
}

func (f *cleanClipExecutor) Execute(_ context.Context, plan render.RenderPlan, subtitle *localization.SubtitleAsset) (localization.RenderFacts, error) {
	f.plans = append(f.plans, plan)
	f.subtitleAssets = append(f.subtitleAssets, subtitle)
	if subtitle != nil {
		return localization.RenderFacts{}, fmt.Errorf("clean render received subtitle asset %q", subtitle.LocalPath)
	}
	return localization.RenderFacts{
		LocalPath:          plan.OutputPath,
		SHA256:             strings.Repeat("c", 64),
		SizeBytes:          4096,
		DurationMS:         6500,
		VideoCodec:         "h264",
		AudioCodec:         "aac",
		FrameCount:         195,
		DurationUS:         6_500_000,
		ProfileID:          "VELOX_CLEAN_V1",
		CopyEligible:       true,
		FirstFrameKeyframe: true,
		ClosedGOP:          true,
		ExtradataSHA256:    strings.Repeat("d", 64),
	}, nil
}

// TestLocalizedRender_MuteIntroRendersCertifiedCleanClipEvenWithSubtitlesEnabled
// is the end-to-end mute-intro contract: a fixed-media intro whose ASR found no
// speech must flow through the REAL composition root (plan builder → renderer →
// sealed render plan → scheduler → publisher) and produce a certified clip with
// subtitles ENABLED in the payload. The clip is clean, not failed: no text track
// is resolved, no ASS is wired, the executor receives no subtitle asset, and the
// certified artifact reaches the runner as UPLOADED with the renderer's full
// copy-readiness certificate.
func TestLocalizedRender_MuteIntroRendersCertifiedCleanClipEvenWithSubtitlesEnabled(t *testing.T) {
	executor := &cleanClipExecutor{}
	uploader := &fakeServiceUploader{}
	cfg := testServiceConfig()
	cfg.WorkDir = t.TempDir()
	svc, err := NewLocalizationService(LocalizationDeps{
		Sources: fakeServiceSourceResolver{facts: localization.SourceFacts{
			AssetID:    "clip-1",
			LocalPath:  "/media/clip-1.mp4",
			SHA256:     strings.Repeat("a", 64),
			DurationMS: 6500,
			FrameRate:  audio.IntegerFrameRate(30),
		}},
		TrackResolver:    mustNotResolveTrack{t: t},
		SubtitleResolver: mustNotResolveSubtitle{t: t},
		SubtitleCompiler: fakeServiceSubtitleCompiler{},
		Executor:         executor,
		Uploader:         uploader,
	}, cfg)
	if err != nil {
		t.Fatalf("NewLocalizationService: %v", err)
	}

	tracks := &recordingTrackRepo{ready: map[string][]detail.TimedCue{}}
	a := newLocalizedRenderEnqueuerAdapter(svc, tracks, &recordingCueWriter{}, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "en",
		FolderID:       "folder-1",
		FolderAdmin:    &localizedRenderFolderAdmin{},
	}, zap.NewNop(),
		&fakeClipAssets{resolved: map[string]cliprender.AssetRef{
			"clip-1": {AssetID: "clip-1", MediaType: "video", LocalPath: "/media/clip-1.mp4"},
		}},
		&fakeClipMaterializer{},
		noSpeechTranscript{},
		nil, nil)

	var published scriptgeneration.LocalizedRenderResult
	in := testEnqueuerInput()
	in.FixedMedia = true // an intro card: fixed bytes, no narration
	in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
	in.OnRendered = func(rendered scriptgeneration.LocalizedRenderResult) error {
		published = rendered
		return nil
	}

	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("a mute fixed-media intro must render clean even with subtitles enabled, got: %v", err)
	}

	if len(executor.plans) != 1 {
		t.Fatalf("render calls = %d, want exactly 1 clean render", len(executor.plans))
	}
	if executor.subtitleAssets[0] != nil {
		t.Fatalf("the clean render reached the executor with a subtitle asset: %+v", executor.subtitleAssets[0])
	}
	if published.Status != string(localization.LocalizedClipUploaded) {
		t.Fatalf("final status = %q, want UPLOADED (a certified, delivered clip)", published.Status)
	}
	if published.RenderSource != localization.RenderSourceFreshGPU || published.Reused {
		t.Fatalf("render source = %q (reused=%v), want a fresh certified render", published.RenderSource, published.Reused)
	}
	if published.SHA256 != strings.Repeat("c", 64) || published.SizeBytes != 4096 || published.DurationMS != 6500 {
		t.Fatalf("certified facts were not projected to the runner: %+v", published)
	}
	if !published.CopyEligible || !published.FirstFrameKeyframe || !published.ClosedGOP ||
		published.ProfileID != "VELOX_CLEAN_V1" || published.ExtradataSHA256 != strings.Repeat("d", 64) {
		t.Fatalf("copy-readiness certificate lost: %+v", published)
	}
	if published.DriveFolderID != "folder-1/es" {
		t.Fatalf("destination folder = %q, want the per-language clips folder", published.DriveFolderID)
	}

	uploader.mu.Lock()
	uploads := append([]localization.DriveUploadInput(nil), uploader.got...)
	uploader.mu.Unlock()
	if len(uploads) != 1 {
		t.Fatalf("uploads = %d, want 1 (the clean clip)", len(uploads))
	}
	if uploads[0].Language != "es" || uploads[0].FolderID != "folder-1/es" || uploads[0].ContentHash != strings.Repeat("c", 64) {
		t.Fatalf("uploaded artifact = %+v, want the certified es clip in its language folder", uploads[0])
	}
}

func TestLocalizationConfigFromConfig_SourceLanguageFromMultilingual(t *testing.T) {
	cfg := &config.Config{}
	cfg.Media.Multilingual.SourceLanguage = "it"
	c := LocalizationConfigFromConfig(cfg)
	if c.SourceLanguage != "it" {
		t.Fatalf("source language = %q, want it", c.SourceLanguage)
	}
}
