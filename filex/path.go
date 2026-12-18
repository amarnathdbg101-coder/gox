package filex

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// SafeJoin joins baseDir and relPath while guaranteeing the resulting path stays strictly inside baseDir.
// Rejects null bytes, absolute relPaths, and "../" escapes.
func SafeJoin(baseDir, relPath string) (string, error) {
	if baseDir == "" || relPath == "" {
		return "", ErrInvalidFilename
	}
	if strings.ContainsRune(relPath, '\x00') || strings.ContainsRune(baseDir, '\x00') {
		return "", ErrPathTraversal
	}
	if filepath.IsAbs(relPath) || filepath.VolumeName(relPath) != "" || strings.HasPrefix(relPath, "/") || strings.HasPrefix(relPath, "\\") {
		return "", ErrPathTraversal
	}

	absBase, err := filepath.Abs(filepath.Clean(baseDir))
	if err != nil {
		return "", fmt.Errorf("filex: invalid base dir: %w", err)
	}
	joined := filepath.Join(absBase, filepath.Clean(relPath))
	rel, err := filepath.Rel(absBase, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", ErrPathTraversal
	}
	return joined, nil
}

// SanitizeFilename produces a safe ASCII filename preserving a clean lowercase extension.
func SanitizeFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == ".." {
		return "file"
	}
	ext := strings.ToLower(filepath.Ext(base))
	stem := strings.TrimSuffix(base, filepath.Ext(base))

	var b strings.Builder
	b.Grow(len(stem))
	lastDash := false
	for i := 0; i < len(stem); i++ {
		c := stem[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if isAlphaNum {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			b.WriteByte(c)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	cleanStem := strings.Trim(b.String(), "-")
	if cleanStem == "" {
		cleanStem = "file"
	}
	return cleanStem + ext
}

// UniqueStorageKey creates a clean, collision-resistant object storage key (e.g. for S3/R2).
func UniqueStorageKey(folder, filename string) string {
	safe := SanitizeFilename(filename)
	cleanFolder := strings.Trim(path.Clean("/"+strings.ReplaceAll(folder, "\\", "/")), "/")
	key := fmt.Sprintf("%d_%s", time.Now().UnixNano(), safe)
	if cleanFolder == "" || cleanFolder == "." {
		return key
	}
	return cleanFolder + "/" + key
}
