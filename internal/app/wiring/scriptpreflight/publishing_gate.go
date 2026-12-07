package scriptpreflight

// publishing_gate.go adapts the Master's unified social catalog (the same
// catalog the remote final-job handoff resolves a payload's channel_name with)
// to the narrow port POST /api/script/preflight consumes.
//
// Why an adapter instead of a second catalog read: two views of the same OAuth
// accounts is the divergence that made a render job pick a channel the direct
// publish path blocks. The preflight resolves the name through the exact reader
// the delivery plan uses, and the script capability stays free of the Master's
// transport types.

import (
	"context"

	scriptapi "github.com/Marcuss-ops/PipelineGen/internal/capabilities/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/veloxsocial"
)

// PublishingChannelReader is the one catalog read the gate needs.
type PublishingChannelReader interface {
	ResolveChannel(ctx context.Context, workspaceID int64, platform, channelName string) (veloxsocial.Channel, error)
}

// scriptPublishingPreflightGate projects a resolved catalog row onto the facts
// the preflight reports.
type scriptPublishingPreflightGate struct {
	reader PublishingChannelReader
}

// NewScriptPublishingPreflightGate returns nil when no catalog is wired, so the
// caller leaves the port unset and the route reports a payload that relies on
// name resolution as unverified instead of a false green.
func NewScriptPublishingPreflightGate(reader PublishingChannelReader) scriptapi.PublishingTargetPreflightReader {
	if reader == nil {
		return nil
	}
	return scriptPublishingPreflightGate{reader: reader}
}

func (g scriptPublishingPreflightGate) PreflightPublishingTarget(ctx context.Context, workspaceID int64, platform, channelName string) (scriptapi.PublishingTargetPreflightFact, error) {
	channel, err := g.reader.ResolveChannel(ctx, workspaceID, platform, channelName)
	if err != nil {
		return scriptapi.PublishingTargetPreflightFact{}, err
	}
	return scriptapi.PublishingTargetPreflightFact{
		DestinationID: channel.DestinationID,
		Publishable:   channel.Publishable,
		BlockReason:   channel.BlockReason,
	}, nil
}
