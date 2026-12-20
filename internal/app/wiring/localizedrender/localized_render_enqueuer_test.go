package localizedrender

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/texttracks"
	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/localization"
	scriptgeneration "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	infradrive "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

// ── fakes ───────────────────────────────────────────────────────────

// recordingLocalizer records every LocalizeInput and returns a canned result.
type recordingLocalizer struct {
	mu              sync.Mutex
	got             []LocalizeInput
	err             error
	result          *localization.LocalizeResult
	uploadedFolders []string
}

func (l *recordingLocalizer) Localize(_ context.Context, in LocalizeInput) (*localization.LocalizeResult, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return nil, l.err
	}
	l.got = append(l.got, in)
	if l.result != nil {
		return l.result, nil
	}
	return &localization.LocalizeResult{}, nil
}

func (l *recordingLocalizer) snapshot() []LocalizeInput {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]LocalizeInput(nil), l.got...)
}

// UploadRendered makes the fake satisfy the recovery-only uploader the adapter
// type-asserts for, and records the destination folder so the crash-retry path
// can be proven to target the same folder the render used.
func (l *recordingLocalizer) UploadRendered(_ context.Context, artifact localization.LocalizedClipArtifact, folderID string) (localization.LocalizedClipArtifact, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return localization.LocalizedClipArtifact{}, l.err
	}
	l.uploadedFolders = append(l.uploadedFolders, folderID)
	artifact.DriveFolderID = folderID
	artifact.DriveFileID = "drive-" + artifact.ClipID
	artifact.DriveLink = "https://drive.google.com/file/d/drive-" + artifact.ClipID + "/view"
	return artifact, nil
}

func (l *recordingLocalizer) uploadedFolderSnapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.uploadedFolders...)
}

// recordingTrackRepo records UpsertBatch calls and satisfies the full
// detail.TextTrackRepository interface.
type recordingTrackRepo struct {
	mu     sync.Mutex
	listed []detail.TextTrack
	tracks []detail.TextTrack
	ready  map[string][]detail.TimedCue
	err    error
}

func (r *recordingTrackRepo) UpsertBatch(_ context.Context, tracks []detail.TextTrack) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.tracks = append(r.tracks, tracks...)
	return nil
}

func (r *recordingTrackRepo) snapshot() []detail.TextTrack {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]detail.TextTrack(nil), r.tracks...)
}

// setReady simulates the canonical backfill write: the adapter re-reads the
// target through FindReady after the materializer returns.
func (r *recordingTrackRepo) setReady(language string, cues []detail.TimedCue) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ready == nil {
		r.ready = make(map[string][]detail.TimedCue)
	}
	r.ready[language] = append([]detail.TimedCue(nil), cues...)
}

func (r *recordingTrackRepo) Find(context.Context, string, string, detail.TextTrackKind) (*detail.TextTrack, error) {
	return nil, nil
}
func (r *recordingTrackRepo) ListByAsset(context.Context, string) ([]detail.TextTrack, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]detail.TextTrack(nil), r.listed...), nil
}
func (r *recordingTrackRepo) FindReady(_ context.Context, assetID, language string, _ detail.TextTrackKind) (*detail.TextTrack, []detail.TimedCue, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cues := r.ready[language]
	if len(cues) == 0 {
		return nil, nil, nil
	}
	for _, listed := range r.listed {
		if listed.LanguageCode == language && listed.TextKind == detail.TextTrackTranscript {
			track := listed
			track.AssetID = assetID
			track.TextContent = cues[0].Text
			return &track, append([]detail.TimedCue(nil), cues...), nil
		}
	}
	return &detail.TextTrack{ID: 1, AssetID: assetID, LanguageCode: language, TextKind: detail.TextTrackTranscript, TextContent: cues[0].Text, TextHash: detail.TextHash(cues[0].Text, language, detail.TextTrackTranscript), Status: detail.TextTrackReady}, append([]detail.TimedCue(nil), cues...), nil
}
func (r *recordingTrackRepo) ListReadyLanguages(context.Context, string, detail.TextTrackKind) ([]string, error) {
	return nil, nil
}
func (r *recordingTrackRepo) FindCurrentForTranslation(context.Context, string, detail.TextTrackKind, string, string, string, string, string) (*detail.TextTrack, error) {
	return nil, nil
}
func (r *recordingTrackRepo) InsertTranslationWithAuditPredecessor(context.Context, detail.TextTrack) error {
	return nil
}

// recordingCueWriter records the full per-asset cue set passed to
// ReplaceTranscriptCues (the last write wins, mirroring the replace semantic).
type recordingCueWriter struct {
	mu     sync.Mutex
	byLang map[string]map[string][]detail.TimedCue
	err    error
}

func (w *recordingCueWriter) ReplaceTranscriptCues(_ context.Context, assetID string, byLang map[string][]detail.TimedCue) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return w.err
	}
	if w.byLang == nil {
		w.byLang = make(map[string]map[string][]detail.TimedCue)
	}
	w.byLang[assetID] = byLang
	return nil
}

func (w *recordingCueWriter) last(assetID string) map[string][]detail.TimedCue {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.byLang[assetID]
}

// recordingSubtitleMaterializer simulates the canonical BackfillService for a
// missing target language: it records the request and writes the target cues
// into the repository the adapter reads back. It can fail on demand so the
// fail-closed path is proven rather than assumed.
type recordingSubtitleMaterializer struct {
	mu         sync.Mutex
	calls      []string
	repo       *recordingTrackRepo
	targetCues []detail.TimedCue
	err        error
	delay      time.Duration
}

func (m *recordingSubtitleMaterializer) EnsureTranslatedSubtitleTrack(_ context.Context, assetID, sourceLang, targetLang string) error {
	m.mu.Lock()
	m.calls = append(m.calls, assetID+":"+sourceLang+"->"+targetLang)
	delay := m.delay
	err := m.err
	m.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	if err != nil {
		return err
	}
	m.repo.setReady(targetLang, m.targetCues)
	return nil
}

func (m *recordingSubtitleMaterializer) callCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.calls)
}

var _ localizedSubtitleMaterializer = (*recordingSubtitleMaterializer)(nil)
var _ detail.TextTrackRepository = (*recordingTrackRepo)(nil)
var _ texttracks.TimedCueWriter = (*recordingCueWriter)(nil)
var _ localizedLocalizer = (*recordingLocalizer)(nil)

func testEnqueuerInput() scriptgeneration.LocalizedRenderInput {
	return scriptgeneration.LocalizedRenderInput{
		RunID:          "run-1",
		JobID:          "job-1",
		SceneID:        "scene-1",
		SceneIndex:     0,
		Language:       "es",
		Text:           "Hola mundo",
		Voiceover:      scriptgeneration.AudioReference{ID: "vo-scene-1-es"},
		SourceLanguage: "en",
		SourceText:     "Hello world",
		ClipID:         "clip-1",
		ClipAssetID:    "clip-1",
		ClipSHA256:     "aaaa",
		ClipDurationMS: 6500,
	}
}

func newTestEnqueuerAdapter(l *recordingLocalizer, t *recordingTrackRepo, c *recordingCueWriter) *localizedRenderEnqueuerAdapter {
	return newTestEnqueuerAdapterWithCommitter(l, t, c, nil)
}

// newTestEnqueuerAdapterWithCommitter wires the canonical media committer as
// the extra the production composition passes, so the SSOT commit path is
// exercised instead of skipped. A nil committer reproduces a hermetic
// composition without the media plane.
func newTestEnqueuerAdapterWithCommitter(l *recordingLocalizer, t *recordingTrackRepo, c *recordingCueWriter, committer persistence.AssetCommitter) *localizedRenderEnqueuerAdapter {
	return newTestEnqueuerAdapterWithAdmin(l, t, c, committer, &localizedRenderFolderAdmin{})
}

// newTestEnqueuerAdapterWithAdmin is the harness for the destination-layout
// tests: it hands the caller the FolderAdmin so the resolved folder LEVELS (and
// how often each was created) can be asserted, not just that some id returned.
func newTestEnqueuerAdapterWithAdmin(l *recordingLocalizer, t *recordingTrackRepo, c *recordingCueWriter, committer persistence.AssetCommitter, admin *localizedRenderFolderAdmin) *localizedRenderEnqueuerAdapter {
	t.ready = map[string][]detail.TimedCue{
		"en": {{StartMs: 0, EndMs: 1200, Text: "DB English subtitle"}},
		"es": {{StartMs: 0, EndMs: 1200, Text: "DB Spanish subtitle"}},
		"it": {{StartMs: 0, EndMs: 1200, Text: "DB Italian subtitle"}},
	}
	return newLocalizedRenderEnqueuerAdapter(l, t, c, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "en",
		FolderID:       "folder-1",
		FolderAdmin:    admin,
	}, zap.NewNop(), nil, nil, nil, nil, committer)
}

