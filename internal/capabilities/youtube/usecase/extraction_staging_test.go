// Package usecase — extraction_staging_test.go: the merged-window staging
// contract.
//
// September 2026 replaced the "stage the whole source once, cut N locally"
// optimization with "stage ONLY the requested windows, merged into contiguous
// blocks, one yt-dlp --download-sections call per block". Two properties are
// load-bearing and pinned here:
//
//  1. the merge is aggressive enough to keep the invocation count low (a
//     contiguous 3-clip batch must be ONE sectioned download, not three) while
//     never downloading more than a bounded gap between distant windows, and
//  2. the mapping segment → (staged file, offset inside that file) is exactly
//     right, because the local cut is `segmentStart - offset`: an off-by-a-block
//     offset silently publishes the wrong seconds.
//
// The fail-soft matrix is pinned too: a block that cannot be staged must drop
// out of the result (its segments fall back to the per-segment yt-dlp path)
// rather than fail the extraction or be reported as staged.
package usecase

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/acquisition"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	youtubeports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	textutil "github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

// sectionStager is the acquisition.SourceStager double for the sectioned
// staging path. It records every Prepare so a test can assert HOW MANY blocks
// were staged and WITH WHICH section, and it can fail a chosen section to pin
// the fail-soft contract. Prepare is called from concurrent goroutines, so
// every access is mutex-guarded.
type sectionStager struct {
	mu             sync.Mutex
	prepares       []acquisition.PrepareRequest
	released       []string
	failSections   map[string]bool
	prepareStarted chan string
	prepareGates   map[string]<-chan struct{}
	failAll        bool
	// emptyPath makes Prepare succeed with a receipt carrying no local path,
	// the shape a misbehaving stager would return.
	emptyPath bool
	// wholeSource makes Prepare return the FULL-SOURCE receipt shape: the
	// staged bytes are the whole video and the receipt certifies the absolute
	// window, which is what a full-source mirror hit produces.
	wholeSource bool
}

func (s *sectionStager) Prepare(_ context.Context, req acquisition.PrepareRequest) (*acquisition.PrepareContext, error) {
	s.mu.Lock()
	s.prepares = append(s.prepares, req)
	s.mu.Unlock()
	if s.prepareStarted != nil {
		s.prepareStarted <- req.Source.DownloadSection
	}
	if gate := s.prepareGates[req.Source.DownloadSection]; gate != nil {
		<-gate
	}

	if s.failAll || s.failSections[req.Source.DownloadSection] {
		return nil, errors.New("cdn refused")
	}
	if s.emptyPath {
		return &acquisition.PrepareContext{}, nil
	}
	prepared := &acquisition.PrepareContext{
		LocalPath:    "/cache/yt/" + sectionSlug(req.Source.DownloadSection) + ".mp4",
		CleanupToken: "token-" + req.Source.DownloadSection,
		SizeBytes:    1024,
		SHA256:       "deadbeef",
	}
	if s.wholeSource {
		prepared.LocalPath = "/cache/yt/full-source.mp4"
		prepared.SourceWindow = &media.SourceWindow{
			AssetSHA256: "deadbeef",
			SizeBytes:   1024,
			StartUS:     600_000_000,
			EndUS:       630_000_000,
		}
	}
	return prepared, nil
}

func (s *sectionStager) Release(_ context.Context, cleanupToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.released = append(s.released, cleanupToken)
	return nil
}

var _ acquisition.SourceStager = (*sectionStager)(nil)

// recordedPrepares returns a copy of the recorded Prepare calls in arrival
// order (concurrent, so arrival order is not the block order).
func (s *sectionStager) recordedPrepares() []acquisition.PrepareRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]acquisition.PrepareRequest(nil), s.prepares...)
}

// recordedSections returns the staged DownloadSection values, sorted, so an
// assertion does not depend on goroutine scheduling.
func (s *sectionStager) recordedSections() []string {
	sections := make([]string, 0, len(s.recordedPrepares()))
	for _, req := range s.recordedPrepares() {
		sections = append(sections, req.Source.DownloadSection)
	}
	sort.Strings(sections)
	return sections
}

