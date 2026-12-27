package finaljob

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func FinalJobRenderLanguage(req contract.GenerateRequest, result *contract.GenerateResult) (string, error) {
	if len(req.Languages) > 1 {
		return "", fmt.Errorf("final_job requires one output language per plan; got %d targets", len(req.Languages))
	}
	var target contract.Language
	if len(req.Languages) == 1 {
		target = req.Languages[0]
	}
	var candidates []contract.Language
	if result != nil {
		for _, rendered := range result.LocalizedRenders {
			if !LocalizedRenderIsCertifiedClip(rendered) {
				continue
			}
			candidates = append(candidates, rendered.Language)
		}
	}
	resolved, err := renderunits.ResolveOutputLanguage(target, req.SourceLanguage, candidates)
	if err != nil {
		return "", fmt.Errorf("no unambiguous final-job render language: %w", err)
	}
	return strings.TrimSpace(string(resolved)), nil
}

// certifiedLocalizedRendersForScene returns the certified renders of one scene
// for one language. A render is certified only when its published MP4 identity
// is complete (drive file id + 64-char SHA256 + positive duration): the runtime
// copies those bytes by identity and never re-renders them here.
func certifiedLocalizedRendersForScene(result *contract.GenerateResult, SceneID, language string) []contract.LocalizedRenderResult {
	if result == nil {
		return nil
	}
	var out []contract.LocalizedRenderResult
	for _, rendered := range result.LocalizedRenders {
		if !strings.EqualFold(strings.TrimSpace(rendered.SceneID), SceneID) {
			continue
		}
		if language != "" && !strings.EqualFold(strings.TrimSpace(string(rendered.Language)), language) {
			continue
		}
		if !LocalizedRenderIsCertifiedClip(rendered) {
			continue
		}
		out = append(out, rendered)
	}
	return out
}

// CertifiedLocalizedRenderForClip is the fixed-media projection: one certified
// render for the exact (scene, clip, language) unit, or none.
func CertifiedLocalizedRenderForClip(result *contract.GenerateResult, SceneID, clipID, language string) (contract.LocalizedRenderResult, bool) {
	if result == nil || strings.TrimSpace(clipID) == "" {
		return contract.LocalizedRenderResult{}, false
	}
	for _, rendered := range certifiedLocalizedRendersForScene(result, SceneID, language) {
		if strings.EqualFold(strings.TrimSpace(rendered.ClipID), strings.TrimSpace(clipID)) {
			return rendered, true
		}
	}
	return contract.LocalizedRenderResult{}, false
}

// CertifiedLocalizedRenderForPlacement resolves the certified render of one
// exact timeline placement: scene + clip + language + placement index +
// source window. It never falls back to the first render of the same clip.
// A placement whose stored window is empty (legacy render without window
// metadata) matches only when the caller requests the whole-source window
// (sourceInUS == 0 and sourceOutUS == 0).
func CertifiedLocalizedRenderForPlacement(result *contract.GenerateResult, SceneID, clipID, language string, placementIndex int, sourceInUS, sourceOutUS int64) (contract.LocalizedRenderResult, bool) {
	if result == nil || strings.TrimSpace(clipID) == "" {
		return contract.LocalizedRenderResult{}, false
	}
	for _, rendered := range certifiedLocalizedRendersForScene(result, SceneID, language) {
		if !strings.EqualFold(strings.TrimSpace(rendered.ClipID), strings.TrimSpace(clipID)) {
			continue
		}
		if rendered.PlacementIndex != placementIndex {
			continue
		}
		rIn, rOut := rendered.SourceInUS, rendered.SourceOutUS
		if rIn == 0 && rOut == 0 {
			// Legacy result: no window metadata means whole-source render.
			if sourceInUS != 0 || sourceOutUS != 0 {
				continue
			}
			return rendered, true
		}
		if rIn == sourceInUS && rOut == sourceOutUS {
			return rendered, true
		}
	}
	return contract.LocalizedRenderResult{}, false
}

