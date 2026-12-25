package filex

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeJoinPreventsTraversal(t *testing.T) {
	base := t.TempDir()

	valid, err := SafeJoin(base, "notes/unit1/intro.pdf")
	if err != nil {
		t.Fatalf("SafeJoin(valid) error = %v", err)
	}
	if !strings.HasPrefix(valid, base) {
		t.Fatalf("expected path inside %s, got %s", base, valid)
	}

	for _, evil := range []string{"../etc/passwd", "a/../../secret", "/etc/passwd", "bad\x00.txt"} {
		if _, err := SafeJoin(base, evil); !errors.Is(err, ErrPathTraversal) {
			t.Fatalf("SafeJoin(%q) expected ErrPathTraversal, got %v", evil, err)
		}
	}
}

func TestInspectUploadStreamingAndLimits(t *testing.T) {
	// Valid PNG magic header + payload
	pngData := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte("A"), 600)...)
	meta, stream, err := InspectUpload(bytes.NewReader(pngData), "My Notes!!.PNG", 1024, "image/png", "application/pdf")
	if err != nil {
		t.Fatalf("InspectUpload(valid PNG) = %v", err)
	}
	if meta.SniffedMIME != "image/png" || meta.SafeFilename != "my-notes.png" {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	gotBytes, err := io.ReadAll(stream)
	if err != nil || !bytes.Equal(gotBytes, pngData) {
		t.Fatalf("stream mismatch: err=%v len=%d/%d", err, len(gotBytes), len(pngData))
	}

	// Spoofed extension: plain text disguised as .pdf
	if _, _, err := InspectUpload(strings.NewReader("<html>not a pdf</html>"), "fake.pdf", 1024, "application/pdf"); !errors.Is(err, ErrUnsupportedMIME) {
		t.Fatalf("expected ErrUnsupportedMIME for spoofed pdf, got %v", err)
	}

	// Oversized stream rejected during streaming
	_, oversizedStream, err := InspectUpload(bytes.NewReader(pngData), "big.png", 100, "image/png")
	if err != nil && !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}
	if oversizedStream != nil {
		if _, readErr := io.ReadAll(oversizedStream); !errors.Is(readErr, ErrFileTooLarge) {
			t.Fatalf("expected ErrFileTooLarge on stream read, got %v", readErr)
		}
	}
}

func TestWriteAtomicAndSHA256Reader(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sub", "data.bin")
	payload := []byte("hello atomic filex")

	if err := WriteAtomic(target, payload, 0o600); err != nil {
		t.Fatalf("WriteAtomic = %v", err)
	}
	readBack, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(readBack, payload) {
		t.Fatalf("ReadFile mismatch: %v", err)
	}

	digest, n, err := SHA256Reader(bytes.NewReader(payload))
	if err != nil || n != int64(len(payload)) || len(digest) != 64 {
		t.Fatalf("SHA256Reader = %q, n=%d, err=%v", digest, n, err)
	}
}

func TestEnsureDirAndCopyFile(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "nested", "folder")
	if err := EnsureDir(subDir); err != nil {
		t.Fatalf("EnsureDir failed: %v", err)
	}

	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(subDir, "dst.txt")
	payload := []byte("copy test")
	if err := os.WriteFile(src, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	n, err := CopyFile(src, dst)
	if err != nil || n != int64(len(payload)) {
		t.Fatalf("CopyFile failed: n=%d err=%v", n, err)
	}

	readBack, _ := os.ReadFile(dst)
	if !bytes.Equal(readBack, payload) {
		t.Fatal("CopyFile content mismatch")
	}
}

func BenchmarkSanitizeFilename(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = SanitizeFilename("2026 Semester #1 Notes (Final)!!.PDF")
	}
}
