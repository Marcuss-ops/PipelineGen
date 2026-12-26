package rustexec

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	mediabudget "github.com/Marcuss-ops/PipelineGen/internal/platform/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/rustworker"
	"go.uber.org/zap"
)

const (
	defaultRustExecutionSlots = 2
	maxRustExecutionSlots     = 4
	mediaExecutionSlotsEnv    = "VELOX_MEDIA_EXECUTION_SLOTS"
	defaultRustOutputLimit    = 64 * 1024
	defaultRustTimeout        = 10 * time.Minute
)

// RustProcessRunner owns the lifecycle of one Rust executor process. It is
// kept as a port so tests can exercise Executor without depending on a real
// binary.
type RustProcessRunner = rustworker.Runner
type ResourceLimiter = rustworker.ResourceLimiter

func NewResourceLimiter(capacity int) *ResourceLimiter {
	return rustworker.NewResourceLimiter(capacity)
}

// Executor is the shared owner of the Rust process runner, cancellation
// policy, output bounds, and execution slots. Adapters should share one
// instance when they belong to the same composition root.
type Executor struct {
	lifecycleMu sync.RWMutex
	closed      bool
	binaryPath  string
	ffmpegPath  string
	log         *zap.Logger
	runner      RustProcessRunner
	runnerPool  chan RustProcessRunner
	outputLimit int64
	timeout     time.Duration
	// budget is set only by the production constructor. Test constructors keep
	// it nil so their own bounded runner pools remain the sole gate.
	budget *mediabudget.MediaBudget
}

type rustExecutionTimeoutContextKey struct{}

func withRustExecutionTimeout(ctx context.Context, timeout time.Duration) context.Context {
	if timeout <= 0 {
		return ctx
	}
	return context.WithValue(ctx, rustExecutionTimeoutContextKey{}, timeout)
}

func NewExecutor(binaryPath, ffmpegPath string, log *zap.Logger) *Executor {
	budget := mediabudget.Shared()
	slots := configuredExecutionSlots()
	if mediabudget.EncodingMode() != "legacy" && slots > budget.Capacity() {
		slots = budget.Capacity()
	}
	executor := NewExecutorWithLimit(binaryPath, ffmpegPath, slots, log)
	if executor != nil {
		executor.budget = budget
	}
	return executor
}

// configuredExecutionSlots controls bounded media concurrency without making
// the composition root depend on a GPU-specific config type. The ceiling is
// deliberate: more than four simultaneous NVENC graphs generally increases
// contention instead of throughput on the supported single-GPU workers.
func configuredExecutionSlots() int {
	slots := defaultRustExecutionSlots
	if raw := strings.TrimSpace(os.Getenv(mediaExecutionSlotsEnv)); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			slots = parsed
		}
	}
	if slots < 1 {
		return 1
	}
	if slots > maxRustExecutionSlots {
		return maxRustExecutionSlots
	}
	return slots
}

func NewExecutorWithLimit(binaryPath, ffmpegPath string, slots int, log *zap.Logger) *Executor {
	return NewExecutorWithOutputLimit(binaryPath, ffmpegPath, slots, defaultRustOutputLimit, log)
}

// NewExecutorWithOutputLimit creates a bounded process executor with an
// explicit protocol response cap. Semantic manifests need a larger cap than
// media command acknowledgements because they carry grounded source spans.
func NewExecutorWithOutputLimit(binaryPath, ffmpegPath string, slots int, outputLimit int64, log *zap.Logger) *Executor {
	if log == nil {
		log = zap.NewNop()
	}
	if outputLimit <= 0 {
		outputLimit = defaultRustOutputLimit
	}
	if ffmpegPath == "" {
		ffmpegPath = "ffmpeg"
	}
	primary := newPersistentRustProcessRunner()
	executor := &Executor{
		binaryPath:  binaryPath,
		ffmpegPath:  ffmpegPath,
		log:         log,
		runner:      primary,
		outputLimit: outputLimit,
		timeout:     defaultRustTimeout,
	}
	if slots > 1 {
		executor.runnerPool = make(chan RustProcessRunner, slots)
		executor.runnerPool <- primary
		for i := 1; i < slots; i++ {
			executor.runnerPool <- newPersistentRustProcessRunner()
		}
	}
	return executor
}

// NewMultiplexedExecutorWithEnvironment is the same worker with explicit
// KEY=VALUE environment overrides (used to opt semantic-engine into its disk
// cache). Nil env keeps the inherited environment.
func NewMultiplexedExecutorWithEnvironment(binaryPath, ffmpegPath string, maxInFlight int, outputLimit int64, env []string, log *zap.Logger) *Executor {
	if log == nil {
		log = zap.NewNop()
	}
	if outputLimit <= 0 {
		outputLimit = defaultRustOutputLimit
	}
	if ffmpegPath == "" {
		ffmpegPath = "ffmpeg"
	}
	return &Executor{
		binaryPath: binaryPath, ffmpegPath: ffmpegPath, log: log,
		runner:      rustworker.NewMultiplexedPersistentRunnerWithEnv(maxInFlight, env),
		outputLimit: outputLimit, timeout: defaultRustTimeout,
	}
}