// CertifiedLocalizedRenderForUniqueWholeClip is the compatibility lookup for
// older render records that predate placement metadata. It is safe only when
// the source clip occurs exactly once in the scene and the record describes a
// whole-source render. Repeated placements must use the exact placement key
// above so an artifact for one cut can never be bound to another cut.
func CertifiedLocalizedRenderForUniqueWholeClip(result *contract.GenerateResult, SceneID, clipID, language string) (contract.LocalizedRenderResult, bool) {
	if result == nil || strings.TrimSpace(clipID) == "" {
		return contract.LocalizedRenderResult{}, false
	}
	var match contract.LocalizedRenderResult
	count := 0
	for _, rendered := range certifiedLocalizedRendersForScene(result, SceneID, language) {
		if !strings.EqualFold(strings.TrimSpace(rendered.ClipID), strings.TrimSpace(clipID)) {
			continue
		}
		if rendered.PlacementIndex != 0 || rendered.SourceInUS != 0 || rendered.SourceOutUS != 0 {
			continue
		}
		match = rendered
		count++
	}
	return match, count == 1
}

func LocalizedRenderIsCertifiedClip(rendered contract.LocalizedRenderResult) bool {
	if len(strings.TrimSpace(rendered.SHA256)) != 64 || rendered.DurationMS <= 0 {
		return false
	}
	if !finalJobRenderedCertificateCoherent(rendered) {
		return false
	}
	if !FinalJobObjectStoreConfigured() {
		return strings.TrimSpace(rendered.DriveFileID) != ""
	}
	// Objectstore mode: a local path is a convenience, not the certificate.
	// A render that stayed in the shared store is certified by its immutable
	// storage key/URL plus the byte size the render boundary measured.
	if strings.TrimSpace(rendered.LocalPath) != "" {
		return true
	}
	if rendered.SizeBytes <= 0 {
		return false
	}
	return strings.TrimSpace(rendered.StorageKey) != "" || strings.TrimSpace(rendered.ArtifactURL) != ""
}

// clipSceneRuntimeAsset builds the runtime asset reference of a clip-only scene
// from its certified localized render. A scene without a certified render — or
// a scene that produced more than one — fails closed: the clip-only contract is
// "send the clip this pipeline produced", so there is no fallback to the
// unmodified source clip. The payload builder may repeat this certified visual
// to fill the longer canonical narration duration.
func clipSceneRuntimeAsset(ctx context.Context, resolver FinalJobAssetResolver, result *contract.GenerateResult, renderLanguage string, renderLanguageErr error, SceneID string) (map[string]any, int64, error) {
	if renderLanguageErr != nil {
		return nil, 0, fmt.Errorf("final_job clip-only scene %q: %w", SceneID, renderLanguageErr)
	}
	rendered := certifiedLocalizedRendersForScene(result, SceneID, renderLanguage)
	if len(rendered) == 0 {
		rejections := DiagnoseLocalizedRenders(result, SceneID, renderLanguage)
		if len(rejections) == 0 {
			return nil, 0, fmt.Errorf("final_job clip-only scene %q has no certified rendered clip for language %q and no render record to diagnose: refusing to hand the unmodified source clip to the runtime", SceneID, renderLanguage)
		}
		parts := make([]string, 0, len(rejections))
		for _, rejection := range rejections {
			parts = append(parts, rejection.String())
		}
		return nil, 0, fmt.Errorf("final_job clip-only scene %q has no certified rendered clip for language %q (rejected render records: %s): refusing to hand the unmodified source clip to the runtime",
			SceneID, renderLanguage, strings.Join(parts, "; "))
	}
	if len(rendered) > 1 {
		return nil, 0, fmt.Errorf("final_job clip-only scene %q has %d certified rendered clips for language %q: a clip-only final job sends exactly one rendered clip per scene", SceneID, len(rendered), renderLanguage)
	}
	return RenderedClipAssetRef(ctx, resolver, rendered[0], SceneID)
}

// finalJobFixedClipDurationToleranceMS absorbs the container padding a
// subtitle render necessarily adds: AAC packets and H.264 frame boundaries
// round a track to a frame/packet length, so a certified render is never
// byte-exactly the requested millisecond window.
const finalJobFixedClipDurationToleranceMS = 50

// resolveFinalJobFixedMediaAsset uses a localized subtitle render only for the
// exact fixed-media clip and language. The output is still one complete clip;
// source duration is retained in the final timeline and stock never reaches
// this path.
//
// requestedDurationMS is the playback window the scene actually asks for (the
// fixed-playback source window, or the post-segment clip duration); 0 means
// "the complete physical clip". The duration assertion compares the render
// against THAT window, never against the catalog's whole-asset duration_ms:
// the catalog value is a rounded estimate (106000ms for a 105541ms file), so
// asserting against it rejected every honest subtitle render of a trimmed
// clip (ticket 33, carte v2f).
func resolveFinalJobFixedMediaAsset(ctx context.Context, resolver FinalJobAssetResolver, result *contract.GenerateResult, SceneID, clipID, renderLanguage string, requestedDurationMS int64) (map[string]any, error) {
	return resolveFinalJobFixedMediaAssetForPlacement(ctx, resolver, result, SceneID, clipID, renderLanguage, 0, 0, 0, requestedDurationMS)
}

