// runner_localized_render_coalesce.go — cross-scene coalescing for narrated
// clip renders.
//
// A longform script renders the same source clip once per narration beat: the
// visual bed of `contesto-N` (6–8 s of narration) and any other narrated scene
// that reuses the same clip and language produce IDENTICAL bytes except for the
// window length. The render window is part of the plan fingerprint, so those
// scenes could never share a render and Chronon was asked to render the same
// clip once per scene.
//
// The coalescer below merges requests that are already in flight for the same
// (run, clip, language, no-burn-subtitle render spec) into ONE render executed
// at the LARGEST requested window. Every requesting scene still gets the
// certified artifact: OnRenderReady and OnRendered are fanned out per member
// with that member's SceneID/SceneIndex, so the run record, checkpoint and
// document projection keep one entry per scene.
//
// SAFETY DIRECTION:
//   - Only strictly-render-content fields take part in the key (clip identity,
//     language, render spec, final-job/video-only, object-store publication,
//     overlay lineage). Editorial input (scene text, voiceover) never splits a
//     group because it cannot change the composite of a no-subtitle clip.
//   - Only narrated bounded renders (MaxDurationMS > 0) are coalesced. Burn-in
//     renders are admitted only when the caption text is non-empty and the
//     exact caption, source window and max duration join the key, so two
//     placements share bytes only when every rendered pixel is identical.
//     An unbounded/fixed-media render needs the whole clip and has nothing to
//     merge.
//   - A resumed unit (ResumeFrom != nil) never joins a group: it may only
//     upload the artifact it already produced.
//   - A member needing a LONGER window than the in-flight render cannot reuse
//     its bytes, so it executes on its own instead of being mis-served.
//   - Completed groups make their artifact reusable for later, SHORTER requests
//     of the same key (the same source clip reached by another scene).
package scriptgeneration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// defaultLocalizedRenderCoalesceWindow is how long the first request of a key
// waits for same-key siblings before the merged render starts. It bounds the
// added latency of a coalescable render: without it the first scene would start
// rendering before the sibling's narration duration was even sealed.
const defaultLocalizedRenderCoalesceWindow = 250 * time.Millisecond

// localizedRenderCoalescer merges localized render requests per key.
type localizedRenderCoalescer struct {
	window time.Duration
	exec   func(context.Context, LocalizedRenderInput) error

	mu     sync.Mutex
	groups map[string]*localizedRenderCoalesceGroup
}

type localizedRenderCoalesceGroup struct {
	key           string
	ctx           context.Context
	leader        LocalizedRenderInput
	maxDurationMS int64
	started       bool
	finished      bool
	members       []*localizedRenderCoalesceMember
	timer         *time.Timer
	// ready / rendered are the certified sinks observed for the group's ONE
	// render, kept after completion so a later shorter request can reuse them.
	ready    *contract.LocalizedRenderResult
	rendered *contract.LocalizedRenderResult
}

type localizedRenderCoalesceMember struct {
	in   LocalizedRenderInput
	done chan struct{}
	err  error

	readyDelivered  bool
	renderDelivered bool
	failedDelivered bool
}

// localizedRenderCoalescer returns the run's coalescer, creating it on first
// use. Tests may set localizedRenderCoalesceWindow before the first enqueue.
func (r *Runner) localizedRenderCoalescer() *localizedRenderCoalescer {
	if r == nil {
		return nil
	}
	r.localizedRenderCoalesceMu.Lock()
	defer r.localizedRenderCoalesceMu.Unlock()
	if r.localizedRenderCoalesce == nil {
		window := r.localizedRenderCoalesceWindow
		if window <= 0 {
			window = defaultLocalizedRenderCoalesceWindow
		}
		r.localizedRenderCoalesce = newLocalizedRenderCoalescer(window, r.enqueueLocalizedRenderDirect)
	}
	return r.localizedRenderCoalesce
}

func newLocalizedRenderCoalescer(window time.Duration, exec func(context.Context, LocalizedRenderInput) error) *localizedRenderCoalescer {
	if window <= 0 {
		window = defaultLocalizedRenderCoalesceWindow
	}
	return &localizedRenderCoalescer{
		window: window,
		exec:   exec,
		groups: make(map[string]*localizedRenderCoalesceGroup),
	}
}

