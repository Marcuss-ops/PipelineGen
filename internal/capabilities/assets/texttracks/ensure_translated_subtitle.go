// Package texttracks — ensure_translated_subtitle.go: the on-demand
// requested-language subtitle materialization used by the localized render.
//
// The runner can emit a localized render before the post-commit
// `asset.text.materialize` fan-out has created the target language's text
// track. The render must not fall back to the source language, and it must not
// grow a second translation path either. This method delegates to the SAME
// BackfillService.ProcessAsset pipeline as the job handler and the operator CLI
// (translate → align cues → persist → deliver ASS), then re-reads the target
// track as the success signal.
//
// Demand-driven guarantees (ticket #143):
//   - languages are normalized with the canonical BCP-47 entry point, so
//     "IT" or "pt-br" address the same track as "it"/"pt-BR";
//   - concurrent requests for the same (asset, source, target) collapse to ONE
//     materialization through singleflight (one provider round-trip);
//   - an asset that declares NO_SPEECH fails typed without any translation or
//     provider call.
package texttracks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"go.uber.org/zap"
)

// EnsureTranslatedSubtitleTrack guarantees that assetID has a READY transcript
// track with timed cues in targetLang. An existing READY target is reused
// without a translation call. A missing (or text-only) target is repaired
// through the canonical backfill pipeline.
//
// Fail-closed: an asset that cannot be loaded, a per-asset failure reported by
// ProcessAsset, or a target that still has no timed cues after the write is a
// typed error. It is never replaced by the source-language track.
func (s *BackfillService) EnsureTranslatedSubtitleTrack(ctx context.Context, assetID, sourceLang, targetLang string) error {
	started := time.Now()
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: asset_id is required")
	}
	if strings.TrimSpace(sourceLang) == "" || strings.TrimSpace(targetLang) == "" {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: source_language and target_language are required")
	}
	normalizedSource, err := normalizeRequestedLanguage("source_language", sourceLang)
	if err != nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: %w", err)
	}
	normalizedTarget, err := normalizeRequestedLanguage("target_language", targetLang)
	if err != nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: %w", err)
	}
	if strings.EqualFold(normalizedSource, normalizedTarget) {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: target language %q equals the source language (a translated track is not applicable)", normalizedTarget)
	}
	if s == nil || s.repo == nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: text-track repository is required")
	}
	// Idempotent fast path: a READY target with timing costs one lookup and
	// proves the requested language is already burnable. It deliberately does
	// not require the asset lister, so a wired render can reuse an existing
	// track even in a composition without the media-asset reader.
	if track, cues, err := s.repo.FindReady(ctx, assetID, normalizedTarget, detail.TextTrackTranscript); err != nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: find %q/%q: %w", assetID, normalizedTarget, err)
	} else if track != nil && len(cues) > 0 {
		logSubtitleDemand(s, assetID, normalizedSource, normalizedTarget, "ready_cache", false, started)
		return nil
	}

	key := "texttracks.ensure:" + assetID + ":" + strings.ToLower(normalizedSource) + ":" + strings.ToLower(normalizedTarget)
	_, sfErr, shared := s.inflight.Do(key, func() (any, error) {
		return nil, s.ensureTranslatedSubtitleTrackOnce(ctx, assetID, normalizedSource, normalizedTarget)
	})
	outcome := "ready"
	if sfErr != nil {
		var noSpeech *ErrNoSpeech
		if errors.As(sfErr, &noSpeech) {
			outcome = "no_speech"
		} else {
			outcome = "failed"
		}
	}
	logSubtitleDemand(s, assetID, normalizedSource, normalizedTarget, outcome, shared, started)
	return sfErr
}

// logSubtitleDemand emits bounded-cardinality operational evidence for demand
// (source/target languages, outcome, singleflight sharing and elapsed time).
// It supports measuring first-use latency and avoiding eager translations
// without recording transcript text or asset metadata.
func logSubtitleDemand(s *BackfillService, assetID, sourceLanguage, targetLanguage, outcome string, shared bool, started time.Time) {
	if s == nil || s.log == nil {
		return
	}
	s.log.Info("texttracks.translation.demand",
		zap.String("asset_id", assetID),
		zap.String("source_language", sourceLanguage),
		zap.String("target_language", targetLanguage),
		zap.String("outcome", outcome),
		// Demand-driven calls are inline materializations, never eager fan-out
		// jobs. The reason is explicit so the 8.02h it→en runtime can be
		// attributed to a real request instead of reported as a saving.
		zap.String("reason", MaterializeReasonOnDemand),
		zap.Bool("singleflight_shared", shared),
		zap.Int64("duration_ms", time.Since(started).Milliseconds()),
	)
}

