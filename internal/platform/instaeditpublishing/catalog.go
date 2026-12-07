package instaeditpublishing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// ResolveDestinationID maps a human channel selection to the opaque external
// destination id a Velox delivery plan resolves.
//
// This is deliberately a READ of the same catalog PublishYouTube uses. The
// direct publishing path posts through InstaEdit and never needs the opaque id,
// while a Master-delivered composite names the destination and never sees the
// OAuth account. Resolving here is what lets one payload select a channel by
// name and still produce a delivery plan the Master can act on.
//
// Resolution refuses to guess: an unknown, inactive, unpublished or
// destination-less channel is an error, and so is a name two accounts share —
// publishing to the wrong channel is not recoverable after the fact.
func (c *Client) ResolveDestinationID(ctx context.Context, workspaceID int64, platform, channelName string) (string, error) {
	if c == nil {
		return "", fmt.Errorf("InstaEdit publishing client is nil")
	}
	if workspaceID <= 0 {
		return "", fmt.Errorf("publishing workspace_id is required")
	}
	if workspaceID != c.cfg.WorkspaceID {
		return "", fmt.Errorf("publishing workspace_id %d does not match the configured workspace %d", workspaceID, c.cfg.WorkspaceID)
	}
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "", "youtube":
	default:
		return "", fmt.Errorf("publishing catalog does not serve platform %q (supported: youtube)", platform)
	}
	name := strings.TrimSpace(channelName)
	if name == "" {
		return "", fmt.Errorf("channel_name is required")
	}

	path := fmt.Sprintf("/api/v1/publishing/targets?workspace_id=%d", workspaceID)
	data, err := c.do(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return "", fmt.Errorf("read InstaEdit publishing targets: %w", err)
	}
	var response targetsResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return "", fmt.Errorf("decode InstaEdit publishing targets: %w", err)
	}

	matches := make([]*channelTarget, 0, 1)
	for i := range response.Channels {
		channel := &response.Channels[i]
		if strings.EqualFold(strings.TrimSpace(channel.ChannelName), name) {
			matches = append(matches, channel)
		}
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("channel %q is not in the publishing catalog of workspace %d", name, workspaceID)
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("channel name %q matches %d accounts in workspace %d; select it by destination_id instead", name, len(matches), workspaceID)
	}

	target := matches[0]
	if !strings.EqualFold(strings.TrimSpace(target.Status), "active") {
		return "", fmt.Errorf("channel %q is not active (status=%q)", name, target.Status)
	}
	if target.IsPublishable != nil && !*target.IsPublishable {
		return "", fmt.Errorf("channel %q is not publishable", name)
	}
	destinationID := target.veloxDestinationID()
	if destinationID == "" {
		return "", fmt.Errorf("channel %q has no Velox external destination, so the Master cannot deliver to it", name)
	}
	return destinationID, nil
}
