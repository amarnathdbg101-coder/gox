package storagex

import (
	"bytes"
	"context"
	"io"
	"os"
	"testing"
)

func TestLocalStorage(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "storagex_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	store, err := NewLocalStorage(tmpDir, "http://localhost:8080/uploads")
	if err != nil {
		t.Fatalf("NewLocalStorage failed: %v", err)
	}

	ctx := context.Background()
	key := "products/item-1.png"
	content := []byte("fake-image-bytes")

	// Test Put
	url, err := store.Put(ctx, key, bytes.NewReader(content))
	if err != nil {
		t.Fatalf("Put failed: %v", err)
	}
	if url != "http://localhost:8080/uploads/products/item-1.png" {
		t.Errorf("unexpected URL: %s", url)
	}

	// Test Get
	reader, err := store.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}

	data, err := io.ReadAll(reader)
	reader.Close()
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(data, content) {
		t.Errorf("content mismatch: got %s, want %s", data, content)
	}

	// Test PresignURL
	presigned, err := store.PresignURL(ctx, key, 10)
	if err != nil {
		t.Fatalf("PresignURL failed: %v", err)
	}
	if presigned == "" {
		t.Errorf("expected presigned URL, got empty")
	}

	// Test Delete
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	_, err = store.Get(ctx, key)
	if err == nil {
		t.Errorf("expected error getting deleted file, got nil")
	}
}
