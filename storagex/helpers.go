package storagex

import (
	"path/filepath"
	"regexp"
	"strings"
)

var nonAlnumRegexp = regexp.MustCompile(`[^a-zA-Z0-9_.-]+`)

// SanitizeFilename cleans unsafe characters from uploaded filenames.
func SanitizeFilename(filename string) string {
	base := filepath.Base(filename)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)

	cleanName := nonAlnumRegexp.ReplaceAllString(name, "_")
	cleanExt := nonAlnumRegexp.ReplaceAllString(ext, "")

	if cleanName == "" {
		cleanName = "file"
	}
	return cleanName + cleanExt
}
