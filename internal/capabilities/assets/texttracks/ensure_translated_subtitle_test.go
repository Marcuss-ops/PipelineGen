package texttracks

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestEnsureTranslatedSubtitleTrack_ReusesReadyTargetWithoutAssetLister(t *testing.T) {
	svc := &BackfillService{repo: &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{
		"it": {{StartMs: 0, EndMs: 1000, Text: "ciao"}},
	}}}

	if err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-1", "es", "it"); err != nil {
		t.Fatalf("EnsureTranslatedSubtitleTrack with a READY target: %v", err)
	}
}

func TestEnsureTranslatedSubtitleTrack_RequiresAssetListerForMissingTarget(t *testing.T) {
	svc := &BackfillService{repo: &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{
		"es": {{StartMs: 0, EndMs: 1000, Text: "hola"}},
	}}}

	err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-1", "es", "it")
	if err == nil || !strings.Contains(err.Error(), "asset lister") {
		t.Fatalf("error = %v, want a missing asset-lister error", err)
	}
}

func TestEnsureTranslatedSubtitleTrack_RejectsSourceAsTarget(t *testing.T) {
	svc := &BackfillService{repo: &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{}}}

	err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-1", "es", "es")
	if err == nil || !strings.Contains(err.Error(), "equals the source language") {
		t.Fatalf("error = %v, want the source-as-target rejection", err)
	}
}

func TestEnsureTranslatedSubtitleTrack_TextOnlyTargetIsNotReady(t *testing.T) {
	svc := &BackfillService{repo: &subtitleTrackRepoStub{
		ready: map[string][]detail.TimedCue{"it": nil},
		text:  map[string]string{"it": "ciao"},
	}}

	err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-1", "es", "it")
	if err == nil {
		t.Fatal("a track with text but no timed cues must not be treated as subtitle-ready")
	}
}

// Normalized languages address the same READY track ("IT" -> "it").
func TestEnsureTranslatedSubtitleTrack_NormalizesLanguageCodes(t *testing.T) {
	svc := &BackfillService{repo: &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{
		"it": {{StartMs: 0, EndMs: 1000, Text: "ciao"}},
	}}}
	if err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-1", "ES", "IT"); err != nil {
		t.Fatalf("normalized READY target must be reused: %v", err)
	}
}

func TestEnsureTranslatedSubtitleTrack_RejectsUnderscoreLocale(t *testing.T) {
	svc := &BackfillService{repo: &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{}}}
	err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-1", "en", "pt_br")
	if err == nil || !strings.Contains(err.Error(), "BCP-47") {
		t.Fatalf("error = %v, want BCP-47 rejection", err)
	}
}

func TestEnsureTranslatedSubtitleTrack_NormalizesBCP47RegionBeforeLookup(t *testing.T) {
	svc := &BackfillService{repo: &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{
		"pt-BR": {{StartMs: 0, EndMs: 1000, Text: "olá"}},
	}}}
	if err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-1", "en-us", "PT-br"); err != nil {
		t.Fatalf("normalized regional READY track should be reused: %v", err)
	}
}

// An asset that declares NO_SPEECH fails typed before any acquisition or
// translation attempt.
func TestEnsureTranslatedSubtitleTrack_NoSpeechIsTypedAndSkipsTranslation(t *testing.T) {
	svc := &BackfillService{
		repo: &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{}},
		clips: &clipsListerStub{item: &asset.Asset{
			ID:       "asset-silent",
			Metadata: asset.Metadata{"provider.no_speech": true},
		}},
	}
	err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-silent", "en", "it")
	var noSpeech *ErrNoSpeech
	if !errors.As(err, &noSpeech) {
		t.Fatalf("error = %v, want typed ErrNoSpeech", err)
	}
}

// countingLister records List calls; used to prove concurrent demand collapses
// to one materialization attempt (singleflight).
type countingLister struct {
	item  *asset.Asset
	calls atomic.Int32
	delay time.Duration
}

