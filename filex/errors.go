package filex

import "errors"

var (
	// ErrPathTraversal indicates a path attempted to escape the configured base directory.
	ErrPathTraversal = errors.New("filex: path traversal detected")
	// ErrFileTooLarge indicates the file or stream exceeded the maximum allowed byte limit.
	ErrFileTooLarge = errors.New("filex: file exceeds maximum allowed size")
	// ErrUnsupportedMIME indicates the sniffed MIME type is not in the allowed list.
	ErrUnsupportedMIME = errors.New("filex: unsupported file content type")
	// ErrEmptyFile indicates the uploaded file or stream contained zero bytes.
	ErrEmptyFile = errors.New("filex: empty file")
	// ErrInvalidFilename indicates an empty or invalid filename.
	ErrInvalidFilename = errors.New("filex: invalid filename")
)
