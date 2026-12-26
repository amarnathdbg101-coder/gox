package strx_test

import (
	"testing"

	"github.com/amarnathdbg101-coder/gox/strx"
)

func TestSlugAndTruncate(t *testing.T) {
	slug := strx.Slug("  My  First   Post!!  ")
	if slug != "my-first-post" {
		t.Fatalf("expected 'my-first-post', got '%s'", slug)
	}

	emptySlug := strx.Slug("")
	if emptySlug != "" {
		t.Fatalf("expected empty slug")
	}

	short := strx.Truncate("नमस्ते दुनिया 🚀", 7)
	if short == "" {
		t.Fatalf("expected non-empty truncated string")
	}

	shortEmpty := strx.Truncate("Short", 10)
	if shortEmpty != "Short" {
		t.Fatalf("expected untruncated string, got %s", shortEmpty)
	}
}

func TestCases(t *testing.T) {
	if strx.ToSnakeCase("UserID") != "user_id" {
		t.Fatalf("ToSnakeCase UserID failed: %s", strx.ToSnakeCase("UserID"))
	}
	if strx.ToSnakeCase("APIResponse") != "api_response" {
		t.Fatalf("ToSnakeCase APIResponse failed: %s", strx.ToSnakeCase("APIResponse"))
	}
	if strx.ToCamelCase("user_id") != "userId" {
		t.Fatalf("ToCamelCase failed")
	}
	if strx.ToKebabCase("user_id") != "user-id" {
		t.Fatalf("ToKebabCase failed")
	}
	if strx.ToPascalCase("user_id") != "UserId" {
		t.Fatalf("ToPascalCase failed")
	}

	stripped := strx.StripHTML("<p class=\"text\">Hello <script type=\"text/javascript\">alert(1)</script></p>")
	if stripped != "Hello alert(1)" {
		t.Fatalf("StripHTML failed: %s", stripped)
	}
}

func BenchmarkSlug(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = strx.Slug("  My  First   Post!!  ")
	}
}
