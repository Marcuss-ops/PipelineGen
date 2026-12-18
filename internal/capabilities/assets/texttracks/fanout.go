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
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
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

	targets := f.effectiveTargets(sourceLanguage)
	// An explicit source-only subset means no translation. Sending an empty
	// override would ask the materializer to expand to every enabled language.
	if len(f.targetLanguages) > 0 && len(targets) == 0 {
		return nil
	}
	payload := MaterializeJobPayload{
		AssetID:         assetID,
		SourceLanguage:  sourceLanguage,
		SourceTextHash:  sourceTextHash,
		TargetLanguages: targets,
		TextKinds:       make([]string, 0, len(kinds)),
		Reason:          MaterializeReasonEager,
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
		zap.String("reason", payload.Reason),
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

// materializeBatchChunks is how many jobs one source is split into. The
// text-materialize pool has two lanes by default: two sequential chunks keep
// both lanes busy without changing translator concurrency. One chunk would
// halve the source's throughput; N per-clip jobs recreate the queue churn
// this batching removes. Two chunks also keep a 27-clip source inside the 2h
// materialize attempt budget at the observed ~5 min per clip (14 × 5 = 70m).
const materializeBatchChunks = 2

// EnqueueMaterializeBatch schedules materialization for every committed clip
// of one source. A single item keeps the historical single-asset payload;
// a chunk with two or more items becomes one batch payload carrying the
// canonical source hash the persistence layer wrote. Items are grouped by
// source language before chunking so each group keeps the target subset
// derived from its own source. The caller is the extraction fan-out, which
// collects the clips that actually committed and flushes once after the
// segment fan-out.
func (f *MaterializeFanOut) EnqueueMaterializeBatch(
	ctx context.Context,
	sourceID string,
	items []detail.MaterializeItem,
) error {
	if strings.TrimSpace(sourceID) == "" {
		return &ErrInvalidMaterializeRequest{Field: "source_id", Reason: "source_id is required for a batch"}
	}
	if len(items) == 0 {
		return &ErrInvalidMaterializeRequest{Field: "items", Reason: "items must contain at least one committed asset"}
	}
	normalized, err := normalizeMaterializeItems(items)
	if err != nil {
		return err
	}
	if len(normalized) == 1 {
		item := normalized[0]
		return f.EnqueueMaterializeOne(
			ctx, item.AssetID, item.SourceLanguage, item.SourceTextHash,
			[]detail.TextTrackKind{detail.TextTrackTranscript},
		)
	}

	// Group by source language before chunking: the target subset is derived
	// from the source language, so a mixed-language source cannot share one
	// batch-level override without either dropping the configured subset or
	// applying another item's source to this one.
	groups, order := groupMaterializeItemsByLanguage(normalized)
	for _, language := range order {
		group := groups[language]
		targets := f.effectiveTargets(group[0].SourceLanguage)
		if len(f.targetLanguages) > 0 && len(targets) == 0 {
			continue
		}
		for i, chunk := range splitMaterializeItems(group, materializeBatchChunks) {
			if err := f.enqueueMaterializeChunk(ctx, sourceID, i, chunk, targets); err != nil {
				return err
			}
		}
	}
	return nil
}

// EnqueueCommittedClipBatch is the void post-commit seam consumed by the
// extraction fan-out. Like EnqueueCommittedClip it logs instead of
// propagating: the clips are already durable, and the operator backfill can
// repair a broker hiccup.
func (f *MaterializeFanOut) EnqueueCommittedClipBatch(ctx context.Context, sourceID string, items []detail.MaterializeItem) {
	if f == nil {
		return
	}
	if err := f.EnqueueMaterializeBatch(ctx, sourceID, items); err != nil {
		f.log.Warn("texttracks.materialize batch fan-out failed (clips are committed; recover via backfill)",
			zap.String("source_id", sourceID),
			zap.Error(err))
	}
}

func normalizeMaterializeItems(items []detail.MaterializeItem) ([]detail.MaterializeItem, error) {
	seen := make(map[string]string, len(items))
	out := make([]detail.MaterializeItem, 0, len(items))
	for i, item := range items {
		item.AssetID = strings.TrimSpace(item.AssetID)
		item.SourceLanguage = strings.TrimSpace(item.SourceLanguage)
		item.SourceTextHash = strings.TrimSpace(item.SourceTextHash)
		if item.AssetID == "" {
			return nil, &ErrInvalidMaterializeRequest{Field: fmt.Sprintf("items[%d].asset_id", i), Reason: "asset_id is required"}
		}
		if item.SourceLanguage == "" {
			return nil, &ErrInvalidMaterializeRequest{Field: fmt.Sprintf("items[%d].source_language", i), Reason: "source_language is required"}
		}
		if item.SourceTextHash == "" {
			return nil, &ErrInvalidMaterializeRequest{Field: fmt.Sprintf("items[%d].source_text_hash", i), Reason: "source_text_hash is required"}
		}
		if previous, duplicate := seen[item.AssetID]; duplicate {
			if previous != item.SourceTextHash {
				return nil, &ErrInvalidMaterializeRequest{Field: fmt.Sprintf("items[%d].asset_id", i), Reason: "the same asset appears with two different source hashes"}
			}
			continue
		}
		seen[item.AssetID] = item.SourceTextHash
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AssetID == out[j].AssetID {
			return out[i].SourceTextHash < out[j].SourceTextHash
		}
		return out[i].AssetID < out[j].AssetID
	})
	return out, nil
}