func sectionSlug(section string) string {
	replacer := strings.NewReplacer("*", "", ":", "", "-", "_")
	return replacer.Replace(section)
}

// countingFFProbe counts ProbeFacts calls so a test can pin the
// once-per-block probe contract (never once per segment).
type countingFFProbe struct {
	mu    sync.Mutex
	calls int
}

func (p *countingFFProbe) ValidateClip(_ context.Context, _ string, _ int, _ bool) (*youtubeports.FFProbeReport, error) {
	return &youtubeports.FFProbeReport{ContainerReadable: true, VideoStreamPresent: true}, nil
}

func (p *countingFFProbe) ProbeFacts(_ context.Context, _ string) (*mediaexec.MediaFacts, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	return &mediaexec.MediaFacts{
		VideoCodec: "h264",
		AudioCodec: "aac",
		Width:      1920,
		Height:     1080,
		FPSNum:     30,
		FPSDen:     1,
	}, nil
}

func (p *countingFFProbe) probeCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// newStagingTestService builds the minimum ExtractionService whose per-segment
// use case carries stager. The rest of the deps are the canonical test stubs
// (the constructor fail-closes on nil wiring, godlike/07).
func newStagingTestService(stager acquisition.SourceStager) *ExtractionService {
	return newStagingTestServiceWithProbe(stager, nil)
}

func newStagingTestServiceWithProbe(stager acquisition.SourceStager, probe youtubeports.FFProbePort) *ExtractionService {
	uc := newTestProcessSegmentUseCase(zap.NewNop(), &fakeVideoPipeline{})
	uc.media.Stager = stager
	uc.media.FFProbe = probe
	return &ExtractionService{log: zap.NewNop(), processSeg: uc}
}

func stagingRequest() *youtubetypes.ExtractRequest {
	return &youtubetypes.ExtractRequest{URL: "https://www.youtube.com/watch?v=vid123"}
}

// stagingSegments builds n CONTIGUOUS one-minute segments.
func stagingSegments(n int) []youtubetypes.Segment {
	out := make([]youtubetypes.Segment, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, segment(i*60, (i+1)*60))
	}
	return out
}

// segment renders one segment from whole seconds using the canonical HH:MM:SS
// formatter — the same form every caller supplies and step1_BuildClipID parses.
func segment(startSec, endSec int) youtubetypes.Segment {
	return youtubetypes.Segment{
		Start: textutil.FormatSecondsToTimestamp(startSec),
		End:   textutil.FormatSecondsToTimestamp(endSec),
	}
}

// ── block merging ────────────────────────────────────────────────────────

