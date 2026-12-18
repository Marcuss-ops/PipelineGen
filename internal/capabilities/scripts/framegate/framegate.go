// Package framegate is the pure, shared frame-window preflight compiler for
// PipelineGen (ticket #121).
//
// The compiler answers ONE question with rational arithmetic and frame indices
// (never independent millisecond guesses): can every placement in a script plan
// be rendered from its certified source window?
//
//   - Gate 1 runs before TTS: it validates declared/known windows, missing
//     assets and policy/budget, and explicitly defers duration-dependent
//     placements (it never invents a TTS duration).
//   - Gate 2 runs after the effective TTS duration is known and the timeline is
//     frozen: it resolves every placement, rejects any frame overflow, and
//     emits a deterministic receipt bound to the plan/source digests.
//
// All violations are collected (never fail-fast), carry scene/clip/expected/
// actual/delta and are deterministic 422 errors, not retryable transient work.
package framegate

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	kgdigest "github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"sort"
	"strings"
)

// ReceiptVersion identifies the receipt contract; bump on incompatible shape
// changes so a cached/stale receipt can never validate a newer plan.
const ReceiptVersion = "framegate.receipt.v1"

// FPS is an exact rational frame rate (e.g. 24/1, 30000/1001).
type FPS struct {
	Num int64 `json:"num"`
	Den int64 `json:"den"`
}

// Validate checks a positive rational rate.
func (f FPS) Validate() error {
	if f.Num <= 0 || f.Den <= 0 {
		return fmt.Errorf("invalid fps %d/%d: numerator and denominator must be positive", f.Num, f.Den)
	}
	return nil
}

// FrameAtMS converts a millisecond offset to the canonical frame index using
// the same round-half-up rational rule as the audio FrameResolver and finaljob
// FinalJobFrameAtUS. The interval is half-open [start, end). Negative offsets
// clamp to frame zero.
func (f FPS) FrameAtMS(ms int64) int64 {
	if ms <= 0 || f.Num <= 0 || f.Den <= 0 {
		return 0
	}
	// ms * Num / 1000 / Den with explicit round-half-up:
	// (ms*Num + (1000*Den)/2) / (1000*Den)
	den := int64(1000) * f.Den
	return (ms*f.Num + den/2) / den
}

// DurationMS returns the exact duration of n frames rounded to whole ms.
func (f FPS) DurationMS(frames int64) int64 {
	if frames <= 0 || f.Num <= 0 || f.Den <= 0 {
		return 0
	}
	den := f.Num
	return (frames*int64(1000)*f.Den + den/2) / den
}

// MediaCertificate is the immutable source identity a placement is validated
// against: source SHA, exact rational fps, certified frame count, duration and
// (for copy-lane) keyframe/GOP facts.
type MediaCertificate struct {
	AssetID    string  `json:"asset_id"`
	SHA256     string  `json:"sha256"`
	FPS        FPS     `json:"fps"`
	FrameCount int64   `json:"frame_count"`
	DurationMS int64   `json:"duration_ms"`
	Keyframes  []int64 `json:"keyframes,omitempty"`
	ClosedGOP  bool    `json:"closed_gop,omitempty"`
}

// Validate rejects a certificate that cannot certify any window.
func (c MediaCertificate) Validate() error {
	if strings.TrimSpace(c.AssetID) == "" {
		return errors.New("media certificate asset_id is required")
	}
	sha := strings.TrimSpace(c.SHA256)
	decodedSHA, shaErr := hex.DecodeString(sha)
	if shaErr != nil || len(decodedSHA) != kgdigest.SHA256Size {
		return fmt.Errorf("media certificate %q sha256 must be 64 hexadecimal characters", c.AssetID)
	}
	if err := c.FPS.Validate(); err != nil {
		return fmt.Errorf("media certificate %q: %w", c.AssetID, err)
	}
	if c.FrameCount <= 0 {
		return fmt.Errorf("media certificate %q frame_count must be positive (got %d)", c.AssetID, c.FrameCount)
	}
	return nil
}

