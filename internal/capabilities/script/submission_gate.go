package script

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/script/gate"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// gateCacheKey builds the cache key from the canonical payload hash and the
// sorted project list so a different project never reuses a verdict.
func gateCacheKey(env *scriptpkg.GenerationEnvelopeV2) string {
	if env == nil {
		return ""
	}
	sha := scriptpkg.CanonicalPayloadSHA256(env)
	if sha == "" {
		return ""
	}
	seen := make(map[string]struct{})
	for index := range env.Items {
		if project := strings.TrimSpace(env.Items[index].Project); project != "" {
			seen[project] = struct{}{}
		}
	}
	projects := make([]string, 0, len(seen))
	for project := range seen {
		projects = append(projects, project)
	}
	sort.Strings(projects)
	return sha + "|" + strings.Join(projects, ",")
}

// evaluateSubmissionGate runs the blocking submit gates once and caches the
// immutable verdict by payload identity. Both /preflight and /generate call
// this method; a second call with the same payload reuses the first verdict.
func (h *HandlerGenerate) evaluateSubmissionGate(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2) gate.Report {
	if h == nil || env == nil {
		return gate.Report{Verified: true}
	}
	key := gateCacheKey(env)
	// Validate the source contract before consulting the cache: a preflight
	// verdict cached as green must never bypass the submit-side gate (RJ-17).
	if sourceErrs := sourceContractErrors(env); len(sourceErrs) > 0 {
		return gate.Report{
			PayloadSHA256: scriptpkg.CanonicalPayloadSHA256(env),
			Errors:        gateErrorsFromMessages(sourceErrs),
			Verified:      true,
		}
	}
	if key != "" {
		if cached, ok := h.gateCache.Get(key); ok {
			return cached
		}
	}
	var messages []string
	messages = append(messages, h.stockSubmissionErrors(ctx, env)...)

	var deterministic preflightReport
	collectFinalJobStockPoolIdentity(env, &deterministic)
	collectDurationBudget(env, &deterministic)
	collectFinalJobCapabilities(ctx, env, &deterministic)
	collectFinalJobHandoff(env, &deterministic)
	messages = append(messages, deterministic.Errors...)

	messages = append(messages, h.duplicateProblems(ctx, env, scriptpkg.CanonicalPayloadSHA256(env))...)

	report := gate.Report{
		PayloadSHA256: scriptpkg.CanonicalPayloadSHA256(env),
		Errors:        gateErrorsFromMessages(messages),
		Verified:      true,
	}
	if key != "" {
		h.gateCache.Put(key, report)
	}
	return report
}

// sourceContractErrors validates the source discriminator after normalization
// and before the gate verdict is cached. An empty or unknown source type is a
// contract error, never a silent lookup or invented text (RJ-17).
func sourceContractErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil {
		return nil
	}
	var errs []string
	for i := range env.Items {
		item := env.Items[i]
		typ := item.Source.Type
		if strings.TrimSpace(string(typ)) == "" {
			errs = append(errs, fmt.Sprintf("items[%d].source.type: required (source type is empty)", i))
			continue
		}
		if !scriptpkg.IsKnownSourceType(typ) {
			errs = append(errs, fmt.Sprintf("items[%d].source.type: unsupported source type %q", i, typ))
			continue
		}
		if typ == scriptpkg.SourceSearch && strings.TrimSpace(item.Source.Query) == "" && strings.TrimSpace(item.Source.Topic) == "" {
			errs = append(errs, fmt.Sprintf("items[%d].source.query: required for source type %q", i, typ))
		}
	}
	return errs
}
