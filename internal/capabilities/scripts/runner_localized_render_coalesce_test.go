package scriptgeneration

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/require"
)

type coalesceExec struct {
	mu      sync.Mutex
	seen    []LocalizedRenderInput
	block   chan struct{}
	started chan struct{}
	fail    bool
}

func (e *coalesceExec) exec(_ context.Context, in LocalizedRenderInput) error {
	if e.started != nil {
		close(e.started)
	}
	if e.block != nil {
		<-e.block
	}
	e.mu.Lock()
	e.seen = append(e.seen, in)
	e.mu.Unlock()

	if e.fail {
		failure := contract.LocalizedRenderFailure{
			SceneID: in.SceneID, Language: in.Language, ClipID: in.ClipID,
			ErrorCode: "RENDER_FAILED", Error: "boom",
		}
		if in.OnFailed != nil {
			_ = in.OnFailed(failure)
		}
		return errors.New("boom")
	}
	result := contract.LocalizedRenderResult{
		SceneID:    in.SceneID,
		SceneIndex: in.SceneIndex,
		Language:   in.Language,
		ClipID:     in.ClipID,
		AssetID:    "asset-" + in.ClipID,
		SHA256:     strings.Repeat("b", 64),
		DurationMS: in.MaxDurationMS,
		LocalPath:  "/tmp/" + in.ClipID + ".mp4",
	}
	if in.OnRenderReady != nil {
		if err := in.OnRenderReady(result); err != nil {
			return err
		}
	}
	if in.OnRendered != nil {
		if err := in.OnRendered(result); err != nil {
			return err
		}
	}
	return nil
}

func (e *coalesceExec) inputs() []LocalizedRenderInput {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]LocalizedRenderInput(nil), e.seen...)
}

type coalesceCollector struct {
	mu             sync.Mutex
	readyScenes    []string
	renderedScenes []string
	renderedSHAs   []string
	failedScenes   []string
}

func (c *coalesceCollector) onReady(result contract.LocalizedRenderResult) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readyScenes = append(c.readyScenes, result.SceneID)
	return nil
}

func (c *coalesceCollector) onRendered(result contract.LocalizedRenderResult) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.renderedScenes = append(c.renderedScenes, result.SceneID)
	c.renderedSHAs = append(c.renderedSHAs, result.SHA256)
	return nil
}

func (c *coalesceCollector) onFailed(failure contract.LocalizedRenderFailure) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failedScenes = append(c.failedScenes, failure.SceneID)
	return nil
}

func (c *coalesceCollector) attach(in LocalizedRenderInput) LocalizedRenderInput {
	in.OnRenderReady = c.onReady
	in.OnRendered = c.onRendered
	in.OnFailed = c.onFailed
	return in
}

func coalesceInput(sceneID, clipID string, lang contract.Language, windowMS int64) LocalizedRenderInput {
	return LocalizedRenderInput{
		RunID:          "run-coalesce",
		SceneID:        sceneID,
		SceneIndex:     0,
		Language:       lang,
		ClipID:         clipID,
		ClipAssetID:    clipID,
		ClipSHA256:     strings.Repeat("a", 64),
		ClipDurationMS: 50_000,
		MaxDurationMS:  windowMS,
		Render: scriptpkg.VideoRenderSpec{
			Enabled:   true,
			Subtitles: &scriptpkg.VideoSubtitlesSpec{Enabled: false},
		},
	}
}

// waitForCoalesceMembers waits until the key's group has registered `want`
// members, so the test flushes only after both scenes have enqueued.
func waitForCoalesceMembers(t *testing.T, c *localizedRenderCoalescer, key string, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		c.mu.Lock()
		group := c.groups[key]
		registered := 0
		if group != nil {
			registered = len(group.members)
		}
		c.mu.Unlock()
		if registered >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("coalesce group has %d members, want %d", registered, want)
		}
		time.Sleep(time.Millisecond)
	}
}

