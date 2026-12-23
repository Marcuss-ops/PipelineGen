package media

import (
	"context"
	"testing"
)

func TestAckOnlyOutboxHandlerTerminatesCertificationDecision(t *testing.T) {
	handler := &AckOnlyOutboxHandler{EventType: EventAssetCertificationDecision}
	if err := handler.Handle(context.Background(), &OutboxClaim{}); err != nil {
		t.Fatalf("audit-only event must ack, got %v", err)
	}
	if EventAssetCertificationDecision != "asset.certification.decision" {
		t.Fatalf("canonical event identity drifted: %q", EventAssetCertificationDecision)
	}
}
