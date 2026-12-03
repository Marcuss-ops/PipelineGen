// Package texttracks — fanout.go: canonical post-publish helper
// that enqueues `asset.text.materialize` jobs from any pipeline's
// success seam.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 3 (July 2026): the
// Stock / Script / Video pipelines. Before this helper, the
// package's job handler was registered at composition time but
// no pipeline actively emitted `asset.text.materialize` jobs.
// This file introduces the SOLE canonical post-publish enqueue
// helper that pipeline finalizers MUST delegate to
// (godlike/06 SSOT: one canonical owner per fact).
//
// godlike/06 SSOT: this file is the SOLE canonical owner of:
//   - the post-publish → materialize-job dispatch logic
//     (EnqueueMaterializeOne below), AND
//   - the "what does a fanout producer need to dispatch?"
//     narrow port (`MaterializeEnqueuer` interface).
//
// Pipeline finalizers MUST NOT inline the EnqueueRequest
// construction themselves; they call this helper. Renaming or
// restructuring the dispatch surface must happen here and ONLY
// here.
//
// godlike/07 typed-error contract: pipeline consumers match the
// typed sentinel errors via errors.As/Is — the helper returns
// the canonical *ErrInvalidMaterializeRequest for empty-arg
// failures (pre-broker-side) and wraps broker errors in
// "texttracks.fanout.enqueue: %w" form so the error chain is
// observable.
package texttracks

import (
	"context"
	"errors"
	"fmt"
	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/pkg/corid"

	"go.uber.org/zap"
)

// childCorrelationID derives a per-child correlation id from the parent
// carried by ctx. The broker deduplicates on (type, correlation_id), so N
// siblings that inherit the same parent id collapse onto the first job (the
// same P0 already fixed for the voiceover fan-out in
// PR-VO-FANOUT-SIBLING-COLLAPSE-FIX). An empty parent yields an empty child:
// the ActiveKey remains the sole idempotency surface in that case.
func childCorrelationID(ctx context.Context, suffix string) string {
	parent := corid.FromContext(ctx)
	if parent == "" {
		return ""
	}
	return parent + ":" + suffix
}

// MaterializeEnqueuer is the narrow consumer-side port for the
// fanout helper. The fanout helper requires ONLY the Enqueue
// method on the broker (godlike/07 minimum-blast-radius: isolates
// the enqueue surface, NOT the full *jobs.Service) AND keeps
// the helper unit-testable with a hand-rolled fake that implements
// one short method.
//
// godlike/06 SSOT: the canonical production implementation is
// *appjobs.Service (the broker's typed Enqueue entry point).
type MaterializeEnqueuer interface {
	Enqueue(ctx context.Context, req *job.EnqueueRequest) (*job.Job, error)
}

// errMissingJobs is the panic message surfaced at construction
// when the broker is nil. Centralized so the message stays
// stable across multiple call sites + the NewService fanout
// wiring site in build_bundles_texttracks.go.
var errMissingJobs = errors.New("texttracks.NewMaterializeFanOut: jobs is required")

// MaterializeFanOut is the canonical post-publish helper.
// Pipelines call EnqueueMaterializeOne immediately after a
// media_assets row + the source track have been durably
// written.
//
// godlike/07 fail-closed: nil enqueuer panics at construction
// (composition-time wiring gap). nil log falls back to
// zap.NewNop() (test ergonomics — log-on-log panics during
// hermetic tests).
type MaterializeFanOut struct {
	jobs                  MaterializeEnqueuer
	log                   *zap.Logger
	defaultSourceLanguage string
	// targetLanguages is the optional post-commit translation subset
	// (multilingual.materialize_languages). Nil/empty preserves the
	// historical all-enabled expansion; a subset trades eager
	// multilingual search + subtitle delivery for a smaller ingest
	// fan-out. Requested languages remain available on demand through
	// BackfillService.EnsureTranslatedSubtitleTrack.
	targetLanguages []string
}

func (f *MaterializeFanOut) SetDefaultSourceLanguage(language string) {
	if f != nil {
		f.defaultSourceLanguage = language
	}
}

