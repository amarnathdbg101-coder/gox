# filex

Zero-dependency secure file handling, path-traversal protection, streaming upload validation, atomic writes, and SHA-256 hashing for Go (`github.com/amarnathdbg101-coder/gox/filex`).

## The Problem

Handling user uploads and local/object-storage files repeatedly introduces critical bugs:
- Path traversal (`../../etc/passwd`) when joining user-supplied filenames.
- Spoofed `Content-Type` headers or file extensions (`evil.html` renamed to `notes.pdf`).
- Buffering entire multi-megabyte uploads in RAM just to check size or MIME type.
- Corrupted files when a process crashes mid-write.

## How `filex` Solves It

- **`SafeJoin(baseDir, relPath)`:** Strictly confines resolved paths inside `baseDir`, rejecting `../`, null bytes, and absolute-path escapes (`ErrPathTraversal`).
- **`InspectUpload(...)`:** Sniffs only the first 512 bytes for magic-byte MIME verification (`http.DetectContentType`), enforces `maxBytes` during streaming (`ErrFileTooLarge`), and returns a seamless `io.MultiReader` in `O(1)` memory.
- **`WriteAtomic(path, data, perm)`:** Writes to a same-directory temp file, calls `Sync()`, and atomically renames.
- **`SanitizeFilename`, `UniqueStorageKey`, `SHA256Reader`:** Clean ASCII slugification, S3/R2-ready keys, and `O(1)` memory streaming SHA-256 digests.

## Quick Start

```go
meta, stream, err := filex.InspectUpload(file, header.Filename, 8<<20, "image/png", "image/jpeg", "application/pdf")
if err != nil {
    // Handle filex.ErrUnsupportedMIME or filex.ErrFileTooLarge
}

key := filex.UniqueStorageKey("notes", meta.SafeFilename)
safePath, err := filex.SafeJoin("/var/app/uploads", key)
```
