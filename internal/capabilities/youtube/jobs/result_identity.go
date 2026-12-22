package jobs

import (
	"errors"
	"fmt"
	"strings"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
)

var (
	ErrConflictingResultSHA     = errors.New("youtube result: conflicting SHA for one canonical identity")
	ErrConflictingResultReceipt = errors.New("youtube result: conflicting receipt for one canonical identity")
)

// canonicalResultKey derives the same identity the verifier uses:
// yt_<videoID>_<start>_<end>_<policy>. Items already carrying a canonical ID
// keep it verbatim; legacy fixtures fall back to their ID, then to the
// window/name tuple so no item is silently dropped.
func canonicalResultKey(videoID string, item youtubetypes.ExtractItem) string {
	if strings.HasPrefix(item.ID, "yt_") {
		return item.ID
	}
	video := strings.TrimSpace(videoID)
	if video != "" && item.EndSeconds > 0 {
		policy := "v1"
		if idx := strings.LastIndex(item.ID, "_"); idx >= 0 && strings.HasPrefix(item.ID[idx+1:], "v") {
			policy = item.ID[idx+1:]
		}
		return fmt.Sprintf("yt_%s_%d_%d_%s", video, item.StartSeconds, item.EndSeconds, policy)
	}
	if strings.TrimSpace(item.ID) != "" {
		return item.ID
	}
	return fmt.Sprintf("window:%s:%s:%s", item.Start, item.End, item.Name)
}

// dedupeExtractItems collapses retry artifacts into one item per canonical
// identity. Equal SHA is required; the richer item (Drive/upload proof) wins.
func dedupeExtractItems(resp *youtubetypes.ExtractResponse) ([]youtubetypes.ExtractItem, error) {
	if resp == nil {
		return nil, nil
	}
	byKey := map[string]youtubetypes.ExtractItem{}
	order := make([]string, 0, len(resp.Items))
	for _, item := range resp.Items {
		key := canonicalResultKey(resp.VideoID, item)
		prev, exists := byKey[key]
		if !exists {
			order = append(order, key)
			byKey[key] = item
			continue
		}
		if prev.ContentSHA256 != "" && item.ContentSHA256 != "" && prev.ContentSHA256 != item.ContentSHA256 {
			return nil, fmt.Errorf("%w: key=%s", ErrConflictingResultSHA, key)
		}
		if resultItemCertificationScore(item) > resultItemCertificationScore(prev) {
			byKey[key] = item
		}
	}
	out := make([]youtubetypes.ExtractItem, 0, len(order))
	for _, key := range order {
		out = append(out, byKey[key])
	}
	return out, nil
}

func resultItemCertificationScore(item youtubetypes.ExtractItem) int {
	score := 0
	if item.ContentSHA256 != "" {
		score++
	}
	if item.DriveFileID != "" {
		score++
	}
	if item.DriveLink != "" || item.DownloadLink != "" {
		score++
	}
	if strings.EqualFold(item.DeliveryStatus, "uploaded") {
		score++
	}
	if item.Status == "processed" || item.Status == "succeeded" {
		score++
	}
	return score
}
