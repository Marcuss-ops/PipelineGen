package remotejob

// client_prewarm.go is the Producer side of the Master's cache-only asset
// prewarm (asset.prewarm.v1). It is deliberately separate from PREPARE: a
// prewarm queues verified bytes on one explicit worker and never creates a
// render job. The Master answers 202 as soon as the control message is queued;
// completion is reported on the worker lifecycle stream, not here.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// AssetPrewarmItem is one immutable source. The Master requires a content
// SHA-256, a positive size, a kind, and exactly one locator (Drive id or HTTPS
// source URI). CertifyVideo asks the worker to run the canonical
// video.source.certify.v1 executor after the bytes are verified.
type AssetPrewarmItem struct {
	SHA256       string `json:"sha256"`
	DriveFileID  string `json:"drive_file_id,omitempty"`
	SourceURI    string `json:"source_uri,omitempty"`
	SizeBytes    int64  `json:"size_bytes"`
	Kind         string `json:"kind"`
	MIMEType     string `json:"mime_type,omitempty"`
	CertifyVideo bool   `json:"certify_video,omitempty"`
}

// AssetPrewarmRequest targets ONE worker. The Master does not fan a prewarm
// out to every connected worker: a speculative download must follow the same
// placement decision the later render will use.
type AssetPrewarmRequest struct {
	RequestID string             `json:"request_id"`
	WorkerID  string             `json:"worker_id"`
	Assets    []AssetPrewarmItem `json:"assets"`
}

// ErrAssetPrewarmContentConflict is the Master's 409: the Drive source no
// longer has the submitted identity. Replaying the same SHA-256/size can never
// succeed; the caller must refresh the source metadata and resend the new
// identity instead.
var ErrAssetPrewarmContentConflict = errors.New("asset prewarm: Drive source content does not match the submitted identity")

// AssetPrewarmConflictError carries the Master's 409 diagnostic. It unwraps to
// ErrAssetPrewarmContentConflict so the caller can branch without parsing the
// response body.
type AssetPrewarmConflictError struct {
	StatusCode int
	Detail     string
}

func (e *AssetPrewarmConflictError) Error() string {
	if e == nil {
		return ErrAssetPrewarmContentConflict.Error()
	}
	detail := strings.TrimSpace(e.Detail)
	if detail == "" {
		return ErrAssetPrewarmContentConflict.Error()
	}
	return fmt.Sprintf("%s: %s", ErrAssetPrewarmContentConflict.Error(), detail)
}

func (e *AssetPrewarmConflictError) Unwrap() error { return ErrAssetPrewarmContentConflict }

// ErrAssetPrewarmPolicyMissing is the Master's deterministic refusal of a
// prewarm because no source policy is configured on this origin. Refreshing
// the signed URL cannot repair it: the next useful step is the capability
// check and a Master deployment, not another batch.
var ErrAssetPrewarmPolicyMissing = errors.New("asset prewarm: source policy is not configured")

// AssetPrewarmPolicyError carries only sanitized, machine-readable fields.
// The raw response body (which may contain a signed URL) is never retained.
type AssetPrewarmPolicyError struct {
	StatusCode int
	Host       string
	Code       string
	Reason     string
	Index      int
}

func (e *AssetPrewarmPolicyError) Error() string {
	if e == nil {
		return ErrAssetPrewarmPolicyMissing.Error()
	}
	detail := e.Reason
	if strings.TrimSpace(detail) == "" {
		detail = e.Code
	}
	return fmt.Sprintf("%s (host=%s code=%s index=%d): %s",
		ErrAssetPrewarmPolicyMissing.Error(), e.Host, e.Code, e.Index, detail)
}

func (e *AssetPrewarmPolicyError) Unwrap() error { return ErrAssetPrewarmPolicyMissing }

type assetPrewarmRejectedBody struct {
	Error  string `json:"error"`
	Reason string `json:"reason"`
	Code   string `json:"code"`
	Index  int    `json:"index"`
}

