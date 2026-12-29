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

type options struct {
	contentType string
	isPublic    bool
}

// Option configures upload/storage parameters.
type Option func(*options)

func WithContentType(ct string) Option {
	return func(o *options) {
		o.contentType = ct
	}
}

func WithPublic(public bool) Option {
	return func(o *options) {
		o.isPublic = public
	}
}

// Client defines the unified cloud storage interface.
type Client interface {
	// Put uploads data from reader to the given storage key. Returns public URL or storage path.
	Put(ctx context.Context, key string, reader io.Reader, opts ...Option) (string, error)

	// PutBytes uploads byte slice to storage.
	PutBytes(ctx context.Context, key string, data []byte, opts ...Option) (string, error)

	// Get retrieves a file reader for the given storage key.
	Get(ctx context.Context, key string) (io.ReadCloser, error)

	// GetBytes retrieves file content as a byte slice.
	GetBytes(ctx context.Context, key string) ([]byte, error)

	// Delete removes a file from storage.
	Delete(ctx context.Context, key string) error

	// Exists checks if a file exists in storage.
	Exists(ctx context.Context, key string) (bool, error)

	// Size returns the size of the file in bytes.
	Size(ctx context.Context, key string) (int64, error)

	// PresignURL generates a temporary presigned download URL for private files.
	PresignURL(ctx context.Context, key string, expiry time.Duration) (string, error)
}
