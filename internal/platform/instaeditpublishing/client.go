// Package instaeditpublishing is the InstaEdit adapter for direct YouTube
// publishing. It implements the youtube.upload port with the same sequence
// used by the InstaEdit web client:
//
//	GET  /api/v1/publishing/targets
//	POST /api/v1/media/presign
//	PUT  {presigned upload_url}
//	POST /api/v1/media/{asset_id}/complete
//	POST /api/v1/posts
//	GET  /api/v1/post-targets/{target_id}
//
// The API key is workspace-scoped and must carry read, accounts, media, write
// and publish permissions. The adapter never logs the key.
package instaeditpublishing

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

const (
	defaultPollInterval    = 3 * time.Second
	defaultPublishTimeout  = 20 * time.Minute
	defaultTargetsTTL      = 60 * time.Second
	apiCallTimeout         = 30 * time.Second
	maxRetryAfter          = 30 * time.Second
	defaultRetryAttempts   = 5
	idempotencyRecoveryWin = 6 * time.Hour
	maxResponseBody        = 8 << 20
)

// HTTPError is a non-2xx response from InstaEdit.
type HTTPError struct {
	StatusCode int
	Message    string
	// RetryAfter carries the provider's Retry-After instruction when it
	// supplied one. Zero means the response did not pin a delay.
	RetryAfter time.Duration
}

// IdempotencyConflictError means InstaEdit already holds a post for this
// idempotency key but with a different request body. The existing post cannot
// be adopted blindly: the key identifies a different payload (the presigned
// asset changes on every attempt), so publishing it would publish the wrong
// video. The caller must reconcile the published post or retry with a fresh
// key derived from the current payload.
type IdempotencyConflictError struct {
	Key   string
	Title string
}

func (e *IdempotencyConflictError) Error() string {
	return fmt.Sprintf("create InstaEdit post: idempotency key %q was already used for a different body (title=%q); the existing post could not be matched safely", e.Key, e.Title)
}

func (e *HTTPError) Error() string {
	message := strings.TrimSpace(e.Message)
	if message == "" {
		message = http.StatusText(e.StatusCode)
	}
	return fmt.Sprintf("InstaEdit returned HTTP %d: %s", e.StatusCode, message)
}

// Client publishes to InstaEdit. PollInterval and PublishTimeout are exported
// so tests and operators can tune the wait without changing the wire contract.
// TargetsTTL, RetryAttempts and RetryBase bound the catalog cache and the
// 429/5xx retry loop; zero selects the defaults.
type Client struct {
	cfg            Config
	http           *http.Client
	PollInterval   time.Duration
	PublishTimeout time.Duration
	TargetsTTL     time.Duration
	RetryAttempts  int
	RetryBase      time.Duration

	targetsMu    sync.Mutex
	targetsCache map[int64]cachedTargets
}

// cachedTargets is the per-workspace catalog snapshot. The catalog changes
// rarely (a channel is connected or disabled), so a short TTL removes the read
// that every upload used to repeat and the 429s it caused.
type cachedTargets struct {
	channels  []channelTarget
	fetchedAt time.Time
}

// NewClient validates the configuration and constructs an HTTP client without
// a global timeout: video uploads can legitimately take longer than a normal
// JSON call, and every operation is bounded by its request context.
func NewClient(cfg Config) (*Client, error) {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	if cfg.BaseURL == "" || cfg.APIKey == "" {
		return nil, fmt.Errorf("InstaEdit publishing base URL and API key are required")
	}
	if cfg.WorkspaceID <= 0 {
		return nil, fmt.Errorf("InstaEdit publishing workspace id is required")
	}
	parsed, err := url.Parse(cfg.BaseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, fmt.Errorf("invalid InstaEdit publishing base URL")
	}
	return &Client{
		cfg:            cfg,
		http:           &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConns: 10, IdleConnTimeout: 90 * time.Second}},
		PollInterval:   defaultPollInterval,
		PublishTimeout: defaultPublishTimeout,
		TargetsTTL:     defaultTargetsTTL,
		RetryAttempts:  defaultRetryAttempts,
		RetryBase:      time.Second,
		targetsCache:   make(map[int64]cachedTargets),
	}, nil
}