// resolveFinalJobFixedMediaAssetForPlacement resolves the certified render of
// the exact placement (index + source window). When the window is non-zero the
// placement variant must match; the legacy 6-arg helper keeps the original
// whole-source lookup for callers without placement metadata.
func resolveFinalJobFixedMediaAssetForPlacement(ctx context.Context, resolver FinalJobAssetResolver, result *contract.GenerateResult, SceneID, clipID, renderLanguage string, placementIndex int, sourceInMS, sourceOutMS, requestedDurationMS int64) (map[string]any, error) {
	source, err := resolveFinalJobAsset(ctx, resolver, clipID)
	if err != nil {
		return nil, err
	}
	sourceDurationMS := finalJobInt64(source["duration_ms"])
	if renderLanguage == "" {
		return source, nil
	}
	var rendered contract.LocalizedRenderResult
	var ok bool
	if placementIndex > 0 || sourceInMS > 0 || sourceOutMS > 0 {
		rendered, ok = CertifiedLocalizedRenderForPlacement(result, SceneID, clipID, renderLanguage, placementIndex, sourceInMS*1000, sourceOutMS*1000)
		if !ok && placementIndex == 0 && sourceInMS == 0 && sourceOutMS > 0 && sourceDurationMS > 0 {
			// A whole-source localized render recorded with zero window metadata
			// (SourceInUS=0, SourceOutUS=0) is still the exact render for [0, sourceDurationMS)
			// when its physical duration matches the requested whole-clip window.
			delta := sourceOutMS - sourceDurationMS
			if delta >= -finalJobFixedClipDurationToleranceMS && delta <= finalJobFixedClipDurationToleranceMS {
				if whole, wok := CertifiedLocalizedRenderForUniqueWholeClip(result, SceneID, clipID, renderLanguage); wok {
					rendered = whole
					ok = true
				}
			}
		}
		if !ok {
			// No render for this exact placement/window: never reuse another
			// placement's artifact, fall back to the source clip instead.
			return source, nil
		}
	} else {
		rendered, ok = CertifiedLocalizedRenderForClip(result, SceneID, clipID, renderLanguage)
		if !ok {
			return source, nil
		}
	}
	// The requested window is authoritative. The catalog duration is only a
	// last resort for callers that carry no window at all (a complete-clip
	// fixed section); it is an uncertified estimate and never overrides a
	// measured window.
	expectedDurationMS := requestedDurationMS
	if expectedDurationMS <= 0 {
		expectedDurationMS = sourceDurationMS
	}
	if expectedDurationMS <= 0 {
		return nil, fmt.Errorf("final_job fixed clip %q has no certified source duration and no requested playback window", clipID)
	}
	asset, renderedDurationMS, err := RenderedClipAssetRef(ctx, resolver, rendered, SceneID)
	if err != nil {
		return nil, err
	}
	// Reject a render that actually shortened or extended the requested
	// window. The comparison target is the requested/probed window, so
	// container rounding cannot masquerade as a trim.
	delta := renderedDurationMS - expectedDurationMS
	if delta < -finalJobFixedClipDurationToleranceMS || delta > finalJobFixedClipDurationToleranceMS {
		hint := ""
		if expectedDurationMS == sourceDurationMS {
			hint = "; full-clip window changed by the render"
		}
		return nil, fmt.Errorf("final_job localized fixed clip %q changed the requested %dms window to %dms (source=%dms, delta %+dms, tolerance ±%dms); refusing a trimmed or extended subtitle render%s",
			clipID, expectedDurationMS, renderedDurationMS, sourceDurationMS, delta, finalJobFixedClipDurationToleranceMS, hint)
	}
	// The certified render's own probed duration is what the timeline must
	// use: it describes the bytes being copied, not the catalog estimate.
	asset["duration_ms"] = renderedDurationMS
	return asset, nil
}

