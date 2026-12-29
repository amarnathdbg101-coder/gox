package storagex

import (
	"context"
	"io"
	"time"
)

// FileInfo holds metadata about a stored file.
type FileInfo struct {
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	ContentType  string    `json:"content_type"`
	LastModified time.Time `json:"last_modified"`
	URL          string    `json:"url"`
}

// Option configures upload/storage parameters.
type Option struct {
	ContentType string
	Public      bool
}

// Client defines the unified cloud storage interface.
type Client interface {
	// Put uploads data from reader to the given storage key. Returns public URL or storage path.
	Put(ctx context.Context, key string, reader io.Reader, opts ...Option) (string, error)

	// Get retrieves a file reader for the given storage key.
	Get(ctx context.Context, key string) (io.ReadCloser, error)

	// Delete removes a file from storage.
	Delete(ctx context.Context, key string) error

	// PresignURL generates a temporary presigned download URL for private files.
	PresignURL(ctx context.Context, key string, expiry time.Duration) (string, error)
}
