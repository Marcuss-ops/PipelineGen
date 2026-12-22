package finalization

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrSecondPublisher is raised when the local finalizer and the remote final
// job both try to publish the same certified output (VS-17).
var ErrSecondPublisher = errors.New("SECOND_PUBLISHER_REJECTED")

// PublishPort is the narrow side-effect needed by the local finalizer. The
// production adapter must return a verified remote identity; this package
// never fabricates one.
type PublishPort interface {
	PublishDelivered(ctx context.Context, event FinalPlanEvent, outputSHA string) (DeliveryReceipt, error)
}

// LocalFinalizer is the official owner of local delivery. It consumes a
// structured FINAL_PLAN_READY event, calls ONE publisher and persists the
// receipt. It never reads logs or scans temporary directories.
type LocalFinalizer struct {
	mu        sync.Mutex
	publisher PublishPort
	receipts  []DeliveryReceipt
	owners    map[string]string // idempotency key -> owning run
}

func NewLocalFinalizer(p PublishPort) *LocalFinalizer {
	return &LocalFinalizer{publisher: p, owners: make(map[string]string)}
}

// Finalize publishes (or reuses) the delivered artifact. A second run using
// the same bytes gets the existing receipt instead of uploading again; a
// competing publisher within the same run is rejected.
func (f *LocalFinalizer) Finalize(ctx context.Context, event FinalPlanEvent, receipt DeliveryReceipt) (DeliveryReceipt, error) {
	if !event.BelongsTo(receipt.RunID) {
		return DeliveryReceipt{}, fmt.Errorf("FINAL_PLAN_READY belongs to %q, not %q", event.RunID, receipt.RunID)
	}
	if receipt.PlanSHA256 != event.PlanSHA256 {
		return DeliveryReceipt{}, errors.New("receipt is bound to a different plan revision")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := receipt.IdempotencyKey()
	// A VERIFIED receipt is authoritative: a later episode may reuse it.
	if _, ok := ReusePublished(f.receipts, receipt); ok {
		reused := receipt
		for _, prior := range f.receipts {
			if prior.IdempotencyKey() != key || !prior.VerifiedRemote {
				continue
			}
			reused.DriveFileID = prior.DriveFileID
			reused.DeliveryStatus = "DELIVERED"
			reused.VerifiedRemote = true
			if reused.VerificationMethod == "" {
				reused.VerificationMethod = prior.VerificationMethod
			}
			if reused.DriveLink == "" {
				reused.DriveLink = prior.DriveLink
			}
			break
		}
		if err := reused.Validate(); err != nil {
			return DeliveryReceipt{}, err
		}
		f.owners[key] = receipt.RunID
		f.receipts = append(f.receipts, reused)
		return reused, nil
	}
	// No verified receipt yet: only the owning run may start publication.
	if owner, exists := f.owners[key]; exists && owner != receipt.RunID {
		return DeliveryReceipt{}, fmt.Errorf("%w: %s owned by %s", ErrSecondPublisher, key, owner)
	}
	if f.publisher == nil {
		return DeliveryReceipt{}, errors.New("local finalizer has no publish port")
	}
	// Reserve the publication before the side-effect: two concurrent owners
	// must never both upload, even while the first call is still in flight.
	f.owners[key] = receipt.RunID
	published, err := f.publisher.PublishDelivered(ctx, event, receipt.OutputSHA256)
	if err != nil {
		receipt.DeliveryStatus = "DELIVERY_FAILED"
		receipt.VerifiedRemote = false
		f.receipts = append(f.receipts, receipt)
		return DeliveryReceipt{}, err
	}
	// The publisher owns the remote identity; the caller owns the plan/run
	// identity. Merge both instead of trusting either side to repeat the other.
	if published.RunID == "" {
		published.RunID = receipt.RunID
	}
	if published.PlanSHA256 == "" {
		published.PlanSHA256 = receipt.PlanSHA256
	}
	if published.OutputSHA256 == "" {
		published.OutputSHA256 = receipt.OutputSHA256
	}
	if published.DriveFolderID == "" {
		published.DriveFolderID = receipt.DriveFolderID
	}
	if published.VerificationMethod == "" {
		published.VerificationMethod = receipt.VerificationMethod
	}
	if err := published.Validate(); err != nil {
		return DeliveryReceipt{}, err
	}
	f.owners[key] = receipt.RunID
	f.receipts = append(f.receipts, published)
	return published, nil
}

// Receipts returns a copy for reporting and manifest generation.
func (f *LocalFinalizer) Receipts() []DeliveryReceipt {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]DeliveryReceipt(nil), f.receipts...)
}
