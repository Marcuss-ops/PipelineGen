package delivery

import (
	"context"
	"fmt"
	"strings"
)

// AdminUploadService is the application use case for an operator-directed
// upload into an already-resolved Drive folder. It keeps the CLI from
// choosing Drive write algorithms or calling infrastructure ports directly.
type AdminUploadService struct {
	publisher Publisher
}

// AdminUploadCommand describes one explicit-folder administrative publish.
type AdminUploadCommand struct {
	// LocalPath is a process-local input: the bytes are read by the publisher
	// in this process and never cross a serialization boundary.
	LocalPath string `json:"-"`
	FolderID  string
	Filename  string
	// TargetFileID pins an explicitly authorized update to one Drive object.
	// Use only after the caller has resolved and validated the existing ID.
	TargetFileID string
	Description  string
	// Optional identity carried by the canonical operator upload command.
	// ContentHash is the hex SHA-256 of the local bytes; IdempotencyKey makes
	// a resumed upload find the file it already created instead of writing a
	// duplicate; SizeBytes is the pre-computed length the uploader verifies.
	ContentHash    string
	IdempotencyKey string
	SizeBytes      int64
	// ConflictPolicy is the canonical Drive collision verdict. The zero value
	// keeps the historical admin behaviour (overwrite); an operator resuming a
	// large upload passes ConflictSkip so an already-present file is reused
	// instead of uploaded again.
	ConflictPolicy ConflictPolicy
}

// NewAdminUploadService constructs the admin upload use case.
func NewAdminUploadService(publisher Publisher) (*AdminUploadService, error) {
	if publisher == nil {
		return nil, fmt.Errorf("delivery: admin upload publisher is required")
	}
	return &AdminUploadService{publisher: publisher}, nil
}

// Publish sends the file through the canonical delivery.Publisher. The
// explicit folder is already resolved by the command's operator input, so
// the publisher must not consult a configured root or invent path segments.
func (s *AdminUploadService) Publish(ctx context.Context, cmd AdminUploadCommand) (*PublishResult, error) {
	if s == nil || s.publisher == nil {
		return nil, fmt.Errorf("delivery: admin upload service is not wired")
	}
	if strings.TrimSpace(cmd.LocalPath) == "" {
		return nil, fmt.Errorf("delivery: admin upload local path is required")
	}
	if strings.TrimSpace(cmd.FolderID) == "" {
		return nil, fmt.Errorf("delivery: admin upload folder ID is required")
	}
	if strings.TrimSpace(cmd.Filename) == "" {
		return nil, fmt.Errorf("delivery: admin upload filename is required")
	}

	policy := cmd.ConflictPolicy
	if policy == ConflictPolicyUnset {
		policy = ConflictOverwrite
	}
	result, err := s.publisher.Publish(ctx, PublishRequest{
		Destination:         DestinationAdmin,
		LocalPath:           cmd.LocalPath,
		Filename:            cmd.Filename,
		TargetFileID:        strings.TrimSpace(cmd.TargetFileID),
		Description:         cmd.Description,
		DestinationFolderID: cmd.FolderID,
		ConflictPolicy:      policy,
		ContentHash:         strings.TrimSpace(cmd.ContentHash),
		IdempotencyKey:      strings.TrimSpace(cmd.IdempotencyKey),
		SizeBytes:           cmd.SizeBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("delivery: admin upload %q: %w", cmd.Filename, err)
	}
	if result == nil || strings.TrimSpace(result.FileID) == "" {
		return nil, fmt.Errorf("delivery: admin upload %q returned no Drive file ID", cmd.Filename)
	}
	return result, nil
}