func groupMaterializeItemsByLanguage(items []detail.MaterializeItem) (map[string][]detail.MaterializeItem, []string) {
	groups := make(map[string][]detail.MaterializeItem, 1)
	order := make([]string, 0, 1)
	for _, item := range items {
		key := strings.ToLower(item.SourceLanguage)
		if _, seen := groups[key]; !seen {
			order = append(order, key)
		}
		groups[key] = append(groups[key], item)
	}
	return groups, order
}

func splitMaterializeItems(items []detail.MaterializeItem, chunks int) [][]detail.MaterializeItem {
	if chunks < 1 {
		chunks = 1
	}
	if len(items) < chunks {
		chunks = len(items)
	}
	out := make([][]detail.MaterializeItem, 0, chunks)
	base, extra := len(items)/chunks, len(items)%chunks
	start := 0
	for i := 0; i < chunks; i++ {
		size := base
		if i < extra {
			size++
		}
		out = append(out, items[start:start+size])
		start += size
	}
	return out
}

func (f *MaterializeFanOut) enqueueMaterializeChunk(
	ctx context.Context,
	sourceID string,
	chunkIndex int,
	items []detail.MaterializeItem,
	targets []string,
) error {
	if len(items) == 1 {
		// An odd split can leave a one-item chunk. Keep the historical
		// single-asset payload for it: a batch of one only adds indirection,
		// and the per-item target resolution is the more precise contract.
		item := items[0]
		return f.EnqueueMaterializeOne(
			ctx, item.AssetID, item.SourceLanguage, item.SourceTextHash,
			[]detail.TextTrackKind{detail.TextTrackTranscript},
		)
	}
	payload := MaterializeJobPayload{
		SourceID:        sourceID,
		TargetLanguages: append([]string(nil), targets...),
		TextKinds:       []string{string(detail.TextTrackTranscript)},
		Items:           append([]detail.MaterializeItem(nil), items...),
		Reason:          MaterializeReasonEager,
	}
	chunkDigest := materializeItemsDigest(items)
	activeKey := fmt.Sprintf(
		"asset.text.materialize.batch:%s:%d:%s",
		sourceID, chunkIndex, chunkDigest,
	)

	f.log.Info("texttracks.fanout.enqueue_batch",
		zap.String("source_id", sourceID),
		zap.Int("chunk_index", chunkIndex),
		zap.Int("item_count", len(items)),
		zap.Strings("target_languages", payload.TargetLanguages),
		zap.String("reason", payload.Reason),
		zap.String("active_key", activeKey),
	)

	correlationSuffix := fmt.Sprintf("texttracks:materialize:batch:%s:%d:%s", sourceID, chunkIndex, chunkDigest)
	correlationID := childCorrelationID(ctx, correlationSuffix)
	if correlationID == "" {
		// Two chunks enqueued from a context without a parent must not share
		// the empty correlation value; the digest keeps them distinct while
		// still stable across retries of the same chunk.
		correlationID = correlationSuffix
	}
	_, err := f.jobs.Enqueue(ctx, &job.EnqueueRequest{
		Type:          asset.TypeTextMaterialize,
		Payload:       payload,
		CorrelationID: correlationID,
		ActiveKey:     activeKey,
	})
	if err != nil {
		f.log.Warn("texttracks.fanout.enqueue_batch.failed",
			zap.String("source_id", sourceID),
			zap.Int("chunk_index", chunkIndex),
			zap.Error(err))
		return fmt.Errorf("texttracks.fanout.enqueue_batch: %w", err)
	}
	return nil
}

func materializeItemsDigest(items []detail.MaterializeItem) string {
	parts := make([]string, 0, len(items)*3)
	for _, item := range items {
		parts = append(parts, item.AssetID, item.SourceLanguage, item.SourceTextHash)
	}
	return digest.Fingerprint(parts...)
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
		Reason:         MaterializeReasonEager,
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