// TestSectionBlocksForSegments_MergeMatrix pins when windows share a block.
// Merging too eagerly downloads seconds nobody asked for; merging too rarely
// pays the downloader's fixed per-invocation overhead once per window.
func TestSectionBlocksForSegments_MergeMatrix(t *testing.T) {
	cases := []struct {
		name        string
		segments    []youtubetypes.Segment
		wantWindows [][2]int
		wantIndexes [][]int
	}{
		{
			name:        "touching windows merge into one block",
			segments:    []youtubetypes.Segment{segment(0, 60), segment(60, 120)},
			wantWindows: [][2]int{{0, 120}},
			wantIndexes: [][]int{{0, 1}},
		},
		{
			name:        "overlapping windows merge into one block",
			segments:    []youtubetypes.Segment{segment(0, 30), segment(10, 45)},
			wantWindows: [][2]int{{0, 45}},
			wantIndexes: [][]int{{0, 1}},
		},
		{
			name:        "gap within tolerance merges into one block",
			segments:    []youtubetypes.Segment{segment(0, 10), segment(20, 30)},
			wantWindows: [][2]int{{0, 30}},
			wantIndexes: [][]int{{0, 1}},
		},
		{
			name:        "gap beyond tolerance splits",
			segments:    []youtubetypes.Segment{segment(0, 10), segment(40, 50)},
			wantWindows: [][2]int{{0, 10}, {40, 50}},
			wantIndexes: [][]int{{0}, {1}},
		},
		{
			name:        "unsorted input yields ascending blocks with caller indexes",
			segments:    []youtubetypes.Segment{segment(600, 660), segment(0, 60)},
			wantWindows: [][2]int{{0, 60}, {600, 660}},
			wantIndexes: [][]int{{1}, {0}},
		},
		{
			name:        "chain of near windows collapses into a single block",
			segments:    []youtubetypes.Segment{segment(0, 10), segment(20, 30), segment(40, 50)},
			wantWindows: [][2]int{{0, 50}},
			wantIndexes: [][]int{{0, 1, 2}},
		},
		{
			name:        "unparseable and inverted windows are excluded, never guessed",
			segments:    []youtubetypes.Segment{{Start: "bogus", End: "00:01:00"}, segment(30, 30), segment(0, 60)},
			wantWindows: [][2]int{{0, 60}},
			wantIndexes: [][]int{{2}},
		},
		{
			name:        "no usable window yields no block at all",
			segments:    []youtubetypes.Segment{{Start: "", End: ""}, {Start: "00:00:10", End: "00:00:05"}},
			wantWindows: nil,
			wantIndexes: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blocks := sectionBlocksForSegments(tc.segments)
			// Declared without make so "no block" stays nil and compares equal to
			// the empty expectation instead of differing only by nil-vs-empty.
			var gotWindows [][2]int
			var gotIndexes [][]int
			for _, b := range blocks {
				gotWindows = append(gotWindows, [2]int{int(b.StartSec), int(b.EndSec)})
				gotIndexes = append(gotIndexes, b.SegmentIndexes)
			}
			if !reflect.DeepEqual(gotWindows, tc.wantWindows) {
				t.Fatalf("block windows = %v, want %v", gotWindows, tc.wantWindows)
			}
			if !reflect.DeepEqual(gotIndexes, tc.wantIndexes) {
				t.Fatalf("block segment indexes = %v, want %v", gotIndexes, tc.wantIndexes)
			}
		})
	}
}

func TestSectionBlocksForSegmentIndexes_StagesOnlyMissesAndKeepsRequestIndexes(t *testing.T) {
	segments := []youtubetypes.Segment{
		segment(0, 30),
		segment(60, 90),
		segment(600, 630),
		segment(660, 690),
	}
	// Simulate two misses among four requested clips. The sparse planner must
	// preserve request indexes even while sorting windows by source timestamp.
	blocks := sectionBlocksForSegmentIndexes(segments, []int{3, 0})
	if len(blocks) != 2 {
		t.Fatalf("blocks = %d, want 2 disjoint blocks", len(blocks))
	}
	if blocks[0].StartSec != 0 || !reflect.DeepEqual(blocks[0].SegmentIndexes, []int{0}) {
		t.Errorf("first block = %+v, want original index [0]", blocks[0])
	}
	if blocks[1].StartSec != 660 || !reflect.DeepEqual(blocks[1].SegmentIndexes, []int{3}) {
		t.Errorf("second block = %+v, want original index [3]", blocks[1])
	}
	sources := segmentSourcesFromStaged(len(segments), []stagedSection{{
		Block: blocks[1], Path: "/cache/missing-3.mp4",
	}})
	if sources[3].Path != "/cache/missing-3.mp4" || sources[1].Path != "" {
		t.Fatalf("sparse block mapping did not preserve original indexes: %+v", sources)
	}
}

// TestSectionDownloadString_RendersYtDlpAbsoluteRange pins the wire form the
// downloader passes to `--download-sections`.
func TestSectionDownloadString_RendersYtDlpAbsoluteRange(t *testing.T) {
	if got := sectionDownloadString(0, 120); got != "*00:00:00-00:02:00" {
		t.Fatalf("sectionDownloadString(0,120) = %q", got)
	}
	if got := sectionDownloadString(3661, 3721); got != "*01:01:01-01:02:01" {
		t.Fatalf("sectionDownloadString(3661,3721) = %q", got)
	}
}

// ── staging ──────────────────────────────────────────────────────────────