// PublishYouTube uploads the video and waits for the InstaEdit post target to
// reach a terminal state. It returns the YouTube video id when InstaEdit
// publishes the target.
func (c *Client) PublishYouTube(ctx context.Context, req ports.YouTubeUploadRequest) (*ports.YouTubeUploadResult, error) {
	if c == nil {
		return nil, fmt.Errorf("InstaEdit publishing client is nil")
	}
	if err := validatePublishRequest(req); err != nil {
		return nil, err
	}
	channel, err := c.resolveTarget(ctx, req.PlatformAccountID, req.DestinationID, req.WorkspaceID)
	if err != nil {
		return nil, err
	}

	videoPath, cleanup, err := c.materializeVideo(ctx, req)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	video, err := inspectVideo(videoPath)
	if err != nil {
		return nil, err
	}
	destinationIdentity := canonicalDestinationID(channel)
	if destinationIdentity == "" {
		destinationIdentity = strings.TrimSpace(req.DestinationID)
	}
	if destinationIdentity == "" && channel != nil {
		destinationIdentity = strings.TrimSpace(channel.ChannelID)
	}
	publishIntentID := strings.TrimSpace(req.IdempotencyKey)
	if publishIntentID == "" {
		publishIntentID = strings.TrimSpace(req.PublicationID)
	}
	intentKey, err := compositeIdempotencyKey(destinationIdentity, video.SHA256,
		channel.PlatformAccountID, publishIntentID)
	if err != nil {
		return nil, err
	}
	req.IdempotencyKey = intentKey
	asset, err := c.presign(ctx, video)
	if err != nil {
		return nil, err
	}
	if err := c.upload(ctx, asset, video); err != nil {
		return nil, err
	}
	if err := c.complete(ctx, asset.AssetID); err != nil {
		return nil, err
	}
	post, err := c.createPost(ctx, req, asset.AssetID, channel.PlatformAccountID)
	if err != nil {
		return nil, err
	}
	postID := post.postID()
	if postID == 0 {
		return nil, fmt.Errorf("InstaEdit created a post but returned no post id")
	}
	// The web client creates immediate posts with status=queued and never
	// calls /publish. Keep /publish as a defensive fallback only for an
	// unexpected draft response.
	if strings.EqualFold(post.postStatus(), "draft") {
		if err := c.publishPost(ctx, postID, req.IdempotencyKey); err != nil {
			return nil, err
		}
	}
	targetID := targetIDFor(post.Targets, channel.PlatformAccountID)
	if targetID == 0 {
		return nil, fmt.Errorf("InstaEdit created post %d but returned no target for platform_account_id %d", postID, channel.PlatformAccountID)
	}
	target, err := c.waitForTarget(ctx, targetID)
	if err != nil {
		return nil, err
	}
	privacy := target.PrivacyStatus
	if privacy == "" {
		privacy = normalizePrivacy(req.PrivacyStatus)
	}
	videoID := target.videoID()
	result := &ports.YouTubeUploadResult{
		PostID:                postID,
		TargetID:              targetID,
		VideoID:               videoID,
		VideoURL:              target.videoURL(),
		Status:                target.Status,
		PrivacyStatus:         privacy,
		WorkspaceID:           c.cfg.WorkspaceID,
		DestinationID:         channel.veloxDestinationID(),
		PublicationID:         strings.TrimSpace(req.PublicationID),
		PlatformAccountID:     channel.PlatformAccountID,
		ChannelID:             channel.ChannelID,
		ChannelName:           channel.ChannelName,
		RecoveredFromConflict: post.recovered,
	}
	if result.VideoURL == "" && videoID != "" {
		result.VideoURL = "https://youtu.be/" + videoID
	}
	return result, nil
}