// localizedRenderFolderAdmin is the hermetic Drive FolderAdmin of this adapter's
// tests. It mints a deterministic, readable id from (parent, name) so a test can
// assert the folder LEVELS a destination is built from, and it counts
// GetOrCreateFolder so the per-(parent, name) cache is provable rather than
// assumed.
type localizedRenderFolderAdmin struct {
	mu      sync.Mutex
	calls   []localizedFolderCall
	callErr error
	// failName fails GetOrCreateFolder for ONE folder name, so a test can pin
	// WHICH level of a destination is fail-closed instead of only that some
	// level was.
	failName string
}

type localizedFolderCall struct{ name, parentID string }

func (f *localizedRenderFolderAdmin) GetOrCreateFolder(_ context.Context, name, parentID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.callErr != nil {
		return "", f.callErr
	}
	if f.failName != "" && name == f.failName {
		return "", errors.New("drive unavailable: " + name)
	}
	f.calls = append(f.calls, localizedFolderCall{name: name, parentID: parentID})
	return parentID + "/" + name, nil
}

func (f *localizedRenderFolderAdmin) snapshot() []localizedFolderCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]localizedFolderCall(nil), f.calls...)
}

func (f *localizedRenderFolderAdmin) names() []string {
	out := make([]string, 0, len(f.calls))
	for _, call := range f.snapshot() {
		out = append(out, call.name)
	}
	return out
}

func (f *localizedRenderFolderAdmin) GetFolderName(context.Context, string) (string, error) {
	return "", nil
}
func (f *localizedRenderFolderAdmin) TrashFolder(context.Context, string) error  { return nil }
func (f *localizedRenderFolderAdmin) DeleteFolder(context.Context, string) error { return nil }
func (f *localizedRenderFolderAdmin) TrashFile(context.Context, string) error    { return nil }
func (f *localizedRenderFolderAdmin) DeleteFile(context.Context, string) error   { return nil }
func (f *localizedRenderFolderAdmin) RenameFile(context.Context, string, string) error {
	return nil
}
func (f *localizedRenderFolderAdmin) MoveFile(context.Context, string, string, string) error {
	return nil
}
func (f *localizedRenderFolderAdmin) Ping(context.Context) error { return nil }

var _ infradrive.Admin = (*localizedRenderFolderAdmin)(nil)

// recordingAssetCommitter captures the canonical media-SSOT commits a
// localized render performs and can fail on demand, so the fail-closed
// contract is proven rather than assumed.
type recordingAssetCommitter struct {
	mu   sync.Mutex
	reqs []persistence.AssetCommitRequest
	err  error
}

func (c *recordingAssetCommitter) CommitTx(context.Context, persistence.Transaction, persistence.CommitRequest) (persistence.CommitResult, error) {
	return persistence.CommitResult{}, c.err
}

func (c *recordingAssetCommitter) CommitAndIndex(context.Context, persistence.CommitRequest) (persistence.CommitResult, error) {
	return persistence.CommitResult{}, c.err
}

func (c *recordingAssetCommitter) CommitAsset(_ context.Context, req persistence.AssetCommitRequest) (persistence.CommittedAsset, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return persistence.CommittedAsset{}, c.err
	}
	c.reqs = append(c.reqs, req)
	return persistence.CommittedAsset{}, nil
}

func (c *recordingAssetCommitter) snapshot() []persistence.AssetCommitRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]persistence.AssetCommitRequest(nil), c.reqs...)
}

var _ persistence.AssetCommitter = (*recordingAssetCommitter)(nil)

// ── tests ───────────────────────────────────────────────────────────

func TestLocalizedRenderEnqueuer_MapsToSingleLanguageLocalize(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	if err := a.EnqueueLocalizedRender(context.Background(), testEnqueuerInput()); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}

	got := l.snapshot()
	if len(got) != 1 {
		t.Fatalf("Localize calls: got %d, want 1", len(got))
	}
	in := got[0]
	if in.AssetID != "clip-1" || in.JobID != "run-1" || in.SceneID != "scene-1" || in.ClipID != "clip-1" {
		t.Fatalf("LocalizeInput identity = %+v", in)
	}
	if in.SourceLanguage != "en" {
		t.Fatalf("SourceLanguage = %q, want en", in.SourceLanguage)
	}
	if len(in.Request.Languages) != 1 || in.Request.Languages[0].Language != "es" {
		t.Fatalf("languages = %+v, want single es", in.Request.Languages)
	}
	// The render destination is the language folder under the clips root:
	// <clips root>/<language>.
	if in.FolderID != "folder-1/es" {
		t.Fatalf("folder = %q", in.FolderID)
	}
}

func TestLocalizedRenderEnqueuer_UsesOriginalTranscriptInsteadOfAlphabeticalTranslation(t *testing.T) {
	ready := make(map[string][]detail.TimedCue)
	listed := make([]detail.TextTrack, 0, 5)
	for _, language := range []string{"de", "en", "es", "fr", "it"} {
		ready[language] = []detail.TimedCue{{StartMs: 0, EndMs: 1200, Text: "Roma"}}
		track := detail.TextTrack{
			LanguageCode: language,
			TextKind:     detail.TextTrackTranscript,
			Status:       detail.TextTrackReady,
			IsCurrent:    true,
		}
		if language == "it" {
			track.SourceType = detail.TextSourceYouTubeSubtitle
			track.SourceLanguageCode = "it"
			track.IsOriginal = true
		} else {
			track.SourceType = detail.TextSourceTranslation
			track.SourceLanguageCode = "it"
		}
		listed = append(listed, track)
	}
	repo := &recordingTrackRepo{listed: listed, ready: ready}
	adapter := newTestEnqueuerAdapter(&recordingLocalizer{}, repo, &recordingCueWriter{})

	for _, target := range []string{"pt", "pl", "ru", "tr", "id"} {
		got, err := adapter.resolveExistingSubtitleLanguage(context.Background(), "clip-1", target, 0)
		if err != nil {
			t.Fatalf("target %q: resolve source: %v", target, err)
		}
		if got != "it" {
			t.Errorf("target %q: source language = %q, want original Italian transcript (not first alphabetic READY language)", target, got)
		}
	}
}

// TestLocalizedRenderEnqueuer_IgnoresLowConfidenceMisdetectedSource pins the
// 2026-12-04 Contorno failure: an Italian 4-second clip was persisted as `es`
// with confidence 0.43. That row must not become the translation source; the
// renderer keeps the requested `it` and regenerates the transcript with the
// declared language instead of failing after script and TTS.
func TestLocalizedRenderEnqueuer_IgnoresLowConfidenceMisdetectedSource(t *testing.T) {
	confidence := 0.43
	repo := &recordingTrackRepo{
		listed: []detail.TextTrack{{
			LanguageCode: "es", SourceLanguageCode: "es", TextKind: detail.TextTrackTranscript,
			Status: detail.TextTrackReady, IsCurrent: true, IsOriginal: true, Confidence: &confidence,
		}},
	}
	adapter := newTestEnqueuerAdapter(&recordingLocalizer{}, repo, &recordingCueWriter{})
	// The shared harness seeds en/es/it; this scenario is exactly the one where
	// no requested `it` track exists and only a low-confidence `es` row does.
	repo.ready = map[string][]detail.TimedCue{"es": {{StartMs: 0, EndMs: 1200, Text: "No, inmediatamente"}}}
	got, err := adapter.resolveExistingSubtitleLanguage(context.Background(), "clip-1", "it", 0)
	if err != nil {
		t.Fatalf("resolve source: %v", err)
	}
	if got != "" {
		t.Fatalf("source language = %q, want empty so the caller generates the requested it track", got)
	}
}

