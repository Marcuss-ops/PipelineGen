// Package common — HTTP handlers for system-wide endpoints (health, ready).
//
// fix(health) close-out (June 2026, problem #2 final cleanup): the
// readiness policy moved out of this handler into
// application/system/health.ReadyChecker. The handler is now thin
// transport (Pattern 8 from AGENTS.md): it asks the checker, maps
// ready.OK -> HTTP 200 / 503, and serializes the response.
//
// Health contract (codex/health-ready-contract, June 2026):
//   - GET /health → fast liveness, no automatic dependency checks, HTTP 200
//   - GET /health?deep=true → full set (db, drive, jobs)
//   - GET /health?check=db&check=jobs → repeated query params
//   - GET /health?check=db,jobs → comma-separated (compatibility)
//   - Unknown check → HTTP 400 (typed ErrUnknownCheck)
//   - Empty names after normalisation → fast liveness
package transport

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	systemhealth "github.com/Marcuss-ops/PipelineGen/internal/capabilities/system/health"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/buildinfo"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/toolchain"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/rendercacheinfo"
	"github.com/gin-gonic/gin"
)

const readyProbeTimeout = 15 * time.Second

// readyCacheTTL bounds how long GET /ready reuses one probe result
// (ticket 05, 2026-12-16; ticket 03 risoluzione-20261216): the endpoint used
// to run all ~17 live probes (Drive canary/root/folder, yt-dlp, TTS, Ollama)
// on every request and cost 3.1-4.4 s per call. The default is 60 s because
// external pollers hit /ready every 37-70 s: a 15 s TTL expired between two
// consecutive polls and paid the full probe on every call. Override with
// VELOX_READY_CACHE_TTL_SECONDS (5..300). ?fresh=true bypasses the cache for
// canaries and deploys.
const (
	readyCacheTTLDefaultSeconds = 60
	readyCacheTTLMinSeconds     = 5
	readyCacheTTLMaxSeconds     = 300
)

func readyCacheTTLFromEnv() time.Duration {
	raw := strings.TrimSpace(os.Getenv("VELOX_READY_CACHE_TTL_SECONDS"))
	if raw == "" {
		return time.Duration(readyCacheTTLDefaultSeconds) * time.Second
	}
	s, err := strconv.Atoi(raw)
	if err != nil || s < readyCacheTTLMinSeconds || s > readyCacheTTLMaxSeconds {
		return time.Duration(readyCacheTTLDefaultSeconds) * time.Second
	}
	return time.Duration(s) * time.Second
}

var readyCacheTTL = readyCacheTTLFromEnv()

// GPUAdmissionStatus is the admission/worker slot snapshot published on
// /ready. ParityOK is false when either side is invalid or the two disagree.
type GPUAdmissionStatus struct {
	Lanes    int  `json:"lanes"`
	Slots    int  `json:"slots"`
	ParityOK bool `json:"parity_ok"`
}

