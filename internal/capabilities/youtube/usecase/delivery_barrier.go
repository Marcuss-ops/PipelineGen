package usecase

import (
	"context"
	"fmt"
	"time"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// deliveryPollInterval is small enough to hide the ~7 minute outbox drain
// behind the job response, and large enough not to hammer PostgreSQL.
const deliveryPollInterval = 2 * time.Second

// AwaitDelivery is the job-level delivery barrier (ticket 21). It polls the
// PostgreSQL media SSOT until every clip has its Drive file and a terminal
// index state, or until the timeout expires. It never reports terminal=true
// while a required channel still has pending rows.
func (s *Service) AwaitDelivery(ctx context.Context, assetIDs []string, driveRequired bool, timeout time.Duration) (*youtubetypes.DeliverySummary, error) {
	if s == nil || s.assetReader == nil {
		return nil, fmt.Errorf("delivery barrier: PostgreSQL asset reader is not wired")
	}
	if len(assetIDs) == 0 {
		return &youtubetypes.DeliverySummary{
			Drive:    youtubetypes.DriveDeliveryCounts{Required: driveRequired},
			Index:    youtubetypes.IndexDeliveryCounts{Required: true},
			Terminal: true,
		}, nil
	}
	deadline := time.Now().Add(timeout)
	for {
		summary, err := s.deliverySnapshot(ctx, assetIDs, driveRequired)
		if err != nil {
			return nil, err
		}
		if summary.Terminal {
			summary.CompletedAt = time.Now().UTC().Format(time.RFC3339)
			return summary, nil
		}
		if timeout <= 0 || time.Now().After(deadline) {
			return summary, nil
		}
		select {
		case <-ctx.Done():
			return summary, ctx.Err()
		case <-time.After(deliveryPollInterval):
		}
	}
}

func (s *Service) deliverySnapshot(ctx context.Context, assetIDs []string, driveRequired bool) (*youtubetypes.DeliverySummary, error) {
	summary := &youtubetypes.DeliverySummary{
		Drive: youtubetypes.DriveDeliveryCounts{Required: driveRequired},
		Index: youtubetypes.IndexDeliveryCounts{Required: true},
	}
	seen := make(map[string]struct{}, len(assetIDs))
	for _, id := range assetIDs {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}

		details, err := s.assetReader.Get(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("delivery barrier: read asset %s: %w", id, err)
		}
		if details == nil || details.Asset == nil {
			// The row is not visible yet: treat it as pending on both
			// channels instead of a hard failure while the outbox commits.
			summary.Drive.Pending++
			summary.Index.Pending++
			continue
		}
		applyAssetDelivery(details.Asset, driveRequired, summary)
	}
	summary.Terminal = summary.Drive.Pending == 0 && summary.Index.Pending == 0
	return summary, nil
}

func applyAssetDelivery(a *asset.Asset, driveRequired bool, summary *youtubetypes.DeliverySummary) {
	if driveRequired {
		switch {
		case a.DriveFileID() != "":
			summary.Drive.Uploaded++
		case a.DeliveryStatus() == youtubetypes.DeliveryStatusFailed:
			summary.Drive.Failed++
		default:
			summary.Drive.Pending++
		}
	}

	switch asset.IndexState(a.IndexState()) {
	case asset.StateIndexed, asset.StateNotIndexable:
		summary.Index.Indexed++
	case asset.StateEmbeddingFailed, asset.StateIndexingFailed, asset.StateDELETED:
		summary.Index.Failed++
	default:
		summary.Index.Pending++
	}
}