// TestStageSectionBlocks_ContiguousBatchStagesExactlyOneSection is the core
// regression guard for the whole change: a contiguous multi-segment batch must
// cost ONE sectioned download whose range covers exactly the published
// windows — not one download per segment (the per-segment cost the old
// download-once path existed to avoid) and not the whole source (what it did).
func TestStageSectionBlocks_ContiguousBatchStagesExactlyOneSection(t *testing.T) {
	stager := &sectionStager{}
	svc := newStagingTestService(stager)
	segments := stagingSegments(3)

	blocks := sectionBlocksForSegments(segments)
	if len(blocks) != 1 {
		t.Fatalf("contiguous 3-segment batch must collapse into 1 block, got %d", len(blocks))
	}
	staged := svc.stageSectionBlocks(context.Background(), stagingRequest(), "vid123", blocks)
	if len(staged) != 1 {
		t.Fatalf("staged sections = %d, want 1", len(staged))
	}
	if got := stager.recordedSections(); !reflect.DeepEqual(got, []string{"*00:00:00-00:03:00"}) {
		t.Fatalf("staged sections = %v, want one window covering the published seconds", got)
	}
	for _, req := range stager.recordedPrepares() {
		if req.VideoBlockCount != 1 {
			t.Fatalf("VideoBlockCount = %d, want 1 for a single-block video", req.VideoBlockCount)
		}
	}
	sources := segmentSourcesFromStaged(len(segments), staged)
	for i, src := range sources {
		if src.Path == "" {
			t.Fatalf("segment %d has no staged path; the run would re-download per segment", i)
		}
		if src.OffsetSec != 0 {
			t.Fatalf("segment %d offset = %v, want the block start (0)", i, src.OffsetSec)
		}
	}
}

// TestStageSectionBlocks_StagesOneDownloadPerBlockWithExactOffsets pins the
// block→segment mapping the local cut depends on: each segment is handed the
// file of ITS block and that block's start as the offset.
func TestStageSectionBlocks_StagesOneDownloadPerBlockWithExactOffsets(t *testing.T) {
	stager := &sectionStager{}
	probe := &countingFFProbe{}
	svc := newStagingTestServiceWithProbe(stager, probe)
	segments := []youtubetypes.Segment{
		segment(0, 20),
		segment(30, 50),   // 10s gap → same block as the first
		segment(600, 630), // far away → its own block
	}

	staged := svc.stageSectionBlocks(context.Background(), stagingRequest(), "vid123", sectionBlocksForSegments(segments))
	if len(staged) != 2 {
		t.Fatalf("staged sections = %d, want 2 blocks", len(staged))
	}
	wantSections := []string{"*00:00:00-00:00:50", "*00:10:00-00:10:30"}
	if got := stager.recordedSections(); !reflect.DeepEqual(got, wantSections) {
		t.Fatalf("staged sections = %v, want %v", got, wantSections)
	}

	for _, req := range stager.recordedPrepares() {
		if req.Source.ForceKeyframes {
			t.Errorf("section %q staged WITH ForceKeyframes: yt-dlp would re-encode the whole block at staging time; stream copy keeps the block timeline exact via the MP4 edit list", req.Source.DownloadSection)
		}
		if req.Source.MergeFormat != "mp4" {
			t.Errorf("section %q MergeFormat = %q, want mp4", req.Source.DownloadSection, req.Source.MergeFormat)
		}
		if req.CallerRef != "youtube.extract.section:vid123" {
			t.Errorf("CallerRef = %q, want the section-staging owner ref", req.CallerRef)
		}
		if req.VideoBlockCount != 2 {
			t.Errorf("VideoBlockCount = %d, want 2 for a two-block video", req.VideoBlockCount)
		}
		if req.IdempotencyKey == "" {
			t.Errorf("section %q staged without an idempotency key", req.Source.DownloadSection)
		}
	}
	// Two windows of the SAME url must never share a stage: the section (and so
	// the key) differs, or a re-run would serve one block's bytes for the other.
	prepares := stager.recordedPrepares()
	if len(prepares) == 2 && prepares[0].IdempotencyKey == prepares[1].IdempotencyKey {
		t.Fatal("both blocks derived the SAME idempotency key; the staged windows would collide")
	}

	if !staged[0].StreamCopied || !staged[1].StreamCopied {
		t.Fatal("stream-copied staged blocks must be marked StreamCopied so the cutter renders instead of cut-copying the hidden pre-roll")
	}
	sources := segmentSourcesFromStaged(len(segments), staged)
	if source := sources[0]; !source.StreamCopied {
		t.Fatal("segmentSourcesFromStaged must propagate StreamCopied")
	}
	if sources[0].OffsetSec != 0 || sources[1].OffsetSec != 0 {
		t.Fatalf("segments of the first block must keep offset 0, got %v/%v", sources[0].OffsetSec, sources[1].OffsetSec)
	}
	if sources[2].OffsetSec != 600 {
		t.Fatalf("far segment offset = %v, want 600 (its block's start)", sources[2].OffsetSec)
	}
	if sources[0].Path == "" || sources[0].Path == sources[2].Path {
		t.Fatalf("blocks must map to distinct staged files; got %q and %q", sources[0].Path, sources[2].Path)
	}
	if sources[0].Facts == nil || sources[2].Facts == nil {
		t.Fatal("every staged block must carry its probed facts")
	}
	// Once PER BLOCK, never per segment (3 segments, 2 blocks).
	if got := probe.probeCalls(); got != 2 {
		t.Fatalf("ProbeFacts calls = %d, want 2 (one per staged block)", got)
	}
	// The receipts belong to the CALLER's stack: staging must not release them.
	if len(stager.released) != 0 {
		t.Fatalf("stageSectionBlocks must NOT release its own receipts; released=%v", stager.released)
	}

	svc.releaseStagedSections(context.Background(), svc.processSeg.FullSourceStager(), staged)
	if len(stager.released) != 2 {
		t.Fatalf("releaseStagedSections released %d receipts, want 2 (one per staged block)", len(stager.released))
	}
}

