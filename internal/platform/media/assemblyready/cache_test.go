package assemblyready

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func resetProbeCacheForTests() {
	certificateCache.mu.Lock()
	certificateCache.entries = make(map[string]VideoFacts)
	certificateCache.store = nil
	certificateCache.mu.Unlock()
	ffprobeLimiter.mu.Lock()
	ffprobeLimiter.configured = 0
	ffprobeLimiter.sem = make(chan struct{}, resolveProbeLimit(0))
	ffprobeLimiter.mu.Unlock()
}

// countingFFprobe writes a fake ffprobe that appends one line to countFile per
// executed probe and, when sleepSeconds > 0, waits before answering.
func countingFFprobe(t *testing.T, dir, countFile string, sleepSeconds string) string {
	t.Helper()
	stream := `{"codec_name":"h264","profile":"High","level":40,"width":1920,"height":1080,"pix_fmt":"yuv420p","has_b_frames":0,"avg_frame_rate":"24/1","r_frame_rate":"24/1","duration":"1.000000","nb_read_frames":"24","sample_aspect_ratio":"1:1","time_base":"1/90000","color_range":"tv","color_space":"bt709","color_transfer":"bt709","color_primaries":"bt709","field_order":"progressive","extradata_hash":"SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`
	var packets []string
	for i := 0; i < 24; i++ {
		flags := "__ "
		if i == 0 {
			flags = "K__"
		}
		packets = append(packets, fmt.Sprintf(`{"flags":%q,"pts_time":"0.000000"}`, flags))
	}
	body := `{"streams":[` + stream + `],"packets":[` + strings.Join(packets, ",") + `]}`
	path := filepath.Join(dir, "ffprobe")
	script := "#!/bin/sh\n"
	if sleepSeconds != "" {
		script += "sleep " + sleepSeconds + "\n"
	}
	script += "echo x >> " + countFile + "\ncat <<'JSON'\n" + body + "\nJSON\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake ffprobe: %v", err)
	}
	return path
}

func countLines(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("read count file: %v", err)
	}
	return strings.Count(string(raw), "\n")
}

func TestProbeVideoCachesByContentSHA(t *testing.T) {
	resetProbeCacheForTests()
	t.Cleanup(resetProbeCacheForTests)
	dir := t.TempDir()
	count := filepath.Join(dir, "calls")
	ffprobe := countingFFprobe(t, dir, count, "")
	clip := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clip, []byte("episode-one-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	first, err := ProbeVideo(context.Background(), ffprobe, clip)
	if err != nil {
		t.Fatalf("first probe: %v", err)
	}
	if got := countLines(t, count); got != 1 {
		t.Fatalf("ffprobe invocations = %d, want 1", got)
	}
	second, err := ProbeVideo(context.Background(), ffprobe, clip)
	if err != nil {
		t.Fatalf("second probe: %v", err)
	}
	if got := countLines(t, count); got != 1 {
		t.Fatalf("ffprobe invocations after cached probe = %d, want 1", got)
	}
	if first != second {
		t.Fatalf("cached facts drifted: %+v vs %+v", first, second)
	}
	if first.StreamDuration != time.Second {
		t.Fatalf("StreamDuration = %s, want 1s (duration must survive the cache round-trip)", first.StreamDuration)
	}
}

func TestProbeVideoReprobesAfterContentChange(t *testing.T) {
	resetProbeCacheForTests()
	t.Cleanup(resetProbeCacheForTests)
	dir := t.TempDir()
	count := filepath.Join(dir, "calls")
	ffprobe := countingFFprobe(t, dir, count, "")
	clip := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clip, []byte("original-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ProbeVideo(context.Background(), ffprobe, clip); err != nil {
		t.Fatalf("first probe: %v", err)
	}
	if err := os.WriteFile(clip, []byte("rewritten-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ProbeVideo(context.Background(), ffprobe, clip); err != nil {
		t.Fatalf("probe after rewrite: %v", err)
	}
	if got := countLines(t, count); got != 2 {
		t.Fatalf("ffprobe invocations = %d, want 2 (new content must miss)", got)
	}
}

func TestProbeVideoSingleflightCoalescesConcurrentProbes(t *testing.T) {
	resetProbeCacheForTests()
	t.Cleanup(resetProbeCacheForTests)
	dir := t.TempDir()
	count := filepath.Join(dir, "calls")
	ffprobe := countingFFprobe(t, dir, count, "0.2")
	clip := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clip, []byte("shared-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	const callers = 8
	var wg sync.WaitGroup
	errs := make([]error, callers)
	facts := make([]VideoFacts, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			facts[index], errs[index] = ProbeVideo(context.Background(), ffprobe, clip)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d: %v", i, err)
		}
		if facts[i].FrameCount != 24 {
			t.Fatalf("caller %d facts not returned: %+v", i, facts[i])
		}
	}
	if got := countLines(t, count); got != 1 {
		t.Fatalf("ffprobe invocations = %d, want 1 (singleflight must coalesce identical probes)", got)
	}
}

type memoryCertificateStore struct {
	mu    sync.Mutex
	items map[string]VideoFacts
	saved int
}

func (s *memoryCertificateStore) Load(_ context.Context, key string) (VideoFacts, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	facts, ok := s.items[key]
	return facts, ok, nil
}

func (s *memoryCertificateStore) Save(_ context.Context, key string, facts VideoFacts) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = make(map[string]VideoFacts)
	}
	s.items[key] = facts
	s.saved++
	return nil
}