func (f *MaterializeFanOut) DefaultSourceLanguage() string {
	if f == nil {
		return ""
	}
	return f.defaultSourceLanguage
}

// SetTargetLanguages limits the post-commit fan-out to this ordered set of
// target languages. Empty keeps the historical all-enabled expansion. Values
// are trimmed, de-duplicated case-insensitively, and the source language is
// never a target.
func (f *MaterializeFanOut) SetTargetLanguages(languages []string) {
	if f == nil {
		return
	}
	f.targetLanguages = normalizeMaterializeTargets(languages)
}

// TargetLanguages returns the configured subset (defensive copy).
func (f *MaterializeFanOut) TargetLanguages() []string {
	if f == nil || len(f.targetLanguages) == 0 {
		return nil
	}
	return append([]string(nil), f.targetLanguages...)
}

func normalizeMaterializeTargets(languages []string) []string {
	if len(languages) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(languages))
	out := make([]string, 0, len(languages))
	for _, language := range languages {
		language = strings.TrimSpace(language)
		if language == "" {
			continue
		}
		key := strings.ToLower(language)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, language)
	}
	return out
}

// effectiveTargets drops the source language: the materializer translates
// FROM the source, so a target equal to it is not a translation.
func (f *MaterializeFanOut) effectiveTargets(sourceLanguage string) []string {
	if f == nil || len(f.targetLanguages) == 0 {
		return nil
	}
	out := make([]string, 0, len(f.targetLanguages))
	for _, language := range f.targetLanguages {
		if strings.EqualFold(language, sourceLanguage) {
			continue
		}
		out = append(out, language)
	}
	return out
}