// TestStageSectionBlocks_DropsOnlyTheFailedBlock pins the fail-soft contract:
// successful blocks remain usable, while a failed attempted block is reported
// distinctly so fanout fails those windows without starting one download per
// segment.
func TestStageSectionBlocks_DropsOnlyTheFailedBlock(t *testing.T) {
	stager := &sectionStager{failSections: map[string]bool{"*00:10:00-00:10:30": true}}
	svc := newStagingTestService(stager)
	segments := []youtubetypes.Segment{segment(0, 20), segment(600, 630)}
	outcomes := make(map[int]stagedBlockOutcome, len(segments))
	var outcomesMu sync.Mutex
	staged := svc.stageSectionBlocksStreaming(context.Background(), stagingRequest(), "vid123", sectionBlocksForSegments(segments),
		func(block sectionBlock, outcome stagedBlockOutcome) {
			outcomesMu.Lock()
			defer outcomesMu.Unlock()
			for _, index := range block.SegmentIndexes {
				outcomes[index] = outcome
			}
		})
	if len(staged) != 1 {
		t.Fatalf("staged sections = %d, want the surviving block only", len(staged))
	}
	if outcomes[0].Section == nil || outcomes[0].Err != nil {
		t.Fatal("the segment of the surviving block must keep its staged file")
	}
	if !outcomes[1].Attempted || outcomes[1].Err == nil || outcomes[1].Section != nil {
		t.Fatalf("the failed block must report an attempted failure, got %+v", outcomes[1])
	}
}

