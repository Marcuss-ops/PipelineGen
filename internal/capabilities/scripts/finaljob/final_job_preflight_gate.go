package finaljob

import (
	"context"
	"fmt"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/planlint"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// FinalJobPreflightCoversPlan reports whether the durable marker certifies the
// CURRENT sealed plan. An empty digest is never a match.
func FinalJobPreflightCoversPlan(result *contract.GenerateResult) bool {
	if result == nil || result.OverlayPlan == nil || result.FinalJobPreflight == nil || !result.FinalJobPreflight.Passed {
		return false
	}
	digest := OverlayPlanRenderDigest(result.OverlayPlan)
	return digest != "" && result.FinalJobPreflight.PlanDigest == digest
}

// FinalJobImagePreflightOnce verifies the image contract at most once per
// sealed plan. The first caller pays the network verification; every later
// caller (the final-job payload build and the overlay handoff) trusts the
// marker only while the plan digest is unchanged.
//
// Why this exists: the same verification used to run after the overlay render,
// so a job whose promised images were invalid paid for the full GPU render
// before learning it would never ship them. Moving the gate to the render
// boundary turns that class from "wasted render" into "fast failure", and the
// digest-bound marker keeps the late fail-closed check without paying the
// downloads twice on the happy path.
func FinalJobImagePreflightOnce(ctx context.Context, imageRequested bool, result *contract.GenerateResult) error {
	if result == nil || result.OverlayPlan == nil || !imageRequested {
		return nil
	}
	// The digest is computed ONCE and reused for the marker check and the
	// marker write. It used to be recomputed after the verification, which paid
	// the whole per-item render-key walk twice on every cold plan.
	planDigest := OverlayPlanRenderDigest(result.OverlayPlan)
	if planDigest != "" && result.FinalJobPreflight != nil &&
		result.FinalJobPreflight.Passed && result.FinalJobPreflight.PlanDigest == planDigest {
		return nil
	}
	imageRequired := result.OverlayAudit != nil && result.OverlayAudit.EntityImages != nil && result.OverlayAudit.EntityImages.Required
	if err := finalJobImagePreflightContext(ctx, result.OverlayPlan.Items, nil, true, imageRequired); err != nil {
		// A failed verification leaves no marker: a retry must re-check the
		// bytes instead of inheriting an unproven pass.
		return err
	}
	result.FinalJobPreflight = &contract.FinalJobPreflight{
		PlanDigest: planDigest,
		Passed:     true,
	}
	return nil
}

// FinalJobPreRenderPreflight is the gate at the overlay render boundary: the
// cheap entity-image coverage check first (no network), then the content
// verification. It runs only for a final job that asked for images, and only
// when at least one render is about to be submitted.
func FinalJobPreRenderPreflight(ctx context.Context, req contract.GenerateRequest, result *contract.GenerateResult) error {
	if result == nil || result.OverlayPlan == nil {
		return nil
	}
	// Layout lint runs for every final job, with or without images: a card a
	// viewer cannot read is a defect of the render, not of the image lane. It
	// runs BEFORE any bytes are fetched, so an unreadable plan costs nothing.
	if err := FinalJobOverlayLint(result.OverlayPlan); err != nil {
		return err
	}
	if !FinalJobImageRequested(req) {
		return nil
	}
	if err := FinalJobEntityImageGate(result.OverlayAudit, true); err != nil {
		return err
	}
	return FinalJobImagePreflightOnce(ctx, true, result)
}

// FinalJobOverlayLint blocks a final render whose compiled plan violates a
// layout invariant (ticket 12). The compile-time lint reports warnings; this is
// the gate that turns them into a fast, named failure before the GPU render.
func FinalJobOverlayLint(plan *capmodel.OverlayPlan) error {
	issues := planlint.LintOverlayPlan(plan, planlint.LintPolicy{}.WithDefaults())
	blocking := planlint.LintErrors(issues)
	if len(blocking) == 0 {
		return nil
	}
	details := make([]string, 0, len(blocking))
	for i, issue := range blocking {
		if i == 5 {
			details = append(details, fmt.Sprintf("and %d more", len(blocking)-5))
			break
		}
		details = append(details, fmt.Sprintf("%s item=%s scene=%s: %s", issue.Code, issue.ItemID, issue.SceneID, issue.Detail))
	}
	return fmt.Errorf("final_job overlay lint: %s", strings.Join(details, "; "))
}
