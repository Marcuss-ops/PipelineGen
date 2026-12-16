package gencore

// segment_validation_cache.go — per-segment reuse.
//
// The whole-script cache is all-or-nothing: changing segment 69 invalidates
// the input hash of the entire run, so 89 already-validated scenes are
// regenerated (the measured cost of the 2026-12-09 wave). This cache keys ONE
// generated segment on the exact contract the model saw, and re-validates any
// hit against the CURRENT gates before returning it.

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	textutil "github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

const (
	// segmentCacheMode is the MemoryGate mode of the per-segment cache.
	segmentCacheMode = "segment-v1"
	// segmentCacheSemanticsVersion must be bumped whenever the validation
	// semantics change: a cached text that passed yesterday's gates must not
	// silently survive a new rule.
	segmentCacheSemanticsVersion = 1
)

// segmentCacheKey is the EXACT identity of one generated segment: model,
// language, prompt layout, the three prompt fields the model sees, the source
// text, the word budget, the bound clips and the evidence fingerprint. Called
// AFTER segmentReq is composed so it hashes what the model actually receives,
// not a reconstruction.
func segmentCacheKey(plan *scriptpkg.ResolvedGenerationPlan, segment scriptpkg.ScriptSegment, segmentReq ports.TextGenerationRequest) string {
	h := digest.NewSHA256()
	write := func(parts ...string) {
		for _, part := range parts {
			_, _ = io.WriteString(h, strings.TrimSpace(part))
			_, _ = io.WriteString(h, "\x00")
		}
	}
	model, language := "", ""
	if plan != nil {
		model, language = plan.Model, plan.Language
	}
	write("segment-cache", fmt.Sprint(segmentCacheSemanticsVersion), model, language, SegmentPromptLayout())
	write(segmentReq.Prompt, segmentReq.SharedPrefix, segmentReq.SegmentAssignment)
	write(segmentReq.SourceText, segment.Topic)
	write(fmt.Sprint(segment.TargetWords, segment.MinWords, segment.MaxWords))
	for _, id := range segment.ClipIDs {
		write("clip", id)
	}
	if plan != nil && plan.ClipEvidence != nil {
		write("evidence", plan.ClipEvidence.Fingerprint())
	}
	return hex.EncodeToString(h.Sum(nil))
}

// segmentCacheSpace is the identity of the cache namespace: the plan's project
// when known, else "global". It keeps one project's segments from colliding
// with another's even if their prompts are textually identical.
func segmentCacheSpace(plan *scriptpkg.ResolvedGenerationPlan) string {
	if plan != nil {
		if project := strings.TrimSpace(plan.Project); project != "" {
			return project
		}
	}
	return "global"
}

// findCachedSegment returns a cached text only when it still passes every
// current gate. A hit is never trusted blindly: the cache can contain text
// produced under an older contract, and this call is the re-validation.
func (e *Engine) findCachedSegment(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan, segmentPlan *scriptpkg.ResolvedGenerationPlan, segment scriptpkg.ScriptSegment, key string, settings segmentValidationSettings) (string, bool) {
	if e == nil || e.segmentCache == nil || key == "" {
		return "", false
	}
	cached, err := e.segmentCache.FindExactOutput(ctx, segmentCacheSpace(plan), segmentCacheMode, key)
	if err != nil {
		// The cache is an optimization: a read error is logged and generation
		// proceeds normally.
		if e.log != nil {
			e.log.Warn("segment cache read failed", zap.Error(err))
		}
		return "", false
	}
	if cached == nil {
		return "", false
	}
	text := strings.TrimSpace(cached.OutputText)
	if text == "" {
		return "", false
	}
	report := validateSegmentTexts(segmentPlan, []string{text}, settings)
	if !report.Valid || isRepeatedClipSource(text, segment.SourceText) ||
		len(scriptpkg.MissingRequiredFacts(text, segment.Anchors())) != 0 {
		return "", false
	}
	observability.ScriptCacheHits.WithLabelValues("segment", segmentCacheSpace(plan)).Inc()
	if e.log != nil {
		e.log.Debug("segment cache hit",
			zap.String("segment_id", segmentIdentity(segment, 0)),
			zap.String("cache_space", segmentCacheSpace(plan)))
	}
	return text, true
}

func (e *Engine) saveCachedSegment(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan, segment scriptpkg.ScriptSegment, key, text string) {
	if e == nil || e.segmentCache == nil || key == "" || strings.TrimSpace(text) == "" {
		return
	}
	language := ""
	model := ""
	if plan != nil {
		language, model = plan.Language, plan.Model
	}
	_, err := e.segmentCache.SaveGeneration(ctx, ports.SaveGenerationInput{
		ChannelID: segmentCacheSpace(plan),
		Mode:      segmentCacheMode,
		Language:  language,
		Title:     segment.ID,
		Prompt:    key,
		Model:     model,
		WordCount: textutil.CountWords(text),
		CacheKey:  key,
	}, text)
	if err != nil && e.log != nil {
		e.log.Warn("segment cache write failed", zap.Error(err))
	}
}
