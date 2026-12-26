package jsonx

import (
	"encoding/json"
	"strings"
)

const defaultRedacted = "[REDACTED]"

// Mask redacts values of specified sensitive keys (e.g. "password", "card_number", "token")
// directly in raw JSON byte payload before writing to logs.
func Mask(data []byte, sensitiveKeys ...string) []byte {
	if len(data) == 0 || len(sensitiveKeys) == 0 {
		return data
	}

	targets := make(map[string]struct{}, len(sensitiveKeys))
	for _, k := range sensitiveKeys {
		targets[strings.ToLower(strings.TrimSpace(k))] = struct{}{}
	}

	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return data
	}

	maskValue(&root, targets)

	out, err := json.Marshal(root)
	if err != nil {
		return data
	}
	return out
}

// MaskString redacts values of specified sensitive keys in raw JSON string.
func MaskString(jsonStr string, sensitiveKeys ...string) string {
	masked := Mask([]byte(jsonStr), sensitiveKeys...)
	return string(masked)
}

func maskValue(val *any, targets map[string]struct{}) {
	if val == nil || *val == nil {
		return
	}

	switch v := (*val).(type) {
	case map[string]any:
		for k, child := range v {
			if _, exists := targets[strings.ToLower(k)]; exists {
				v[k] = defaultRedacted
			} else {
				maskValue(&child, targets)
				v[k] = child
			}
		}
	case []any:
		for i := range v {
			maskValue(&v[i], targets)
		}
	}
}