// TestLocalizedRenderEnqueuer_FailsEarlyWhenNoCueFallsInsideTheSealedWindow
// pins the window half of the subtitle contract: a valid READY transcript can
// still have no cue inside the window a narration beat renders. The ASS compile
// drops every cue and the render dies with "no cues remain inside clip
// duration" after script and TTS were paid for; the identity resolution now
// reaches the same verdict first, with the window in the message.
func TestLocalizedRenderEnqueuer_FailsEarlyWhenNoCueFallsInsideTheSealedWindow(t *testing.T) {
	repo := &recordingTrackRepo{
		listed: []detail.TextTrack{{
			LanguageCode: "it", SourceLanguageCode: "it", TextKind: detail.TextTrackTranscript,
			Status: detail.TextTrackReady, IsCurrent: true, IsOriginal: true,
		}},
	}
	adapter := newTestEnqueuerAdapter(&recordingLocalizer{}, repo, &recordingCueWriter{})
	// Speech only at 20–24 s of a 60 s clip: the beat renders the first 6.9 s.
	repo.ready = map[string][]detail.TimedCue{"it": {{StartMs: 20000, EndMs: 24000, Text: "si parla dopo il taglio"}}}

	if got, err := adapter.resolveExistingSubtitleLanguage(context.Background(), "clip-1", "it", 0); err != nil || got != "it" {
		t.Fatalf("unbounded resolve = %q, %v; want it", got, err)
	}
	_, err := adapter.resolveExistingSubtitleLanguage(context.Background(), "clip-1", "it", 6917)
	if err == nil || !strings.Contains(err.Error(), "SOURCE_SUBTITLES_OUT_OF_WINDOW") {
		t.Fatalf("error = %v, want SOURCE_SUBTITLES_OUT_OF_WINDOW before the render", err)
	}
	if !strings.Contains(err.Error(), "6917 ms render window") {
		t.Fatalf("the rejection must name the window that failed: %v", err)
	}
	if got, err := adapter.resolveExistingSubtitleLanguage(context.Background(), "clip-1", "it", 24000); err != nil || got != "it" {
		t.Fatalf("windowed resolve = %q, %v; want it", got, err)
	}
}

func TestLocalizedRenderEnqueuer_RejectsMissingRequestedSubtitleLanguage(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{ready: map[string][]detail.TimedCue{
		"en": {{StartMs: 0, EndMs: 1200, Text: "DB English subtitle"}},
	}}
	cw := &recordingCueWriter{}
	a := newLocalizedRenderEnqueuerAdapter(l, tr, cw, LocalizedRenderEnqueuerConfig{SourceLanguage: "en"}, zap.NewNop())

	in := testEnqueuerInput()
	in.Language = "es"
	// The subtitle opt-out contract (render.subtitles.enabled=false) skips the
	// translated-track requirement entirely — a render without subtitles does
	// not need the language's track. The rejection only applies when the
	// caller REQUESTS subtitles, so the fixture must enable them.
	in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err == nil {
		t.Fatal("missing requested subtitles must fail closed instead of rendering the source-language track")
	} else if !strings.Contains(err.Error(), "refusing source-language fallback") {
		t.Fatalf("error must identify the forbidden fallback, got %v", err)
	}
	if len(l.snapshot()) != 0 {
		t.Fatal("Localize must not run when the requested subtitle language is unavailable")
	}
}

// TestLocalizedRenderEnqueuer_MaterializesMissingTargetSubtitleOnDemand pins
// the multilingual render contract: a Spanish clip rendered with Italian text
// must get its Italian track created through the canonical backfill pipeline
// before Localize, instead of failing or burning the Spanish track.
func TestLocalizedRenderEnqueuer_MaterializesMissingTargetSubtitleOnDemand(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{ready: map[string][]detail.TimedCue{
		"es": {{StartMs: 0, EndMs: 1200, Text: "Hola mundo"}},
	}}
	cw := &recordingCueWriter{}
	a := newLocalizedRenderEnqueuerAdapter(l, tr, cw, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "es",
		FolderID:       "folder-1",
		FolderAdmin:    &localizedRenderFolderAdmin{},
	}, zap.NewNop())
	mat := &recordingSubtitleMaterializer{
		repo:       tr,
		targetCues: []detail.TimedCue{{StartMs: 0, EndMs: 1200, Text: "Ciao mondo"}},
	}
	a.SetSubtitleMaterializer(mat)

	in := testEnqueuerInput()
	in.SourceLanguage = "es"
	in.SourceText = "Hola mundo"
	in.Language = "it"
	in.Text = "Ciao mondo"
	in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}

	if len(mat.calls) != 1 || mat.calls[0] != "clip-1:es->it" {
		t.Fatalf("on-demand materialization calls = %v, want [clip-1:es->it]", mat.calls)
	}
	got := l.snapshot()
	if len(got) != 1 {
		t.Fatalf("Localize calls = %d, want 1", len(got))
	}
	if got[0].SourceLanguage != "es" || len(got[0].Request.Languages) != 1 || got[0].Request.Languages[0].Language != "it" {
		t.Fatalf("LocalizeInput = %+v, want source es and target it", got[0])
	}
	if _, ok := tr.ready["it"]; !ok {
		t.Fatal("target Italian track was not persisted")
	}
}

// TestLocalizedRenderEnqueuer_MaterializationFailureDoesNotFallBack pins the
// other half: when the canonical pipeline cannot create the target, the render
// stops before Localize and never burns the source-language track.
func TestLocalizedRenderEnqueuer_MaterializationFailureDoesNotFallBack(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{ready: map[string][]detail.TimedCue{
		"es": {{StartMs: 0, EndMs: 1200, Text: "Hola mundo"}},
	}}
	cw := &recordingCueWriter{}
	a := newLocalizedRenderEnqueuerAdapter(l, tr, cw, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "es",
		FolderID:       "folder-1",
		FolderAdmin:    &localizedRenderFolderAdmin{},
	}, zap.NewNop())
	a.SetSubtitleMaterializer(&recordingSubtitleMaterializer{repo: tr, err: errors.New("translator unavailable")})

	in := testEnqueuerInput()
	in.SourceLanguage = "es"
	in.SourceText = "Hola mundo"
	in.Language = "it"
	in.Text = "Ciao mondo"
	in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
	err := a.EnqueueLocalizedRender(context.Background(), in)
	if err == nil || !strings.Contains(err.Error(), "translator unavailable") {
		t.Fatalf("error = %v, want the canonical materialization failure", err)
	}
	if len(l.snapshot()) != 0 {
		t.Fatal("Localize must not run when the requested subtitle track could not be materialized")
	}
	if _, ok := tr.ready["it"]; ok {
		t.Fatal("a failed materialization must not leave a target track behind")
	}
}

func TestLocalizedRenderEnqueuer_PersistsSourceAndSubtitleTracks(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	if err := a.EnqueueLocalizedRender(context.Background(), testEnqueuerInput()); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}

	if len(tr.snapshot()) != 0 || len(cw.last("clip-1")) != 0 {
		t.Fatal("existing DB subtitles must not be overwritten by narration text")
	}
}

func TestLocalizedRenderEnqueuer_PersistsSourceTrackForSameLanguage(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	in := testEnqueuerInput()
	in.Language = "en"
	in.Text = ""
	in.SourceText = "Hello source language"
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}

	if len(tr.snapshot()) != 0 || len(cw.last("clip-1")) != 0 {
		t.Fatal("same-language render must reuse DB subtitles")
	}
}

// TestLocalizedRenderEnqueuer_SameLanguageUsesCanonicalText pins the exact
// clips-source failure: a run with language == source language (en→en) whose
// narration lives in the canonical `Text` slot (LLM-generated scene text) and
// whose SourceText is empty. The old persistTracks required sourceLang !=
// targetLang on BOTH branches, so it persisted zero tracks and failed with
// "no text to persist" — blocking the localized clip render before any
// source track must fall back to `Text` for the source language.
func TestLocalizedRenderEnqueuer_SameLanguageUsesCanonicalText(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	in := testEnqueuerInput()
	in.Language = "en"
	in.SourceLanguage = "en"
	in.Text = "Michael Jordan signed a major partnership with Nike."
	in.SourceText = ""
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender must succeed for same-language clips text: %v", err)
	}

	if len(tr.snapshot()) != 0 || len(cw.last("clip-1")) != 0 {
		t.Fatal("scene narration must never be persisted as subtitles")
	}
	// The fan-out must still reach Rust: Localize is called exactly once.
	if len(l.snapshot()) != 1 {
		t.Fatalf("Localize calls: got %d, want 1 (the render must proceed)", len(l.snapshot()))
	}
}

func TestLocalizedRenderEnqueuer_PersistsFullSpanCues(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	if err := a.EnqueueLocalizedRender(context.Background(), testEnqueuerInput()); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}

	if len(cw.last("clip-1")) != 0 {
		t.Fatal("existing timed cues must not be replaced with full-span narration cues")
	}
}