func TestStageSectionBlocksStreaming_NotifiesReadyBlockBeforeSlowSibling(t *testing.T) {
	slowGate := make(chan struct{})
	stager := &sectionStager{
		prepareStarted: make(chan string, 2),
		prepareGates: map[string]<-chan struct{}{
			"*00:10:00-00:10:10": slowGate,
		},
	}
	svc := newStagingTestService(stager)
	blocks := sectionBlocksForSegments([]youtubetypes.Segment{segment(0, 10), segment(600, 610)})
	if len(blocks) != 2 {
		t.Fatalf("blocks = %d, want 2", len(blocks))
	}
	ready := make(chan int, 2)
	done := make(chan []stagedSection, 1)
	go func() {
		done <- svc.stageSectionBlocksStreaming(context.Background(), stagingRequest(), "vid123", blocks,
			func(block sectionBlock, outcome stagedBlockOutcome) {
				if outcome.Section != nil {
					ready <- int(block.StartSec)
				} else {
					ready <- -int(block.StartSec) - 1
				}
			})
	}()
	<-stager.prepareStarted
	<-stager.prepareStarted
	if got := <-ready; got != 0 {
		t.Fatalf("first ready block starts at %d, want the unblocked block at 0", got)
	}
	select {
	case got := <-ready:
		t.Fatalf("slow sibling at 600 reported ready before its gate opened: %d", got)
	default:
	}
	close(slowGate)
	if got := <-ready; got != 600 {
		t.Fatalf("second ready block starts at %d, want 600", got)
	}
	if staged := <-done; len(staged) != 2 {
		t.Fatalf("staged blocks = %d, want 2", len(staged))
	}
}

func TestStageSectionBlocksStreaming_ReportsAttemptedFailureWithoutFallbackPermission(t *testing.T) {
	stager := &sectionStager{failAll: true}
	svc := newStagingTestService(stager)
	blocks := sectionBlocksForSegments([]youtubetypes.Segment{segment(0, 10)})
	outcomes := make(chan stagedBlockOutcome, 1)
	staged := svc.stageSectionBlocksStreaming(context.Background(), stagingRequest(), "vid123", blocks,
		func(_ sectionBlock, outcome stagedBlockOutcome) { outcomes <- outcome })
	if len(staged) != 0 {
		t.Fatalf("staged blocks = %d, want none", len(staged))
	}
	outcome := <-outcomes
	if !outcome.Attempted || outcome.Err == nil {
		t.Fatalf("failed shared prepare outcome = %+v, want attempted failure", outcome)
	}
	if sectionStagingRetryable(outcome.Err) {
		t.Fatal("an untyped permanent staging error must not trigger a job retry")
	}
	if !sectionStagingRetryable(context.DeadlineExceeded) {
		t.Fatal("a typed deadline must remain retryable")
	}
}

// TestStageSectionBlocks_ReceiptWithoutLocalPathIsDropped pins the defensive
// branch: a stager that "succeeds" without a path is not a staged section.
func TestStageSectionBlocks_ReceiptWithoutLocalPathIsDropped(t *testing.T) {
	svc := newStagingTestService(&sectionStager{emptyPath: true})
	staged := svc.stageSectionBlocks(context.Background(), stagingRequest(), "vid123", sectionBlocksForSegments(stagingSegments(2)))
	if len(staged) != 0 {
		t.Fatalf("staged sections = %d, want 0 when the receipt carries no local path", len(staged))
	}
}

// TestStageSectionBlocks_SkipsWhenNotApplicable pins the no-op matrix: nothing
// may start a network stage when there is nothing to stage.
func TestStageSectionBlocks_SkipsWhenNotApplicable(t *testing.T) {
	blocks := sectionBlocksForSegments(stagingSegments(2))

	var nilSvc *ExtractionService
	if got := nilSvc.stageSectionBlocks(context.Background(), stagingRequest(), "vid123", blocks); got != nil {
		t.Fatal("a nil service must no-op")
	}

	stager := &sectionStager{}
	svc := newStagingTestService(stager)
	if got := svc.stageSectionBlocks(context.Background(), nil, "vid123", blocks); got != nil {
		t.Fatal("a nil request must no-op")
	}
	if got := svc.stageSectionBlocks(context.Background(), stagingRequest(), "vid123", nil); got != nil {
		t.Fatal("no blocks must no-op")
	}
	if got := svc.stageSectionBlocks(context.Background(), &youtubetypes.ExtractRequest{URL: "   "}, "vid123", blocks); got != nil {
		t.Fatal("an empty URL must no-op")
	}
	// A composition with no stager wired: the extraction still runs, on the
	// per-segment path.
	noStager := newStagingTestService(nil)
	if got := noStager.stageSectionBlocks(context.Background(), stagingRequest(), "vid123", blocks); got != nil {
		t.Fatal("an unwired stager must no-op instead of half-staging")
	}
	if len(stager.prepares) != 0 {
		t.Fatalf("no Prepare may be attempted for a no-op case; got %d", len(stager.prepares))
	}
}