// HealthHandler exposes /health and /ready endpoints.
type HealthHandler struct {
	svc   *systemhealth.Service
	ready *systemhealth.ReadyChecker
	// wire is the optional WireRegistry. When set, the /ready
	// response includes a "wire" field listing which API capabilities
	// are mounted. nil → wire field is still emitted (with all values
	// NOT_MOUNTED per the All() nil-safe contract) so operators
	// can detect a 404'd capability without grepping server logs.
	// Set via SetWireRegistry at composition root after the gin
	// engine has all routes registered.
	wire *WireRegistry
	// finalJobHandoff reports whether the process actually wired the remote
	// final-job submitter. It is a process-local fact, not a config value: a
	// server that answers 200 while every final_job=true request is doomed is
	// exactly the false green the 2026-12-09 incident hit.
	finalJobHandoff func() bool
	// build, when set, supplies the runtime build identity published as the
	// "build" object on BOTH /health and /ready. It exists so the question
	// "is this process running the binary and config I just built?" is one
	// curl away instead of a manual comparison of systemd units, `ps`
	// output, binary mtimes and port owners (see platform/buildinfo).
	//
	// A function rather than a value: the executable digest is computed
	// once and memoized, and a live accessor keeps the handler free of
	// construction-order coupling.
	build func() buildinfo.Identity
	// toolchainInfo publishes the verified ffmpeg/ffprobe pair (path, version,
	// field-order check). A stale probe is a process-contract violation, not an
	// inference: the startup check records the verdict here.
	toolchainInfo func() toolchain.Info
	// renderCache, when set, publishes the overlay render cache's runtime
	// status (enabled/wired/epoch/reason) on /health and /ready. A cache that
	// silently failed to wire was previously only visible by grepping the
	// startup log; one health poll now answers "is this process reusing
	// certified overlay renders, under which epoch, and if not why?".
	renderCache func() rendercacheinfo.Status
	// gpuAdmission publishes the admission/worker slot contract on /ready so
	// the 2026-11-22 drift (3 admitted vs 2 executed) is visible without
	// reading systemd units or the worker config.
	gpuAdmission func() GPUAdmissionStatus
	// rendererEpoch publishes the renderer identity that participates in the
	// clip.render fingerprint (kernel/renderinfo). A renderer upgrade changes
	// it, which is exactly what invalidates cached artifacts; exposing it on
	// /health makes that epoch visible without grepping the startup log.
	rendererEpoch func() string
	tempRoot      string

	readyCacheMu       sync.Mutex
	readyCacheAt       time.Time
	readyCacheResp     systemhealth.HealthResponse
	readyCacheInflight chan struct{}
}

// NewHealthHandler constructs the handler. Both deps are required;
// the previous version accepted just *Service, which allowed a nil
// ready to slip through silently when the policy was inline.
func NewHealthHandler(svc *systemhealth.Service, ready *systemhealth.ReadyChecker) *HealthHandler {
	return &HealthHandler{svc: svc, ready: ready}
}

// SetWireRegistry wires the WireRegistry into the handler. nil-safe
// (passing nil resets the registry to the all-NOT_MOUNTED default).
// The composition root calls this after the gin engine has all
// routes registered (i.e. after Setup() has built the engine).
func (h *HealthHandler) SetWireRegistry(r *WireRegistry) {
	h.wire = r
}

// SetBuildInfo installs the runtime build-identity accessor. The composition
// root wires buildinfo.Current; tests may pass a fixed tuple.
func (h *HealthHandler) SetBuildInfo(fn func() buildinfo.Identity) {
	h.build = fn
}

// SetToolchainInfo installs the verified media-toolchain accessor. nil keeps
// the historical payload shape for fixtures that construct the handler
// directly.
func (h *HealthHandler) SetToolchainInfo(fn func() toolchain.Info) {
	h.toolchainInfo = fn
}

// SetTempRoot publishes the configured scratch location and filesystem free
// bytes on /health and /ready, so operators can verify the running storage
// contract before submitting long renders.
func (h *HealthHandler) SetTempRoot(root string) { h.tempRoot = root }

// SetRenderCacheStatus installs the overlay render cache status accessor. The
// composition root wires rendercacheinfo.Current; tests may pass a fixed
// snapshot. nil keeps the historical payload shape for direct fixtures.
func (h *HealthHandler) SetRenderCacheStatus(fn func() rendercacheinfo.Status) {
	h.renderCache = fn
}

// SetGPUAdmission installs the admission/worker slot accessor. nil keeps the
// ready payload unchanged for fixtures that construct the handler directly.
func (h *HealthHandler) SetGPUAdmission(fn func() GPUAdmissionStatus) {
	h.gpuAdmission = fn
}

// SetRendererEpoch installs the renderer epoch accessor (kernel/renderinfo).
// nil omits the field, keeping the payload shape stable for direct fixtures.
func (h *HealthHandler) SetRendererEpoch(fn func() string) {
	h.rendererEpoch = fn
}

// SetFinalJobHandoff installs the process-local final-job wiring accessor. nil
// omits the field, keeping the payload shape stable for direct fixtures.
func (h *HealthHandler) SetFinalJobHandoff(fn func() bool) {
	h.finalJobHandoff = fn
}

