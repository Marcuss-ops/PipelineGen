// Package veloxsocial reads the Velox Master's unified social catalog.
//
// A Master-orchestrated final job delivers through the Master's own delivery
// planner, so the destinations it can actually reach are the Master's catalog
// rows. Resolving a channel name against that catalog — instead of a second view
// of the same OAuth accounts — is what makes the render path and the direct
// publish path agree: a channel an operator can address with
// POST /api/v1/social/publish is exactly a channel a render job can deliver to.
//
//	GET /api/v1/social/channels?workspace_id=N&platform=youtube
//
// The call is M2M-authenticated and needs the social.channels.read scope. A
// deployment whose job credential lacks that scope gets a 403 naming the scope
// instead of a silent fallback to a different catalog, because two catalogs
// disagreeing is the failure this adapter exists to remove.
package veloxsocial

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	apiCallTimeout  = 30 * time.Second
	maxResponseBody = 8 << 20

	// destinationPrefix is how the Master names the local delivery destination
	// of a social channel (publishing.DestinationIDForExternal). A delivery
	// plan must carry that exact id: the Master hydrates the plan row by
	// destination id and strips the prefix only when it calls InstaEdit.
	destinationPrefix = "instaedit_"

	// catalogScope is the M2M scope GET /api/v1/social/channels requires.
	catalogScope = "social.channels.read"
)

// HTTPError is a non-2xx response from the Master.
type HTTPError struct {
	StatusCode int
	Message    string
}

func (e *HTTPError) Error() string {
	message := strings.TrimSpace(e.Message)
	if message == "" {
		message = http.StatusText(e.StatusCode)
	}
	if e.StatusCode == http.StatusForbidden && !strings.Contains(message, catalogScope) {
		message = fmt.Sprintf("%s (the job credential needs the %s scope)", message, catalogScope)
	}
	return fmt.Sprintf("Master returned HTTP %d: %s", e.StatusCode, message)
}

// Client resolves channel selections against the Master catalog.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewClient validates the Master endpoint and constructs an HTTP client.
func NewClient(baseURL, token string) (*Client, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	token = strings.TrimSpace(token)
	if baseURL == "" || token == "" {
		return nil, fmt.Errorf("Master social catalog requires a base URL and an M2M token")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, fmt.Errorf("invalid Master social catalog base URL")
	}
	return &Client{
		baseURL: baseURL,
		token:   token,
		http:    &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConns: 10, IdleConnTimeout: 90 * time.Second}},
	}, nil
}

// ResolveDestinationID maps a human channel selection to the opaque destination
// id the Master's delivery plan resolves.
//
// Resolution refuses to guess: an unknown, inactive, blocked or destination-less
// channel is an error, and so is a name two accounts share — publishing to the
// wrong channel is not recoverable after the fact.
func (c *Client) ResolveDestinationID(ctx context.Context, workspaceID int64, platform, channelName string) (string, error) {
	target, err := c.matchChannel(ctx, workspaceID, platform, channelName)
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(channelName)
	if status := strings.TrimSpace(target.Status); status != "" && !strings.EqualFold(status, "active") {
		return "", fmt.Errorf("channel %q is not active (status=%q)", name, status)
	}
	// An explicit false is a fail-closed rejection; an omitted flag is a
	// legacy-compatible row whose status is the only signal available.
	if target.CanPublish != nil && !*target.CanPublish {
		if reason := strings.TrimSpace(target.BlockReason); reason != "" {
			return "", fmt.Errorf("channel %q cannot publish: %s", name, reason)
		}
		return "", fmt.Errorf("channel %q cannot publish", name)
	}
	destinationID := target.destinationID()
	if destinationID == "" {
		return "", fmt.Errorf("channel %q has no destination in the Master social catalog, so a delivery plan cannot route to it", name)
	}
	return destinationID, nil
}

// Channel is the catalog row a channel selection resolves to. Publishable
// carries the Master's verdict as a FACT: a blocked channel still resolves to a
// destination, and a caller that only reports (the preflight) must be able to
// name it without pretending the name was unknown. BlockReason is set exactly
// when Publishable is false.
type Channel struct {
	DestinationID string
	ChannelName   string
	Status        string
	Publishable   bool
	BlockReason   string
}

// ResolveChannel resolves a name to its catalog row WITHOUT turning the
// Master's publishability verdict into a refusal. The handoff keeps using
// ResolveDestinationID, which refuses a blocked channel; the preflight asks the
// same question earlier and reports the block, because a block (quota, a
// reauthorisation) is a state an operator can lift before delivery while an
// unknown or ambiguous name is a configuration error.
func (c *Client) ResolveChannel(ctx context.Context, workspaceID int64, platform, channelName string) (Channel, error) {
	target, err := c.matchChannel(ctx, workspaceID, platform, channelName)
	if err != nil {
		return Channel{}, err
	}
	resolved := Channel{
		DestinationID: target.destinationID(),
		ChannelName:   strings.TrimSpace(target.ChannelName),
		Status:        strings.TrimSpace(target.Status),
	}
	if block := target.publishBlock(); block != "" {
		resolved.BlockReason = block
	} else {
		resolved.Publishable = true
	}
	return resolved, nil
}

