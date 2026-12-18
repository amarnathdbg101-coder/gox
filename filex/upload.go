package filex

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// UploadMeta describes a validated streaming upload.
type UploadMeta struct {
	SafeFilename string
	SniffedMIME  string
}

// InspectUpload validates an upload stream in O(1) memory by sniffing only the first 512 bytes
// for magic-byte MIME detection and wrapping the stream with a strict maxBytes limit.
// Callers should read from the returned io.Reader, which replays the sniffed header seamlessly.
func InspectUpload(r io.Reader, filename string, maxBytes int64, allowedMIMEs ...string) (*UploadMeta, io.Reader, error) {
	if r == nil || strings.TrimSpace(filename) == "" {
		return nil, nil, ErrInvalidFilename
	}

	header := make([]byte, 512)
	n, err := io.ReadFull(r, header)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, nil, fmt.Errorf("filex: read header failed: %w", err)
	}
	if n == 0 {
		return nil, nil, ErrEmptyFile
	}
	header = header[:n]

	if maxBytes > 0 && int64(n) > maxBytes {
		return nil, nil, ErrFileTooLarge
	}

	sniffed := normalizeMIME(http.DetectContentType(header))
	if len(allowedMIMEs) > 0 && !isAllowedMIME(sniffed, allowedMIMEs) {
		return nil, nil, fmt.Errorf("%w: %s", ErrUnsupportedMIME, sniffed)
	}

	var rest io.Reader = r
	if maxBytes > 0 {
		remaining := maxBytes - int64(n)
		rest = &limitedErrorReader{r: r, n: remaining}
	}

	meta := &UploadMeta{
		SafeFilename: SanitizeFilename(filename),
		SniffedMIME:  sniffed,
	}
	return meta, io.MultiReader(bytes.NewReader(header), rest), nil
}

type limitedErrorReader struct {
	r io.Reader
	n int64
}

func (l *limitedErrorReader) Read(p []byte) (int, error) {
	if l.n <= 0 {
		var probe [1]byte
		n, err := l.r.Read(probe[:])
		if n > 0 {
			return 0, ErrFileTooLarge
		}
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.r.Read(p)
	l.n -= int64(n)
	return n, err
}

// WriteAtomic writes data to a temporary file in the target directory, syncs it to disk,
// and atomically renames it to targetPath so partial writes never corrupt existing files.
func WriteAtomic(targetPath string, data []byte, perm os.FileMode) error {
	if targetPath == "" {
		return ErrInvalidFilename
	}
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("filex: mkdir failed: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("filex: create temp file failed: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("filex: write temp file failed: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		return fmt.Errorf("filex: chmod temp file failed: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("filex: sync temp file failed: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("filex: close temp file failed: %w", err)
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		return fmt.Errorf("filex: atomic rename failed: %w", err)
	}
	cleanup = false
	return nil
}

// SHA256Reader computes the lowercase hex SHA-256 digest of a stream in O(1) memory.
func SHA256Reader(r io.Reader) (digest string, bytesRead int64, err error) {
	h := sha256.New()
	n, err := io.Copy(h, r)
	if err != nil {
		return "", n, fmt.Errorf("filex: sha256 stream failed: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func normalizeMIME(mime string) string {
	if idx := strings.IndexByte(mime, ';'); idx >= 0 {
		mime = mime[:idx]
	}
	return strings.ToLower(strings.TrimSpace(mime))
}

func isAllowedMIME(sniffed string, allowed []string) bool {
	for _, a := range allowed {
		if strings.EqualFold(strings.TrimSpace(a), sniffed) {
			return true
		}
	}
	return false
}
