# mdx

Zero-dependency single-pass Markdown AST block parser and LaTeX/KaTeX sanitizer for Go (`github.com/amarnathdbg101-coder/gox/mdx`).

## The Problem

AI chat, EdTech, and documentation backends frequently need to:
- Offload heavy Markdown parsing from mobile/web clients to the Go server (`heading`, `code`, `formula`, `table`, `callout`, `checklist`, `list_item`).
- Normalize LLM-emitted `\[...\]` / `\(...\)` delimiters into `$$...$$` / `$...$` without breaking fenced code blocks.
- Convert LaTeX equations (`\frac{\alpha}{\sqrt{x}}`) into clean Unicode plain text for previews, search indexing, PDFs, or notifications.

## Quick Start

```go
// 1. Normalize LaTeX delimiters for KaTeX/Flutter renderers
cleanMD := mdx.NormalizeDelimiters(llmOutput)

// 2. Parse into structured UI blocks in a single O(N) pass
blocks := mdx.Parse(cleanMD)

// 3. Convert LaTeX to clean Unicode plain text
preview := mdx.SanitizeLaTeX(`\frac{\alpha + \beta}{\sqrt{x}} \leq \infty`)
// Output: "(α + β / √(x)) ≤ ∞"
```
