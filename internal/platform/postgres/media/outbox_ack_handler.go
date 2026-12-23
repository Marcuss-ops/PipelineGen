package media

import "context"

// AckOnlyOutboxHandler terminates an event whose effect is already durable in
// the same transaction that emitted it. It exists so an audit event cannot
// turn into an infinite retry loop when no capability needs to consume it.
type AckOnlyOutboxHandler struct {
	// EventType is only documentation for operators; the worker keys the
	// registration by the type passed to RegisterHandler.
	EventType string
}

// Handle acknowledges the claim without doing work. The worker marks the
// event completed on a nil return (outbox_worker.go), which is exactly the
// desired terminal state for a certification audit record.
func (*AckOnlyOutboxHandler) Handle(context.Context, *OutboxClaim) error { return nil }