func TestLocalizedRenderEnqueuer_NoSourceClipIsNoop(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	in := testEnqueuerInput()
	in.ClipAssetID = ""
	in.ClipID = ""
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}
	if len(l.snapshot()) != 0 || len(tr.snapshot()) != 0 {
		t.Fatal("audio-only scene must be a no-op (no Localize, no track writes)")
	}
}

func TestLocalizedRenderEnqueuer_NilServiceIsNoop(t *testing.T) {
	a := newLocalizedRenderEnqueuerAdapter(nil, &recordingTrackRepo{}, &recordingCueWriter{}, LocalizedRenderEnqueuerConfig{}, zap.NewNop())
	if err := a.EnqueueLocalizedRender(context.Background(), testEnqueuerInput()); err != nil {
		t.Fatalf("nil service must be a no-op, got %v", err)
	}
}

func TestLocalizedRenderEnqueuer_PropagatesLocalizeError(t *testing.T) {
	l := &recordingLocalizer{err: errors.New("render failed")}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	if err := a.EnqueueLocalizedRender(context.Background(), testEnqueuerInput()); err == nil {
		t.Fatal("must propagate a Localize error (fail-closed)")
	}
}

func TestLocalizedRenderEnqueuer_ConcurrentLanguagesDontClobberCues(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	es := testEnqueuerInput()
	es.Language = "es"
	es.Text = "Hola mundo"

	it := testEnqueuerInput()
	it.Language = "it"
	it.Text = "Ciao mondo"

	var wg sync.WaitGroup
	for _, in := range []scriptgeneration.LocalizedRenderInput{es, it} {
		wg.Add(1)
		go func(in scriptgeneration.LocalizedRenderInput) {
			defer wg.Done()
			_ = a.EnqueueLocalizedRender(context.Background(), in)
		}(in)
	}
	wg.Wait()

	if len(cw.last("clip-1")) != 0 {
		t.Fatal("concurrent renders must not rewrite DB cue timing")
	}
}

// TestLocalizedRenderEnqueuer_ReportsProducedVideo certifies that the adapter
// projects the certified uploaded video artifact of a successful fan-out back
// to the runner via OnRendered — the final MP4 (asset id, sha256, Drive link)
// is never orphaned from the run that produced it.
func TestLocalizedRenderEnqueuer_ReportsProducedVideo(t *testing.T) {
	l := &recordingLocalizer{result: &localization.LocalizeResult{
		Artifacts: []localization.LocalizedClipArtifact{
			{
				SceneID:     "scene-1",
				Language:    "es",
				ClipID:      "clip-1",
				AssetID:     "vid-123",
				SHA256:      "deadbeef",
				DriveFileID: "drive-abc",
				DriveLink:   "https://drive.google.com/file/d/drive-abc/view",
				DurationMS:  6500,
				Status:      localization.LocalizedClipUploaded,
			},
		},
	}}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	var got scriptgeneration.LocalizedRenderResult
	in := testEnqueuerInput()
	in.OnRendered = func(rendered scriptgeneration.LocalizedRenderResult) error {
		got = rendered
		return nil
	}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}

	if got.AssetID != "vid-123" || got.SHA256 != "deadbeef" {
		t.Fatalf("projected video identity = %+v", got)
	}
	if got.SceneID != "scene-1" || got.Language != "es" || got.ClipID != "clip-1" {
		t.Fatalf("projected video correlation = %+v", got)
	}
	if got.DriveFileID != "drive-abc" || got.DriveLink != "https://drive.google.com/file/d/drive-abc/view" {
		t.Fatalf("projected video drive identity = %+v", got)
	}
	if got.DurationMS != 6500 || got.Status != string(localization.LocalizedClipUploaded) {
		t.Fatalf("projected video facts = %+v", got)
	}
}

// TestLocalizedRenderEnqueuer_ReportSinkErrorFailsClosed certifies that an
// OnRendered error fails the enqueue — a failed recording is never a silent
// success (the run must not claim a rendered video it failed to record).
func TestLocalizedRenderEnqueuer_ReportSinkErrorFailsClosed(t *testing.T) {
	l := &recordingLocalizer{result: &localization.LocalizeResult{
		Artifacts: []localization.LocalizedClipArtifact{
			{SceneID: "scene-1", Language: "es", AssetID: "vid-123", Status: localization.LocalizedClipUploaded},
		},
	}}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	in := testEnqueuerInput()
	in.OnRendered = func(rendered scriptgeneration.LocalizedRenderResult) error {
		return errors.New("recording failed")
	}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err == nil {
		t.Fatal("must fail closed when the video recording sink errors")
	}
}

// TestLocalizedRenderEnqueuer_CommitsRenderedClipToTheCanonicalSSOT certifies
// that a produced localized clip is PERSISTED in the media SSOT instead of
// living only as a Drive upload, and that the run records the canonical
// content-addressed identity the committed row owns — so a later lookup by
// asset id finds the render instead of re-deriving it at runtime.
func TestLocalizedRenderEnqueuer_CommitsRenderedClipToTheCanonicalSSOT(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	wantAssetID := "cliprender_" + sha[:24]

	l := &recordingLocalizer{result: &localization.LocalizeResult{
		Artifacts: []localization.LocalizedClipArtifact{{
			SceneID: "scene-1", Language: "es", ClipID: "clip-1", AssetID: "vid-123",
			SHA256: sha, SizeBytes: 4096, DurationMS: 6500,
			DriveFileID:   "drive-abc",
			DriveLink:     "https://drive.google.com/file/d/drive-abc/view",
			DriveFolderID: "folder-xyz",
			Status:        localization.LocalizedClipUploaded,
		}},
	}}
	committer := &recordingAssetCommitter{}
	a := newTestEnqueuerAdapterWithCommitter(l, &recordingTrackRepo{}, &recordingCueWriter{}, committer)

	var got scriptgeneration.LocalizedRenderResult
	in := testEnqueuerInput()
	in.OnRendered = func(rendered scriptgeneration.LocalizedRenderResult) error {
		got = rendered
		return nil
	}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}

	reqs := committer.snapshot()
	if len(reqs) != 1 {
		t.Fatalf("canonical commits = %d, want 1 (the rendered clip must land in the media SSOT, not only on Drive)", len(reqs))
	}
	req := reqs[0]
	if req.AssetID != wantAssetID {
		t.Fatalf("committed asset id = %q, want the content-addressed %q", req.AssetID, wantAssetID)
	}
	if req.ContentHash != sha || req.MediaType != "video" || req.LifecycleState != "ACTIVE" {
		t.Fatalf("committed row must carry the certified content hash and an active lifecycle: %+v", req)
	}
	if req.FolderID != "folder-xyz" {
		t.Fatalf("committed folder = %q, want the resolved Drive leaf folder", req.FolderID)
	}
	if len(req.Locations) != 1 || req.Locations[0].ExternalID != "drive-abc" || !req.Locations[0].IsPrimary {
		t.Fatalf("committed Drive location = %+v", req.Locations)
	}
	if req.Metadata.Extra["source_asset_id"] != "clip-1" || req.Metadata.Extra["language"] != "es" {
		t.Fatalf("committed metadata must keep the source asset id and language: %+v", req.Metadata.Extra)
	}
	if got.AssetID != wantAssetID {
		t.Fatalf("run recorded asset id = %q, want the committed canonical %q", got.AssetID, wantAssetID)
	}
	// The destination is projected too, so "where did this render land?" is
	// readable on the run result instead of only in the log.
	if got.DriveFolderID != "folder-xyz" {
		t.Fatalf("run recorded folder = %q, want the resolved Drive leaf folder", got.DriveFolderID)
	}
}

