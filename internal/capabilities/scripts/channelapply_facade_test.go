package scriptgeneration

import (
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/channelprofile"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/channelapply"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func channelWantsSubtitles(s *channelprofile.SubtitlesProfile) bool {
	return channelapply.ChannelWantsSubtitles(s)
}
func audioRunsLayers(req *contract.GenerateRequest) bool { return channelapply.AudioRunsLayers(req) }
func overlayBackgroundSelectionIsBlank(spec *scriptpkg.OverlayBackgroundSpec) bool {
	return channelapply.OverlayBackgroundSelectionIsBlank(spec)
}
func clipOnlySingleClipID(req *contract.GenerateRequest) string {
	return channelapply.ClipOnlySingleClipID(req)
}

const (
	videoBackgroundModeAsset   = channelapply.VideoBackgroundModeAsset
	overlayBackgroundPlateKind = channelapply.OverlayBackgroundPlateKind
)