// ensureTranslatedSubtitleTrackOnce runs the single-flight-guarded body of
// EnsureTranslatedSubtitleTrack. The READY fast path is checked again so a
// caller that joined after another goroutine finished reuses the result
// instead of paying a second provider call.
func (s *BackfillService) ensureTranslatedSubtitleTrackOnce(ctx context.Context, assetID, normalizedSource, normalizedTarget string) error {
	track, cues, err := s.repo.FindReady(ctx, assetID, normalizedTarget, detail.TextTrackTranscript)
	if err != nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: recheck %q/%q: %w", assetID, normalizedTarget, err)
	}
	if track != nil && len(cues) > 0 {
		return nil
	}
	if s.clips == nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: asset lister is required to materialize %q/%q", assetID, normalizedTarget)
	}

	assets, err := s.clips.List(ctx, asset.Filter{IDs: []string{assetID}, Limit: 1})
	if err != nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: load asset %q: %w", assetID, err)
	}
	if len(assets) != 1 || assets[0] == nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: asset %q not found in the media SSOT", assetID)
	}
	assetItem := assets[0]
	if assetDeclaresNoSpeech(assetItem) {
		return &ErrNoSpeech{AssetID: assetID, TargetLanguage: normalizedTarget}
	}
	result, err := s.ProcessAsset(ctx, assetItem, BackfillOptions{
		Source:          string(assetItem.Source),
		SourceLanguage:  normalizedSource,
		TargetLanguages: []string{normalizedTarget},
		TextKind:        detail.TextTrackTranscript,
	})
	if err != nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: materialize %q/%q: %w", assetID, normalizedTarget, err)
	}
	if result.Err != "" {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: materialize %q/%q: %s", assetID, normalizedTarget, result.Err)
	}
	if reason := result.FailedReasons[normalizedTarget]; reason != "" {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: materialize %q/%q failed: %s", assetID, normalizedTarget, reason)
	}

	track, cues, err = s.repo.FindReady(ctx, assetID, normalizedTarget, detail.TextTrackTranscript)
	if err != nil {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: verify %q/%q: %w", assetID, normalizedTarget, err)
	}
	if track == nil || len(cues) == 0 {
		return fmt.Errorf("texttracks.EnsureTranslatedSubtitleTrack: %q has no timed %s track for %q after materialization", assetID, detail.TextTrackTranscript, normalizedTarget)
	}
	return nil
}

// normalizeRequestedLanguage applies the canonical BCP-47 normalization and
// rejects the undetermined "und" signal (an unknown language cannot address a
// concrete subtitle track).
func normalizeRequestedLanguage(field, raw string) (string, error) {
	normalized, err := asset.Normalize(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("%s %q is not a valid BCP-47 language: %w", field, raw, err)
	}
	if normalized == "" || strings.EqualFold(normalized, "und") {
		return "", fmt.Errorf("%s %q is undetermined", field, raw)
	}
	return normalized, nil
}

// MetadataNoSpeechKey and MetadataSpeechPresentKey are the canonical
// namespaced metadata keys that declare an asset NO_SPEECH. Both are
// registered in detail.allowedMetadataKeys.
const (
	MetadataNoSpeechKey      = "provider.no_speech"
	MetadataSpeechPresentKey = "provider.speech_present"
)

// assetDeclaresNoSpeech reports whether the asset metadata explicitly marks
// the media as silent/NO_SPEECH. An absent declaration is not silent (fail
// open to translation); `speech_present=false` or `no_speech=true` is.
func assetDeclaresNoSpeech(a *asset.Asset) bool {
	if a == nil || a.Metadata == nil {
		return false
	}
	if truthyMetadata(a.Metadata[MetadataNoSpeechKey]) {
		return true
	}
	if raw, ok := a.Metadata[MetadataSpeechPresentKey]; ok && explicitlyFalseMetadata(raw) {
		return true
	}
	return false
}

func truthyMetadata(v any) bool {
	switch value := v.(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(strings.TrimSpace(value), "true") || strings.EqualFold(strings.TrimSpace(value), "1")
	case float64:
		return value != 0
	case int:
		return value != 0
	case int64:
		return value != 0
	default:
		return false
	}
}

// explicitlyFalseMetadata reports a value that is an explicit false (bool
// false, "false"/"0", or numeric 0). An absent, nil or unrecognized value is
// NOT a declaration and must fail open to translation.
func explicitlyFalseMetadata(v any) bool {
	switch value := v.(type) {
	case bool:
		return !value
	case string:
		trimmed := strings.TrimSpace(value)
		return strings.EqualFold(trimmed, "false") || trimmed == "0"
	case float64:
		return value == 0
	case int:
		return value == 0
	case int64:
		return value == 0
	default:
		return false
	}
}