func runCoalescedEnqueues(c *localizedRenderCoalescer, inputs ...LocalizedRenderInput) []error {
	var wg sync.WaitGroup
	errs := make([]error, len(inputs))
	for i, in := range inputs {
		wg.Add(1)
		go func(i int, in LocalizedRenderInput) {
			defer wg.Done()
			errs[i] = c.enqueue(context.Background(), in)
		}(i, in)
	}
	wg.Wait()
	return errs
}

// TestLocalizedRenderCoalescerMergesSameClipLanguage pins Ticket 02's coalescing
// criterion: two narrated scenes (6 s and 10 s) on the same clip and language
// execute ONE render at the maximum window, and both scenes receive the
// certified artifact under their own scene identity.
func TestLocalizedRenderCoalescerMergesSameClipLanguage(t *testing.T) {
	exec := &coalesceExec{}
	c := newLocalizedRenderCoalescer(time.Hour, exec.exec)
	var collector coalesceCollector

	first := collector.attach(coalesceInput("scene-01", "clip-shared", "en", 6000))
	second := collector.attach(coalesceInput("scene-02", "clip-shared", "en", 10000))
	key, ok := localizedRenderCoalesceKey(first)
	require.True(t, ok, "a bounded no-subtitle narrated clip render must be coalescable")

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, in := range []LocalizedRenderInput{first, second} {
		wg.Add(1)
		go func(i int, in LocalizedRenderInput) {
			defer wg.Done()
			errs[i] = c.enqueue(context.Background(), in)
		}(i, in)
	}
	waitForCoalesceMembers(t, c, key, 2)
	c.flushNow(key)
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Len(t, exec.inputs(), 1, "same clip and language must share one render")
	require.Equal(t, int64(10000), exec.inputs()[0].MaxDurationMS, "the larger window must win")
	require.ElementsMatch(t, []string{"scene-01", "scene-02"}, collector.readyScenes)
	require.ElementsMatch(t, []string{"scene-01", "scene-02"}, collector.renderedScenes)
	require.Len(t, collector.renderedSHAs, 2)
	require.Equal(t, collector.renderedSHAs[0], collector.renderedSHAs[1], "both scenes receive the same bytes")
}

// TestLocalizedRenderCoalescerIgnoresRunID pins VS-02: run identity is
// certification metadata, not rendered content. Two episodes using the same
// clip/language/treatment must not pay for two renders when they overlap.
func TestLocalizedRenderCoalescerIgnoresRunID(t *testing.T) {
	exec := &coalesceExec{}
	c := newLocalizedRenderCoalescer(time.Hour, exec.exec)
	var collector coalesceCollector
	first := collector.attach(coalesceInput("scene-01", "clip-shared", "en", 6000))
	first.RunID = "episode-01"
	second := collector.attach(coalesceInput("scene-02", "clip-shared", "en", 10000))
	second.RunID = "episode-02"
	k1, ok1 := localizedRenderCoalesceKey(first)
	k2, ok2 := localizedRenderCoalesceKey(second)
	require.True(t, ok1 && ok2)
	require.Equal(t, k1, k2, "RunID must not enter the coalescing key")

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, in := range []LocalizedRenderInput{first, second} {
		wg.Add(1)
		go func(i int, in LocalizedRenderInput) {
			defer wg.Done()
			errs[i] = c.enqueue(context.Background(), in)
		}(i, in)
	}
	waitForCoalesceMembers(t, c, k1, 2)
	c.flushNow(k1)
	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Len(t, exec.inputs(), 1, "cross-episode equivalents must share the render")
}

