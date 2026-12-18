package localizedrender

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	scriptgeneration "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// mutatingTrackRepo wraps the recording repo and mutates the READY track cues
// on a chosen FindReady call, simulating a cache/DB change between the
// certificate issue (build) and the enqueue verification (ticket #137).
type mutatingTrackRepo struct {
	*recordingTrackRepo
	mu          sync.Mutex
	callsByLang map[string]int
	mutateLang  string
	mutateAt    int
	mutateTo    []detail.TimedCue
}

func (r *mutatingTrackRepo) FindReady(ctx context.Context, assetID, language string, kind detail.TextTrackKind) (*detail.TextTrack, []detail.TimedCue, error) {
	r.mu.Lock()
	if r.callsByLang == nil {
		r.callsByLang = make(map[string]int)
	}
	r.callsByLang[language]++
	call := r.callsByLang[language]
	mutate := language == r.mutateLang && call == r.mutateAt
	r.mu.Unlock()
	if mutate {
		r.recordingTrackRepo.mu.Lock()
		r.recordingTrackRepo.ready[r.mutateLang] = append([]detail.TimedCue(nil), r.mutateTo...)
		r.recordingTrackRepo.mu.Unlock()
	}
	return r.recordingTrackRepo.FindReady(ctx, assetID, language, kind)
}

// readyListedTrack makes recordingTrackRepo.FindReady return a current,
// authoritative READY track (the default fallback has IsCurrent=false, which
// the new certificate gate rejects as track_not_ready before the window check).
func readyListedTrack(id int64, lang string) detail.TextTrack {
	return detail.TextTrack{
		ID: id, LanguageCode: lang, SourceLanguageCode: lang,
		TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady,
		IsCurrent: true, IsOriginal: true,
	}
}

func subtitleGateInput() scriptgeneration.LocalizedRenderInput {
	in := testEnqueuerInput()
	in.Language = "en"
	in.SourceLanguage = "en"
	in.ClipDurationMS = 2000
	in.MaxDurationMS = 1200
	in.SourceInMS = 0
	in.SourceOutMS = 0
	return in
}

func newShadowAdapter(l *recordingLocalizer, tr *mutatingTrackRepo) *localizedRenderEnqueuerAdapter {
	return newLocalizedRenderEnqueuerAdapter(l, tr, &recordingCueWriter{}, LocalizedRenderEnqueuerConfig{
		SourceLanguage:           "en",
		FolderID:                 "folder-1",
		FolderAdmin:              &localizedRenderFolderAdmin{},
		SubtitleWindowGateShadow: true,
	}, zap.NewNop())
}

func newStrictShadowAdapter(l *recordingLocalizer, tr *mutatingTrackRepo) *localizedRenderEnqueuerAdapter {
	return newLocalizedRenderEnqueuerAdapter(l, tr, &recordingCueWriter{}, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "en",
		FolderID:       "folder-1",
		FolderAdmin:    &localizedRenderFolderAdmin{},
	}, zap.NewNop())
}

// TestLocalizedRenderEnqueuer_RefusesStaleReadyTrackBeforeLocalize pins the
// acceptance fixture "cache READY vecchia": the track row and cues change
// after the window certificate is issued. The enqueue gate must refuse with
// the typed cues_changed violation and emit ZERO Localize calls.
func TestLocalizedRenderEnqueuer_RefusesStaleReadyTrackBeforeLocalize(t *testing.T) {
	l := &recordingLocalizer{}
	base := &recordingTrackRepo{
		listed: []detail.TextTrack{readyListedTrack(1, "en")},
		ready: map[string][]detail.TimedCue{
			"en": {{StartMs: 0, EndMs: 1200, Text: "DB English subtitle"}},
		},
	}
	tr := &mutatingTrackRepo{
		recordingTrackRepo: base,
		mutateLang:         "en",
		mutateAt:           4, // resolve, ensure, Issue, Verify
		mutateTo:           []detail.TimedCue{{StartMs: 0, EndMs: 600, Text: "DB English subtitle"}},
	}
	a := newStrictShadowAdapter(l, tr)
	err := a.EnqueueLocalizedRender(context.Background(), subtitleGateInput())
	if err == nil {
		t.Fatal("a stale READY track must be refused at enqueue")
	}
	if !strings.Contains(err.Error(), "certificate refused") || !strings.Contains(err.Error(), "cues_changed") {
		t.Fatalf("error = %v, want typed cues_changed certificate refusal", err)
	}
	if len(l.snapshot()) != 0 {
		t.Fatalf("Localize calls = %d, want 0 for a stale certificate", len(l.snapshot()))
	}
}

// TestLocalizedRenderEnqueuer_ShadowModeLogsStaleCertificateAndProceeds pins
// the rollback switch: with the shadow flag on, the new certificate binding
// does not block the render.
func TestLocalizedRenderEnqueuer_ShadowModeLogsStaleCertificateAndProceeds(t *testing.T) {
	l := &recordingLocalizer{}
	base := &recordingTrackRepo{
		listed: []detail.TextTrack{readyListedTrack(1, "en")},
		ready: map[string][]detail.TimedCue{
			"en": {{StartMs: 0, EndMs: 1200, Text: "DB English subtitle"}},
		},
	}
	tr := &mutatingTrackRepo{
		recordingTrackRepo: base,
		mutateLang:         "en",
		mutateAt:           4,
		mutateTo:           []detail.TimedCue{{StartMs: 0, EndMs: 600, Text: "DB English subtitle"}},
	}
	a := newShadowAdapter(l, tr)
	if err := a.EnqueueLocalizedRender(context.Background(), subtitleGateInput()); err != nil {
		t.Fatalf("shadow mode must not block the render: %v", err)
	}
	if got := len(l.snapshot()); got != 1 {
		t.Fatalf("Localize calls = %d, want 1", got)
	}
}