// Placement is one source window bound to a scene. Gate 2 requires Resolved &&
// DurationMS > 0 for every TTS-dependent placement.
type Placement struct {
	SceneID      string `json:"scene_id"`
	ClipID       string `json:"clip_id"`
	SourceInMS   int64  `json:"source_in_ms"`
	SourceOutMS  int64  `json:"source_out_ms"`
	DurationMS   int64  `json:"duration_ms,omitempty"`
	CopyLane     bool   `json:"copy_lane,omitempty"`
	TTSDependent bool   `json:"tts_dependent,omitempty"`
	Resolved     bool   `json:"resolved,omitempty"`
	KeepAudio    bool   `json:"keep_audio,omitempty"`
}

// Plan is the immutable preflight input. BudgetMS=0 means no budget ceiling.
type Plan struct {
	Revision     string      `json:"revision"`
	ProjectScope string      `json:"project_scope,omitempty"`
	Policy       string      `json:"policy,omitempty"`
	BudgetMS     int64       `json:"budget_ms,omitempty"`
	Placements   []Placement `json:"placements"`
}

// Violation is a single deterministic refusal with structured remediation.
type Violation struct {
	Code            string `json:"code"`
	SceneID         string `json:"scene_id,omitempty"`
	ClipID          string `json:"clip_id,omitempty"`
	SourceInMS      int64  `json:"source_in_ms,omitempty"`
	SourceOutMS     int64  `json:"source_out_ms,omitempty"`
	RequestedFrames int64  `json:"requested_frames,omitempty"`
	CertifiedFrames int64  `json:"certified_frames,omitempty"`
	DeltaFrames     int64  `json:"delta_frames,omitempty"`
	// SourceSHA256 is the certified artifact identity the mismatch was measured
	// against, and FPSNum/FPSDen the certified rational timebase. They complete
	// the mismatch tuple VeloxEditiingg #47 asks the preflight to report:
	// artifact identity, frame_count, source_in/out, timebase and the requested
	// frame range, so the Master's refusal is reproducible without re-probing.
	SourceSHA256 string `json:"source_sha256,omitempty"`
	FPSNum       int64  `json:"fps_num,omitempty"`
	FPSDen       int64  `json:"fps_den,omitempty"`
	Message      string `json:"message"`
	Remediation  string `json:"remediation"`
	Retryable    bool   `json:"retryable"`
	HTTPStatus   int    `json:"http_status"`
}

func (v Violation) Error() string {
	where := v.SceneID
	if where == "" {
		where = v.ClipID
	}
	return fmt.Sprintf("%s: %s [%s]", where, v.Code, v.Message)
}

// SceneReceipt is the frozen per-scene frame table entry.
type SceneReceipt struct {
	SceneID         string `json:"scene_id"`
	ClipID          string `json:"clip_id"`
	SourceInMS      int64  `json:"source_in_ms"`
	SourceOutMS     int64  `json:"source_out_ms"`
	StartFrame      int64  `json:"start_frame"`
	EndFrame        int64  `json:"end_frame"`
	RequestedFrames int64  `json:"requested_frames"`
	SourceSHA256    string `json:"source_sha256"`
	FPSNum          int64  `json:"fps_num"`
	FPSDen          int64  `json:"fps_den"`
	CertificateMS   int64  `json:"certificate_duration_ms"`
}

// Receipt is the frozen preflight proof: same plan + same certificates always
// produce the same PlanSHA256 and receipt bytes.
type Receipt struct {
	Version      string         `json:"version"`
	Gate         string         `json:"gate"`
	PlanRevision string         `json:"plan_revision"`
	PlanSHA256   string         `json:"plan_sha256"`
	ProjectScope string         `json:"project_scope,omitempty"`
	Policy       string         `json:"policy,omitempty"`
	Scenes       []SceneReceipt `json:"scenes"`
}

// Report is the complete compiler verdict for one gate.
type Report struct {
	Gate       string      `json:"gate"`
	Valid      bool        `json:"valid"`
	Deferred   bool        `json:"deferred"`
	NeedGate2  bool        `json:"need_gate2"`
	Violations []Violation `json:"violations,omitempty"`
	Receipt    *Receipt    `json:"receipt,omitempty"`

	scenes []SceneReceipt
}

// Gate1 validates everything knowable before TTS. Placements marked
// TTSDependent and not yet resolved are reported as Deferred/NeedGate2 rather
// than refused for an invented duration.
func Gate1(plan Plan, certs map[string]MediaCertificate) Report {
	return compile("gate1", plan, certs, false)
}

