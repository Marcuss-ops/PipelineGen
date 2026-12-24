package delivery

import "context"

// Publisher is the canonical contract for uploading files to Google Drive.
// It lives in the kernel so infrastructure adapters (e.g. platform/drive) can
// import the contract without importing the delivery capability.
type Publisher interface {
	Publish(ctx context.Context, req PublishRequest) (*PublishResult, error)

	// ResolveFolder resolves the Drive folder for a destination without
	// uploading a file. Used by capabilities that need folder-only lookups.
	ResolveFolder(ctx context.Context, req PublishRequest) (string, error)
}