func (h *HealthHandler) gpuAdmissionStatus() *GPUAdmissionStatus {
	if h.gpuAdmission == nil {
		return nil
	}
	status := h.gpuAdmission()
	return &status
}

// renderCacheStatus returns a snapshot, or nil when unwired so the response
// omits the field instead of publishing an invented state.
func (h *HealthHandler) renderCacheStatus() *rendercacheinfo.Status {
	if h.renderCache == nil {
		return nil
	}
	status := h.renderCache()
	return &status
}

// buildInfo returns the current build identity, or nil when unwired so the
// response omits the field instead of publishing an all-empty document.
func (h *HealthHandler) buildInfo() *buildinfo.Identity {
	if h.build == nil {
		return nil
	}
	identity := h.build()
	return &identity
}

// fastHealthNames is the default deep-check set used when ?deep=true.
var fastHealthNames = []string{"db", "drive", "jobs"}

// Health serves /health with the canonical contract:
//   - No params → fast liveness (all names empty → Service returns
//     {ok: true, status: "healthy"} without touching any dependency).
//   - ?deep=true → full set (db, drive, jobs).
//   - ?check=X[&check=Y] → repeated query params.
//   - ?check=X,Y → comma-separated (compatibility).
//   - Unknown check name → HTTP 400 (typed ErrUnknownCheck).
func (h *HealthHandler) Health(c *gin.Context) {
	if h.svc == nil {
		unwired := gin.H{"ok": false, "status": "unhealthy", "error": "health service not initialized"}
		if identity := h.buildInfo(); identity != nil {
			h.attachBuildIdentity(unwired, identity)
		}
		if h.toolchainInfo != nil {
			unwired["toolchain"] = h.toolchainInfo()
		}
		if status := h.renderCacheStatus(); status != nil {
			unwired["render_cache"] = status
		}
		h.addRendererEpoch(unwired)
		c.JSON(http.StatusServiceUnavailable, unwired)
		return
	}

	var names []string

	deep := strings.ToLower(strings.TrimSpace(c.Query("deep")))
	if deep == "true" || deep == "1" {
		names = fastHealthNames
	} else if checkVals, ok := c.Request.URL.Query()["check"]; ok && len(checkVals) > 0 {
		names = systemhealth.NormalizeCheckNames(checkVals)
		if len(names) == 0 {
			// All check values were empty/whitespace after normalisation:
			// fall through to fast liveness.
			c.JSON(http.StatusOK, h.healthPayload(systemhealth.HealthResponse{OK: true, Status: "healthy"}))
			return
		}
		if err := systemhealth.ValidateCheckNames(names); err != nil {
			var unknownErr *systemhealth.ErrUnknownCheck
			if errors.As(err, &unknownErr) {
				c.JSON(http.StatusBadRequest, gin.H{
					"ok":     false,
					"status": "bad request",
					"error":  unknownErr.Error(),
				})
				return
			}
		}
	}
	// else: no params → fast liveness (names stays nil/empty)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	resp := h.svc.Check(ctx, names)
	status := http.StatusOK
	if !resp.OK {
		status = http.StatusServiceUnavailable
	}
	c.JSON(status, h.healthPayload(resp))
}

// healthPayload serialises a health response with the runtime build identity
// attached. The identity is emitted on every /health shape (fast, deep and
// granular) so a script never has to guess which probe carries it; when the
// accessor is unwired the document is returned unchanged, keeping the shape
// stable for the integration fixtures that construct the handler directly.
func (h *HealthHandler) healthPayload(resp systemhealth.HealthResponse) gin.H {
	payload := gin.H{"ok": resp.OK, "status": resp.Status}
	if resp.Checks != nil {
		payload["checks"] = resp.Checks
	}
	if identity := h.buildInfo(); identity != nil {
		h.attachBuildIdentity(payload, identity)
	}
	if h.toolchainInfo != nil {
		payload["toolchain"] = h.toolchainInfo()
	}
	h.addTempInfo(payload)
	if status := h.renderCacheStatus(); status != nil {
		payload["render_cache"] = status
	}
	h.addRendererEpoch(payload)
	return payload
}