// enqueue registers the request in its group and blocks until the group's ONE
// render has delivered this member's callbacks. The synchronous return keeps
// the runner's render WaitGroup semantics: a phase that joins it cannot finish
// before every coalesced scene has received its certified artifact.
func (c *localizedRenderCoalescer) enqueue(ctx context.Context, in LocalizedRenderInput) error {
	if c == nil {
		return fmt.Errorf("localized render coalescer is nil")
	}
	key, ok := localizedRenderCoalesceKey(in)
	if !ok {
		return c.exec(ctx, in)
	}

	member := &localizedRenderCoalesceMember{in: in, done: make(chan struct{})}

	c.mu.Lock()
	group := c.groups[key]
	if group == nil {
		group = c.openLocalizedRenderCoalesceGroup(key, ctx, in, member)
		c.groups[key] = group
		c.mu.Unlock()
		return waitForLocalizedRender(ctx, member)
	}
	if group.finished {
		// A completed group is reusable only when its artifact covers this
		// member's needed window; otherwise this member starts a fresh group.
		if group.rendered != nil && localizedRenderCovers(*group.rendered, in) {
			ready, rendered := group.ready, group.rendered
			c.mu.Unlock()
			return reuseCoalescedLocalizedRender(in, ready, rendered)
		}
		group = c.openLocalizedRenderCoalesceGroup(key, ctx, in, member)
		c.groups[key] = group
		c.mu.Unlock()
		return waitForLocalizedRender(ctx, member)
	}
	if group.started {
		// Never mis-serve a member whose window is longer than the in-flight
		// render: its frames would be missing from the artifact.
		if in.MaxDurationMS > group.maxDurationMS {
			c.mu.Unlock()
			return c.exec(ctx, in)
		}
		group.members = append(group.members, member)
		c.mu.Unlock()
		return waitForLocalizedRender(ctx, member)
	}
	// Open group: the largest requested window wins before the render starts.
	group.members = append(group.members, member)
	if in.MaxDurationMS > group.maxDurationMS {
		group.maxDurationMS = in.MaxDurationMS
	}
	c.mu.Unlock()
	return waitForLocalizedRender(ctx, member)
}

func (c *localizedRenderCoalescer) openLocalizedRenderCoalesceGroup(key string, ctx context.Context, in LocalizedRenderInput, member *localizedRenderCoalesceMember) *localizedRenderCoalesceGroup {
	group := &localizedRenderCoalesceGroup{
		key:           key,
		ctx:           ctx,
		leader:        in,
		maxDurationMS: in.MaxDurationMS,
		members:       []*localizedRenderCoalesceMember{member},
	}
	group.timer = time.AfterFunc(c.window, func() { c.flush(key, group) })
	return group
}

// flushNow starts a pending group immediately. It is the deterministic hook for
// tests and for callers that already know every same-clip scene has registered.
func (c *localizedRenderCoalescer) flushNow(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	group := c.groups[key]
	c.mu.Unlock()
	if group != nil {
		c.flush(key, group)
	}
}

// flush executes the group's ONE render at the largest requested window and
// fans the certified artifact out to every member.
func (c *localizedRenderCoalescer) flush(key string, group *localizedRenderCoalesceGroup) {
	if c == nil || group == nil {
		return
	}
	c.mu.Lock()
	if group.started || group.finished {
		c.mu.Unlock()
		return
	}
	group.started = true
	leader := group.leader
	leader.MaxDurationMS = group.maxDurationMS
	leader.OnRenderReady = func(result contract.LocalizedRenderResult) error {
		return c.deliverLocalizedRenderReady(group, result)
	}
	leader.OnRendered = func(result contract.LocalizedRenderResult) error {
		return c.deliverLocalizedRenderResult(group, result)
	}
	leader.OnFailed = func(failure contract.LocalizedRenderFailure) error {
		return c.deliverLocalizedRenderFailure(group, failure)
	}
	c.mu.Unlock()

	err := c.exec(group.ctx, leader)

	c.mu.Lock()
	group.finished = true
	ready, rendered := group.ready, group.rendered
	members := group.members
	// Release the per-scene closures and the run context: a completed group is
	// reused from its certified result only.
	group.leader = LocalizedRenderInput{}
	group.ctx = nil
	group.members = nil
	c.mu.Unlock()

	for _, member := range members {
		if !member.readyDelivered && ready != nil && member.in.OnRenderReady != nil {
			member.readyDelivered = true
			if callbackErr := member.in.OnRenderReady(localizedRenderForMember(*ready, member)); callbackErr != nil && member.err == nil {
				member.err = callbackErr
			}
		}
		if !member.renderDelivered && rendered != nil && member.in.OnRendered != nil {
			member.renderDelivered = true
			if callbackErr := member.in.OnRendered(localizedRenderForMember(*rendered, member)); callbackErr != nil && member.err == nil {
				member.err = callbackErr
			}
		}
		if err != nil && member.err == nil {
			member.err = err
		}
		close(member.done)
	}
}