func (c *countingLister) List(_ context.Context, _ asset.Filter) ([]*asset.Asset, error) {
	c.calls.Add(1)
	if c.delay > 0 {
		time.Sleep(c.delay)
	}
	if c.item == nil {
		return nil, nil
	}
	return []*asset.Asset{c.item}, nil
}

func TestEnsureTranslatedSubtitleTrack_ConcurrentRequestsSingleflight(t *testing.T) {
	lister := &countingLister{
		item:  &asset.Asset{ID: "asset-1", Metadata: asset.Metadata{"provider.no_speech": true}},
		delay: 50 * time.Millisecond,
	}
	svc := &BackfillService{
		repo:  &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{}},
		clips: lister,
	}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-1", "en", "it")
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		var noSpeech *ErrNoSpeech
		if !errors.As(err, &noSpeech) {
			t.Fatalf("error = %v, want ErrNoSpeech", err)
		}
	}
	if got := lister.calls.Load(); got != 1 {
		t.Fatalf("List calls = %d, want 1 (singleflight must collapse concurrent demand)", got)
	}
}

func TestAssetDeclaresNoSpeechRequiresExplicitFalse(t *testing.T) {
	for _, value := range []any{"unknown", "", nil, true, "true", "1", 1} {
		if assetDeclaresNoSpeech(&asset.Asset{Metadata: asset.Metadata{"provider.speech_present": value}}) {
			t.Errorf("speech_present=%#v must not imply NO_SPEECH", value)
		}
	}
	for _, value := range []any{false, "false", "0", 0, float64(0)} {
		if !assetDeclaresNoSpeech(&asset.Asset{Metadata: asset.Metadata{"provider.speech_present": value}}) {
			t.Errorf("speech_present=%#v is an explicit no-speech signal", value)
		}
	}
}

type failOnSecondFindReadyRepo struct {
	*subtitleTrackRepoStub
	calls atomic.Int32
	err   error
}

func (r *failOnSecondFindReadyRepo) FindReady(ctx context.Context, assetID, lang string, kind detail.TextTrackKind) (*detail.TextTrack, []detail.TimedCue, error) {
	if r.calls.Add(1) == 2 {
		return nil, nil, r.err
	}
	return r.subtitleTrackRepoStub.FindReady(ctx, assetID, lang, kind)
}

func TestEnsureTranslatedSubtitleTrack_PropagatesRecheckError(t *testing.T) {
	want := errors.New("repository temporarily unavailable")
	repo := &failOnSecondFindReadyRepo{
		subtitleTrackRepoStub: &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{}},
		err:                   want,
	}
	svc := &BackfillService{
		repo:  repo,
		clips: &clipsListerStub{item: &asset.Asset{ID: "asset-1"}},
		log:   zap.NewNop(),
	}
	err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-1", "en", "it")
	if !errors.Is(err, want) || !strings.Contains(err.Error(), "recheck") {
		t.Fatalf("error = %v, want wrapped singleflight recheck error", err)
	}
}

// Ticket #143: an on-demand request must be logged with an explicit reason,
// distinct from the eager fan-out job payload. This is the evidence that
// separates real demand from translations that were never consumed.
func TestEnsureTranslatedSubtitleTrack_LogsOnDemandReason(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	svc := &BackfillService{
		repo: &subtitleTrackRepoStub{ready: map[string][]detail.TimedCue{
			"it": {{StartMs: 0, EndMs: 1000, Text: "ciao"}},
		}},
		log: zap.New(core),
	}
	if err := svc.EnsureTranslatedSubtitleTrack(context.Background(), "asset-reason", "es", "it"); err != nil {
		t.Fatalf("EnsureTranslatedSubtitleTrack: %v", err)
	}
	entries := logs.FilterMessage("texttracks.translation.demand").All()
	if len(entries) != 1 {
		t.Fatalf("demand log entries = %d, want 1", len(entries))
	}
	if got := entries[0].ContextMap()["reason"]; got != MaterializeReasonOnDemand {
		t.Fatalf("reason = %v, want %q", got, MaterializeReasonOnDemand)
	}
}