// TestLocalizedRenderEnqueuer_CommitFailsClosedOnUnusableDigest pins that a
// digest too short to mint the canonical asset id fails the enqueue: it must
// neither panic on the slice nor commit a partial row while claiming a
// produced video.
func TestLocalizedRenderEnqueuer_CommitFailsClosedOnUnusableDigest(t *testing.T) {
	l := &recordingLocalizer{result: &localization.LocalizeResult{
		Artifacts: []localization.LocalizedClipArtifact{{
			SceneID: "scene-1", Language: "es", ClipID: "clip-1", AssetID: "vid-123",
			SHA256: "deadbeef", Status: localization.LocalizedClipUploaded,
		}},
	}}
	committer := &recordingAssetCommitter{}
	a := newTestEnqueuerAdapterWithCommitter(l, &recordingTrackRepo{}, &recordingCueWriter{}, committer)

	in := testEnqueuerInput()
	in.OnRendered = func(rendered scriptgeneration.LocalizedRenderResult) error {
		t.Fatal("a render that was never committed must not be recorded as produced")
		return nil
	}
	err := a.EnqueueLocalizedRender(context.Background(), in)
	if err == nil {
		t.Fatal("an unusable digest must fail the enqueue instead of panicking or committing a partial row")
	}
	if !strings.Contains(err.Error(), "unusable SHA-256") {
		t.Fatalf("error must name the unusable digest, got %v", err)
	}
	if len(committer.snapshot()) != 0 {
		t.Fatal("nothing may be committed when the digest cannot mint the canonical asset id")
	}
}

// TestLocalizedRenderEnqueuer_CommitErrorFailsClosed certifies that a media
// SSOT failure aborts the enqueue: the run must never report a produced video
// whose row was not persisted.
func TestLocalizedRenderEnqueuer_CommitErrorFailsClosed(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	l := &recordingLocalizer{result: &localization.LocalizeResult{
		Artifacts: []localization.LocalizedClipArtifact{{
			SceneID: "scene-1", Language: "es", ClipID: "clip-1", SHA256: sha,
			Status: localization.LocalizedClipUploaded,
		}},
	}}
	committer := &recordingAssetCommitter{err: errors.New("postgres unavailable")}
	a := newTestEnqueuerAdapterWithCommitter(l, &recordingTrackRepo{}, &recordingCueWriter{}, committer)

	in := testEnqueuerInput()
	in.OnRendered = func(rendered scriptgeneration.LocalizedRenderResult) error {
		t.Fatal("a failed SSOT commit must not be reported as a produced video")
		return nil
	}
	err := a.EnqueueLocalizedRender(context.Background(), in)
	if err == nil {
		t.Fatal("a commit failure must fail the enqueue (fail-closed)")
	}
	if !strings.Contains(err.Error(), "postgres unavailable") {
		t.Fatalf("error must keep the commit cause, got %v", err)
	}
}

// ── visual-layer propagation fakes ───────────────────────────────────

// fakeClipAssets resolves every asset_id to a fixed ref and materializes a
// fixed content-addressed artifact (idempotent).
type fakeClipAssets struct {
	resolved map[string]cliprender.AssetRef
}

type fakeClipMaterializer struct{}

func (f *fakeClipAssets) ResolveAsset(_ context.Context, assetID string) (*cliprender.AssetRef, error) {
	if ref, ok := f.resolved[assetID]; ok {
		return &ref, nil
	}
	return nil, errors.New("unknown asset " + assetID)
}

func (f *fakeClipMaterializer) Materialize(_ context.Context, ref cliprender.AssetRef) (*cliprender.MaterializedAsset, error) {
	return &cliprender.MaterializedAsset{
		AssetID:   ref.AssetID,
		LocalPath: "/scratch/" + ref.AssetID + ".bin",
		SHA256:    strings.Repeat("9", 64),
	}, nil
}

var _ cliprender.AssetResolver = (*fakeClipAssets)(nil)
var _ cliprender.AssetMaterializer = (*fakeClipMaterializer)(nil)

// TestLocalizedRenderEnqueuer_PropagatesBackgroundAndStyles verifies the
// enqueuer resolves the background asset (mode=asset), normalizes blur_source,
// and projects watermark style + subtitle style into the LocalizeInput — the
// full script.generate render block reaches the fan-out without loss.
func TestLocalizedRenderEnqueuer_PropagatesBackgroundAndStyles(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	resolver := &fakeClipAssets{resolved: map[string]cliprender.AssetRef{
		"asset-bg": {AssetID: "asset-bg", MediaType: string(asset.MediaTypeClip), LocalPath: "/local/bg.mp4"},
		"logo":     {AssetID: "logo", MediaType: string(asset.MediaTypeImage), LocalPath: "/local/logo.png"},
	}}
	materializer := &fakeClipMaterializer{}
	a := newTestEnqueuerAdapter(l, tr, cw)
	a.assets = resolver
	a.material = materializer

	in := testEnqueuerInput()
	in.Render = scriptpkg.VideoRenderSpec{
		Enabled: true,
		Background: &scriptpkg.VideoBackgroundSpec{
			Mode:    "asset",
			AssetID: "asset-bg",
		},
		Watermark: &scriptpkg.VideoWatermarkSpec{
			Enabled:  true,
			AssetID:  "logo",
			Position: "top_right",
			Opacity:  0.9,
			MarginPX: 24,
			Style: &scriptpkg.VideoVisualStyleSpec{
				WidthPX:      180,
				ScalePercent: 100,
				Shadow:       &scriptpkg.VideoShadowSpec{Color: "#000000", Opacity: 0.55, BlurPX: 14, OffsetY: 8},
				TransitionIn: &scriptpkg.VideoTransitionSpec{Preset: "fade_in", DurationMS: 250},
			},
		},
		Subtitles: &scriptpkg.VideoSubtitlesSpec{
			Enabled: true,
			Mode:    "burn",
			StyleID: "shorts-v1",
			Style: &scriptpkg.VideoVisualStyleSpec{
				Color:      "#FFFFFF",
				FontSizePX: 54,
				Shadow:     &scriptpkg.VideoShadowSpec{Color: "#000000", Opacity: 0.7, BlurPX: 10, OffsetY: 5},
			},
		},
	}

	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}
	got := l.snapshot()
	if len(got) != 1 {
		t.Fatalf("Localize calls: got %d, want 1", len(got))
	}
	call := got[0]

	// Background: mode=asset must be materialized and passed with its bytes.
	if call.BackgroundMode != cliprender.BackgroundModeAsset || call.Background == nil ||
		call.Background.AssetID != "asset-bg" || call.Background.LocalPath != "/scratch/asset-bg.bin" {
		t.Fatalf("background not propagated: mode=%q asset=%+v", call.BackgroundMode, call.Background)
	}
	// Watermark style rides the sealed WatermarkSpec.
	if call.WatermarkSpec == nil || call.WatermarkSpec.Style == nil ||
		call.WatermarkSpec.Style.WidthPX != 180 || call.WatermarkSpec.Style.Shadow == nil ||
		call.WatermarkSpec.Style.Shadow.Opacity != 0.55 || call.WatermarkSpec.Style.TransitionIn == nil ||
		call.WatermarkSpec.Style.TransitionIn.DurationMS != 250 {
		t.Fatalf("watermark style not propagated: %+v", call.WatermarkSpec)
	}
	if call.Watermark == nil || call.Watermark.AssetID != "logo" {
		t.Fatalf("watermark asset not materialized: %+v", call.Watermark)
	}
	// Subtitle style reaches the fan-out.
	if call.SubtitlesStyle == nil || call.SubtitlesStyle.Color != "#FFFFFF" ||
		call.SubtitlesStyle.FontSizePX != 54 || call.SubtitlesStyle.Shadow == nil || call.SubtitlesStyle.Shadow.BlurPX != 10 {
		t.Fatalf("subtitle style not propagated: %+v", call.SubtitlesStyle)
	}
}

// TestLocalizedRenderEnqueuer_BlurSourceBackgroundCarriesNoAsset pins the
// no-asset background modes: blur_source is passed verbatim and never tries
// to resolve an asset (no resolver is wired).
func TestLocalizeInputPreservesSubtitleBurnOptOut(t *testing.T) {
	a := &localizedRenderEnqueuerAdapter{}
	in := scriptgeneration.LocalizedRenderInput{Render: scriptpkg.VideoRenderSpec{
		Subtitles: &scriptpkg.VideoSubtitlesSpec{Enabled: false},
	}}
	built := localizedRenderRequest{generatedSubtitles: true}
	got := a.localizeInput(in, built)
	if !got.DisableSubtitleBurn {
		t.Fatal("subtitles.enabled=false was lost before the localization service")
	}
	if got.UploadSubtitleArtifact {
		t.Fatal("disabled subtitles must not request an ASS artifact upload")
	}
	in.Render.Subtitles.Enabled = true
	got = a.localizeInput(in, built)
	if got.DisableSubtitleBurn {
		t.Fatal("subtitles.enabled=true was converted to a burn opt-out")
	}
}