// NewMaterializeFanOut constructs the helper. The enqueuer is
// mandatory (the helper has no other dispatch path); the
// logger is nil-safe (defaults to zap.NewNop()).
func NewMaterializeFanOut(jobs MaterializeEnqueuer, log *zap.Logger) *MaterializeFanOut {
	if jobs == nil {
		panic(errMissingJobs.Error())
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &MaterializeFanOut{jobs: jobs, log: log}
}

// EnqueueMaterializeOne enqueues an `asset.text.materialize` job
// for the (asset_id, source_language, source_text_hash) tuple
// with one or more text_kinds (e.g. [TextTrackTranscript] for
// clips with audio-to-text tracks; [TextTrackDescription,
// TextTrackSummary] for assets with metadata-derived text rows).
//
// Idempotency (two-level):
//  1. Broker-side: ActiveKey =
//     `asset.text.materialize:<asset_id>:<source_text_hash>`.
//     jobs.Service.Enqueue's UNIQUE-constraint rescue
//     collapses repeated post-publish enqueues for the same
//     (asset, source) to a single broker job (godlike/07
//     fails-closed; no double materialize run for the same
//     source).
//  2. Materializer-internal: MaterializationKey.matches
//     compares (source_version, model_version) on the
//     existing READY track row per target language
//     (per-language skip; policy.go:40).
//
// godlike/06 SSOT: this helper does NOT compute the source's
// hash (auto-computation would conflict with the source-
// tracker's own hash). The caller passes the precomputed hash
// from the source track row's TextHash field. This is the
// canonical contract — the materializer's Hash contract
// check (materializer.go: source.TextHash != callerHash →
// ErrInvalid) is the regression lock.
//
// Return contract:
//   - *ErrInvalidMaterializeRequest on empty-arg pre-broker
//     failures (fail-closed at the helper boundary).
//   - Wrapped broker error otherwise — the prefix
//     "texttracks.fanout.enqueue" lets callers grep the
//     error chain for the fanout surface specifically.
func (f *MaterializeFanOut) EnqueueMaterializeOne(
	ctx context.Context,
	assetID string,
	sourceLanguage string,
	sourceTextHash string,
	kinds []detail.TextTrackKind,
) error {
	if assetID == "" {
		return &ErrInvalidMaterializeRequest{
			Field:  "asset_id",
			Reason: "asset_id is required",
		}
	}
	if sourceLanguage == "" {
		return &ErrInvalidMaterializeRequest{
			Field:  "source_language",
			Reason: "source_language is required",
		}
	}
	if sourceTextHash == "" {
		return &ErrInvalidMaterializeRequest{
			Field:  "source_text_hash",
			Reason: "source_text_hash is required (caller pre-computes SHA-256 of the source text)",
		}
	}
	if len(kinds) == 0 {
		return &ErrInvalidMaterializeRequest{
			Field:  "text_kinds",
			Reason: "text_kinds must contain at least one kind",
		}
	}

	payload := MaterializeJobPayload{
		AssetID:         assetID,
		SourceLanguage:  sourceLanguage,
		SourceTextHash:  sourceTextHash,
		TargetLanguages: f.effectiveTargets(sourceLanguage),
		TextKinds:       make([]string, 0, len(kinds)),
	}
	for _, k := range kinds {
		payload.TextKinds = append(payload.TextKinds, string(k))
	}

	// The application job service owns the single payload marshal. Passing the
	// typed structure avoids the double-marshal/base64 failure mode.
	activeKey := fmt.Sprintf(
		"asset.text.materialize:%s:%s",
		assetID, sourceTextHash,
	)

	f.log.Info("texttracks.fanout.enqueue",
		zap.String("asset_id", assetID),
		zap.String("source_language", sourceLanguage),
		zap.String("source_text_hash", sourceTextHash),
		zap.Strings("text_kinds", payload.TextKinds),
		zap.Strings("target_languages", payload.TargetLanguages),
		zap.String("active_key", activeKey),
	)

	_, err := f.jobs.Enqueue(ctx, &job.EnqueueRequest{
		Type:    asset.TypeTextMaterialize,
		Payload: payload,
		// Per-asset correlation: without it every clip of one extraction
		// shares the parent correlation and the broker returns the FIRST
		// materialize job for all the others.
		CorrelationID: childCorrelationID(ctx, "texttracks:materialize:"+assetID+":"+sourceTextHash),
		ActiveKey:     activeKey,
	})
	if err != nil {
		f.log.Warn("texttracks.fanout.enqueue.failed",
			zap.String("asset_id", assetID),
			zap.Error(err),
		)
		return fmt.Errorf("texttracks.fanout.enqueue: %w", err)
	}
	return nil
}

// EnqueueAcquireOne schedules source-transcript acquisition followed by the
// configured multilingual materialization. It is used when an artifact has
// been persisted without a source text hash yet: the worker acquires the
// original transcript through the canonical subtitle/Whisper chain, saves it,
// and then translates it into every configured target language.
func (f *MaterializeFanOut) EnqueueAcquireOne(
	ctx context.Context,
	assetID string,
	sourceLanguage string,
	kinds []detail.TextTrackKind,
) error {
	if assetID == "" {
		return &ErrInvalidMaterializeRequest{Field: "asset_id", Reason: "asset_id is required"}
	}
	if sourceLanguage == "" {
		return &ErrInvalidMaterializeRequest{Field: "source_language", Reason: "source_language is required"}
	}
	if len(kinds) == 0 {
		return &ErrInvalidMaterializeRequest{Field: "text_kinds", Reason: "text_kinds must contain at least one kind"}
	}

	payload := MaterializeJobPayload{
		AssetID:        assetID,
		SourceLanguage: sourceLanguage,
		TextKinds:      make([]string, 0, len(kinds)),
	}
	for _, kind := range kinds {
		payload.TextKinds = append(payload.TextKinds, string(kind))
	}

	_, err := f.jobs.Enqueue(ctx, &job.EnqueueRequest{
		Type: asset.TypeTextMaterialize,
		// Pass the typed payload through the broker. The application job
		// service owns the single JSON marshal; pre-marshalling here would
		// persist a JSON string (base64 in SQLite) and the worker would
		// reject it as an invalid MaterializeJobPayload.
		Payload:       payload,
		Priority:      5,
		CorrelationID: childCorrelationID(ctx, "texttracks:acquire:"+assetID+":"+sourceLanguage),
		ActiveKey:     fmt.Sprintf("asset.text.acquire:%s:%s", assetID, sourceLanguage),
	})
	if err != nil {
		return fmt.Errorf("texttracks.fanout.enqueue_acquire: %w", err)
	}
	return nil
}