func (c *Client) prewarmRejection(statusErr *HTTPStatusError) error {
	body := assetPrewarmRejectedBody{}
	_ = json.Unmarshal([]byte(statusErr.Body), &body)
	code := strings.ToLower(strings.TrimSpace(body.Code))
	reason := strings.ToLower(strings.TrimSpace(body.Reason))
	combined := code + " " + reason + " " + strings.ToLower(strings.TrimSpace(body.Error))
	host := ""
	if parsed, err := url.Parse(c.BaseURL); err == nil {
		host = parsed.Host
	}
	if strings.Contains(combined, "source policy is not configured") ||
		strings.Contains(combined, "source_policy_not_configured") ||
		code == "source_uri_rejected" {
		return &AssetPrewarmPolicyError{StatusCode: statusErr.StatusCode, Host: host, Code: body.Code, Reason: body.Reason, Index: body.Index}
	}
	return fmt.Errorf("asset prewarm rejected by Master (host=%s code=%s reason=%s index=%d)", host, body.Code, body.Reason, body.Index)
}

// AssetPrewarmReceipt is the enqueue acknowledgement, not a completion
// receipt. QueuedAssets counts the deduplicated items accepted by the Master.
type AssetPrewarmReceipt struct {
	OK                   bool   `json:"ok"`
	RequestID            string `json:"request_id"`
	WorkerID             string `json:"worker_id"`
	QueuedAssets         int    `json:"queued_assets"`
	CertificationsQueued int    `json:"certifications_queued"`
	Mode                 string `json:"mode"`
}

// PrewarmAssets posts one cache-only batch. The caller owns the deadline: the
// endpoint only enqueues, so a short timeout is appropriate and a timeout is
// never a render failure.
func (c *Client) PrewarmAssets(ctx context.Context, req AssetPrewarmRequest) (AssetPrewarmReceipt, error) {
	var receipt AssetPrewarmReceipt
	if err := c.ready(); err != nil {
		return receipt, err
	}
	req.RequestID = strings.TrimSpace(req.RequestID)
	req.WorkerID = strings.TrimSpace(req.WorkerID)
	if req.RequestID == "" || len(req.RequestID) > 128 {
		return receipt, fmt.Errorf("asset prewarm requires a request_id of at most 128 characters")
	}
	if req.WorkerID == "" {
		return receipt, fmt.Errorf("asset prewarm requires an explicit worker_id")
	}
	if len(req.Assets) == 0 || len(req.Assets) > 500 {
		return receipt, fmt.Errorf("asset prewarm requires 1 to 500 assets, got %d", len(req.Assets))
	}
	for index, item := range req.Assets {
		if err := validateAssetPrewarmItem(item); err != nil {
			return receipt, fmt.Errorf("asset prewarm item %d: %w", index, err)
		}
	}
	if err := c.request(ctx, http.MethodPost, "/api/v1/assets/prewarm", req, &receipt, http.StatusAccepted); err != nil {
		var statusErr *HTTPStatusError
		if errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusConflict {
			return receipt, &AssetPrewarmConflictError{StatusCode: statusErr.StatusCode, Detail: statusErr.Body}
		}
		if errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusBadRequest {
			return receipt, c.prewarmRejection(statusErr)
		}
		return receipt, err
	}
	return receipt, nil
}

func validateAssetPrewarmItem(item AssetPrewarmItem) error {
	sha := strings.ToLower(strings.TrimSpace(item.SHA256))
	if len(sha) != 64 {
		return fmt.Errorf("sha256 must be 64 hex characters")
	}
	for _, char := range sha {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return fmt.Errorf("sha256 must be 64 hex characters")
		}
	}
	if item.SizeBytes <= 0 {
		return fmt.Errorf("size_bytes must be positive")
	}
	drive := strings.TrimSpace(item.DriveFileID)
	source := strings.TrimSpace(item.SourceURI)
	if (drive == "") == (source == "") {
		return fmt.Errorf("exactly one locator is required: drive_file_id or source_uri")
	}
	if source != "" && !strings.HasPrefix(strings.ToLower(source), "https://") {
		return fmt.Errorf("source_uri must be HTTPS")
	}
	switch strings.ToLower(strings.TrimSpace(item.Kind)) {
	case "video", "image", "audio":
	default:
		return fmt.Errorf("kind must be video, image or audio")
	}
	if item.CertifyVideo && !strings.EqualFold(item.Kind, "video") {
		return fmt.Errorf("only video assets may request source certification")
	}
	return nil
}
