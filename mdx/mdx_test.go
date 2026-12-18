package mdx

import (
	"strings"
	"testing"
)

func TestSanitizeLatexUniversalParity(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Arbitrary unpredicted words like cent and example",
			input:    `For \example: 50 \cent`,
			expected: "For example: 50 cent",
		},
		{
			name:     "Greek symbols and operators",
			input:    `\alpha + \beta = \gamma and \tau = r \times F`,
			expected: "α + β = γ and τ = r × F",
		},
		{
			name:     "Nested macros with braces",
			input:    `\text{Hello World} \customTag{Important Concept}`,
			expected: "Hello World Important Concept",
		},
		{
			name:     "Fractions and square roots",
			input:    `Speed = \frac{\Delta x}{\Delta t} and \sqrt{16}`,
			expected: "Speed = (Δ x / Δ t) and √(16)",
		},
		{
			name:     "Punctuation un-escaping",
			input:    `100\% score in \$50 test with \_var`,
			expected: "100% score in $50 test with _var",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := SanitizeLaTeX(tt.input)
			if actual != tt.expected {
				t.Errorf("SanitizeLaTeX(%q) = %q, expected %q", tt.input, actual, tt.expected)
			}
		})
	}
}

func TestGenerateSpokenTranscriptParity(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		contains   []string
		notContain []string
	}{
		{
			name:       "Calculus integral and fraction conversion",
			input:      `The formula is $$\int_0^1 \frac{x^2}{2} dx$$`,
			contains:   []string{"definite integral from 0 to 1 of", "divided by 2", "x squared"},
			notContain: []string{`\int`, `\frac`, `$`, `\`, `^`},
		},
		{
			name:       "Bold highlighted text never says one or keeps asterisks",
			input:      `The **Newton's Second Law** states that $F = ma$`,
			contains:   []string{"Newton's Second Law", "F = ma"},
			notContain: []string{"**", " one ", "$"},
		},
		{
			name:       "Pedagogical steps and academic abbreviations",
			input:      `Step 1: Calculate acceleration w.r.t. time. e.g., when $a = 5 m/s^2$`,
			contains:   []string{"Step 1.", "with respect to", "for example", "meters per second squared"},
			notContain: []string{"w.r.t.", "e.g.", "m/s^2", "$"},
		},
		{
			name:       "Quadratic formula with nested sqrt in fraction and text macro",
			input:      `The roots are $$x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}$$ with speed $v = 10\text{ m/s}$`,
			contains:   []string{"divided by 2a", "square root of", "b squared", "plus or minus", "10 meters per second"},
			notContain: []string{"frac", "text", `\frac`, `\sqrt`, `\text`, "$", `\`},
		},
		{
			name:       "Markdown blockquote and emoji translation",
			input:      "> 💡 **Pro Tip:** Remember that $v_f = v_i + at$\n> ⚠️ Watch out for units!",
			contains:   []string{"Pro tip:", "v final = v initial + at", "Watch out, exam trap warning:"},
			notContain: []string{">", "💡", "⚠️", "v_f", "v_i"},
		},
		{
			name:       "LaTeX environments and chemistry reactions",
			input:      "\\begin{aligned} CaCO_3(s) \\xrightarrow{\\Delta} CaO(s) + CO_2(g) \\end{aligned}",
			contains:   []string{"solid", "reacts under heat to form", "carbon dioxide", "gas"},
			notContain: []string{"begin", "aligned", "end", `\xrightarrow`, `\Delta`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transcript := GenerateSpokenTranscript(tt.input)
			for _, exp := range tt.contains {
				if !strings.Contains(transcript, exp) {
					t.Errorf("Expected transcript to contain %q, but got: %q", exp, transcript)
				}
			}
			for _, notExp := range tt.notContain {
				if strings.Contains(transcript, notExp) {
					t.Errorf("Expected transcript NOT to contain %q, but got: %q", notExp, transcript)
				}
			}
		})
	}
}

func TestNormalizeDelimitersAndParseBlocks(t *testing.T) {
	raw := "Inline \\(x^2\\), literal `\\(keep_inline\\)`, and:\n```go\nfmt.Println(\"\\(keep\\)\")\n```\n\\[a + b\\]"
	norm := NormalizeDelimiters(raw)
	if !strings.Contains(norm, "$x^2$") || !strings.Contains(norm, "$$a + b$$") || !strings.Contains(norm, "`\\(keep_inline\\)`") || !strings.Contains(norm, `fmt.Println("\(keep\)")`) {
		t.Fatalf("unexpected NormalizeDelimiters output:\n%s", norm)
	}

	plain := PlainText("# **Binary** [Search](https://example.com)\n\nUse `mid` with $\\alpha$")
	if plain != "Binary Search Use mid with $α$" {
		t.Fatalf("unexpected PlainText: %q", plain)
	}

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
	if blocks[0].Type != BlockHeading || blocks[2].Type != BlockCallout || blocks[3].Type != BlockTable || blocks[4].Type != BlockCode || blocks[5].Type != BlockFormula || blocks[6].Type != BlockChecklist || blocks[7].Type != BlockListItem {
		t.Fatalf("unexpected blocks: %+v", blocks)
	}
}

func BenchmarkParseMarkdown(b *testing.B) {
	doc := "# Heading\n\nParagraph text.\n\n```go\nx := 1\n```\n\n| A | B |\n| - | - |\n| 1 | 2 |\n"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Parse(doc)
	}
}