// Gate2 validates the frozen plan after the effective TTS duration is known.
// Every placement must be resolved and fit its certified frame grid.
func Gate2(plan Plan, certs map[string]MediaCertificate) Report {
	return compile("gate2", plan, certs, true)
}

func compile(gate string, plan Plan, certs map[string]MediaCertificate, requireResolved bool) Report {
	r := Report{Gate: gate}
	if strings.TrimSpace(plan.Revision) == "" {
		r.Violations = append(r.Violations, deterministicViolation(
			"plan_revision_missing", "", "", 0, 0, 0, 0, 0,
			"plan revision is empty: a receipt cannot bind an unversioned plan",
			"freeze and submit a plan revision before preflight"))
	}
	if len(plan.Placements) == 0 {
		r.Violations = append(r.Violations, deterministicViolation(
			"placements_missing", "", "", 0, 0, 0, 0, 0,
			"plan has no placements to validate",
			"submit at least one scene placement"))
	}
	var totalDurationMS int64
	for _, p := range plan.Placements {
		if p.SourceInMS < 0 {
			r.Violations = append(r.Violations, deterministicViolation(
				"invalid_interval", p.SceneID, p.ClipID, p.SourceInMS, p.SourceOutMS, 0, 0, 0,
				fmt.Sprintf("source_in_ms=%d is negative", p.SourceInMS),
				"start the source window at >=0"))
			continue
		}
		cert, ok := certs[p.ClipID]
		if !ok {
			r.Violations = append(r.Violations, deterministicViolation(
				"missing_asset", p.SceneID, p.ClipID, p.SourceInMS, p.SourceOutMS, 0, 0, 0,
				fmt.Sprintf("no media certificate for clip %q", p.ClipID),
				"certify the asset (frame_count/fps/sha256) before preflight"))
			continue
		}
		if err := cert.Validate(); err != nil {
			r.Violations = append(r.Violations, deterministicViolation(
				"certificate_invalid", p.SceneID, p.ClipID, p.SourceInMS, p.SourceOutMS, 0, cert.FrameCount, 0,
				err.Error(), "re-measure and store a valid media certificate"))
			continue
		}
		// TTS-dependent and unresolved: gate 1 declares the dependency and
		// defers the window verdict to gate 2. Gate 2 must not accept it.
		if p.TTSDependent && !p.Resolved {
			if requireResolved {
				r.Violations = append(r.Violations, deterministicViolation(
					"unresolved_tts_window", p.SceneID, p.ClipID, p.SourceInMS, p.SourceOutMS, 0, cert.FrameCount, 0,
					"TTS-dependent placement is not resolved at gate 2",
					"resolve the effective TTS duration and rewrite the frozen plan before gate 2"))
			} else {
				r.Deferred = true
				r.NeedGate2 = true
				continue
			}
			continue
		}
		durationMS := p.SourceOutMS - p.SourceInMS
		if p.DurationMS > 0 {
			durationMS = p.DurationMS
		}
		if durationMS <= 0 {
			r.Violations = append(r.Violations, deterministicViolation(
				"invalid_interval", p.SceneID, p.ClipID, p.SourceInMS, p.SourceOutMS, 0, cert.FrameCount, 0,
				fmt.Sprintf("window [%d,%d] has non-positive duration", p.SourceInMS, p.SourceOutMS),
				"declare a positive duration_ms or source_out_ms > source_in_ms"))
			continue
		}
		totalDurationMS += durationMS
		sourceOutMS := p.SourceOutMS
		if sourceOutMS <= p.SourceInMS {
			sourceOutMS = p.SourceInMS + durationMS
		}
		startFrame := cert.FPS.FrameAtMS(p.SourceInMS)
		endFrame := cert.FPS.FrameAtMS(sourceOutMS)
		requestedFrames := endFrame - startFrame
		if requestedFrames <= 0 {
			r.Violations = append(r.Violations, deterministicViolationCert(
				cert, "invalid_interval", p.SceneID, p.ClipID, p.SourceInMS, sourceOutMS, requestedFrames, cert.FrameCount, 0,
				fmt.Sprintf("window [%d,%d] ms maps to zero frames at %d/%d fps", p.SourceInMS, sourceOutMS, cert.FPS.Num, cert.FPS.Den),
				"widen the window or fix the certified fps"))
			continue
		}
		if endFrame > cert.FrameCount {
			delta := endFrame - cert.FrameCount
			r.Violations = append(r.Violations, deterministicViolationCert(
				cert, "window_past_source", p.SceneID, p.ClipID, p.SourceInMS, sourceOutMS, requestedFrames, cert.FrameCount, delta,
				fmt.Sprintf("window [%d,%d] ms needs frames [%d,%d) = %d frames but certified source has %d frames (%d missing)",
					p.SourceInMS, sourceOutMS, startFrame, endFrame, requestedFrames, cert.FrameCount, delta),
				"choose an authorized editorial action: split the scene, replace the clip, or move the window inside the certified frames"))
			continue
		}
		if p.CopyLane {
			if !cert.ClosedGOP {
				r.Violations = append(r.Violations, deterministicViolationCert(
					cert, "copy_lane_open_gop", p.SceneID, p.ClipID, p.SourceInMS, sourceOutMS, requestedFrames, cert.FrameCount, 0,
					"copy-lane placement requires a certified closed-GOP source",
					"render this placement through the canonical encode lane or choose a certified copy-compatible source"))
			}
			if !containsFrame(cert.Keyframes, startFrame) {
				r.Violations = append(r.Violations, deterministicViolationCert(
					cert, "copy_lane_start_not_keyframe", p.SceneID, p.ClipID, p.SourceInMS, sourceOutMS, requestedFrames, cert.FrameCount, 0,
					fmt.Sprintf("copy-lane start frame %d is not a certified keyframe", startFrame),
					"align the window start to a certified keyframe or use the encode lane"))
			}
		}
		if !requireResolved {
			// Gate 1 still needs to validate known windows, but a receipt is
			// only frozen by gate 2 once TTS is final.
			continue
		}
		r.ReceiptScenesAdd(SceneReceipt{
			SceneID: p.SceneID, ClipID: p.ClipID,
			SourceInMS: p.SourceInMS, SourceOutMS: sourceOutMS,
			StartFrame: startFrame, EndFrame: endFrame,
			RequestedFrames: requestedFrames, SourceSHA256: cert.SHA256,
			FPSNum: cert.FPS.Num, FPSDen: cert.FPS.Den,
			CertificateMS: cert.DurationMS,
		})
	}
	if plan.BudgetMS > 0 && totalDurationMS > plan.BudgetMS {
		r.Violations = append(r.Violations, deterministicViolation(
			"budget_exceeded", "", "", 0, 0, 0, 0, 0,
			fmt.Sprintf("resolved timeline %d ms exceeds declared budget %d ms", totalDurationMS, plan.BudgetMS),
			"shorten scenes or raise the explicitly authorized budget"))
	}
	if len(r.Violations) > 0 {
		r.Valid = false
		if gate == "gate2" {
			r.Receipt = nil
		}
		return r
	}
	r.Valid = true
	if gate == "gate2" {
		receipt := &Receipt{
			Version: ReceiptVersion, Gate: gate,
			PlanRevision: plan.Revision,
			PlanSHA256:   planDigest(plan, certs),
			ProjectScope: plan.ProjectScope, Policy: plan.Policy,
			Scenes: r.scenes,
		}
		r.Receipt = receipt
		r.ReceiptScenesClear()
	}
	return r
}

