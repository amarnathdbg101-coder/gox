package jsonx_test

import (
	"strings"
	"testing"

	"github.com/amarnathdbg101-coder/gox/jsonx"
)

func TestGet(t *testing.T) {
	raw := []byte(`{
		"status": 200,
		"success": true,
		"data": {
			"user": {
				"id": "usr_12345",
				"age": 28,
				"score": 98.5
			},
			"items": ["apple", "banana"]
		}
	}`)

	if jsonx.GetString(raw, "data.user.id") != "usr_12345" {
		t.Fatalf("expected usr_12345, got %s", jsonx.GetString(raw, "data.user.id"))
	}

	if jsonx.GetInt(raw, "data.user.age") != 28 {
		t.Fatalf("expected 28, got %d", jsonx.GetInt(raw, "data.user.age"))
	}

	if jsonx.GetBool(raw, "success") != true {
		t.Fatalf("expected true, got %v", jsonx.GetBool(raw, "success"))
	}

	if jsonx.GetString(raw, "data.items.0") != "apple" {
		t.Fatalf("expected apple, got %s", jsonx.GetString(raw, "data.items.0"))
	}
}

func TestMask(t *testing.T) {
	raw := `{
		"user": "amarnath",
		"password": "secret_password_123",
		"credit_card": "4111-2222-3333-4444"
	}`

	masked := jsonx.MaskString(raw, "password", "credit_card")
	if strings.Contains(masked, "secret_password_123") || strings.Contains(masked, "4111-2222-3333-4444") {
		t.Fatalf("expected sensitive values to be redacted: %s", masked)
	}

	if !strings.Contains(masked, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] in masked JSON: %s", masked)
	}
}
