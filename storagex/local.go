package storagex

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type LocalStorage struct {
	baseDir   string
	publicURL string
}

// NewLocalStorage creates a local filesystem storage driver.
func NewLocalStorage(baseDir string, publicURL string) (*LocalStorage, error) {
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("storagex: invalid base dir: %w", err)
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return nil, fmt.Errorf("storagex: failed to create base dir: %w", err)
	}

	return &LocalStorage{
		baseDir:   abs,
		publicURL: strings.TrimRight(publicURL, "/"),
	}, nil
}

func (s *LocalStorage) safePath(key string) (string, error) {
	key = filepath.FromSlash(strings.TrimLeft(key, "/\\"))
	fullPath := filepath.Join(s.baseDir, key)
	if !strings.HasPrefix(fullPath, s.baseDir) {
		return "", fmt.Errorf("storagex: path traversal detected: %s", key)
	}
	return fullPath, nil
}

func (s *LocalStorage) Put(ctx context.Context, key string, reader io.Reader, opts ...Option) (string, error) {
	fullPath, err := s.safePath(key)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return "", fmt.Errorf("storagex: failed to create parent dirs: %w", err)
	}

	f, err := os.Create(fullPath)
	if err != nil {
		return "", fmt.Errorf("storagex: failed to create file: %w", err)
	}
	defer f.Close()

	if _, err := io.Copy(f, reader); err != nil {
		return "", fmt.Errorf("storagex: failed to write file: %w", err)
	}

	url := key
	if s.publicURL != "" {
		url = fmt.Sprintf("%s/%s", s.publicURL, strings.TrimLeft(key, "/"))
	}
	return url, nil
}

func (s *LocalStorage) PutBytes(ctx context.Context, key string, data []byte, opts ...Option) (string, error) {
	return s.Put(ctx, key, bytes.NewReader(data), opts...)
}

func (s *LocalStorage) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	fullPath, err := s.safePath(key)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("storagex: file not found: %w", err)
		}
		return nil, fmt.Errorf("storagex: failed to open file: %w", err)
	}
	return f, nil
}

func (s *LocalStorage) GetBytes(ctx context.Context, key string) ([]byte, error) {
	rc, err := s.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func (s *LocalStorage) Delete(ctx context.Context, key string) error {
	fullPath, err := s.safePath(key)
	if err != nil {
		return err
	}

	if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("storagex: failed to delete file: %w", err)
	}
	return nil
}

func (s *LocalStorage) Exists(ctx context.Context, key string) (bool, error) {
	fullPath, err := s.safePath(key)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(fullPath)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

func (s *LocalStorage) Size(ctx context.Context, key string) (int64, error) {
	fullPath, err := s.safePath(key)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func (s *LocalStorage) PresignURL(ctx context.Context, key string, expiry time.Duration) (string, error) {
	fullPath, err := s.safePath(key)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(fullPath); err != nil {
		return "", fmt.Errorf("storagex: file not found: %w", err)
	}

	url := key
	if s.publicURL != "" {
		url = fmt.Sprintf("%s/%s?expires=%d", s.publicURL, strings.TrimLeft(key, "/"), time.Now().Add(expiry).Unix())
	}
	return url, nil
}