// TestLocalizedRenderCoalescerSeparatesLanguages keeps the language as part of
// the render identity: a translated variant burns different text.
func TestLocalizedRenderCoalescerSeparatesLanguages(t *testing.T) {
	exec := &coalesceExec{}
	c := newLocalizedRenderCoalescer(150*time.Millisecond, exec.exec)
	var collector coalesceCollector

	errs := runCoalescedEnqueues(c,
		collector.attach(coalesceInput("scene-en", "clip-shared", "en", 6000)),
		collector.attach(coalesceInput("scene-es", "clip-shared", "es", 10000)),
	)
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Len(t, exec.inputs(), 2, "different languages must keep separate renders")
}

// TestLocalizedRenderCoalescerKeepsBurnInSeparate pins the subtitle policy:
// a render that burns ASS text composites language-specific pixels and can
// never share an artifact.
func TestLocalizedRenderCoalescerKeepsBurnInSeparate(t *testing.T) {
	exec := &coalesceExec{}
	c := newLocalizedRenderCoalescer(150*time.Millisecond, exec.exec)
	var collector coalesceCollector

	burnIn := func(in LocalizedRenderInput) LocalizedRenderInput {
		in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
		return collector.attach(in)
	}
	errs := runCoalescedEnqueues(c,
		burnIn(coalesceInput("scene-01", "clip-shared", "en", 6000)),
		burnIn(coalesceInput("scene-02", "clip-shared", "en", 10000)),
	)
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Len(t, exec.inputs(), 2, "burn-in subtitles must keep separate renders")
}

// TestLocalizedRenderCoalescerSharesExactNarratedBurnIn pins the broader
// burn-in admission: two narration placements with the same clip, language,
// caption and exact source window share ONE GPU render; different caption or
// window stay separate.
func TestLocalizedRenderCoalescerSharesExactNarratedBurnIn(t *testing.T) {
	narrated := func(sceneID, text string, window int64) LocalizedRenderInput {
		in := coalesceInput(sceneID, "yt_narrated_clip_1", contract.Language("en"), window)
		in.Text = text
		in.SourceInMS = 1_000
		in.SourceOutMS = 1_000 + window
		in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
		return in
	}
	exec := &coalesceExec{}
	c := newLocalizedRenderCoalescer(20*time.Millisecond, exec.exec)
	collector := &coalesceCollector{}

	a := collector.attach(narrated("scene-a", "same caption", 6_000))
	b := collector.attach(narrated("scene-b", "same caption", 6_000))
	diffText := collector.attach(narrated("scene-c", "other caption", 6_000))
	diffWindow := collector.attach(narrated("scene-d", "same caption", 8_000))

	keyA, okA := localizedRenderCoalesceKey(a)
	keyB, okB := localizedRenderCoalesceKey(b)
	require.True(t, okA && okB)
	require.Equal(t, keyA, keyB, "identical narrated burn-in renders must share a key")

	keyText, okText := localizedRenderCoalesceKey(diffText)
	keyWindow, okWindow := localizedRenderCoalesceKey(diffWindow)
	require.True(t, okText && okWindow)
	require.NotEqual(t, keyA, keyText, "different caption text must keep its own key")
	require.NotEqual(t, keyA, keyWindow, "different source window must keep its own key")

	errs := runCoalescedEnqueues(c, a, b)
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Len(t, exec.inputs(), 1, "identical narrated burn-in placements share one render")
	require.ElementsMatch(t, []string{"scene-a", "scene-b"}, collector.renderedScenes)
}

// TestLocalizedRenderCoalescerFansOutFailure pins fail-closed fan-out: one
// render serves several scenes, so every scene must observe the failure with
// its own failure identity.
func TestLocalizedRenderCoalescerFansOutFailure(t *testing.T) {
	exec := &coalesceExec{fail: true}
	c := newLocalizedRenderCoalescer(time.Hour, exec.exec)
	var collector coalesceCollector

	first := collector.attach(coalesceInput("scene-01", "clip-shared", "en", 6000))
	second := collector.attach(coalesceInput("scene-02", "clip-shared", "en", 10000))
	key, ok := localizedRenderCoalesceKey(first)
	require.True(t, ok)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, in := range []LocalizedRenderInput{first, second} {
		wg.Add(1)
		go func(i int, in LocalizedRenderInput) {
			defer wg.Done()
			errs[i] = c.enqueue(context.Background(), in)
		}(i, in)
	}
	waitForCoalesceMembers(t, c, key, 2)
	c.flushNow(key)
	wg.Wait()

	require.Error(t, errs[0])
	require.Error(t, errs[1])
	require.Len(t, exec.inputs(), 1)
	require.ElementsMatch(t, []string{"scene-01", "scene-02"}, collector.failedScenes)
}

