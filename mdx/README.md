# `mdx` — High-Speed Markdown AST & LaTeX Sanitizer

A zero-dependency single-pass Markdown AST block parser and LaTeX/KaTeX sanitizer for Go (`github.com/amarnathdbg101-coder/gox/mdx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Delimiter Normalization (`NormalizeDelimiters`)
```go
// Normalizes LLM LaTeX delimiters (\[...\] and \(...\)) into $$...$$ and $...$
rawLLM := `The formula is \[ \int_0^\infty f(x) dx \] and \(\alpha \le \beta\)`
cleanMD := mdx.NormalizeDelimiters(rawLLM)
// Output: "The formula is $$ \int_0^\infty f(x) dx $$ and $\alpha \le \beta$"
```

### 2. Single-Pass O(N) AST Block Parsing (`Parse`)
```go
// Parses markdown into structured UI blocks (headings, code, formulas, callouts, tables)
blocks := mdx.Parse(markdownText)

for _, b := range blocks {
	switch b.Type {
	case mdx.BlockHeading1, mdx.BlockHeading2:
		fmt.Printf("Heading: %s\n", b.Content)
	case mdx.BlockFormula:
		fmt.Printf("LaTeX: %s\n", b.Content)
	case mdx.BlockCode:
		fmt.Printf("Code (%s): %s\n", b.Language, b.Content)
	}
}
```

### 3. LaTeX-to-Unicode Plain Text Sanitizer (`SanitizeLaTeX`)
```go
// Converts raw TeX equations into clean Unicode plain text for search indexing & previews
plain := mdx.SanitizeLaTeX(`\frac{\alpha + \beta}{\sqrt{x}} \leq \infty`)
// Output: "(α + β / √(x)) ≤ ∞"

spoken := mdx.LaTeXToSpoken(`E = mc^2`)
// Output: "E equals m c squared"
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `mdx.Parse(markdown)` | Parses markdown string into `[]MarkdownBlock` in single $O(N)$ pass |
| `mdx.NormalizeDelimiters(text)` | Converts `\[...\]` and `\(...\)` into standard `$$...$$` and `$...$` |
| `mdx.SanitizeLaTeX(tex)` | Converts TeX expressions to clean Unicode plain text |
| `mdx.LaTeXToSpoken(tex)` | Converts TeX math to spoken English string for TTS / screen readers |
| `mdx.BlockType` | Block types: `BlockParagraph`, `BlockHeading1..3`, `BlockCode`, `BlockFormula`, `BlockCallout`, `BlockTable`, `BlockList`, `BlockChecklist`, `BlockDivider` |
| `MarkdownBlock` | Struct fields: `Type`, `Content`, `Language`, `Extra`, `Children` |