func TestLocalizedRenderEnqueuer_BlurSourceBackgroundCarriesNoAsset(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{}
	cw := &recordingCueWriter{}
	a := newTestEnqueuerAdapter(l, tr, cw)

	in := testEnqueuerInput()
	in.Render = scriptpkg.VideoRenderSpec{
		Enabled:    true,
		Background: &scriptpkg.VideoBackgroundSpec{Mode: "blur_source", BlurPX: 28, Zoom: 1.1},
	}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}
	call := l.snapshot()[0]
	if call.BackgroundMode != cliprender.BackgroundModeBlurSource || call.Background != nil {
		t.Fatalf("blur_source must carry no asset: mode=%q asset=%+v", call.BackgroundMode, call.Background)
	}
	// The documented treatment must reach the sealed plan, not disappear at
	// the script boundary.
	if call.BackgroundBlurPX != 28 || call.BackgroundZoom != 1.1 {
		t.Fatalf("blur treatment not propagated: blur=%v zoom=%v", call.BackgroundBlurPX, call.BackgroundZoom)
	}
}

// ── per-language destination layout ────────────────────────────────
//
// A run renders the SAME clip once per language. The language is therefore a
// FOLDER LEVEL of the destination, not only a filename component, so a human
// (and an operator audit) can read the language of a folder's contents off the
// layout instead of decoding every filename.

// TestLocalizedRenderEnqueuer_LanguageIsAFolderLevelUnderTheJobFolder pins the
// resolution ORDER of the levels: the language nests INSIDE the job folder of
// the run's clips destination, so one language's clips stay grouped in one
// place. Google Docs was retired, so there is no documents tree above it.
func TestLocalizedRenderEnqueuer_LanguageIsAFolderLevelUnderTheClipsRoot(t *testing.T) {
	l := &recordingLocalizer{}
	admin := &localizedRenderFolderAdmin{}
	a := newTestEnqueuerAdapterWithAdmin(l, &recordingTrackRepo{}, &recordingCueWriter{}, nil, admin)

	in := testEnqueuerInput() // Language es
	in.Render = scriptpkg.VideoRenderSpec{Enabled: true, DriveFolderID: "clips-root", DriveSubfolderName: "Dolly Parton"}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}

	got := l.snapshot()
	if len(got) != 1 || got[0].FolderID != "clips-root/Dolly Parton/es" {
		t.Fatalf("destination = %v, want the language nested under the clips subfolder", folderIDs(got))
	}
	calls := admin.snapshot()
	if len(calls) != 2 || calls[0].name != "Dolly Parton" || calls[0].parentID != "clips-root" ||
		calls[1].name != "es" || calls[1].parentID != "clips-root/Dolly Parton" {
		t.Fatalf("folder levels = %+v, want [Dolly Parton under clips-root, es under the subfolder]", calls)
	}
}

// TestLocalizedRenderEnqueuer_PayloadSubfolderKeepsTheClipsDestination pins the
// canonical clips layout: <clips root | payload drive_folder_id>[/<payload
// drive_subfolder_name>]/<language>.
func TestLocalizedRenderEnqueuer_PayloadSubfolderKeepsTheClipsDestination(t *testing.T) {
	l := &recordingLocalizer{}
	admin := &localizedRenderFolderAdmin{}
	tracks := &recordingTrackRepo{ready: map[string][]detail.TimedCue{
		"en": {{StartMs: 0, EndMs: 1200, Text: "DB English subtitle"}},
		"es": {{StartMs: 0, EndMs: 1200, Text: "DB Spanish subtitle"}},
	}}
	a := newLocalizedRenderEnqueuerAdapter(l, tracks, &recordingCueWriter{}, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "en",
		FolderID:       "folder-1",
		FolderAdmin:    admin,
	}, zap.NewNop(), nil, nil, nil, nil, nil)

	in := testEnqueuerInput()
	in.JobID = ""
	in.Render = scriptpkg.VideoRenderSpec{Enabled: true, DriveFolderID: "clips-1", DriveSubfolderName: "Dolly Parton"}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}

	got := folderIDs(l.snapshot())
	if len(got) != 1 || got[0] != "clips-1/Dolly Parton/es" {
		t.Fatalf("destinations = %v, want the historical clips-root layout", got)
	}
}

// TestLocalizedRenderEnqueuer_EachLanguageGetsItsOwnFolder pins that two
// languages of the same clip do not share a destination, and that each level is
// created exactly once even though the fan-out enqueues concurrently.
func TestLocalizedRenderEnqueuer_EachLanguageGetsItsOwnFolder(t *testing.T) {
	l := &recordingLocalizer{}
	admin := &localizedRenderFolderAdmin{}
	a := newTestEnqueuerAdapterWithAdmin(l, &recordingTrackRepo{}, &recordingCueWriter{}, nil, admin)

	for _, lang := range []scriptgeneration.Language{"es", "it", "es"} {
		in := testEnqueuerInput()
		in.Language = lang
		if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
			t.Fatalf("EnqueueLocalizedRender(%s): %v", lang, err)
		}
	}

	got := folderIDs(l.snapshot())
	if len(got) != 3 || got[0] != "folder-1/es" || got[1] != "folder-1/it" || got[2] != "folder-1/es" {
		t.Fatalf("destinations = %v, want each language in its own folder", got)
	}
	// The repeated `es` must be served from the per-(parent, name) cache: one
	// create call per distinct language level, never a duplicate Drive folder.
	if names := admin.names(); len(names) != 2 || names[0] != "es" || names[1] != "it" {
		t.Fatalf("folder create calls = %v, want one per language", names)
	}
}

// canonicalLocalizedRenderLanguages is the configured language set, in the order
// the runner's renderLanguages() authority emits it: the source language first,
// then the translation targets. ONE clip with ONE scene and these languages is
// therefore exactly ten renders of the same clip.
var canonicalLocalizedRenderLanguages = []string{"en", "it", "pl", "ru", "de", "es", "pt-BR", "fr", "tr", "id"}

// TestLocalizedRenderEnqueuer_OneClipTenLanguagesLandInTenPerLanguageFolders is
// the acceptance gate for the 1 clip / 1 scene / 10 languages runtime run:
// every language of the SAME clip must render with ITS OWN subtitles into ITS
// OWN folder under the run folder, so a language is readable from the layout
// instead of only from the filename.
//
// It fails in the three ways that fan-out can silently get this wrong: two
// languages sharing one folder (the pre-contract flat layout), a level resolved
// more than once per (parent, name) — i.e. a duplicate Drive folder racing the
// concurrent fan-out — and a render asked for a language other than the one its
// folder publishes it as.
func TestLocalizedRenderEnqueuer_OneClipTenLanguagesLandInTenPerLanguageFolders(t *testing.T) {
	l := &recordingLocalizer{}
	admin := &localizedRenderFolderAdmin{}
	ready := make(map[string][]detail.TimedCue, len(canonicalLocalizedRenderLanguages))
	for _, lang := range canonicalLocalizedRenderLanguages {
		ready[lang] = []detail.TimedCue{{StartMs: 0, EndMs: 1200, Text: "DB subtitle " + lang}}
	}
	// The shared harness seeds only en/es/it, so this gate wires the adapter
	// directly: every one of the ten languages must own a READY timed track.
	a := newLocalizedRenderEnqueuerAdapter(l, &recordingTrackRepo{ready: ready}, &recordingCueWriter{}, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "en",
		FolderID:       "folder-1",
		FolderAdmin:    admin,
	}, zap.NewNop(), nil, nil, nil, nil, nil)

	for _, lang := range canonicalLocalizedRenderLanguages {
		in := testEnqueuerInput() // one clip (clip-1), one scene (scene-1)
		in.Language = scriptgeneration.Language(lang)
		in.Text = "Narration " + lang
		if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
			t.Fatalf("EnqueueLocalizedRender(%s): %v", lang, err)
		}
	}

	calls := l.snapshot()
	if len(calls) != len(canonicalLocalizedRenderLanguages) {
		t.Fatalf("Localize calls = %d, want one per language (%d)", len(calls), len(canonicalLocalizedRenderLanguages))
	}

	seen := make(map[string]string, len(calls))
	for i, call := range calls {
		lang := canonicalLocalizedRenderLanguages[i]
		wantFolder := "folder-1/" + lang
		if call.FolderID != wantFolder {
			t.Fatalf("language %s published into %q, want %q (one folder per language, beside its script)", lang, call.FolderID, wantFolder)
		}
		if other, shared := seen[call.FolderID]; shared {
			t.Fatalf("languages %s and %s share the folder %q; two languages of one clip must never land together", other, lang, call.FolderID)
		}
		seen[call.FolderID] = lang
		// The burned subtitles are the ones of the language the clip is
		// published as: exactly one language, and it is the requested one.
		if len(call.Request.Languages) != 1 || string(call.Request.Languages[0].Language) != lang {
			t.Fatalf("language %s render asked for %+v, want exactly %s", lang, call.Request.Languages, lang)
		}
	}

	// One create call per language — never a duplicate Drive folder per language.
	names := admin.names()
	if len(names) != len(canonicalLocalizedRenderLanguages) {
		t.Fatalf("folder create calls = %v, want one per language", names)
	}
	for i, call := range admin.snapshot() {
		if call.name != canonicalLocalizedRenderLanguages[i] || call.parentID != "folder-1" {
			t.Fatalf("language folder call %d = %+v, want %s under the clips root", i, call, canonicalLocalizedRenderLanguages[i])
		}
	}
}