// TestLocalizedRenderCoalescerJoinsInFlightRender pins the in-flight join: a
// shorter scene arriving while the max-window render runs must join it instead
// of starting a second GPU render.
func TestLocalizedRenderCoalescerJoinsInFlightRender(t *testing.T) {
	exec := &coalesceExec{block: make(chan struct{}), started: make(chan struct{})}
	c := newLocalizedRenderCoalescer(20*time.Millisecond, exec.exec)
	var collector coalesceCollector

	first := collector.attach(coalesceInput("scene-01", "clip-shared", "en", 10000))
	second := collector.attach(coalesceInput("scene-02", "clip-shared", "en", 6000))
	key, ok := localizedRenderCoalesceKey(first)
	require.True(t, ok)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(1)
	go func() {
		defer wg.Done()
		errs[0] = c.enqueue(context.Background(), first)
	}()
	select {
	case <-exec.started:
	case <-time.After(2 * time.Second):
		t.Fatal("the first render never started")
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		errs[1] = c.enqueue(context.Background(), second)
	}()
	waitForCoalesceMembers(t, c, key, 2)

	close(exec.block)
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Len(t, exec.inputs(), 1, "the shorter scene must join the in-flight render")
	require.Equal(t, int64(10000), exec.inputs()[0].MaxDurationMS)
	require.ElementsMatch(t, []string{"scene-01", "scene-02"}, collector.renderedScenes)
}

// TestLocalizedRenderCoalescerReusesCompletedMaxWindow pins reuse of a
// completed longer render by a later shorter scene of the same clip.
func TestLocalizedRenderCoalescerReusesCompletedMaxWindow(t *testing.T) {
	exec := &coalesceExec{}
	c := newLocalizedRenderCoalescer(time.Hour, exec.exec)
	var collector coalesceCollector

	first := collector.attach(coalesceInput("scene-01", "clip-shared", "en", 10000))
	key, ok := localizedRenderCoalesceKey(first)
	require.True(t, ok)
	var wg sync.WaitGroup
	var firstErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		firstErr = c.enqueue(context.Background(), first)
	}()
	waitForCoalesceMembers(t, c, key, 1)
	c.flushNow(key)
	wg.Wait()
	require.NoError(t, firstErr)

	second := collector.attach(coalesceInput("scene-02", "clip-shared", "en", 6000))
	require.NoError(t, c.enqueue(context.Background(), second))

	require.Len(t, exec.inputs(), 1, "a completed 10 s render must serve the later 6 s scene")
	require.ElementsMatch(t, []string{"scene-01", "scene-02"}, collector.renderedScenes)
}

