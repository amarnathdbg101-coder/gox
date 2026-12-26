# `filex` — Secure File Handling, Path Traversal Guard & Atomic Writes

A zero-dependency file utilities library for Go featuring **strict path-traversal protection**, **streaming multipart upload validation**, **atomic file writes**, and **S3/R2-ready slugification** (`github.com/amarnathdbg101-coder/gox/filex`).

---

## 🚀 Complete Feature & Method Reference

### 1. Path-Traversal Escaping Protection (`SafeJoin`)
```go
// Confines resolved path inside baseDir, rejecting ../ and null bytes
safePath, err := filex.SafeJoin("/var/app/uploads", userInputPath)
if err != nil {
	// Returns filex.ErrPathTraversal if path escapes baseDir
}
```

### 2. Streaming Upload Sniffing & MIME Validation (`InspectUpload`)
```go
// Sniffs first 512 bytes for magic-byte MIME detection, enforces max size, and returns MultiReader
meta, stream, err := filex.InspectUpload(
	file,
	header.Filename,
	8<<20, // 8 MB max limit
	"image/png", "image/jpeg", "application/pdf",
)
if err != nil {
	// Handles filex.ErrFileTooLarge or filex.ErrUnsupportedMIME
}

fmt.Printf("Safe Filename: %s (MIME: %s, Size: %d bytes)\n", meta.SafeFilename, meta.DetectedMIME, meta.Size)
```

### 3. Crash-Safe Atomic File Writes (`WriteAtomic`)
```go
// Writes data to temporary file in same directory, flushes disk buffers, and renames atomically
err := filex.WriteAtomic("/var/app/config.json", jsonData, 0644)
```

### 4. Slugification & Hash Calculation (`SanitizeFilename`, `SHA256Reader`)
```go
// Clean ASCII filename slugification
cleanName := filex.SanitizeFilename("My Resume (Final) #2026.pdf")
// Output: "My_Resume_Final_2026.pdf"

// S3/R2 object storage key generation
key := filex.UniqueStorageKey("notes/user_42", cleanName)

// Stream SHA-256 hash calculation in O(1) memory
hashHex, err := filex.SHA256Reader(reader)
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `filex.SafeJoin(baseDir, relPath)` | Joins paths ensuring resolved result stays inside `baseDir` |
| `filex.InspectUpload(r, name, maxBytes, allowedMIMEs...)` | Sniffs magic bytes MIME type, checks size, and returns `(UploadMetadata, io.Reader, error)` |
| `filex.WriteAtomic(path, data, perm)` | Writes temp file, flushes disk buffers, and renames atomically |
| `filex.SanitizeFilename(name)` | Sanitizes user filename into safe ASCII string |
| `filex.UniqueStorageKey(prefix, name)` | Generates collision-resistant timestamped object storage key |
| `filex.SHA256Reader(r)` | Calculates SHA-256 hex digest while reading stream |
| `filex.EnsureDir(dir, perm)` | Creates directory structure if missing |
| `filex.ErrPathTraversal` | Error returned when path escapes base directory |
| `filex.ErrFileTooLarge` | Error returned when upload exceeds size limit |
| `filex.ErrUnsupportedMIME` | Error returned when magic bytes MIME type is disallowed |