// addRendererEpoch attaches the renderer identity on every /health shape. The
// field is omitted when the accessor is unwired, so direct handler fixtures
// keep their historical document.
func (h *HealthHandler) addRendererEpoch(payload gin.H) {
	if h.rendererEpoch == nil {
		return
	}
	if epoch := strings.TrimSpace(h.rendererEpoch()); epoch != "" {
		payload["renderer_epoch"] = epoch
	}
}

func (h *HealthHandler) addTempInfo(payload gin.H) {
	if h.tempRoot == "" {
		return
	}
	payload["temp_dir"] = h.tempRoot
	var stat syscall.Statfs_t
	if err := syscall.Statfs(h.tempRoot, &stat); err == nil {
		payload["temp_free_bytes"] = uint64(stat.Bavail) * uint64(stat.Bsize)
	}
}

// Ready is the readiness probe. Policy is owned by ReadyChecker;
// this handler only maps CheckReady.OK -> 200 vs 503.
//
// The response always includes a "wire" field (capability → MOUNTED /
// NOT_MOUNTED) so operators can detect a 404'd capability without
// grepping server logs — the canonical use case surfaced by the
// stale-binary incident on 2026-07-07 where /api/stock-pipeline/run
// returned 400 (validation) but the new binary didn't have stock
// wired; a /ready "wire: { stock: NOT_MOUNTED }" would have caught
// it in 5 seconds.
func (h *HealthHandler) Ready(c *gin.Context) {
	if h.ready == nil {
		unwired := gin.H{
			"status": "not ready",
			"ok":     false,
			"error":  "ready checker not initialized",
			"wire":   h.wireMap(),
		}
		if identity := h.buildInfo(); identity != nil {
			h.attachBuildIdentity(unwired, identity)
		}
		if status := h.renderCacheStatus(); status != nil {
			unwired["render_cache"] = status
		}
		if gpu := h.gpuAdmissionStatus(); gpu != nil {
			unwired["gpu_admission"] = gpu
		}
		c.JSON(http.StatusServiceUnavailable, unwired)
		return
	}
	fresh := c.Query("fresh") == "1" || strings.EqualFold(c.Query("fresh"), "true")
	resp := h.readyResponse(c.Request.Context(), fresh)
	status := http.StatusOK
	if !resp.OK {
		status = http.StatusServiceUnavailable
	}
	payload := gin.H{
		"status": statusString(resp.OK),
		"ok":     resp.OK,
		"checks": resp.Checks,
		"wire":   h.wireMap(),
	}
	if identity := h.buildInfo(); identity != nil {
		// /ready is the endpoint a canary waits on, so the build identity
		// must travel with the readiness verdict: one poll answers both
		// "is it up?" and "is it the code I deployed?".
		h.attachBuildIdentity(payload, identity)
		// A binary built from a modified tree cannot be attributed to a
		// revision. Liveness (/health) stays 200 so the process is still
		// diagnosable, but readiness fails closed: this is the runtime half
		// of the clean-tree deploy gate.
		if identity.GitDirty {
			status = http.StatusServiceUnavailable
			payload["ok"] = false
			payload["status"] = "not ready"
			payload["ready_blocked_by"] = "dirty_build"
		}
	}
	if h.finalJobHandoff != nil {
		// Published even while the process is otherwise ready: an operator can
		// tell "final job can be dispatched" from "server is up" without
		// submitting a job to find out the hard way.
		payload["final_job_handoff_wired"] = h.finalJobHandoff()
	}
	if cache := h.renderCacheStatus(); cache != nil {
		// A canary that waits on /ready also observes whether the render
		// reuse plane is active in the process it just certified.
		payload["render_cache"] = cache
	}
	if gpu := h.gpuAdmissionStatus(); gpu != nil {
		// Admission and worker lanes are two sides of one GPU contract; a
		// canary must see a disagreement before it admits more work.
		payload["gpu_admission"] = gpu
	}
	h.addTempInfo(payload)
	c.JSON(status, payload)
}