// TestLocalizedRenderEnqueuer_LanguageFolderFailureFailsClosed pins that an
// unusable language folder aborts the enqueue instead of silently publishing
// the render one level up, where an operator would not find it.
func TestLocalizedRenderEnqueuer_LanguageFolderFailureFailsClosed(t *testing.T) {
	l := &recordingLocalizer{}
	admin := &localizedRenderFolderAdmin{failName: "es"}
	a := newTestEnqueuerAdapterWithAdmin(l, &recordingTrackRepo{}, &recordingCueWriter{}, nil, admin)

	if err := a.EnqueueLocalizedRender(context.Background(), testEnqueuerInput()); err == nil {
		t.Fatal("an unresolvable language folder must fail closed")
	} else if !strings.Contains(err.Error(), "language folder") {
		t.Fatalf("error must name the language folder, got %v", err)
	}
	if len(l.snapshot()) != 0 {
		t.Fatal("no render may run when its destination cannot be resolved")
	}
}

// TestLocalizedRenderEnqueuer_RecoveryUploadsIntoTheLanguageFolder pins that the
// post-crash recovery path resolves the SAME destination a normal render used,
// language level included: a retry that re-uploaded into a different folder
// would orphan the staged artifact from its certified siblings.
func TestLocalizedRenderEnqueuer_RecoveryUploadsIntoTheLanguageFolder(t *testing.T) {
	content := []byte("staged-rendered-mp4")
	path := filepath.Join(t.TempDir(), "clip-1.es.mp4")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write staged artifact: %v", err)
	}

	l := &recordingLocalizer{}
	admin := &localizedRenderFolderAdmin{}
	a := newTestEnqueuerAdapterWithAdmin(l, &recordingTrackRepo{}, &recordingCueWriter{}, nil, admin)

	in := testEnqueuerInput() // Language es
	var projected scriptgeneration.LocalizedRenderResult
	in.OnRendered = func(rendered scriptgeneration.LocalizedRenderResult) error {
		projected = rendered
		return nil
	}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}
	renderFolders := folderIDs(l.snapshot())

	if err := a.UploadRendered(context.Background(), in, scriptgeneration.LocalizedRenderResult{
		SceneID: "scene-1", SceneIndex: 0, Language: "es", ClipID: "clip-1",
		LocalPath: path, SHA256: digest.SHA256Bytes(content), DurationMS: 6500,
	}); err != nil {
		t.Fatalf("UploadRendered: %v", err)
	}

	recoveryFolders := l.uploadedFolderSnapshot()
	if len(recoveryFolders) != 1 || len(renderFolders) != 1 || recoveryFolders[0] != renderFolders[0] {
		t.Fatalf("recovery folder %v must equal the render folder %v", recoveryFolders, renderFolders)
	}
	if recoveryFolders[0] != "folder-1/es" {
		t.Fatalf("recovery destination = %q, want the per-language folder under the clips root", recoveryFolders[0])
	}
	if projected.DriveFileID == "" {
		t.Fatal("recovery must project the published artifact back to the runner")
	}
	if projected.DriveFolderID != recoveryFolders[0] {
		t.Fatalf("recovered folder = %q, want the per-language destination %q", projected.DriveFolderID, recoveryFolders[0])
	}
}

// TestLocalizedRenderEnqueuer_UploadRenderedPublishedArtifactSkipsDrive pins
// the UPLOADED checkpoint path: a row written after publication is projected
// back without a second Drive upload (and without requiring a local file).
func TestLocalizedRenderEnqueuer_UploadRenderedPublishedArtifactSkipsDrive(t *testing.T) {
	l := &recordingLocalizer{}
	a := newTestEnqueuerAdapter(l, &recordingTrackRepo{}, &recordingCueWriter{})

	var projected scriptgeneration.LocalizedRenderResult
	in := testEnqueuerInput()
	in.OnRendered = func(rendered scriptgeneration.LocalizedRenderResult) error {
		projected = rendered
		return nil
	}
	published := scriptgeneration.LocalizedRenderResult{
		SceneID: "scene-1", Language: "es", ClipID: "clip-1",
		AssetID: "cliprender_0123456789abcdef01234567", SHA256: strings.Repeat("a", 64),
		DriveFileID: "drive-1", DriveLink: "https://drive.example/drive-1",
		Status: string(localization.LocalizedClipUploaded),
	}
	if err := a.UploadRendered(context.Background(), in, published); err != nil {
		t.Fatalf("UploadRendered(published): %v", err)
	}
	if len(l.uploadedFolderSnapshot()) != 0 {
		t.Fatal("an already published checkpoint must not be uploaded again")
	}
	if projected.DriveFileID != published.DriveFileID || projected.AssetID != published.AssetID {
		t.Fatalf("projected published artifact = %+v", projected)
	}
}

// noSpeechTranscript is the TranscriptResolver of a clip whose ASR ran and
// found no speech. Lookup misses (nothing cached) and Generate returns the
// typed sentinel the canonical streaming path produces.
type noSpeechTranscript struct{}

func (noSpeechTranscript) Lookup(context.Context, cliprender.TranscriptInput) (*cliprender.TranscriptResult, bool, error) {
	return nil, false, nil
}

func (noSpeechTranscript) Generate(context.Context, cliprender.TranscriptInput, *cliprender.MaterializedAsset) (*cliprender.TranscriptResult, error) {
	return nil, fmt.Errorf("%w", cliprender.ErrNoSpeech)
}

var _ cliprender.TranscriptResolver = noSpeechTranscript{}

// TestLocalizedRenderEnqueuer_NoSpeechIsClassified pins the operator-facing
// contract for a silent/music-only clip: the failure names NO_SPEECH (so it is
// not read as a broken ASR backend) and stays errors.Is(ErrNoSpeech), while the
// broader generation-unavailable sentinel keeps matching old callers.
func TestLocalizedRenderEnqueuer_NoSpeechIsClassified(t *testing.T) {
	a := newTestEnqueuerAdapter(&recordingLocalizer{}, &recordingTrackRepo{}, &recordingCueWriter{})
	a.tracks.(*recordingTrackRepo).ready = map[string][]detail.TimedCue{}
	a.assets = &fakeClipAssets{resolved: map[string]cliprender.AssetRef{
		"clip-1": {AssetID: "clip-1", MediaType: "video", LocalPath: "/local/clip-1.mp4"},
	}}
	a.material = &fakeClipMaterializer{}
	a.transcript = noSpeechTranscript{}

	err := a.EnqueueLocalizedRender(context.Background(), testEnqueuerInput())
	if err == nil {
		t.Fatal("a clip without a timed transcript must fail closed")
	}
	if !errors.Is(err, cliprender.ErrNoSpeech) {
		t.Fatalf("error must keep the ErrNoSpeech identity, got: %v", err)
	}
	if !errors.Is(err, cliprender.ErrTranscriptGenerationUnavailable) {
		t.Fatalf("ErrNoSpeech must unwrap to ErrTranscriptGenerationUnavailable, got: %v", err)
	}
	if !strings.Contains(err.Error(), "NO_SPEECH") {
		t.Fatalf("failure must carry the NO_SPEECH code, got: %v", err)
	}
}