// RenderedClipAssetRef projects a certified localized render into the runtime
// asset reference the remote scene copies. The key set matches the reference
// ResolveFinalJobAsset produces, so the remote sees one asset shape regardless
// of whether the bytes came from the media library or from this render lane.
func RenderedClipAssetRef(ctx context.Context, resolver FinalJobAssetResolver, rendered contract.LocalizedRenderResult, SceneID string) (map[string]any, int64, error) {
	if !FinalJobObjectStoreConfigured() {
		driveID := strings.TrimSpace(rendered.DriveFileID)
		if driveID == "" || len(strings.TrimSpace(rendered.SHA256)) != 64 || rendered.DurationMS <= 0 {
			return nil, 0, fmt.Errorf("final_job scene %q rendered clip %q is not certified", SceneID, rendered.AssetID)
		}
		size, err := resolver.FinalJobPublishedFileSize(ctx, driveID)
		if err != nil {
			return nil, 0, err
		}
		AssetID := firstFinalJobValue(rendered.AssetID, driveID)
		return finalJobRenderedCertification(map[string]any{"asset_id": AssetID, "drive_file_id": driveID, "url": driveFileWebLink(driveID),
			"sha256": strings.TrimSpace(rendered.SHA256), "size_bytes": size, "duration_ms": rendered.DurationMS}, rendered), rendered.DurationMS, nil
	}
	sha := strings.ToLower(strings.TrimSpace(rendered.SHA256))
	storageKey := strings.ToLower(strings.TrimSpace(rendered.StorageKey))
	if len(sha) != 64 || rendered.DurationMS <= 0 {
		return nil, 0, fmt.Errorf("final_job scene %q rendered clip %q is not a certified MP4 (64-char SHA256 and positive duration required)", SceneID, rendered.AssetID)
	}
	if storageKey == "" {
		storageKey = sha
	}
	if storageKey != sha {
		return nil, 0, fmt.Errorf("final_job scene %q rendered clip %q has storage key %q, want its SHA-256", SceneID, rendered.AssetID, storageKey)
	}
	size := rendered.SizeBytes
	localPath := strings.TrimSpace(rendered.LocalPath)
	if localPath != "" {
		// A legacy checkpoint can carry a shared path that now holds a
		// different variant of the same clip. Only bytes matching the
		// certified identity may be published; otherwise recover the
		// original certified object instead of relabeling the wrong bytes.
		localSHA, localSize, err := digest.SHA256File(localPath)
		verified := err == nil && strings.EqualFold(localSHA, sha) && (size <= 0 || localSize == size)
		if err != nil && !os.IsNotExist(err) {
			return nil, 0, fmt.Errorf("final_job scene %q rendered clip %q: hash local render: %w", SceneID, rendered.AssetID, err)
		}
		if !verified {
			recovered, remove, recErr := recoverFinalJobRenderedClipObject(ctx, sha, size)
			if recErr != nil {
				return nil, 0, fmt.Errorf("final_job scene %q rendered clip %q: local file %q does not match certified sha256 %s; recover original object: %w", SceneID, rendered.AssetID, localPath, sha, recErr)
			}
			defer remove()
			localPath = recovered
		}
		// A localized render may carry the x264 1/12288 track timebase. The
		// remote final-job packet-copy lane cannot mix it with the 1/90000
		// stock/intro sources, so rewrite the container timescale before the
		// bytes become a final-job asset. The SHA-256/size therefore describe
		// the normalized file, not the render certificate's original bytes.
		localSHA, localSize, _, err = canonicalizeFinalJobRenderedClipTimeBase(ctx, localPath)
		if err != nil {
			return nil, 0, fmt.Errorf("final_job scene %q rendered clip %q: %w", SceneID, rendered.AssetID, err)
		}
		// The Producer still owns the bytes: publish them once and use the
		// returned reference. Publish already verified the object it
		// uploaded, so asking for a second signature/HEAD here was a
		// duplicate round-trip on every clip.
		asset, err := PublishFinalJobLocalObjectVerified(ctx, rendered.AssetID, localPath, localSHA, localSize)
		if err != nil {
			return nil, 0, fmt.Errorf("publish final_job scene %q rendered clip to Objectstore: %w", SceneID, err)
		}
		asset["duration_ms"] = rendered.DurationMS
		return finalJobRenderedCertification(asset, rendered), rendered.DurationMS, nil
	}
	// Remote-only: RenderingGen certified the upload (storage key,
	// SHA-256, size) and the bytes never came back to the Producer. Sign
	// that identity directly; there is no local file to verify and no
	// reason to download one.
	if size <= 0 {
		return nil, 0, fmt.Errorf("final_job scene %q rendered clip %q is remote-only but carries no certified size", SceneID, rendered.AssetID)
	}
	if strings.TrimSpace(rendered.ArtifactURL) == "" && strings.TrimSpace(rendered.StorageKey) == "" {
		return nil, 0, fmt.Errorf("final_job scene %q rendered clip %q has no certified locator", SceneID, rendered.AssetID)
	}
	// The render certificate proves the bytes were uploaded once; the
	// handoff's single bounded census
	// (VerifyFinalJobRuntimeAssetAvailability) re-checks every non-stock
	// runtime asset once before submit, so signing here stays HEAD-free.
	asset, err := signCertifiedFinalJobObject(storageKey, sha, size)
	if err != nil {
		return nil, 0, err
	}
	asset["duration_ms"] = rendered.DurationMS
	return finalJobRenderedCertification(asset, rendered), rendered.DurationMS, nil
}

