package jsonx

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

var ErrPathNotFound = errors.New("jsonx: path not found")

// Get extracts raw JSON value at dot-separated path (e.g. "data.user.id" or "users.0.name")
// without unmarshaling the entire JSON payload into a struct.
func Get(data []byte, path string) ([]byte, error) {
	if len(data) == 0 || path == "" {
		return nil, ErrPathNotFound
	}

	keys := strings.Split(path, ".")
	current := bytes.TrimSpace(data)

	for _, key := range keys {
		if len(current) == 0 {
			return nil, ErrPathNotFound
		}

		if current[0] == '{' {
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(current, &obj); err != nil {
				return nil, err
			}
			val, ok := obj[key]
			if !ok {
				return nil, ErrPathNotFound
			}
			current = bytes.TrimSpace(val)
		} else if current[0] == '[' {
			idx, err := strconv.Atoi(key)
			if err != nil || idx < 0 {
				return nil, ErrPathNotFound
			}
			var arr []json.RawMessage
			if err := json.Unmarshal(current, &arr); err != nil {
				return nil, err
			}
			if idx >= len(arr) {
				return nil, ErrPathNotFound
			}
			current = bytes.TrimSpace(arr[idx])
		} else {
			return nil, ErrPathNotFound
		}
	}

	return current, nil
}

// GetString extracts string value at dot-separated path.
func GetString(data []byte, path string) string {
	val, err := Get(data, path)
	if err != nil || len(val) == 0 {
		return ""
	}
	var str string
	if err := json.Unmarshal(val, &str); err == nil {
		return str
	}
	return string(val)
}

// GetInt extracts int64 value at dot-separated path.
func GetInt(data []byte, path string) int64 {
	val, err := Get(data, path)
	if err != nil || len(val) == 0 {
		return 0
	}
	n, _ := strconv.ParseInt(string(val), 10, 64)
	return n
}

// GetFloat extracts float64 value at dot-separated path.
func GetFloat(data []byte, path string) float64 {
	val, err := Get(data, path)
	if err != nil || len(val) == 0 {
		return 0
	}
	f, _ := strconv.ParseFloat(string(val), 64)
	return f
}

// GetBool extracts boolean value at dot-separated path.
func GetBool(data []byte, path string) bool {
	val, err := Get(data, path)
	if err != nil || len(val) == 0 {
		return false
	}
	b, _ := strconv.ParseBool(string(val))
	return b
}
