package finaljob

import (
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// FinalJobOverlayStreamWire transports the certified video-stream identity
// without inventing it. A V3 artifact was finalize-validated against the
// canonical timebase and avcC, so its canonical facts are safe to relay. Any
// other profile is a legacy source: it keeps its profile id but makes no
// canonical bitstream claim, and the fragment producer must normalize it.
// finalJobOverlayDuplicateIdentity reports whether the current row repeats an
// already-admitted entity visual in an overlapping window. The caller skips
// that row instead of failing the whole handoff: two planned occurrences of
// one identity are one visual, and the first row already replaces those
// frames with the same certified bytes.
func finalJobOverlayDuplicateIdentity(priorIDs []string, frames map[string]FinalJobFrameWindow, itemsByID map[string]capmodel.OverlayItem, current capmodel.OverlayItem, startFrame, endFrame int64) bool {
	if len(priorIDs) == 0 || len(frames) == 0 {
		return false
	}
	for _, priorID := range priorIDs {
		priorWindow, tracked := frames[priorID]
		if !tracked || startFrame >= priorWindow.End || priorWindow.Start >= endFrame {
			continue
		}
		prior, exists := itemsByID[strings.TrimSpace(priorID)]
		if exists && finalJobOverlayIdentity(prior) != "" && finalJobOverlayIdentity(prior) == finalJobOverlayIdentity(current) {
			return true
		}
	}
	return false
}

// finalJobOverlayIdentity is the identity join for duplicate collapse. It
// prefers the canonical entity id, then the stable entity id, and only then
// the type/name pair; an item without any identity never collapses.
func finalJobOverlayIdentity(item capmodel.OverlayItem) string {
	if ref := item.EntityRef; ref != nil {
		if canonical := strings.TrimSpace(ref.CanonicalEntityID); canonical != "" {
			return "canonical:" + canonical
		}
		if kind := strings.TrimSpace(ref.Type); kind != "" {
			if name := strings.TrimSpace(ref.Name); name != "" {
				return "entity:" + strings.ToLower(kind) + ":" + strings.ToLower(name)
			}
		}
	}
	if stable := strings.TrimSpace(item.EntityID); stable != "" {
		return "stable:" + stable
	}
	return ""
}

func FinalJobOverlayStreamWire(manifest *capmodel.OverlayManifest, artifact *contract.RenderArtifact) *kerneljob.OverlayStreamV1 {
	if artifact == nil {
		return nil
	}
	profileID := strings.TrimSpace(artifact.ProfileID)
	if profileID == "" {
		return nil
	}
	if manifest != nil && manifest.Stream != nil {
		declared := manifest.Stream
		// A declared stream is a CLAIM, not proof. Relay the certified facts
		// only when the manifest's claim matches the artifact's lane, names a
		// certified decoder configuration AND pairs that hash with the encoder
		// revision that produces it; otherwise downgrade to copy_ready=false
		// and do not transport an extradata/timebase that would invite a copy.
		//
		// Two lanes are certified: libx264 and fixed-GOP NVENC. A claim of
		// the NVENC avcC with the libx264 revision is exactly the mismatch this
		// check exists to catch, because the revision is part of the work/cache
		// identity even when the hash alone would look valid.
		if identity, certified := kernelmedia.CertifiedVideoIdentityFor(declared.ExtradataSHA256); certified &&
			strings.TrimSpace(declared.ProfileID) == profileID &&
			declared.ProfileID == kernelmedia.OverlayVideoOnlyAssemblyProfileID &&
			declared.TimeBaseNum == 1 && declared.TimeBaseDen == 90000 &&
			strings.EqualFold(strings.TrimSpace(declared.EncoderRevision), identity.EncoderRevision) {
			return &kerneljob.OverlayStreamV1{
				ProfileID: declared.ProfileID, ExtradataSHA256: identity.ExtradataSHA256,
				TimeBaseNum: declared.TimeBaseNum, TimeBaseDen: declared.TimeBaseDen,
				EncoderRevision: identity.EncoderRevision, CopyReady: true,
			}
		}
		return &kerneljob.OverlayStreamV1{ProfileID: profileID, CopyReady: false}
	}
	if profileID != kernelmedia.OverlayVideoOnlyAssemblyProfileID {
		return &kerneljob.OverlayStreamV1{ProfileID: profileID, CopyReady: false}
	}
	// No manifest stream means no measured claim: the only lane this code can
	// vouch for is the canonical one. An NVENC V3 artifact must declare its
	// stream (hash + revision) to be relayed as copy_ready; guessing the second
	// lane from the profile id alone would invite a copy of bytes nobody
	// certified.
	return &kerneljob.OverlayStreamV1{
		ProfileID: profileID, ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
		TimeBaseNum: 1, TimeBaseDen: 90000,
		EncoderRevision: kernelmedia.CanonicalVideoProfileRevision, CopyReady: true,
	}
}