// matchChannel is the selection every caller shares: validate the request, read
// the catalog, and require exactly one account with that name. Publishability
// is deliberately NOT judged here — the handoff refuses a block while the
// preflight reports it, and both must agree on WHICH row the selection named.
func (c *Client) matchChannel(ctx context.Context, workspaceID int64, platform, channelName string) (*channel, error) {
	if c == nil {
		return nil, fmt.Errorf("Master social catalog client is nil")
	}
	if workspaceID <= 0 {
		return nil, fmt.Errorf("publishing workspace_id is required")
	}
	platform = strings.ToLower(strings.TrimSpace(platform))
	switch platform {
	case "", "youtube":
		platform = "youtube"
	default:
		return nil, fmt.Errorf("Master social catalog does not serve platform %q (supported: youtube)", platform)
	}
	name := strings.TrimSpace(channelName)
	if name == "" {
		return nil, fmt.Errorf("channel_name is required")
	}

	path := fmt.Sprintf("/api/v1/social/channels?workspace_id=%d&platform=%s", workspaceID, url.QueryEscape(platform))
	data, err := c.do(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("read Master social catalog: %w", err)
	}
	var response channelsResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode Master social catalog: %w", err)
	}
	if response.WorkspaceID != 0 && response.WorkspaceID != workspaceID {
		return nil, fmt.Errorf("Master social catalog answered for workspace %d, not %d", response.WorkspaceID, workspaceID)
	}

	matches := make([]*channel, 0, 1)
	for i := range response.Channels {
		channel := &response.Channels[i]
		if strings.EqualFold(strings.TrimSpace(channel.ChannelName), name) {
			matches = append(matches, channel)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("channel %q is not in the Master social catalog of workspace %d", name, workspaceID)
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("channel name %q matches %d accounts in the Master catalog of workspace %d; select it by destination_id instead", name, len(matches), workspaceID)
	}
	return matches[0], nil
}

func (c *Client) do(ctx context.Context, path string) ([]byte, error) {
	callCtx, cancel := context.WithTimeout(ctx, apiCallTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call Master social catalog: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if readErr != nil {
		return nil, fmt.Errorf("read Master social catalog response: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPError{StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(data))}
	}
	return data, nil
}

// channelsResponse mirrors the Master's SocialChannelsResponse. Only the fields
// a delivery plan needs are decoded.
type channelsResponse struct {
	WorkspaceID int64     `json:"workspace_id"`
	Platform    string    `json:"platform"`
	Channels    []channel `json:"channels"`
}

type channel struct {
	DestinationID         string `json:"destination_id"`
	ExternalDestinationID string `json:"external_destination_id"`
	PlatformAccountID     int64  `json:"platform_account_id"`
	ChannelID             string `json:"channel_id"`
	ChannelName           string `json:"channel_name"`
	Platform              string `json:"platform"`
	Status                string `json:"status"`
	CanPublish            *bool  `json:"can_publish"`
	BlockReason           string `json:"block_reason"`
}

// publishBlock returns why the Master's delivery planner would refuse this row,
// or "" when it will accept it. The legs are checked in the same order the
// handoff refuses them, so the reported reason is the operative one.
func (t *channel) publishBlock() string {
	if status := strings.TrimSpace(t.Status); status != "" && !strings.EqualFold(status, "active") {
		return "status=" + status
	}
	if t.CanPublish != nil && !*t.CanPublish {
		if reason := strings.TrimSpace(t.BlockReason); reason != "" {
			return reason
		}
		return "can_publish=false"
	}
	if t.destinationID() == "" {
		return "no destination in the Master social catalog"
	}
	return ""
}

// destinationID returns the local destination id a delivery plan must carry.
// The Master always emits the prefixed form; a bare external id is normalized
// to it so an older Master cannot produce a plan row the planner cannot hydrate.
func (t *channel) destinationID() string {
	for _, candidate := range []string{t.DestinationID, t.ExternalDestinationID} {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if !strings.HasPrefix(candidate, destinationPrefix) {
			return destinationPrefix + candidate
		}
		return candidate
	}
	return ""
}

// IsHTTPStatus reports whether err is a Master response with the given status.
func IsHTTPStatus(err error, status int) bool {
	var httpErr *HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == status
}