// deliverLocalizedRenderReady stores the staged sink and forwards it to every
// member that has not received it yet. One member's callback error never
// prevents the others from receiving the artifact.
func (c *localizedRenderCoalescer) deliverLocalizedRenderReady(group *localizedRenderCoalesceGroup, result contract.LocalizedRenderResult) error {
	c.mu.Lock()
	group.ready = &result
	members := group.members
	c.mu.Unlock()
	var firstErr error
	for _, member := range members {
		if member.readyDelivered {
			continue
		}
		member.readyDelivered = true
		if member.in.OnRenderReady == nil {
			continue
		}
		if err := member.in.OnRenderReady(localizedRenderForMember(result, member)); err != nil && firstErr == nil {
			firstErr = err
			if member.err == nil {
				member.err = err
			}
		}
	}
	return firstErr
}

// deliverLocalizedRenderResult stores the certified artifact and forwards it to
// every member: the run result records one produced video per scene.
func (c *localizedRenderCoalescer) deliverLocalizedRenderResult(group *localizedRenderCoalesceGroup, result contract.LocalizedRenderResult) error {
	c.mu.Lock()
	group.rendered = &result
	members := group.members
	c.mu.Unlock()
	var firstErr error
	for _, member := range members {
		if member.renderDelivered {
			continue
		}
		member.renderDelivered = true
		if member.in.OnRendered == nil {
			continue
		}
		if err := member.in.OnRendered(localizedRenderForMember(result, member)); err != nil && firstErr == nil {
			firstErr = err
			if member.err == nil {
				member.err = err
			}
		}
	}
	return firstErr
}