func TestProbeVideoUsesPersistentStoreAcrossL1Eviction(t *testing.T) {
	resetProbeCacheForTests()
	t.Cleanup(resetProbeCacheForTests)
	dir := t.TempDir()
	count := filepath.Join(dir, "calls")
	ffprobe := countingFFprobe(t, dir, count, "")
	clip := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clip, []byte("persisted-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := &memoryCertificateStore{}
	ConfigureCertificateStore(store)
	t.Cleanup(func() { ConfigureCertificateStore(nil) })

	if _, err := ProbeVideo(context.Background(), ffprobe, clip); err != nil {
		t.Fatalf("first probe: %v", err)
	}
	if store.saved != 1 {
		t.Fatalf("store saves = %d, want 1", store.saved)
	}
	// Simulate a process restart: drop the in-process L1 entries only.
	certificateCache.mu.Lock()
	certificateCache.entries = make(map[string]VideoFacts)
	certificateCache.mu.Unlock()

	facts, err := ProbeVideo(context.Background(), ffprobe, clip)
	if err != nil {
		t.Fatalf("probe after L1 eviction: %v", err)
	}
	if facts.FrameCount != 24 {
		t.Fatalf("facts from persistent store = %+v", facts)
	}
	if got := countLines(t, count); got != 1 {
		t.Fatalf("ffprobe invocations = %d, want 1 (persistent store must answer the second process)", got)
	}
}

func TestCertificateCacheKeyIncludesPolicyToolchainAndSHA(t *testing.T) {
	keyA := certificateCacheKey("/usr/local/bin/ffprobe", "sha-1")
	keyB := certificateCacheKey("/usr/local/bin/ffprobe", "sha-2")
	if keyA == keyB {
		t.Fatal("different content SHA produced the same cache key")
	}
	if !strings.Contains(keyA, CertificateCacheVersion) || !strings.Contains(keyA, CertificatePolicyVersion) {
		t.Fatalf("cache key %q does not carry cache+policy version", keyA)
	}
}

func TestProbeVideoFallsBackToRawForUnhashablePath(t *testing.T) {
	resetProbeCacheForTests()
	t.Cleanup(resetProbeCacheForTests)
	dir := t.TempDir()
	count := filepath.Join(dir, "calls")
	ffprobe := countingFFprobe(t, dir, count, "")
	facts, err := ProbeVideo(context.Background(), ffprobe, "/media/does-not-exist.mp4")
	if err != nil {
		t.Fatalf("fake fixture probe: %v", err)
	}
	if facts.FrameCount != 24 {
		t.Fatalf("facts = %+v", facts)
	}
	if got := countLines(t, count); got != 1 {
		t.Fatalf("ffprobe invocations = %d, want 1", got)
	}
}

func TestProbeLimiterBoundsConcurrencyAndHonoursContext(t *testing.T) {
	resetProbeCacheForTests()
	t.Cleanup(resetProbeCacheForTests)
	SetFFprobeMaxConcurrent(2)
	if got := FFprobeMaxConcurrent(); got != 2 {
		t.Fatalf("FFprobeMaxConcurrent() = %d, want 2", got)
	}

	var inflight, maxInflight int32
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := acquireProbeSlot(context.Background())
			if err != nil {
				t.Errorf("acquire: %v", err)
				return
			}
			now := atomic.AddInt32(&inflight, 1)
			for {
				prev := atomic.LoadInt32(&maxInflight)
				if now <= prev || atomic.CompareAndSwapInt32(&maxInflight, prev, now) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			atomic.AddInt32(&inflight, -1)
			release()
		}()
	}
	wg.Wait()
	if maxInflight > 2 {
		t.Fatalf("max concurrent probes = %d, want <= 2", maxInflight)
	}

	// A waiter whose context expires must not consume a slot.
	release, err := acquireProbeSlot(context.Background())
	if err != nil {
		t.Fatalf("acquire first slot: %v", err)
	}
	release2, err2 := acquireProbeSlot(context.Background())
	if err2 != nil {
		t.Fatalf("acquire second slot: %v", err2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := acquireProbeSlot(ctx); err == nil {
		t.Fatal("acquireProbeSlot with saturated semaphore and expired ctx returned nil error")
	}
	release2()
	release()
}