// Run executes one line-delimited JSON request and removes deterministic .part
// outputs if the Rust process fails or is cancelled. The cleanup is performed
// by Go because SIGKILL cannot run Rust destructors.
func (e *Executor) Run(ctx context.Context, input []byte) ([]byte, []byte, error) {
	if e == nil {
		return nil, nil, fmt.Errorf("rust media executor is nil")
	}
	e.lifecycleMu.RLock()
	defer e.lifecycleMu.RUnlock()
	if e.closed {
		return nil, nil, fmt.Errorf("rust media executor is closed")
	}
	timeout := e.timeout
	if override, ok := ctx.Value(rustExecutionTimeoutContextKey{}).(time.Duration); ok && override > 0 {
		timeout = override
	}
	runCtx := ctx
	cancel := func() {}
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, timeout)
	}
	defer cancel()
	// The shared media budget is the host-wide bound; the runner pool below is
	// only the set of warm Rust processes. In legacy mode the pool stays the
	// historical sole bound for this executor.
	if e.budget != nil && mediabudget.EncodingMode() != "legacy" {
		release, err := e.budget.Acquire(runCtx)
		if err != nil {
			return nil, nil, fmt.Errorf("acquire media execution budget: %w", err)
		}
		defer release()
	}
	// Within a budget slot, the runner pool selects a warm process.
	// The previous design stacked a ResourceLimiter of the same capacity in
	// front of the pool, so each request queued twice for the same slot while
	// holding a limiter slot during the pool wait — a second queue with no
	// additional bound. The limiter type remains exported for adapters and
	// tests that gate non-pool work.
	runner := e.runner
	if e.runnerPool != nil {
		select {
		case runner = <-e.runnerPool:
			defer func() { e.runnerPool <- runner }()
		case <-runCtx.Done():
			return nil, nil, fmt.Errorf("acquire Rust process runner: %w", runCtx.Err())
		}
	}
	stdout, stderr, runErr := runner.Run(runCtx, e.binaryPath, input, e.outputLimit)
	if runErr != nil {
		cleanupPartFiles(input)
		return stdout, stderr, fmt.Errorf("rust media executor: %w: %s", runErr, stderr)
	}
	return stdout, stderr, nil
}

// FFmpegPath is the resolved ffmpeg executable forwarded by Client.
// Close terminates the executor's persistent workers. It is safe to call more
// than once and is intended for bounded benchmark/test lifecycles; long-lived
// application compositions normally keep their shared executor alive.
func (e *Executor) Close() {
	if e == nil {
		return
	}
	e.lifecycleMu.Lock()
	defer e.lifecycleMu.Unlock()
	if e.closed {
		return
	}
	e.closed = true
	if e.runnerPool == nil {
		resetRustRunner(e.runner)
		return
	}
	workers := make([]RustProcessRunner, 0, cap(e.runnerPool))
	for i := 0; i < cap(e.runnerPool); i++ {
		workers = append(workers, <-e.runnerPool)
	}
	for _, worker := range workers {
		resetRustRunner(worker)
		e.runnerPool <- worker
	}
}

func resetRustRunner(runner RustProcessRunner) {
	if resetter, ok := runner.(interface{ Reset() }); ok {
		resetter.Reset()
		return
	}
	if persistent, ok := runner.(*persistentRustProcessRunner); ok {
		persistent.reset()
	}
}

func (e *Executor) FFmpegPath() string {
	if e == nil || e.ffmpegPath == "" {
		return "ffmpeg"
	}
	return e.ffmpegPath
}

type rustProcessRunner = rustworker.ProcessRunner

// persistentRustProcessRunner keeps the newline-delimited Rust dispatcher
// alive across requests. Requests are serialized per runner because run_stdio
// has one request/response stream; Executor's bounded runner pool provides
// cross-request concurrency without spawning a Rust process for every job.
//
// FFmpeg itself remains one process per render. Keeping it alive through a raw
// frame pipe would force host-memory frames and defeat NVDEC/CUDA zero-copy;
// the safe optimization here is persistent Rust dispatch plus bounded CUDA
// concurrency, while a future native libavcodec path can reuse AVCodecContext
// directly without changing this contract.
type persistentRustProcessRunner struct{ inner RustProcessRunner }

func (r *persistentRustProcessRunner) Run(ctx context.Context, binary string, input []byte, outputLimit int64) ([]byte, []byte, error) {
	if r.inner == nil {
		r.inner = rustworker.NewPersistentRunner()
	}
	return r.inner.Run(ctx, binary, input, outputLimit)
}

func (r *persistentRustProcessRunner) reset() {
	if runner, ok := r.inner.(*rustworker.PersistentRunner); ok {
		runner.Reset()
	}
}

func (r *persistentRustProcessRunner) Reset() { r.reset() }

func newPersistentRustProcessRunner() RustProcessRunner {
	return &persistentRustProcessRunner{}
}

// cleanupPartFilesRequest removes the deterministic .part outputs for a
// request the transport still holds as a struct (validation failure, failed
// Rust response).
func cleanupPartFilesRequest(req *request) {
	for _, path := range requestPartPaths(req) {
		_ = os.Remove(partPathForCleanup(path))
	}
}

// cleanupPartFiles removes the deterministic .part outputs for a marshaled
// wire request (the executor only sees bytes). It is the single decode point
// in front of cleanupPartFilesRequest.
func cleanupPartFiles(input []byte) {
	var req request
	if json.Unmarshal(bytes.TrimSpace(input), &req) != nil {
		return
	}
	cleanupPartFilesRequest(&req)
}

// requestPartPaths collects every output-bearing path on the request
// (OutputPath + per-job outputs). The single source of the cleanup path set.
func requestPartPaths(req *request) []string {
	paths := make([]string, 0, len(req.Jobs)+1)
	if req.OutputPath != "" {
		paths = append(paths, req.OutputPath)
	}
	for _, job := range req.Jobs {
		if job.OutputPath != "" {
			paths = append(paths, job.OutputPath)
		}
	}
	return paths
}

func partPathForCleanup(finalPath string) string {
	path := filepath.Clean(finalPath)
	ext := filepath.Ext(path)
	if ext == "" {
		return finalPath + ".part"
	}
	stem := strings.TrimSuffix(filepath.Base(path), ext)
	return filepath.Join(filepath.Dir(path), stem+".part"+ext)
}
