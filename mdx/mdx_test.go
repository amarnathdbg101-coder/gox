package mdx

import (
	"strings"
	"testing"
)

func TestSanitizeLaTeXAndNormalizeDelimiters(t *testing.T) {
	got := SanitizeLaTeX(`\frac{\alpha + \beta}{\sqrt{x}} \leq \infty \implies 100\%`)
	for _, want := range []string{"(α + β / √(x))", "≤", "∞", "⇒", "100%"} {
		if !strings.Contains(got, want) {
			t.Fatalf("SanitizeLaTeX = %q, missing %q", got, want)
		}
	}

	raw := "Inline \\(x^2\\) and:\n```go\nfmt.Println(\"\\(keep\\)\")\n```\n\\[a + b\\]"
	norm := NormalizeDelimiters(raw)
	if !strings.Contains(norm, "$x^2$") || !strings.Contains(norm, "$$a + b$$") || !strings.Contains(norm, `fmt.Println("\(keep\)")`) {
		t.Fatalf("unexpected NormalizeDelimiters output:\n%s", norm)
	}
}

func TestParseMarkdownBlocks(t *testing.T) {
	doc := `# Binary Search

A fast $O(\log n)$ algorithm.

> [!TIP]
> Works only on sorted arrays.

| Step | Complexity |
| --- | --- |
| Lookup | O(log n) |

` + "```go\nmid := (lo + hi) / 2\n```" + `

$$
T(n) = T(n/2) + O(1)
$$

- [x] Understand mid formula
1. Handle overflow`

	blocks := Parse(doc)
	if len(blocks) != 8 {
		t.Fatalf("expected 8 blocks, got %d: %+v", len(blocks), blocks)
	}
	if blocks[0].Type != BlockHeading || blocks[0].Level != 1 {
		t.Fatalf("unexpected heading block: %+v", blocks[0])
	}
	if blocks[2].Type != BlockCallout || blocks[2].Variant != "tip" {
		t.Fatalf("unexpected callout block: %+v", blocks[2])
	}
	if blocks[3].Type != BlockTable || len(blocks[3].Headers) != 2 || len(blocks[3].Rows) != 1 {
		t.Fatalf("unexpected table block: %+v", blocks[3])
	}
	if blocks[4].Type != BlockCode || blocks[4].Language != "go" {
		t.Fatalf("unexpected code block: %+v", blocks[4])
	}
	if blocks[5].Type != BlockFormula || !strings.Contains(blocks[5].Text, "T(n)") {
		t.Fatalf("unexpected formula block: %+v", blocks[5])
	}
	if blocks[6].Type != BlockChecklist || !blocks[6].Checked {
		t.Fatalf("expected checklist block at index 6, got %+v", blocks[6])
	}
}

func BenchmarkParseMarkdown(b *testing.B) {
	doc := "# Heading\n\nParagraph text.\n\n```go\nx := 1\n```\n\n| A | B |\n| - | - |\n| 1 | 2 |\n"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Parse(doc)
	}
}