// TestLocalizedRenderEnqueuer_SubtitleOptOutSkipsTrackMaterialization pins the
// v9 failure: subtitles.enabled=false turns the ASS wire off but used to keep
// requiring the target transcript, so a clip with only a foreign-language track
// failed at RENDERING_VIDEO after script and TTS. A clean render must ask for
// no transcript and no translated track at all.
func TestLocalizedRenderEnqueuer_SubtitleOptOutSkipsTrackMaterialization(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{ready: map[string][]detail.TimedCue{}}
	a := newLocalizedRenderEnqueuerAdapter(l, tr, &recordingCueWriter{}, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "en",
		FolderID:       "folder-1",
		FolderAdmin:    &localizedRenderFolderAdmin{},
	}, zap.NewNop())
	materializer := &recordingSubtitleMaterializer{repo: tr}
	a.SetSubtitleMaterializer(materializer)

	in := testEnqueuerInput()
	in.Language = "it"
	in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: false}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}
	if len(materializer.calls) != 0 {
		t.Fatalf("subtitle materialization calls = %v, want none when subtitles are disabled", materializer.calls)
	}
	got := l.snapshot()
	if len(got) != 1 {
		t.Fatalf("Localize calls = %d, want 1", len(got))
	}
	if !got[0].DisableSubtitleBurn {
		t.Fatal("the clean render must reach the localization service with DisableSubtitleBurn=true")
	}
}

// TestLocalizedRenderEnqueuer_FixedMediaNoSpeechRendersClean pins the mute
// intro/outro beat: a fixed-media clip whose ASR completed with no speech must
// still produce its certified clean render instead of failing the whole job.
func TestLocalizedRenderEnqueuer_FixedMediaNoSpeechRendersClean(t *testing.T) {
	l := &recordingLocalizer{}
	a := newTestEnqueuerAdapter(l, &recordingTrackRepo{}, &recordingCueWriter{})
	a.tracks.(*recordingTrackRepo).ready = map[string][]detail.TimedCue{}
	a.assets = &fakeClipAssets{resolved: map[string]cliprender.AssetRef{
		"clip-1": {AssetID: "clip-1", MediaType: "video", LocalPath: "/local/clip-1.mp4"},
	}}
	a.material = &fakeClipMaterializer{}
	a.transcript = noSpeechTranscript{}

	in := testEnqueuerInput()
	in.FixedMedia = true
	in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("a silent fixed-media clip must render clean, got: %v", err)
	}
	got := l.snapshot()
	if len(got) != 1 {
		t.Fatalf("Localize calls = %d, want 1", len(got))
	}
	if !got[0].DisableSubtitleBurn {
		t.Fatal("a no-speech fixed clip must reach Localize with subtitle burn disabled")
	}
}

func folderIDs(inputs []LocalizeInput) []string {
	out := make([]string, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, in.FolderID)
	}
	return out
}

// TestLocalizedRenderEnqueuer_SkipDrivePublicationSkipsFolders pins the
// final-job object-store path: the adapter must not resolve (and create) the
// Drive folder hierarchy and must forward the skip flag to the service.
func TestLocalizedRenderEnqueuer_SkipDrivePublicationSkipsFolders(t *testing.T) {
	l := &recordingLocalizer{}
	admin := &localizedRenderFolderAdmin{}
	a := newTestEnqueuerAdapterWithAdmin(l, &recordingTrackRepo{}, &recordingCueWriter{}, nil, admin)

	in := testEnqueuerInput()
	in.SkipDrivePublication = true
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}
	got := l.snapshot()
	if len(got) != 1 {
		t.Fatalf("Localize calls = %d, want 1", len(got))
	}
	if !got[0].SkipDrivePublication {
		t.Fatal("SkipDrivePublication must reach the localization service")
	}
	if got[0].FolderID != "" || got[0].SubtitleFolderID != "" {
		t.Fatalf("skip-drive render resolved Drive folders: folder=%q subtitle=%q", got[0].FolderID, got[0].SubtitleFolderID)
	}
	if got[0].UploadSubtitleArtifact {
		t.Fatal("skip-drive render must not request a subtitle upload")
	}
	if calls := admin.snapshot(); len(calls) != 0 {
		t.Fatalf("Drive folder creation ran for a skip-drive render: %+v", calls)
	}
}

// TestLocalizedRenderEnqueuer_SkipDrivePublicationRecoveryDoesNotUpload pins
// that a durable RENDERED checkpoint on the object-store path is projected back
// without a Drive retry or destination resolution.
func TestLocalizedRenderEnqueuer_SkipDrivePublicationRecoveryDoesNotUpload(t *testing.T) {
	l := &recordingLocalizer{}
	a := newTestEnqueuerAdapter(l, &recordingTrackRepo{}, &recordingCueWriter{})

	var projected scriptgeneration.LocalizedRenderResult
	in := testEnqueuerInput()
	in.SkipDrivePublication = true
	in.OnRendered = func(rendered scriptgeneration.LocalizedRenderResult) error {
		projected = rendered
		return nil
	}
	staged := scriptgeneration.LocalizedRenderResult{
		SceneID: "scene-1", Language: "es", ClipID: "clip-1",
		LocalPath: "/tmp/renders/clip-1.es.mp4", SHA256: strings.Repeat("a", 64),
		DurationMS: 6500, Status: string(localization.LocalizedClipRendered),
	}
	if err := a.UploadRendered(context.Background(), in, staged); err != nil {
		t.Fatalf("UploadRendered: %v", err)
	}
	if calls := l.uploadedFolderSnapshot(); len(calls) != 0 {
		t.Fatalf("recovery uploaded a skip-drive render: %v", calls)
	}
	if projected.SHA256 != staged.SHA256 || projected.Status != staged.Status {
		t.Fatalf("projected checkpoint = %+v, want the staged result", projected)
	}
}

func TestLocalizedRenderEnqueuer_RecoveryRejectsChangedBytesAtUploadBoundary(t *testing.T) {
	l := &recordingLocalizer{}
	a := newTestEnqueuerAdapter(l, &recordingTrackRepo{}, &recordingCueWriter{})
	path := filepath.Join(t.TempDir(), "clip.mp4")
	certified := []byte("certified render bytes")
	if err := os.WriteFile(path, certified, 0o600); err != nil {
		t.Fatal(err)
	}
	sha := digest.SHA256Bytes(certified)
	if err := os.WriteFile(path, []byte("mutated render bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	in := testEnqueuerInput()
	staged := scriptgeneration.LocalizedRenderResult{
		SceneID: in.SceneID, Language: in.Language, ClipID: in.ClipID,
		LocalPath: path, SHA256: sha, Status: string(localization.LocalizedClipRendered),
	}
	if err := a.UploadRendered(context.Background(), in, staged); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("UploadRendered changed bytes error = %v, want checksum rejection", err)
	}
	if calls := l.uploadedFolderSnapshot(); len(calls) != 0 {
		t.Fatalf("changed render bytes reached Drive: %v", calls)
	}
}

// TestLocalizedRenderEnqueuer_SkipDrivePublicationCommitsObjectStoreLocation
// pins the media-SSOT half: no Drive file exists, so the committed location is
// the content address, never an empty google_drive row.
func TestLocalizedRenderEnqueuer_SkipDrivePublicationCommitsObjectStoreLocation(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	l := &recordingLocalizer{result: &localization.LocalizeResult{
		Artifacts: []localization.LocalizedClipArtifact{{
			SceneID: "scene-1", Language: "es", ClipID: "clip-1", AssetID: "vid-123",
			SHA256: sha, SizeBytes: 4096, DurationMS: 6500,
			LocalPath: "/tmp/renders/clip-1.es.mp4",
			Status:    localization.LocalizedClipRendered,
		}},
	}}
	committer := &recordingAssetCommitter{}
	a := newTestEnqueuerAdapterWithCommitter(l, &recordingTrackRepo{}, &recordingCueWriter{}, committer)

	in := testEnqueuerInput()
	in.SkipDrivePublication = true
	in.OnRendered = func(scriptgeneration.LocalizedRenderResult) error { return nil }
	if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
		t.Fatalf("EnqueueLocalizedRender: %v", err)
	}
	reqs := committer.snapshot()
	if len(reqs) != 1 {
		t.Fatalf("canonical commits = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.FolderID != "" {
		t.Fatalf("skip-drive commit must not name a Drive folder: %q", req.FolderID)
	}
	if len(req.Locations) != 1 {
		t.Fatalf("locations = %+v, want one object-store location", req.Locations)
	}
	loc := req.Locations[0]
	if loc.Kind != "object_storage" || loc.Provider != "objectstore" || loc.ExternalID != sha || loc.ContentSHA256 != sha || !loc.IsPrimary {
		t.Fatalf("object-storage location = %+v, want the content address as primary location", loc)
	}
}