// Helpers on Report keep the scene accumulation out of callers. scenes is an
// unexported field on Report so the JSON contract stays clean.
func (r *Report) ReceiptScenesAdd(s SceneReceipt) { r.scenes = append(r.scenes, s) }
func (r *Report) ReceiptScenesClear()             { r.scenes = nil }

func deterministicViolation(code, scene, clip string, inMS, outMS, reqFrames, certFrames, delta int64, message, remediation string) Violation {
	return Violation{
		Code: code, SceneID: scene, ClipID: clip,
		SourceInMS: inMS, SourceOutMS: outMS,
		RequestedFrames: reqFrames, CertifiedFrames: certFrames, DeltaFrames: delta,
		Message: message, Remediation: remediation,
		Retryable: false, HTTPStatus: 422,
	}
}

// deterministicViolationCert reports a refusal measured against a specific
// certified source: it fills the artifact identity and rational timebase next
// to the frame tuple, so the violation alone proves which artifact, which
// frames and which timebase disagreed (VeloxEditiingg #47, step 3).
func deterministicViolationCert(cert MediaCertificate, code, scene, clip string, inMS, outMS, reqFrames, certFrames, delta int64, message, remediation string) Violation {
	v := deterministicViolation(code, scene, clip, inMS, outMS, reqFrames, certFrames, delta, message, remediation)
	v.SourceSHA256 = cert.SHA256
	v.FPSNum = cert.FPS.Num
	v.FPSDen = cert.FPS.Den
	return v
}