// recoverFinalJobRenderedClipObject downloads a certified objectstore clip to
// a private temporary file and verifies its exact bytes. It is the recovery
// path for legacy checkpoints whose shared local path now belongs to another
// variant; the source path is never overwritten.
func recoverFinalJobRenderedClipObject(ctx context.Context, sha string, size int64) (string, func(), error) {
	if len(sha) != 64 || size <= 0 {
		return "", nil, fmt.Errorf("certified object identity is incomplete")
	}
	storeURL := strings.TrimRight(finalJobPrivateObjectStoreURL(), "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, storeURL+"/objects/"+sha, nil)
	if err != nil {
		return "", nil, fmt.Errorf("build Objectstore recovery request: %w", err)
	}
	if token := strings.TrimSpace(os.Getenv("OBJECTSTORE_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := finalJobObjectStoreUploadClient.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("fetch Objectstore object %s: %w", sha, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("Objectstore object %s unavailable (GET returned %d)", sha, resp.StatusCode)
	}
	tmp, err := os.CreateTemp("", "final-job-rendered-recover-*.mp4")
	if err != nil {
		return "", nil, fmt.Errorf("create recovery file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }
	written, copyErr := io.Copy(tmp, io.LimitReader(resp.Body, size+1))
	syncErr := tmp.Sync()
	closeErr := tmp.Close()
	if copyErr != nil || syncErr != nil || closeErr != nil {
		cleanup()
		return "", nil, fmt.Errorf("write recovery file: copy=%v sync=%v close=%v", copyErr, syncErr, closeErr)
	}
	if written != size {
		cleanup()
		return "", nil, fmt.Errorf("recovered object %s size %d, want %d", sha, written, size)
	}
	actualSHA, actualSize, err := digest.SHA256File(tmpPath)
	if err != nil || actualSize != size || !strings.EqualFold(actualSHA, sha) {
		cleanup()
		return "", nil, fmt.Errorf("recovered object %s failed verification (sha=%s size=%d)", sha, actualSHA, actualSize)
	}
	return tmpPath, cleanup, nil
}

// finalJobRenderedCertificateCoherent rejects a positive frame count and
// duration pair that disagree by more than one output frame (plus 1ms of
// container rounding). It keeps duration and frame count on the same temporal
// base instead of ever promoting a 14s / 168-frame tuple.
func finalJobRenderedCertificateCoherent(rendered contract.LocalizedRenderResult) bool {
	if rendered.FrameCount <= 0 || rendered.DurationUS <= 0 {
		return true
	}
	fps := kernelmedia.DefaultAssemblyMediaContract().FPS
	if fps.Num <= 0 || fps.Den <= 0 {
		return false
	}
	expected := kernelmedia.FrameDurationUSAtFPS(rendered.FrameCount, int64(fps.Num), int64(fps.Den))
	if expected <= 0 {
		return false
	}
	tolerance := kernelmedia.FrameDurationUSAtFPS(1, int64(fps.Num), int64(fps.Den)) + 1_000
	diff := rendered.DurationUS - expected
	if diff < 0 {
		diff = -diff
	}
	return diff <= tolerance
}

// finalJobRenderedCertification projects the renderer's copy-readiness
// certificate onto the runtime asset the remote scene reads. Without it the
// final-job prepare lane can only learn an artifact's avcC and frame window by
// downloading and probing it, so a scene-sized clip.render output — the exact
// fragment the assembler needs — was always re-cut instead of reused.
//
// The projection is fail-closed: an artifact is only described as a certified
// fragment when the renderer certified the video-only assembly profile, its
// copy eligibility and its exact frame window. Anything less leaves the asset
// untouched and the prepare lane takes its normal course.
func finalJobRenderedCertification(asset map[string]any, rendered contract.LocalizedRenderResult) map[string]any {
	if asset == nil {
		return asset
	}
	extradata := strings.ToLower(strings.TrimSpace(rendered.ExtradataSHA256))
	if rendered.ProfileID != kernelmedia.OverlayVideoOnlyProfileID ||
		!rendered.CopyEligible || !rendered.FirstFrameKeyframe || !rendered.ClosedGOP ||
		rendered.FrameCount <= 0 || rendered.DurationUS <= 0 ||
		!finalJobRenderedCertificateCoherent(rendered) ||
		!kernelmedia.IsCertifiedVideoExtradata(extradata) {
		return asset
	}
	delivery := kernelmedia.DefaultAssemblyMediaContract()
	asset["source_in_us"] = int64(0)
	asset["frame_count"] = rendered.FrameCount
	asset["duration_us"] = rendered.DurationUS
	asset["profile_id"] = rendered.ProfileID
	asset["extradata_sha256"] = extradata
	asset["copy_eligible"] = true
	asset["first_frame_keyframe"] = true
	asset["closed_gop"] = true
	// The V3 profile certifies the geometry and frame rate, and the renderer
	// refuses an artifact that does not match them; they are the profile's
	// facts, not a second measurement taken here.
	asset["width"], asset["height"] = delivery.Width, delivery.Height
	asset["fps_num"], asset["fps_den"] = delivery.FPS.Num, delivery.FPS.Den
	return asset
}

// LocalizedRenderRejection explains why one render record cannot certify a
// clip-only scene. It is diagnostic only: selection still uses the strict
// certified helpers above, never this reason list.
type LocalizedRenderRejection struct {
	Code     string `json:"code"`
	SceneID  string `json:"scene_id"`
	ClipID   string `json:"clip_id,omitempty"`
	Language string `json:"language,omitempty"`
	Detail   string `json:"detail"`
}

func (r LocalizedRenderRejection) String() string {
	return fmt.Sprintf("%s(clip=%q lang=%q): %s", r.Code, r.ClipID, r.Language, r.Detail)
}

// DiagnoseLocalizedRenders reports every concrete reason a render of this
// scene/language was rejected. An empty list with no certified render means
// no render was ever recorded; a populated list distinguishes language,
// identity and certificate faults instead of the old single "no clip" line.
func DiagnoseLocalizedRenders(result *contract.GenerateResult, sceneID, language string) []LocalizedRenderRejection {
	if result == nil {
		return nil
	}
	var out []LocalizedRenderRejection
	for _, rendered := range result.LocalizedRenders {
		if !strings.EqualFold(strings.TrimSpace(rendered.SceneID), sceneID) {
			continue
		}
		base := LocalizedRenderRejection{
			SceneID: sceneID, ClipID: strings.TrimSpace(rendered.ClipID),
			Language: strings.TrimSpace(string(rendered.Language)),
		}
		if language != "" && !strings.EqualFold(base.Language, language) {
			base.Code = "language_mismatch"
			base.Detail = fmt.Sprintf("recorded %q, requested %q", base.Language, language)
			out = append(out, base)
			continue
		}
		switch {
		case len(strings.TrimSpace(rendered.SHA256)) != 64:
			base.Code, base.Detail = "sha256_missing", "render has no 64-character digest"
		case rendered.DurationMS <= 0:
			base.Code, base.Detail = "duration_missing", "render has no positive duration"
		case !finalJobRenderedCertificateCoherent(rendered):
			base.Code, base.Detail = "certificate_incoherent", "render identity fields disagree"
		case !FinalJobObjectStoreConfigured() && strings.TrimSpace(rendered.DriveFileID) == "":
			base.Code, base.Detail = "drive_identity_missing", "render has no Drive file id"
		case FinalJobObjectStoreConfigured() && strings.TrimSpace(rendered.LocalPath) == "" && rendered.SizeBytes <= 0 &&
			strings.TrimSpace(rendered.StorageKey) == "" && strings.TrimSpace(rendered.ArtifactURL) == "":
			base.Code, base.Detail = "object_identity_missing", "render has neither local bytes nor an immutable storage identity"
		default:
			continue
		}
		out = append(out, base)
	}
	return out
}