// TestRunnerLocalizedRenderCoalescesNarratedSameClip pins the Runner seam:
// the two narrated scenes reach one enqueue of the localization service at the
// maximum window instead of two independent renders.
func TestRunnerLocalizedRenderCoalescesNarratedSameClip(t *testing.T) {
	runner, _, _, _, _, _ := newTestRunner()
	runner.localizedRenderCoalesceWindow = time.Hour
	enqueuer := &recordingLocalizedRenderEnqueuer{producedVideo: &LocalizedRenderResult{
		SceneID:    "scene-01",
		Language:   "en",
		ClipID:     "clip-shared",
		AssetID:    "asset-shared",
		SHA256:     strings.Repeat("b", 64),
		DurationMS: 10000,
		LocalPath:  "/tmp/clip-shared.mp4",
	}}
	runner.SetLocalizedRenderEnqueuer(enqueuer)
	var collector coalesceCollector

	first := collector.attach(coalesceInput("scene-01", "clip-shared", "en", 6000))
	second := collector.attach(coalesceInput("scene-02", "clip-shared", "en", 10000))
	key, ok := localizedRenderCoalesceKey(first)
	require.True(t, ok)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, in := range []LocalizedRenderInput{first, second} {
		wg.Add(1)
		go func(i int, in LocalizedRenderInput) {
			defer wg.Done()
			errs[i] = runner.enqueueLocalizedRender(context.Background(), in)
		}(i, in)
	}
	waitForCoalesceMembers(t, runner.localizedRenderCoalescer(), key, 2)
	runner.localizedRenderCoalescer().flushNow(key)
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Len(t, enqueuer.snapshot(), 1, "both scenes must reach the localization service once")
	require.Equal(t, int64(10000), enqueuer.snapshot()[0].MaxDurationMS)
	require.ElementsMatch(t, []string{"scene-01", "scene-02"}, collector.renderedScenes)
}

// TestLocalizedRenderCoalescerSharesExactFixedMediaBurnIn pins ST-04: two
// identical fixed-media coda renders (same clip, window and transcript
// caption) burn the same pixels and share ONE GPU render, while a different
// caption or window keeps its own.
func TestLocalizedRenderCoalescerSharesExactFixedMediaBurnIn(t *testing.T) {
	fixed := func(sceneID, text string, window int64) LocalizedRenderInput {
		in := coalesceInput(sceneID, "yt_coda_clip_1", contract.Language("en"), window)
		in.FixedMedia = true
		in.Text = text
		in.SourceInMS = 0
		in.SourceOutMS = window
		in.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true}
		return in
	}
	exec := &coalesceExec{}
	c := newLocalizedRenderCoalescer(time.Hour, exec.exec)
	collector := &coalesceCollector{}

	a := collector.attach(fixed("coda-a", "same transcript", 10_000))
	b := collector.attach(fixed("coda-b", "same transcript", 10_000))
	diffText := collector.attach(fixed("coda-c", "different transcript", 10_000))
	diffWindow := collector.attach(fixed("coda-d", "same transcript", 12_000))

	keyA, okA := localizedRenderCoalesceKey(a)
	keyB, okB := localizedRenderCoalesceKey(b)
	if !okA || !okB || keyA != keyB {
		t.Fatalf("identical fixed-media burn-in renders must share a key: okA=%v okB=%v", okA, okB)
	}
	keyText, okText := localizedRenderCoalesceKey(diffText)
	keyWindow, okWindow := localizedRenderCoalesceKey(diffWindow)
	if !okText || keyText == keyA {
		t.Fatalf("different caption text must keep its own key")
	}
	if !okWindow || keyWindow == keyA {
		t.Fatalf("different window must keep its own key")
	}

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i, in := range []LocalizedRenderInput{a, b, diffText, diffWindow} {
		wg.Add(1)
		go func(i int, in LocalizedRenderInput) {
			defer wg.Done()
			errs[i] = c.enqueue(context.Background(), in)
		}(i, in)
	}
	waitForCoalesceMembers(t, c, keyA, 2)
	waitForCoalesceMembers(t, c, keyText, 1)
	waitForCoalesceMembers(t, c, keyWindow, 1)
	c.flushNow(keyA)
	c.flushNow(keyText)
	c.flushNow(keyWindow)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("enqueue %d error = %v", i, err)
		}
	}
	if got := len(exec.inputs()); got != 3 {
		t.Fatalf("executed renders = %d, want 3 (one shared + two distinct)", got)
	}
	if len(collector.renderedScenes) != 4 {
		t.Fatalf("rendered callbacks = %d, want 4", len(collector.renderedScenes))
	}
}
