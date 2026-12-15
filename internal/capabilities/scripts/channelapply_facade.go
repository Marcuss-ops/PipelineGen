package scriptgeneration

// Re-exports for the channel-profile applier (scripts/channelapply).

import (
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/channelprofile"
	mediaregistry "github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/channelapply"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func ApplyChannelProfile(req *contract.GenerateRequest, p channelprofile.Profile) error {
	return channelapply.ApplyChannelProfile(req, p)
}

func applyOverlayBackgroundSelection(req *contract.GenerateRequest, policy mediaregistry.EditingAssetsPolicy, seed string) error {
	return channelapply.ApplyOverlayBackgroundSelection(req, policy, seed)
}
