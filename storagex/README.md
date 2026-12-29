# `storagex` — Unified Cloud & Local Storage Abstraction

Zero-dependency unified storage client for Go backends. Supports Local Filesystem (with path traversal defense) and easily extensible to S3/R2 object storage.

---

## Features

- **Unified Interface**: Clean abstraction (`Put`, `Get`, `Delete`, `PresignURL`) across storage backends.
- **Path Traversal Security**: Sanitizes and validates keys to prevent directory traversal attacks (`../`).
- **Zero External Dependencies**: Pure Go standard library implementation for local storage.

---

## Example Usage

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"

	"github.com/amarnathdbg101-coder/gox/storagex"
)

func main() {
	ctx := context.Background()

	// Initialize local storage driver
	store, err := storagex.NewLocalStorage("./uploads", "http://localhost:8080/files")
	if err != nil {
		log.Fatalf("storage init failed: %v", err)
	}

	// Upload a file
	url, err := store.Put(ctx, "invoices/inv-1001.pdf", bytes.NewReader([]byte("%PDF-1.4 ...")))
	if err != nil {
		log.Fatalf("upload failed: %v", err)
	}
	fmt.Printf("File uploaded successfully: %s\n", url)
}
```