func validatePublishRequest(req ports.YouTubeUploadRequest) error {
	if req.PlatformAccountID < 0 {
		return fmt.Errorf("platform_account_id must be a positive integer")
	}
	if req.PlatformAccountID == 0 && strings.TrimSpace(req.DestinationID) == "" {
		return fmt.Errorf("platform_account_id or destination_id is required")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return fmt.Errorf("title is required")
	}
	if len([]rune(title)) > 100 {
		return fmt.Errorf("title must be at most 100 characters")
	}
	if len([]rune(req.Description)) > 5000 {
		return fmt.Errorf("description must be at most 5000 characters")
	}
	if normalizePrivacy(req.PrivacyStatus) == "" {
		return fmt.Errorf("privacy_status must be one of private, unlisted, public")
	}
	if strings.TrimSpace(req.VideoPath) == "" && strings.TrimSpace(req.VideoURL) == "" {
		return fmt.Errorf("one of video_path or video_url is required")
	}
	if strings.TrimSpace(req.VideoPath) == "" {
		parsed, err := url.Parse(strings.TrimSpace(req.VideoURL))
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
			return fmt.Errorf("video_url must be an absolute http(s) URL")
		}
	}
	tagChars := 0
	for _, tag := range req.Tags {
		tagChars += len([]rune(strings.TrimSpace(tag)))
	}
	if tagChars > 500 {
		return fmt.Errorf("tags must contain at most 500 characters in total")
	}
	return nil
}

func normalizePrivacy(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "private":
		return "private"
	case "unlisted":
		return "unlisted"
	case "public":
		return "public"
	default:
		return ""
	}
}

// resolveTarget reads the workspace catalog and selects exactly one channel.
// platformAccountID and destinationID are alternative selectors: when both are
// supplied the catalog row must match both. destinationID is matched against
// velox_destination_id, external_destination_id and destination_id because the
// catalog exposes the opaque id under different names over time.
func (c *Client) resolveTarget(ctx context.Context, platformAccountID int64, destinationID string, workspaceID int64) (*channelTarget, error) {
	destinationID = strings.TrimSpace(destinationID)
	if workspaceID <= 0 {
		workspaceID = c.cfg.WorkspaceID
	}
	if workspaceID != c.cfg.WorkspaceID {
		return nil, fmt.Errorf("publishing workspace_id %d does not match the configured workspace %d", workspaceID, c.cfg.WorkspaceID)
	}
	channels, err := c.fetchChannels(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	var match *channelTarget
	for i := range channels {
		channel := &channels[i]
		if platformAccountID > 0 && channel.PlatformAccountID != platformAccountID {
			continue
		}
		if destinationID != "" && !channel.matchesDestination(destinationID) {
			continue
		}
		match = channel
		break
	}
	if match == nil {
		if destinationID != "" {
			return nil, fmt.Errorf("destination_id %q is not a channel in InstaEdit workspace %d", destinationID, workspaceID)
		}
		return nil, fmt.Errorf("platform_account_id %d is not a channel in InstaEdit workspace %d", platformAccountID, workspaceID)
	}
	label := match.label(destinationID, platformAccountID)
	if !strings.EqualFold(match.Status, "active") {
		return nil, fmt.Errorf("channel %s is not active (status=%q)", label, match.Status)
	}
	if match.IsPublishable != nil && !*match.IsPublishable {
		return nil, fmt.Errorf("channel %s is not publishable", label)
	}
	if match.Enabled != nil && !*match.Enabled {
		return nil, fmt.Errorf("channel %s is disabled", label)
	}
	return match, nil
}

func (c *Client) presign(ctx context.Context, video videoFile) (*presignResponse, error) {
	request := presignRequest{
		Filename:    video.Filename,
		ContentType: video.ContentType,
		SizeBytes:   video.Size,
		SHA256:      video.SHA256,
	}
	var response presignResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/media/presign", request, &response, ""); err != nil {
		return nil, fmt.Errorf("presign InstaEdit media: %w", err)
	}
	if response.AssetID == "" && response.Asset != nil {
		response.AssetID = response.Asset.ID
	}
	if response.AssetID == "" {
		return nil, fmt.Errorf("InstaEdit presign returned no asset_id")
	}
	if strings.TrimSpace(response.UploadURL) == "" {
		return nil, fmt.Errorf("InstaEdit presign returned no upload_url")
	}
	return &response, nil
}