// wireMap returns the wire surface, nil-safe. Always returns a
// non-nil map (all NOT_MOUNTED when the registry is unset) so the
// readyResponse returns one readiness probe result, reusing the cached
// verdict for readyCacheTTL unless fresh is requested. Concurrent callers
// share the single in-flight probe (singleflight) instead of each launching
// the full probe set.
//
// Stale-while-revalidate: once a good verdict exists and its TTL expires, the
// request returns the stale verdict immediately and one background goroutine
// refreshes it. The ~17 live probes cost 3-4 s; before this change every poll
// after TTL expiry paid that cost synchronously. A cold cache and ?fresh=true
// still probe synchronously.
func (h *HealthHandler) readyResponse(ctx context.Context, fresh bool) systemhealth.HealthResponse {
	h.readyCacheMu.Lock()
	hasCache := !h.readyCacheAt.IsZero()
	if !fresh && hasCache && time.Since(h.readyCacheAt) < readyCacheTTL {
		resp := h.readyCacheResp
		h.readyCacheMu.Unlock()
		return resp
	}
	if !fresh && hasCache {
		if h.readyCacheInflight == nil {
			wait := make(chan struct{})
			h.readyCacheInflight = wait
			go h.refreshReadyCache(wait)
		}
		resp := h.readyCacheResp
		h.readyCacheMu.Unlock()
		return resp
	}
	if h.readyCacheInflight != nil {
		wait := h.readyCacheInflight
		h.readyCacheMu.Unlock()
		select {
		case <-wait:
			h.readyCacheMu.Lock()
			resp := h.readyCacheResp
			h.readyCacheMu.Unlock()
			return resp
		case <-ctx.Done():
			return systemhealth.HealthResponse{OK: false, Status: "not ready", Checks: map[string]systemhealth.CheckResult{}}
		}
	}
	wait := make(chan struct{})
	h.readyCacheInflight = wait
	h.readyCacheMu.Unlock()

	probeCtx, cancel := context.WithTimeout(ctx, readyProbeTimeout)
	resp := h.ready.CheckReady(probeCtx)
	cancel()

	h.storeReadyResult(resp, wait)
	return resp
}

// refreshReadyCache runs one background probe (not tied to the HTTP request
// context) and publishes its result.
func (h *HealthHandler) refreshReadyCache(wait chan struct{}) {
	probeCtx, cancel := context.WithTimeout(context.Background(), readyProbeTimeout)
	defer cancel()
	resp := h.ready.CheckReady(probeCtx)
	h.storeReadyResult(resp, wait)
}

func (h *HealthHandler) storeReadyResult(resp systemhealth.HealthResponse, wait chan struct{}) {
	h.readyCacheMu.Lock()
	h.readyCacheResp = resp
	// Never cache a failed probe: during a maintenance VACUUM /ready can
	// return 503 for a few seconds, and caching that verdict for 60 s would
	// keep the service red long after the lock is released.
	if resp.OK {
		h.readyCacheAt = time.Now()
	} else {
		h.readyCacheAt = time.Time{}
	}
	h.readyCacheInflight = nil
	close(wait)
	h.readyCacheMu.Unlock()
}

// /ready JSON shape is stable for operator tooling.
func (h *HealthHandler) wireMap() map[string]string {
	return h.wire.All()
}

// attachBuildIdentity publishes the canonical build object plus the flat
// aliases deploy scripts read (release_sha, git_dirty). The nested object is
// the typed contract; the aliases exist so an operator does not have to parse
// a nested document to answer "which release is running?".
func (h *HealthHandler) attachBuildIdentity(payload gin.H, identity *buildinfo.Identity) {
	if payload == nil || identity == nil {
		return
	}
	payload["build"] = identity
	releaseSHA := identity.GitCommitFull
	if releaseSHA == "" {
		releaseSHA = identity.GitCommit
	}
	payload["release_sha"] = releaseSHA
	payload["git_dirty"] = identity.GitDirty
}

func statusString(ok bool) string {
	if ok {
		return "ready"
	}
	return "not ready"
}