// TestStageSectionBlocks_WholeSourceUsesAbsoluteOffsets pins the SourceWindow
// contract (2026-12-08): when the acquisition layer certifies that the staged
// bytes are the COMPLETE source, every segment of the block must be cut at its
// ABSOLUTE second (offset 0), not at (start - blockStart). Getting this wrong
// produces clips that are formally canonical but contain the wrong seconds of
// the video, which is the failure mode this test exists to prevent.
func TestStageSectionBlocks_WholeSourceUsesAbsoluteOffsets(t *testing.T) {
	stager := &sectionStager{wholeSource: true}
	svc := newStagingTestService(stager)
	segments := []youtubetypes.Segment{segment(600, 630), segment(700, 730)}

	staged := svc.stageSectionBlocks(context.Background(), stagingRequest(), "vid123", sectionBlocksForSegments(segments))
	if len(staged) != 2 {
		t.Fatalf("staged sections = %d, want 2", len(staged))
	}
	for _, sec := range staged {
		if !sec.WholeSource {
			t.Fatalf("block starting at %.0fs: WholeSource = false, want true for a certified source window", sec.Block.StartSec)
		}
		if sec.Path != "/cache/yt/full-source.mp4" {
			t.Fatalf("block starting at %.0fs staged %q, want the full source", sec.Block.StartSec, sec.Path)
		}
	}

	sources := segmentSourcesFromStaged(len(segments), staged)
	for i, src := range sources {
		if src.Path != "/cache/yt/full-source.mp4" {
			t.Fatalf("segment %d path = %q, want the full source", i, src.Path)
		}
		if src.OffsetSec != 0 {
			t.Fatalf("segment %d offset = %v, want 0: a whole source maps t=0 of the file to t=0 of the video", i, src.OffsetSec)
		}
	}
}

// The block-relative path must stay exactly as it was: a section download
// starts at the block, so its segments seek relative to the block start.
func TestSegmentSourcesFromStaged_BlockRelativeOffsetsUnchanged(t *testing.T) {
	staged := []stagedSection{{
		Block: sectionBlock{StartSec: 600, EndSec: 700, SegmentIndexes: []int{0, 1}},
		Path:  "/cache/yt/00_10_00-00_11_40.mp4",
	}}
	sources := segmentSourcesFromStaged(2, staged)
	for i, src := range sources {
		if src.OffsetSec != 600 {
			t.Fatalf("segment %d offset = %v, want the block start 600", i, src.OffsetSec)
		}
	}
}

// TestSectionBlocksForSegments_ElevenMixedWindowsDeterministic pins the
// ticket #142 fixture shape: 11 scattered, overlapping and disjoint windows
// (plus one invalid window that must be skipped) yield a deterministic,
// gap-bounded plan covering every valid segment exactly once.
func TestSectionBlocksForSegments_ElevenMixedWindowsDeterministic(t *testing.T) {
	segments := []youtubetypes.Segment{
		{Start: "00:00:10", End: "00:00:20"},
		{Start: "00:00:15", End: "00:00:25"}, // overlaps #0
		{Start: "00:00:35", End: "00:00:45"}, // 10s gap: merges (<=15s)
		{Start: "00:01:00", End: "00:01:30"},
		{Start: "00:01:30", End: "00:01:40"},   // touching #3
		{Start: "00:02:30", End: "00:02:45"},   // disjoint
		{Start: "00:03:00", End: "00:03:20"},   // 15s gap: merges (<=15s)
		{Start: "not-a-time", End: "00:03:30"}, // invalid: skipped
		{Start: "00:04:00", End: "00:04:10"},
		{Start: "00:04:09", End: "00:04:20"}, // overlaps #8 by 1s
		{Start: "00:06:00", End: "00:06:30"}, // disjoint far
	}
	first := sectionBlocksForSegments(segments)
	second := sectionBlocksForSegments(segments)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("planning must be deterministic: %+v != %+v", first, second)
	}

	seen := map[int]int{}
	for i := 1; i < len(first); i++ {
		if first[i].StartSec-first[i-1].EndSec <= sectionBlockGapToleranceSec {
			t.Fatalf("blocks %d and %d could still be merged (gap %.1fs)", i-1, i, first[i].StartSec-first[i-1].EndSec)
		}
	}
	for _, block := range first {
		for _, idx := range block.SegmentIndexes {
			seen[idx]++
		}
	}
	for _, idx := range []int{0, 1, 2, 3, 4, 5, 6, 8, 9, 10} {
		if seen[idx] != 1 {
			t.Fatalf("segment %d covered %d times, want exactly once", idx, seen[idx])
		}
	}
	if _, ok := seen[7]; ok {
		t.Fatal("invalid window must not be staged")
	}
	// Expected blocks: [0..4] (the 15s gaps at 45-60 and 25-35 merge),
	// [5..6], [8..9], [10].
	if len(first) != 4 {
		t.Fatalf("blocks = %d, want 4: %+v", len(first), first)
	}
}