func (c *Client) upload(ctx context.Context, asset *presignResponse, video videoFile) error {
	uploadURL, err := c.absoluteURL(asset.UploadURL)
	if err != nil {
		return fmt.Errorf("resolve InstaEdit upload URL: %w", err)
	}
	file, err := os.Open(video.Path)
	if err != nil {
		return fmt.Errorf("open video for InstaEdit upload: %w", err)
	}
	defer func() { _ = file.Close() }()

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, file)
	if err != nil {
		return fmt.Errorf("build InstaEdit upload request: %w", err)
	}
	for key, value := range asset.UploadHeaders {
		req.Header.Set(key, value)
	}
	if !hasHeader(asset.UploadHeaders, "Content-Type") {
		req.Header.Set("Content-Type", video.ContentType)
	}
	req.ContentLength = video.Size

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("upload video to InstaEdit storage: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
		return &HTTPError{StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(body))}
	}
	return nil
}

func (c *Client) complete(ctx context.Context, assetID string) error {
	path := "/api/v1/media/" + url.PathEscape(assetID) + "/complete"
	if _, err := c.do(ctx, http.MethodPost, path, nil, ""); err != nil {
		return fmt.Errorf("complete InstaEdit media asset %s: %w", assetID, err)
	}
	return nil
}

func (c *Client) createPost(ctx context.Context, req ports.YouTubeUploadRequest, assetID string, platformAccountID int64) (*createPostResponse, error) {
	description := strings.TrimSpace(req.Description)
	settings := youtubeSettings{
		Title:         strings.TrimSpace(req.Title),
		Description:   description,
		PrivacyStatus: normalizePrivacy(req.PrivacyStatus),
		MadeForKids:   req.MadeForKids,
		Tags:          textutil.CleanTags(req.Tags),
	}
	payload := createPostRequest{
		WorkspaceID: c.cfg.WorkspaceID,
		Status:      "queued",
		Content: createPostContent{
			Title:   strings.TrimSpace(req.Title),
			Caption: description,
			Media:   []createPostMedia{{AssetID: assetID}},
		},
		Targets: []createPostTarget{{
			PlatformAccountID: platformAccountID,
			Settings:          createPostSettings{YouTube: settings},
		}},
	}
	var response createPostResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/posts", payload, &response, req.IdempotencyKey); err != nil {
		var httpErr *HTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusConflict {
			// 409 is "same key, different body" (Stripe semantics). The
			// presigned asset_id changes on every attempt, so a retry of the
			// same video always conflicts. Recover only when exactly one
			// recent post with this exact title and destination exists; never
			// adopt a post we cannot prove is this publication.
			if recovered, recoverErr := c.recoverIdempotentPost(ctx, req, platformAccountID); recoverErr == nil && recovered != nil {
				return recovered, nil
			}
			return nil, &IdempotencyConflictError{Key: strings.TrimSpace(req.IdempotencyKey), Title: strings.TrimSpace(req.Title)}
		}
		return nil, fmt.Errorf("create InstaEdit post: %w", err)
	}
	return &response, nil
}