// TestLocalizedRenderEnqueuer_Scene90BadWindowEmitsNoRender pins the fixture
// "scena 90 errata": the last scene of a wave carries speech only at 20-24 s
// but its effective window is 0-6.917 s. It must be rejected before Localize.
func TestLocalizedRenderEnqueuer_Scene90BadWindowEmitsNoRender(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{
		listed: []detail.TextTrack{readyListedTrack(1, "en")},
		ready: map[string][]detail.TimedCue{
			"en": {{StartMs: 20000, EndMs: 24000, Text: "si parla dopo il taglio"}},
		},
	}
	a := newLocalizedRenderEnqueuerAdapter(l, tr, &recordingCueWriter{}, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "en",
		FolderID:       "folder-1",
		FolderAdmin:    &localizedRenderFolderAdmin{},
	}, zap.NewNop())
	in := subtitleGateInput()
	in.SceneID = "scene-90"
	in.SceneIndex = 89
	in.MaxDurationMS = 6917
	in.ClipDurationMS = 60000
	err := a.EnqueueLocalizedRender(context.Background(), in)
	if err == nil || !strings.Contains(err.Error(), "SOURCE_SUBTITLES_OUT_OF_WINDOW") {
		t.Fatalf("error = %v, want SOURCE_SUBTITLES_OUT_OF_WINDOW", err)
	}
	if len(l.snapshot()) != 0 {
		t.Fatalf("Localize calls = %d, want 0 for an invalid scene 90", len(l.snapshot()))
	}
}

// TestLocalizedRenderEnqueuer_ShadowModeKeepsExistingWindowGuard pins that the
// rollback flag disables only the new binding: the pre-existing out-of-window
// guard still refuses the render.
func TestLocalizedRenderEnqueuer_ShadowModeKeepsExistingWindowGuard(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &mutatingTrackRepo{recordingTrackRepo: &recordingTrackRepo{
		listed: []detail.TextTrack{readyListedTrack(1, "en")},
		ready: map[string][]detail.TimedCue{
			"en": {{StartMs: 20000, EndMs: 24000, Text: "si parla dopo il taglio"}},
		},
	}}
	a := newShadowAdapter(l, tr)
	in := subtitleGateInput()
	in.MaxDurationMS = 6917
	in.ClipDurationMS = 60000
	err := a.EnqueueLocalizedRender(context.Background(), in)
	if err == nil || !strings.Contains(err.Error(), "SOURCE_SUBTITLES_OUT_OF_WINDOW") {
		t.Fatalf("error = %v, want the existing window guard to remain active in shadow mode", err)
	}
	if len(l.snapshot()) != 0 {
		t.Fatalf("Localize calls = %d, want 0", len(l.snapshot()))
	}
}

// TestLocalizedRenderEnqueuer_ConcurrentOnDemandTranslationIsSingleFlight pins
// the acceptance fixture "traduzione on-demand concorrente": two scenes of the
// same clipped asset asking for the same missing language must trigger ONE
// materialization through the translation gate.
func TestLocalizedRenderEnqueuer_ConcurrentOnDemandTranslationIsSingleFlight(t *testing.T) {
	l := &recordingLocalizer{}
	tr := &recordingTrackRepo{ready: map[string][]detail.TimedCue{
		"es": {{StartMs: 0, EndMs: 1200, Text: "Hola mundo"}},
	}}
	a := newLocalizedRenderEnqueuerAdapter(l, tr, &recordingCueWriter{}, LocalizedRenderEnqueuerConfig{
		SourceLanguage: "es",
		FolderID:       "folder-1",
		FolderAdmin:    &localizedRenderFolderAdmin{},
	}, zap.NewNop())
	mat := &recordingSubtitleMaterializer{
		repo:       tr,
		targetCues: []detail.TimedCue{{StartMs: 0, EndMs: 1200, Text: "Ciao mondo"}},
		delay:      30 * time.Millisecond,
	}
	a.SetSubtitleMaterializer(mat)

	mk := func(sceneID string, idx int) scriptgeneration.LocalizedRenderInput {
		in := testEnqueuerInput()
		in.SceneID = sceneID
		in.SceneIndex = idx
		in.SourceLanguage = "es"
		in.SourceText = "Hola mundo"
		in.Language = "it"
		in.Text = "Ciao mondo"
		in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
		return in
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i, in := range []scriptgeneration.LocalizedRenderInput{mk("scene-1", 0), mk("scene-2", 1)} {
		wg.Add(1)
		go func(i int, in scriptgeneration.LocalizedRenderInput) {
			defer wg.Done()
			if err := a.EnqueueLocalizedRender(context.Background(), in); err != nil {
				errs <- err
			}
		}(i, in)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("enqueue error: %v", err)
	}
	if got := mat.callCount(); got != 1 {
		t.Fatalf("materialization calls = %d, want 1 (singleflight under the translation gate)", got)
	}
	if got := len(l.snapshot()); got != 2 {
		t.Fatalf("Localize calls = %d, want 2 (one per scene)", got)
	}
}