// A source change must never reuse a staged section from the previous video:
// the cache key is derived from the full SourceRef (URL, window, forced
// keyframes, merge format, policy version), so the same window on a different
// source is a distinct prepare and a distinct idempotency key.
func TestStageSectionBlocks_SourceChangeUsesDifferentCacheKey(t *testing.T) {
	stager := &sectionStager{}
	svc := newStagingTestService(stager)
	blocks := sectionBlocksForSegments([]youtubetypes.Segment{segment(0, 30)})

	firstReq := stagingRequest()
	firstReq.URL = "https://www.youtube.com/watch?v=source-A"
	svc.stageSectionBlocks(context.Background(), firstReq, "source-A", blocks)
	secondReq := stagingRequest()
	secondReq.URL = "https://www.youtube.com/watch?v=source-B"
	svc.stageSectionBlocks(context.Background(), secondReq, "source-B", blocks)

	prepares := stager.recordedPrepares()
	if len(prepares) != 2 {
		t.Fatalf("prepares = %d, want one per source", len(prepares))
	}
	first, second := prepares[0], prepares[1]
	if first.Source.URL == second.Source.URL {
		t.Fatal("source change did not reach the staging SourceRef")
	}
	if first.Source.DownloadSection != second.Source.DownloadSection {
		t.Fatalf("windows differ: %q vs %q", first.Source.DownloadSection, second.Source.DownloadSection)
	}
	if acquisition.DeriveIdempotencyKey(first.Source) == acquisition.DeriveIdempotencyKey(second.Source) {
		t.Fatal("same window on a different source must not share a staging cache key")
	}
	if first.Source.ForceKeyframes || second.Source.ForceKeyframes {
		t.Fatal("staged sections must stream-copy (ForceKeyframes=false) so staging never re-encodes the block")
	}
}

func TestSectionStagingEnvKnobs(t *testing.T) {
	t.Setenv(EnvSectionBlockGapSeconds, "30")
	t.Setenv(EnvSectionStageConcurrency, "2")
	if got := sectionBlockGapTolerance(); got != 30 {
		t.Fatalf("gap tolerance override = %v, want 30", got)
	}
	if got := sectionStageConcurrencyLimit(); got != 2 {
		t.Fatalf("stage concurrency override = %d, want 2", got)
	}
	t.Setenv(EnvSectionBlockGapSeconds, "garbage")
	t.Setenv(EnvSectionStageConcurrency, "0")
	if got := sectionBlockGapTolerance(); got != sectionBlockGapToleranceSec {
		t.Fatalf("invalid gap tolerance must fall back to %v, got %v", sectionBlockGapToleranceSec, got)
	}
	if got := sectionStageConcurrencyLimit(); got != sectionStageConcurrency {
		t.Fatalf("invalid stage concurrency must fall back to %d, got %d", sectionStageConcurrency, got)
	}
}