// fetchChannels returns the workspace catalog, served from a short-lived cache.
// The cache is keyed by workspace because the API key may be allowed to read
// more than the configured workspace (the resolver still rejects a foreign
// workspace before this call).
func (c *Client) fetchChannels(ctx context.Context, workspaceID int64) ([]channelTarget, error) {
	if workspaceID <= 0 {
		workspaceID = c.cfg.WorkspaceID
	}
	ttl := c.TargetsTTL
	if ttl <= 0 {
		ttl = defaultTargetsTTL
	}
	c.targetsMu.Lock()
	if cached, ok := c.targetsCache[workspaceID]; ok && time.Since(cached.fetchedAt) < ttl {
		channels := append([]channelTarget(nil), cached.channels...)
		c.targetsMu.Unlock()
		return channels, nil
	}
	c.targetsMu.Unlock()

	path := fmt.Sprintf("/api/v1/publishing/targets?workspace_id=%d", workspaceID)
	data, err := c.do(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return nil, fmt.Errorf("read InstaEdit publishing targets: %w", err)
	}
	var response targetsResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode InstaEdit publishing targets: %w", err)
	}
	c.targetsMu.Lock()
	if c.targetsCache == nil {
		c.targetsCache = make(map[int64]cachedTargets)
	}
	c.targetsCache[workspaceID] = cachedTargets{
		channels:  append([]channelTarget(nil), response.Channels...),
		fetchedAt: time.Now(),
	}
	c.targetsMu.Unlock()
	return response.Channels, nil
}

type postListEntry struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// recoverIdempotentPost looks for the post an earlier attempt already created
// for this title and destination. It is deliberately conservative: exact
// title, recent creation, one matching target. A miss returns an error and the
// caller surfaces IdempotencyConflictError instead of publishing twice.
func (c *Client) recoverIdempotentPost(ctx context.Context, req ports.YouTubeUploadRequest, platformAccountID int64) (*createPostResponse, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, fmt.Errorf("title is required for idempotency recovery")
	}
	path := fmt.Sprintf("/api/v1/posts?workspace_id=%d", c.cfg.WorkspaceID)
	data, err := c.do(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return nil, err
	}
	var listing struct {
		Posts []postListEntry `json:"posts"`
	}
	if err := json.Unmarshal(data, &listing); err != nil {
		return nil, err
	}
	matching := make([]postListEntry, 0, 2)
	for _, post := range listing.Posts {
		if strings.TrimSpace(post.Title) != title {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(post.Status)) {
		case "failed", "dlq", "dead_letter", "cancelled", "canceled":
			continue
		}
		if !post.CreatedAt.IsZero() && time.Since(post.CreatedAt) > idempotencyRecoveryWin {
			continue
		}
		matching = append(matching, post)
	}
	if len(matching) == 0 {
		return nil, fmt.Errorf("no recent post with title %q", title)
	}
	sort.Slice(matching, func(i, j int) bool { return matching[i].ID > matching[j].ID })
	targets, err := c.fetchPostTargets(ctx, matching[0].ID)
	if err != nil {
		return nil, err
	}
	for i := range targets {
		if targets[i].PlatformAccountID == platformAccountID {
			return &createPostResponse{
				ID:        matching[0].ID,
				Status:    matching[0].Status,
				Targets:   []postTarget{targets[i]},
				recovered: true,
			}, nil
		}
	}
	return nil, fmt.Errorf("post %d has no target for platform_account_id %d", matching[0].ID, platformAccountID)
}

