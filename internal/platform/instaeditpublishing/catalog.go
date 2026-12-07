package instaeditpublishing

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MasterCatalogClient reads the catalog that the Velox Master will use to
// accept the final-job delivery plan. PipelineGen must resolve names against
// this view so it cannot select a destination absent from the Master.
type MasterCatalogClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func NewMasterCatalogClient(baseURL, token string) (*MasterCatalogClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	token = strings.TrimSpace(token)
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") || token == "" {
		return nil, fmt.Errorf("Master publishing catalog URL and bearer token are required")
	}
	return &MasterCatalogClient{baseURL: baseURL, token: token, http: &http.Client{Timeout: 30 * time.Second}}, nil
}

func (c *MasterCatalogClient) ResolveDestinationID(ctx context.Context, workspaceID int64, platform, channelName string) (string, error) {
	if c == nil || c.http == nil || workspaceID <= 0 || strings.TrimSpace(channelName) == "" {
		return "", fmt.Errorf("Master publishing catalog requires workspace and channel name")
	}
	if platform != "" && !strings.EqualFold(strings.TrimSpace(platform), "youtube") {
		return "", fmt.Errorf("Master publishing catalog does not serve platform %q", platform)
	}
	endpoint := c.baseURL + "/api/v1/social/channels?workspace_id=" + url.QueryEscape(fmt.Sprint(workspaceID)) + "&platform=youtube"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("build Master publishing catalog request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("read Master publishing catalog: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return "", fmt.Errorf("Master publishing catalog returned HTTP %d", resp.StatusCode)
	}
	var catalog struct {
		WorkspaceID int64 `json:"workspace_id"`
		Channels    []struct {
			DestinationID string `json:"destination_id"`
			ChannelName   string `json:"channel_name"`
			Platform      string `json:"platform"`
			Status        string `json:"status"`
			CanPublish    bool   `json:"can_publish"`
		} `json:"channels"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&catalog); err != nil {
		return "", fmt.Errorf("decode Master publishing catalog: %w", err)
	}
	if catalog.WorkspaceID != workspaceID {
		return "", fmt.Errorf("Master publishing catalog returned workspace %d, want %d", catalog.WorkspaceID, workspaceID)
	}
	matches := make([]string, 0, 1)
	for _, channel := range catalog.Channels {
		if !strings.EqualFold(strings.TrimSpace(channel.ChannelName), strings.TrimSpace(channelName)) {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(channel.Platform), "youtube") {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(channel.Status), "active") || !channel.CanPublish || strings.TrimSpace(channel.DestinationID) == "" {
			continue
		}
		matches = append(matches, strings.TrimSpace(channel.DestinationID))
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("channel %q is not publishable in the Master catalog for workspace %d", channelName, workspaceID)
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("channel name %q matches %d Master destinations; select it by destination_id", channelName, len(matches))
	}
	return matches[0], nil
}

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
