// Package imagegate owns the ONE eligibility decision for an image slot, and it
// owns nothing else.
//
// It is a kernel leaf: it depends only on the script candidate DTO and the
// shared semantic verdict vocabulary, so both the scripts capability and
// platform adapters (the Ollama person-image scorer) can import it without a
// cycle or a business-package dependency.
//
// The rule it exists for: discovery metadata — a matching label, adequate
// dimensions, a successful download — is NOT, on its own, evidence that the
// pixels depict the requested person. The serving path runs without a vision
// model (operator decision: a VLM verdict costs ~20 s/candidate and holds a
// large resident model), so the deterministic name/source check is the runtime
// verdict. The gate still vetoes video thumbnails for portrait slots and keeps
// transient failures retryable; the residual visual risk is documented in
// docs/tickets/2026-12-05-entity-image-visual-identity-gate.md.
package imagegate

import (
	"net/url"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ReusablePersonImageVerdict reports whether a candidate already carries a
// verdict the runtime accepts. Without a vision model that means the
// deterministic identity verdict; with a configured model it means the real
// pixel/human verdict. Discovery is allowed to reuse the verdict without
// downloading the image again; only a transient failure (timeout, unavailable
// scorer, download error) stays retryable on a later run.
func ReusablePersonImageVerdict(candidate scriptpkg.SegmentAssetCandidate) bool {
	status := strings.ToLower(strings.TrimSpace(candidate.SemanticStatus))
	if status != scriptpkg.CandidateSemanticAccepted && status != scriptpkg.CandidateSemanticRejected {
		return false
	}
	reason := strings.ToLower(strings.TrimSpace(candidate.QualityReason))
	if status == scriptpkg.CandidateSemanticAccepted {
		// A matching query/entity label and adequate dimensions are discovery
		// metadata, not a verdict about the pixels. Older catalog rows used that
		// metadata-only reason as `accepted`; force those rows through visual
		// verification instead of treating them as a reusable identity image.
		// The runtime policy is deterministic: a vision model is not part of the
		// serving path (it is too slow and memory-hungry for the job budget), so
		// the deterministic identity check is the accepted verdict. It still
		// enforces the name/source gates and the video-thumbnail veto; the
		// residual risk (group photos, siblings) is documented in the
		// visual-identity ticket and measured by RT-005.
		if strings.Contains(reason, "pinned by media_manifest.v1: offline sha256 verify") ||
			strings.Contains(reason, "manual visual identity review confirmed") ||
			strings.Contains(reason, "deterministic identity verification confirmed") {
			return true
		}
		return strings.Contains(reason, "ollama visual identity verification confirmed")
	}
	for _, transient := range []string{
		"verification failed",
		"verification unavailable",
		"could not be downloaded",
		"model is not configured",
	} {
		if strings.Contains(reason, transient) {
			return false
		}
	}
	return true
}

// videoThumbnailHosts serve video preview frames with baked-in title strips;
// they are not portrait sources for an individual PERSON slot.
var videoThumbnailHosts = []string{
	"ytimg.com",
	"youtube.com",
	"vimeocdn.com",
}

// CandidateIsVideoThumbnail reports the deterministic text/thumbnail rejection
// for a person portrait slot. The visual verifier is still the authority for
// every other image; this catches the obvious title-card surface before it is
// downloaded or persisted.
func CandidateIsVideoThumbnail(candidate scriptpkg.SegmentAssetCandidate) bool {
	for _, raw := range []string{candidate.SourceURL, candidate.SourcePageURL, candidate.PreviewURL} {
		parsed, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || parsed.Host == "" {
			continue
		}
		host := strings.ToLower(parsed.Hostname())
		for _, domain := range videoThumbnailHosts {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return true
			}
		}
	}
	return false
}

// CandidateEligibleForSlot is the canonical semantic gate for an image slot.
// Both the PERSON entity lane and the scene-image lane use it; a caller that
// must certify the depicted identity passes requireVisualIdentity=true. It never
// infers a verdict from discovery metadata alone.
func CandidateEligibleForSlot(candidate scriptpkg.SegmentAssetCandidate, requireVisualIdentity bool) bool {
	if !strings.EqualFold(strings.TrimSpace(candidate.SemanticStatus), scriptpkg.CandidateSemanticAccepted) {
		return false
	}
	if CandidateHasWatermark(candidate) {
		return false
	}
	if requireVisualIdentity && CandidateIsVideoThumbnail(candidate) {
		return false
	}
	return !requireVisualIdentity || ReusablePersonImageVerdict(candidate)
}