func (c *Client) fetchPostTargets(ctx context.Context, postID int64) ([]postTarget, error) {
	path := fmt.Sprintf("/api/v1/posts/%d/targets", postID)
	data, err := c.do(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return nil, err
	}
	var response struct {
		Targets []postTarget `json:"targets"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return response.Targets, nil
}

func (c *Client) publishPost(ctx context.Context, postID int64, idempotencyKey string) error {
	path := fmt.Sprintf("/api/v1/posts/%d/publish", postID)
	if _, err := c.do(ctx, http.MethodPost, path, nil, idempotencyKey); err != nil {
		return fmt.Errorf("publish InstaEdit post %d: %w", postID, err)
	}
	return nil
}

// compositeIdempotencyKey binds a delivery attempt to its semantic identity:
// destination, bytes, channel and explicit publish intent. A retry keeps the
// same key; an intentional republish supplies a new intent ID.
func compositeIdempotencyKey(destinationID, contentSHA256 string, accountID int64, publishIntentID string) (string, error) {
	destinationID = strings.TrimSpace(destinationID)
	contentSHA256 = strings.ToLower(strings.TrimSpace(contentSHA256))
	publishIntentID = strings.TrimSpace(publishIntentID)
	if destinationID == "" || len(contentSHA256) != 64 || accountID <= 0 || publishIntentID == "" {
		return "", fmt.Errorf("composite idempotency key requires destination, SHA-256, positive account id, and publish intent")
	}
	if _, err := hex.DecodeString(contentSHA256); err != nil {
		return "", fmt.Errorf("composite idempotency key has invalid content SHA-256: %w", err)
	}
	canonical := fmt.Sprintf("v2|%s|%s|%d|%s", destinationID, contentSHA256, accountID, publishIntentID)
	return digest.SHA256String(canonical), nil
}

func canonicalDestinationID(channel *channelTarget) string {
	if channel == nil {
		return ""
	}
	for _, candidate := range []string{channel.ExternalDestinationID, channel.VeloxDestinationID, channel.DestinationID} {
		if candidate = strings.TrimSpace(candidate); candidate != "" {
			return candidate
		}
	}
	return ""
}

func (c *Client) waitForTarget(ctx context.Context, targetID int64) (*postTarget, error) {
	interval := c.PollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}
	timeout := c.PublishTimeout
	if timeout <= 0 {
		timeout = defaultPublishTimeout
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var last *postTarget
	var lastErr error
	for {
		target, err := c.getPostTarget(waitCtx, targetID)
		if err == nil && target != nil {
			last = target
			switch strings.ToLower(target.Status) {
			case "published", "completed", "success", "succeeded":
				return target, nil
			case "failed", "dlq", "dead_letter", "blocked_auth", "cancelled", "canceled", "partially_published":
				return nil, fmt.Errorf("InstaEdit post target %d finished as %s: %s", targetID, target.Status, target.errorText())
			}
		} else if err != nil {
			lastErr = err
			var httpErr *HTTPError
			if errors.As(err, &httpErr) && (httpErr.StatusCode == http.StatusUnauthorized || httpErr.StatusCode == http.StatusForbidden) {
				return nil, err
			}
		}

		timer := time.NewTimer(interval)
		select {
		case <-waitCtx.Done():
			timer.Stop()
			if last != nil {
				return nil, fmt.Errorf("timed out waiting for InstaEdit post target %d (last status=%q, last error=%v): %w", targetID, last.Status, lastErr, waitCtx.Err())
			}
			if lastErr != nil {
				return nil, fmt.Errorf("timed out waiting for InstaEdit post target %d: %v: %w", targetID, lastErr, waitCtx.Err())
			}
			return nil, fmt.Errorf("timed out waiting for InstaEdit post target %d: %w", targetID, waitCtx.Err())
		case <-timer.C:
		}
	}
}

func (c *Client) getPostTarget(ctx context.Context, targetID int64) (*postTarget, error) {
	path := fmt.Sprintf("/api/v1/post-targets/%d", targetID)
	data, err := c.do(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return nil, fmt.Errorf("read InstaEdit post target %d: %w", targetID, err)
	}
	var wrapper struct {
		Target     *postTarget `json:"target"`
		PostTarget *postTarget `json:"post_target"`
	}
	if err := json.Unmarshal(data, &wrapper); err == nil {
		if wrapper.Target != nil {
			return wrapper.Target, nil
		}
		if wrapper.PostTarget != nil {
			return wrapper.PostTarget, nil
		}
	}
	var target postTarget
	if err := json.Unmarshal(data, &target); err != nil {
		return nil, fmt.Errorf("decode InstaEdit post target %d: %w", targetID, err)
	}
	return &target, nil
}

func (c *Client) materializeVideo(ctx context.Context, req ports.YouTubeUploadRequest) (string, func(), error) {
	if local := strings.TrimSpace(req.VideoPath); local != "" {
		info, err := os.Stat(local)
		if err != nil {
			return "", func() {}, fmt.Errorf("video_path is not readable: %w", err)
		}
		if !info.Mode().IsRegular() {
			return "", func() {}, fmt.Errorf("video_path is not a regular file")
		}
		return local, func() {}, nil
	}

	videoURL := strings.TrimSpace(req.VideoURL)
	parsed, err := url.Parse(videoURL)
	if err != nil {
		return "", func() {}, fmt.Errorf("parse video_url: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, videoURL, nil)
	if err != nil {
		return "", func() {}, fmt.Errorf("build video_url request: %w", err)
	}
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return "", func() {}, fmt.Errorf("download video_url: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
		return "", func() {}, fmt.Errorf("download video_url: InstaEdit source returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	extension := strings.ToLower(filepath.Ext(parsed.Path))
	if extension != ".mp4" && extension != ".mov" && extension != ".m4v" {
		extension = ".mp4"
	}
	tmp, err := os.CreateTemp("", "pipelinegen-youtube-upload-*"+extension)
	if err != nil {
		return "", func() {}, fmt.Errorf("create temporary video: %w", err)
	}
	cleanup := func() { _ = os.Remove(tmp.Name()) }
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", func() {}, fmt.Errorf("download video_url body: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", func() {}, fmt.Errorf("close temporary video: %w", err)
	}
	return tmp.Name(), cleanup, nil
}

func (c *Client) absoluteURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	if parsed.IsAbs() {
		return parsed.String(), nil
	}
	base, err := url.Parse(c.cfg.BaseURL + "/")
	if err != nil {
		return "", err
	}
	return base.ResolveReference(parsed).String(), nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, input, output any, idempotencyKey string) error {
	var body []byte
	if input != nil {
		var err error
		body, err = json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode InstaEdit request: %w", err)
		}
	}
	data, err := c.do(ctx, method, path, body, idempotencyKey)
	if err != nil {
		return err
	}
	if output != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, output); err != nil {
			return fmt.Errorf("decode InstaEdit response: %w", err)
		}
	}
	return nil
}

// do performs the request with a bounded retry on 429 and 5xx. Retries honour
// Retry-After when the provider supplies it; otherwise they back off from
// RetryBase with a cap. Non-retryable errors (4xx other than 429) return
// immediately so a validation failure is never hammered.
func (c *Client) do(ctx context.Context, method, path string, body []byte, idempotencyKey string) ([]byte, error) {
	attempts := c.RetryAttempts
	if attempts < 1 {
		attempts = defaultRetryAttempts
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			delay := c.retryDelay(attempt, lastErr)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		data, err := c.doOnce(ctx, method, path, body, idempotencyKey)
		if err == nil {
			return data, nil
		}
		lastErr = err
		if !retryableHTTP(err) {
			return nil, err
		}
	}
	return nil, lastErr
}

func (c *Client) doOnce(ctx context.Context, method, path string, body []byte, idempotencyKey string) ([]byte, error) {
	callCtx, cancel := context.WithTimeout(ctx, apiCallTimeout)
	defer cancel()

	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(callCtx, method, c.cfg.BaseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call InstaEdit: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if readErr != nil {
		return nil, fmt.Errorf("read InstaEdit response: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPError{
			StatusCode: resp.StatusCode,
			Message:    strings.TrimSpace(string(data)),
			RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
		}
	}
	return data, nil
}

func retryableHTTP(err error) bool {
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) {
		return false
	}
	return httpErr.StatusCode == http.StatusTooManyRequests || httpErr.StatusCode >= 500
}

func (c *Client) retryDelay(attempt int, err error) time.Duration {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) && httpErr.RetryAfter > 0 {
		return httpErr.RetryAfter
	}
	base := c.RetryBase
	if base <= 0 {
		base = time.Second
	}
	shift := attempt - 1
	if shift > 5 {
		shift = 5
	}
	delay := base << shift
	if delay > maxRetryAfter {
		delay = maxRetryAfter
	}
	// A small jitter keeps concurrent uploads from retrying in lockstep.
	jitter := time.Duration(time.Now().UnixNano() % int64(250*time.Millisecond))
	return delay + jitter
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if delay := time.Until(when); delay > 0 {
			return delay
		}
	}
	return 0
}