func containsFrame(frames []int64, target int64) bool {
	for _, f := range frames {
		if f == target {
			return true
		}
	}
	return false
}

type canonicalPlan struct {
	Revision     string               `json:"revision"`
	ProjectScope string               `json:"project_scope,omitempty"`
	Policy       string               `json:"policy,omitempty"`
	BudgetMS     int64                `json:"budget_ms,omitempty"`
	Placements   []canonicalPlacement `json:"placements"`
	Certificates []MediaCertificate   `json:"certificates"`
}

type canonicalPlacement struct {
	SceneID      string `json:"scene_id"`
	ClipID       string `json:"clip_id"`
	SourceInMS   int64  `json:"source_in_ms"`
	SourceOutMS  int64  `json:"source_out_ms"`
	DurationMS   int64  `json:"duration_ms,omitempty"`
	CopyLane     bool   `json:"copy_lane,omitempty"`
	TTSDependent bool   `json:"tts_dependent,omitempty"`
	Resolved     bool   `json:"resolved,omitempty"`
	KeepAudio    bool   `json:"keep_audio,omitempty"`
}

// planDigest hashes the canonical plan + every certificate used by the plan.
// Keyframes are ordered to keep the digest stable across producers.
func planDigest(plan Plan, certs map[string]MediaCertificate) string {
	cp := canonicalPlan{
		Revision: plan.Revision, ProjectScope: plan.ProjectScope,
		Policy: plan.Policy, BudgetMS: plan.BudgetMS,
	}
	for _, p := range plan.Placements {
		cp.Placements = append(cp.Placements, canonicalPlacement{
			SceneID: p.SceneID, ClipID: p.ClipID,
			SourceInMS: p.SourceInMS, SourceOutMS: p.SourceOutMS,
			DurationMS: p.DurationMS, CopyLane: p.CopyLane,
			TTSDependent: p.TTSDependent, Resolved: p.Resolved, KeepAudio: p.KeepAudio,
		})
	}
	ids := make([]string, 0, len(certs))
	for id := range certs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := certs[id]
		c.Keyframes = append([]int64(nil), c.Keyframes...)
		sort.Slice(c.Keyframes, func(i, j int) bool { return c.Keyframes[i] < c.Keyframes[j] })
		cp.Certificates = append(cp.Certificates, c)
	}
	raw, _ := json.Marshal(cp)
	return kgdigest.SHA256Bytes(raw)
}

// VerifyReceipt fails closed when the plan, a certificate or a source SHA
// changed after the receipt was frozen (stale cached target).
func VerifyReceipt(receipt *Receipt, plan Plan, certs map[string]MediaCertificate) error {
	if receipt == nil {
		return errors.New("framegate: receipt is nil")
	}
	if receipt.Version != ReceiptVersion {
		return fmt.Errorf("framegate: receipt version %q is not %q", receipt.Version, ReceiptVersion)
	}
	if receipt.Gate != "gate2" {
		return fmt.Errorf("framegate: receipt gate %q cannot certify a render plan (gate2 required)", receipt.Gate)
	}
	if receipt.PlanRevision != plan.Revision {
		return fmt.Errorf("framegate: receipt plan revision %q does not match plan %q", receipt.PlanRevision, plan.Revision)
	}
	expected := planDigest(plan, certs)
	if receipt.PlanSHA256 != expected {
		return fmt.Errorf("framegate: receipt digest %s does not match current plan/certificates %s (stale preflight)", receipt.PlanSHA256, expected)
	}
	recomputed := Gate2(plan, certs)
	if !recomputed.Valid || recomputed.Receipt == nil {
		return fmt.Errorf("framegate: plan/certificates no longer pass gate2 (%d violations)", len(recomputed.Violations))
	}
	if !sameScenes(receipt.Scenes, recomputed.Receipt.Scenes) {
		return errors.New("framegate: receipt scene table does not match the current plan/certificates (stale or tampered receipt)")
	}
	return nil
}

func sameScenes(a, b []SceneReceipt) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