// OverlayPinCandidateEligible applies the same admission predicate to an
// explicit overlay_images pin. A pin already carries verified bytes (the
// caller probes the SHA and local path), but that says nothing about the
// provenance of the source: an Alamy preview or a document thumbnail must not
// bypass the gate just because it was named explicitly (R61-07).
func OverlayPinCandidateEligible(pin scriptpkg.OverlayImageAsset) (bool, string) {
	candidate := scriptpkg.SegmentAssetCandidate{
		AssetID:        strings.TrimSpace(pin.AssetID),
		LocalPath:      strings.TrimSpace(pin.LocalPath),
		ContentSHA256:  strings.TrimSpace(pin.SHA256),
		MIMEType:       strings.TrimSpace(pin.MIMEType),
		SemanticStatus: scriptpkg.CandidateSemanticAccepted,
	}
	if CandidateHasWatermark(candidate) {
		return false, "WATERMARK"
	}
	// Pins often carry only an asset id and a local file, with no source URL
	// for the host precheck to inspect. Keep the same stock-preview veto on
	// those identity strings instead of creating a pin-only exemption.
	lower := strings.ToLower(strings.TrimSpace(pin.AssetID) + " " + strings.TrimSpace(pin.LocalPath))
	for _, marker := range []string{"alamy", "shutterstock", "istockphoto", "gettyimages", "dreamstime", "123rf", "depositphotos"} {
		if strings.Contains(lower, marker) {
			return false, "WATERMARK"
		}
	}
	if candidateHasDocumentSurface(candidate.LocalPath) {
		return false, "DOCUMENT_THUMBNAIL"
	}
	if strings.TrimSpace(pin.SHA256) == "" || strings.TrimSpace(pin.LocalPath) == "" {
		return false, "UNKNOWN_VERDICT"
	}
	return true, ""
}

func candidateHasDocumentSurface(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	for _, marker := range []string{".pdf", ".djvu", ".svg"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// watermarkHosts are the stock-agency domains whose public URLs normally
// serve comp/preview images with a visible watermark. The deterministic gate
// rejects them before acquisition; the visual verifier's HasWatermark flag is
// the second layer for every other host.
var watermarkHosts = []string{
	"gettyimages.com",
	"istockphoto.com",
	"shutterstock.com",
	"alamy.com",
	"dreamstime.com",
	"123rf.com",
	"depositphotos.com",
	"stock.adobe.com",
}

// CandidateHasWatermark reports whether the candidate carries a watermark
// verdict or is served from a known watermarked stock-preview surface. It is a
// pure, deterministic predicate: it never downloads pixels and never guesses
// identity.
func CandidateHasWatermark(candidate scriptpkg.SegmentAssetCandidate) bool {
	if candidate.HasWatermark {
		return true
	}
	reason := strings.ToLower(strings.TrimSpace(candidate.WatermarkReason + " " + candidate.QualityReason + " " + candidate.LifecycleFailureReason))
	if strings.Contains(reason, "watermark") {
		return true
	}
	for _, raw := range []string{candidate.SourceURL, candidate.SourcePageURL, candidate.PreviewURL} {
		parsed, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || parsed.Host == "" {
			continue
		}
		host := strings.ToLower(parsed.Hostname())
		for _, domain := range watermarkHosts {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return true
			}
		}
		path := strings.ToLower(parsed.Path)
		if strings.Contains(path, "watermark") || strings.Contains(path, "/comp/") || strings.Contains(path, "comp-") {
			return true
		}
	}
	return false
}

// FilterVerifiedPersonImageCandidates is the fail-closed boundary for a
// person-identity search. Discovery metadata and a successful image download
// are not evidence that the pixels depict the requested person.
func FilterVerifiedPersonImageCandidates(candidates []scriptpkg.SegmentAssetCandidate) []scriptpkg.SegmentAssetCandidate {
	out := make([]scriptpkg.SegmentAssetCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if CandidateEligibleForSlot(candidate, true) {
			out = append(out, candidate)
		}
	}
	return out
}

// AllCandidatesHaveReusableVerdict reports whether every candidate already
// carries a definitive pixel verdict, so the caller can skip the download and
// the VLM pass entirely.
func AllCandidatesHaveReusableVerdict(candidates []scriptpkg.SegmentAssetCandidate) bool {
	if len(candidates) == 0 {
		return true
	}
	for _, candidate := range candidates {
		if !ReusablePersonImageVerdict(candidate) {
			return false
		}
	}
	return true
}