// deliverLocalizedRenderFailure forwards one failure to every member. The scene
// identity is the member's, never the leader's: one render serves scenes whose
// IDs differ.
func (c *localizedRenderCoalescer) deliverLocalizedRenderFailure(group *localizedRenderCoalesceGroup, failure contract.LocalizedRenderFailure) error {
	c.mu.Lock()
	members := group.members
	c.mu.Unlock()
	var firstErr error
	for _, member := range members {
		if member.failedDelivered {
			continue
		}
		member.failedDelivered = true
		memberFailure := localizedRenderFailureForMember(failure, member)
		if member.err == nil {
			member.err = fmt.Errorf("%s: %s", memberFailure.ErrorCode, memberFailure.Error)
		}
		if member.in.OnFailed == nil {
			continue
		}
		if err := member.in.OnFailed(memberFailure); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// reuseCoalescedLocalizedRender serves a later, shorter scene from a completed
// group's certified artifact without executing the render boundary again.
func reuseCoalescedLocalizedRender(in LocalizedRenderInput, ready, rendered *contract.LocalizedRenderResult) error {
	member := &localizedRenderCoalesceMember{in: in}
	if ready != nil && in.OnRenderReady != nil {
		if err := in.OnRenderReady(localizedRenderForMember(*ready, member)); err != nil {
			return err
		}
	}
	if rendered != nil && in.OnRendered != nil {
		if err := in.OnRendered(localizedRenderForMember(*rendered, member)); err != nil {
			return err
		}
	}
	return nil
}

func waitForLocalizedRender(ctx context.Context, member *localizedRenderCoalesceMember) error {
	if ctx == nil {
		<-member.done
		return member.err
	}
	select {
	case <-member.done:
		return member.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// localizedRenderForMember projects the group's artifact onto one requesting
// scene. The language and the clip stay the artifact's: the group key pins them.
func localizedRenderForMember(result contract.LocalizedRenderResult, member *localizedRenderCoalesceMember) contract.LocalizedRenderResult {
	result.SceneID = member.in.SceneID
	result.SceneIndex = member.in.SceneIndex
	if result.ClipID == "" {
		result.ClipID = member.in.ClipID
	}
	return result
}

func localizedRenderFailureForMember(failure contract.LocalizedRenderFailure, member *localizedRenderCoalesceMember) contract.LocalizedRenderFailure {
	failure.SceneID = member.in.SceneID
	failure.Language = member.in.Language
	if failure.ClipID == "" {
		failure.ClipID = member.in.ClipID
	}
	return failure
}

// localizedRenderCovers reports whether an already-certified artifact contains
// the frames this request needs. A short clip cannot demand more than its own
// physical duration, so the clip duration caps the needed window.
func localizedRenderCovers(result contract.LocalizedRenderResult, in LocalizedRenderInput) bool {
	if result.DurationMS <= 0 {
		return false
	}
	needed := in.MaxDurationMS
	if in.ClipDurationMS > 0 && in.ClipDurationMS < needed {
		needed = in.ClipDurationMS
	}
	if needed <= 0 {
		return true
	}
	return result.DurationMS >= needed
}

// localizedRenderCoalescable reports whether this request can share another
// scene's render. It is the single gate for the coalescing admission rules.
func localizedRenderCoalescable(in LocalizedRenderInput) bool {
	if in.MaxDurationMS <= 0 || in.ResumeFrom != nil {
		return false
	}
	if !localizedRenderRequested(in.Render) {
		return false
	}
	// A burn-in render composites THIS language's text and style; a subtitle-free
	// render composites the source clip alone and is shareable between scenes.
	// Burn-in can still be shared when the exact caption, window and max
	// duration are part of the key below: two placements with identical render
	// inputs produce byte-identical pixels, regardless of whether the caption
	// came from fixed-media display text or scene narration.
	subtitlesBurned := in.Render.Subtitles != nil && in.Render.Subtitles.Enabled
	if subtitlesBurned && strings.TrimSpace(in.Text) == "" {
		return false
	}
	if strings.TrimSpace(in.ClipAssetID) == "" && strings.TrimSpace(in.ClipID) == "" {
		return false
	}
	return strings.TrimSpace(string(in.Language)) != ""
}

// localizedRenderCoalesceKey is the visual identity of a shareable render:
// source clip, language, treatment and publication lane. Scene/window/RunID
// certify a USE, not the bytes, and are excluded (VS-02).
func localizedRenderCoalesceKey(in LocalizedRenderInput) (string, bool) {
	if !localizedRenderCoalescable(in) {
		return "", false
	}
	render, err := json.Marshal(in.Render)
	if err != nil {
		return "", false
	}
	overlays, err := json.Marshal(in.Overlays)
	if err != nil {
		return "", false
	}
	doc := struct {
		ClipID                  string `json:"clip_id"`
		ClipAssetID             string `json:"clip_asset_id"`
		ClipSHA256              string `json:"clip_sha256"`
		ClipDurationMS          int64  `json:"clip_duration_ms"`
		Language                string `json:"language"`
		SourceLanguage          string `json:"source_language"`
		FinalJob                bool   `json:"final_job"`
		RequiredExtradataSHA256 string `json:"required_extradata_sha256,omitempty"`
		SkipDrivePublication    bool   `json:"skip_drive_publication"`
		Render                  string `json:"render"`
		Overlays                string `json:"overlays"`
		// Exact-duplicate guard for burn-in renders: the caption text and the
		// exact source window must match so the shared artifact carries the
		// same pixels and the same subtitle timing.
		CaptionText   string `json:"caption_text,omitempty"`
		SourceInMS    int64  `json:"source_in_ms,omitempty"`
		SourceOutMS   int64  `json:"source_out_ms,omitempty"`
		MaxDurationMS int64  `json:"max_duration_ms,omitempty"`
	}{
		ClipID:                  in.ClipID,
		ClipAssetID:             in.ClipAssetID,
		ClipSHA256:              in.ClipSHA256,
		ClipDurationMS:          in.ClipDurationMS,
		Language:                string(in.Language),
		SourceLanguage:          string(in.SourceLanguage),
		FinalJob:                in.FinalJob,
		RequiredExtradataSHA256: in.RequiredExtradataSHA256,
		SkipDrivePublication:    in.SkipDrivePublication,
		Render:                  string(render),
		Overlays:                string(overlays),
	}
	if in.Render.Subtitles != nil && in.Render.Subtitles.Enabled {
		doc.CaptionText = in.Text
		doc.SourceInMS = in.SourceInMS
		doc.SourceOutMS = in.SourceOutMS
		doc.MaxDurationMS = in.MaxDurationMS
	}
	hash, err := digest.CanonicalJSONSHA256(doc)
	if err != nil {
		return "", false
	}
	return hash, true
}
