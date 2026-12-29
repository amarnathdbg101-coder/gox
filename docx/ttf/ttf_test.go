package ttf_test

import (
	"testing"

	"github.com/amarnathdbg101-coder/gox/docx/ttf"
)

func TestDevanagariDetection(t *testing.T) {
	if !ttf.ContainsDevanagari("शर्मा किराना स्टोर") {
		t.Fatalf("expected Hindi string to be detected as Devanagari")
	}
	if !ttf.ContainsDevanagari("Order: आशीर्वाद आटा ₹250") {
		t.Fatalf("expected mixed-script string to be detected as Devanagari")
	}
	if ttf.ContainsDevanagari("ShopSilo Invoice #101") {
		t.Fatalf("expected pure ASCII string not to be detected as Devanagari")
	}
}

func TestNewPDFAndHelpers(t *testing.T) {
	p := ttf.New(ttf.PageSizeA4)
	if p.PageCount() != 1 {
		t.Fatalf("expected 1 page, got %d", p.PageCount())
	}
	p.DrawFilledRect(0, 0, ttf.PageSizeA4.W, 40, [3]uint8{15, 23, 42})
	p.DrawLine(20, 60, 575, 60, 1.0, [3]uint8{226, 232, 240})
	p.DrawRoundedRect(20, 80, 200, 40, 4, "F", [3]uint8{248, 250, 252})
	p.AddPage()
	if p.PageCount() != 2 {
		t.Fatalf("expected 2 pages, got %d", p.PageCount())
	}
	if p.Underlying() == nil {
		t.Fatalf("expected non-nil underlying gopdf")
	}
}
