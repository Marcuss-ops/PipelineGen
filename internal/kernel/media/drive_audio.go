package media

import (
	"context"
	"io"
)

// DriveAudioFile is a Drive file entry used by the audio normalization flow.
type DriveAudioFile struct {
	ID       string
	Name     string
	MimeType string
}

// DriveAudioReader is the read-only Drive surface used by audio normalization.
type DriveAudioReader interface {
	ListFiles(ctx context.Context, parentID string) ([]DriveAudioFile, error)
	DownloadFile(ctx context.Context, fileID string) (io.ReadCloser, error)
}
