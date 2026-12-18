package mdx

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	mdLinkRx = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]+\)`)
	mdBoldRx = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	mdItalRx = regexp.MustCompile(`\*([^*]+)\*|_([^_]+)_`)
	mdStrike = regexp.MustCompile(`~~([^~]+)~~`)
	mdCodeRx = regexp.MustCompile("`([^`]+)`")
)

// BlockType identifies a parsed Markdown AST block.
type BlockType string

const (
	BlockHeading   BlockType = "heading"
	BlockParagraph BlockType = "paragraph"
	BlockCode      BlockType = "code"
	BlockFormula   BlockType = "formula"
	BlockTable     BlockType = "table"
	BlockCallout   BlockType = "callout"
	BlockQuote     BlockType = "quote"
	BlockListItem  BlockType = "list_item"
	BlockChecklist BlockType = "checklist"
	BlockDivider   BlockType = "divider"
)

// Block represents a single structured Markdown block for UI rendering or indexing.
type Block struct {
	Type     BlockType  `json:"type"`
	Text     string     `json:"text,omitempty"`
	Level    int        `json:"level,omitempty"`    // Heading level (1..6) or ordered list number
	Indent   int        `json:"indent,omitempty"`   // Nesting depth for indented list items
	Language string     `json:"language,omitempty"` // Code block language
	Checked  bool       `json:"checked,omitempty"`  // Checklist state
	Variant  string     `json:"variant,omitempty"`  // Callout variant: note, tip, warning, important, caution
	Headers  []string   `json:"headers,omitempty"`  // Table headers
	Rows     [][]string `json:"rows,omitempty"`     // Table data rows
}

// Parse parses Markdown (with math blocks, GFM tables, callouts, code fences, lists, headings)
// in a single O(N) pass into structured Blocks.
func Parse(markdown string) []Block {
	clean := strings.TrimSpace(strings.ReplaceAll(markdown, "\r\n", "\n"))
	if clean == "" {
		return nil
	}

	lines := strings.Split(clean, "\n")
	blocks := make([]Block, 0, len(lines)/2+1)

	var (
		inCode     bool
		codeLang   string
		codeBuf    strings.Builder
		inFormula  bool
		formulaBuf strings.Builder
		inTable    bool
		tableLines []string
		inCallout  bool
		calloutVar string
		calloutBuf strings.Builder
		paraBuf    strings.Builder
	)

	flushPara := func() {
		if paraBuf.Len() > 0 {
			blocks = append(blocks, Block{
				Type: BlockParagraph,
				Text: strings.TrimSpace(paraBuf.String()),
			})
			paraBuf.Reset()
		}
	}

	flushTable := func() {
		if inTable && len(tableLines) > 0 {
			headers, rows, raw := parseTableLines(tableLines)
			blocks = append(blocks, Block{
				Type:    BlockTable,
				Text:    raw,
				Headers: headers,
				Rows:    rows,
			})
			tableLines = nil
			inTable = false
		}
	}

	flushCallout := func() {
		if inCallout {
			if txt := strings.TrimSpace(calloutBuf.String()); txt != "" {
				blocks = append(blocks, Block{
					Type:    BlockCallout,
					Text:    txt,
					Variant: calloutVar,
				})
			}
			calloutBuf.Reset()
			calloutVar = ""
			inCallout = false
		}
	}

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)

		// 1. Fenced code blocks
		if strings.HasPrefix(trimmed, "```") {
			if !inCode {
				flushPara()
				flushTable()
				flushCallout()
				inCode = true
				codeLang = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			} else {
				blocks = append(blocks, Block{
					Type:     BlockCode,
					Language: codeLang,
					Text:     strings.TrimRight(codeBuf.String(), "\n"),
				})
				codeBuf.Reset()
				codeLang = ""
				inCode = false
			}
			continue
		}
		if inCode {
			codeBuf.WriteString(rawLine)
			codeBuf.WriteByte('\n')
			continue
		}

		// 2. Display math blocks ($$...$$ or \[...\])
		if strings.HasPrefix(trimmed, "$$") || trimmed == `\[` {
			if !inFormula {
				flushPara()
				flushTable()
				flushCallout()
				// Single-line $$...$$
				if strings.HasPrefix(trimmed, "$$") && len(trimmed) > 4 && strings.HasSuffix(trimmed, "$$") {
					expr := strings.TrimSpace(trimmed[2 : len(trimmed)-2])
					if expr != "" {
						blocks = append(blocks, Block{Type: BlockFormula, Text: expr})
					}
					continue
				}
				inFormula = true
				if after := strings.TrimSpace(strings.TrimPrefix(trimmed, "$$")); after != "" && trimmed != `\[` {
					formulaBuf.WriteString(after)
					formulaBuf.WriteByte('\n')
				}
			} else {
				blocks = append(blocks, Block{
					Type: BlockFormula,
					Text: strings.TrimSpace(formulaBuf.String()),
				})
				formulaBuf.Reset()
				inFormula = false
			}
			continue
		}
		if inFormula {
			if trimmed == `\]` {
				blocks = append(blocks, Block{
					Type: BlockFormula,
					Text: strings.TrimSpace(formulaBuf.String()),
				})
				formulaBuf.Reset()
				inFormula = false
				continue
			}
			formulaBuf.WriteString(rawLine)
			formulaBuf.WriteByte('\n')
			continue
		}

		// 3. Blank line flushes open non-code/formula blocks
		if trimmed == "" {
			flushPara()
			flushTable()
			flushCallout()
			continue
		}

		// 4. Tables
		if strings.HasPrefix(trimmed, "|") && strings.Contains(trimmed[1:], "|") {
			flushPara()
			flushCallout()
			inTable = true
			tableLines = append(tableLines, trimmed)
			continue
		}
		flushTable()

		// 5. Callouts & Blockquotes
		if strings.HasPrefix(trimmed, ">") {
			flushPara()
			content := strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
			if variant, rest, ok := parseCalloutHeader(content); ok {
				flushCallout()
				inCallout = true
				calloutVar = variant
				if rest != "" {
					calloutBuf.WriteString(rest)
					calloutBuf.WriteByte('\n')
				}
				continue
			}
			if inCallout {
				calloutBuf.WriteString(content)
				calloutBuf.WriteByte('\n')
				continue
			}
			blocks = append(blocks, Block{Type: BlockQuote, Text: content})
			continue
		}
		flushCallout()

		// 6. Divider
		if isDivider(trimmed) {
			flushPara()
			blocks = append(blocks, Block{Type: BlockDivider})
			continue
		}

		// 7. Heading (# .. ######)
		if level, title, ok := parseHeading(trimmed); ok {
			flushPara()
			blocks = append(blocks, Block{Type: BlockHeading, Level: level, Text: title})
			continue
		}

		// 8. Checklist (- [ ] / - [x])
		if checked, text, ok := parseChecklist(trimmed); ok {
			flushPara()
			blocks = append(blocks, Block{Type: BlockChecklist, Checked: checked, Indent: leadingIndent(rawLine), Text: text})
			continue
		}

		// 9. Ordered or Bullet List Item
		if order, text, ok := parseListItem(trimmed); ok {
			flushPara()
			blocks = append(blocks, Block{Type: BlockListItem, Level: order, Indent: leadingIndent(rawLine), Text: text})
			continue
		}

		// 10. Paragraph accumulation
		if paraBuf.Len() > 0 {
			paraBuf.WriteByte(' ')
		}
		paraBuf.WriteString(trimmed)
	}

	// Flush any unclosed trailing blocks
	if inCode {
		blocks = append(blocks, Block{Type: BlockCode, Language: codeLang, Text: strings.TrimRight(codeBuf.String(), "\n")})
	}
	if inFormula {
		if txt := strings.TrimSpace(formulaBuf.String()); txt != "" {
			blocks = append(blocks, Block{Type: BlockFormula, Text: txt})
		}
	}
	flushTable()
	flushCallout()
	flushPara()
	return blocks
}

// StripInlineMarkdown removes inline formatting (**bold**, *italic*, `code`, [link](url))
// while preserving readable text.
func StripInlineMarkdown(s string) string {
	s = mdLinkRx.ReplaceAllString(s, `$1`)
	s = mdCodeRx.ReplaceAllString(s, `$1`)
	s = mdBoldRx.ReplaceAllString(s, `$1$2`)
	s = mdItalRx.ReplaceAllString(s, `$1$2`)
	s = mdStrike.ReplaceAllString(s, `$1`)
	return s
}

// PlainText extracts clean plain text from Markdown + LaTeX for search indexing or previews.
func PlainText(markdown string) string {
	blocks := Parse(markdown)
	if len(blocks) == 0 {
		return ""
	}
	var b strings.Builder
	for _, blk := range blocks {
		txt := blk.Text
		if blk.Type == BlockFormula {
			txt = SanitizeLaTeX(txt)
		} else if blk.Type != BlockCode {
			txt = SanitizeLaTeX(StripInlineMarkdown(txt))
		}
		if txt == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(txt)
	}
	return b.String()
}

func leadingIndent(rawLine string) int {
	spaces := 0
	for i := 0; i < len(rawLine); i++ {
		if rawLine[i] == ' ' {
			spaces++
		} else if rawLine[i] == '\t' {
			spaces += 2
		} else {
			break
		}
	}
	return spaces / 2
}

func parseHeading(line string) (int, string, bool) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(line) || line[level] != ' ' {
		return 0, "", false
	}
	return level, strings.TrimSpace(line[level+1:]), true
}

func isDivider(line string) bool {
	if len(line) < 3 {
		return false
	}
	ch := line[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	for i := 0; i < len(line); i++ {
		if line[i] != ch {
			return false
		}
	}
	return true
}

func parseChecklist(line string) (bool, string, bool) {
	if strings.HasPrefix(line, "- [ ] ") {
		return false, strings.TrimSpace(line[6:]), true
	}
	if strings.HasPrefix(line, "- [x] ") || strings.HasPrefix(line, "- [X] ") {
		return true, strings.TrimSpace(line[6:]), true
	}
	return false, "", false
}

func parseListItem(line string) (int, string, bool) {
	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "• ") {
		return 0, strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(line, "- "), "* "), "• ")), true
	}
	i := 0
	for i < len(line) && unicode.IsDigit(rune(line[i])) {
		i++
	}
	if i > 0 && i+1 < len(line) && line[i] == '.' && line[i+1] == ' ' {
		order := 0
		for j := 0; j < i; j++ {
			order = order*10 + int(line[j]-'0')
		}
		return order, strings.TrimSpace(line[i+2:]), true
	}
	return 0, "", false
}

func parseCalloutHeader(content string) (variant, rest string, ok bool) {
	lower := strings.ToLower(content)
	for _, v := range []string{"note", "tip", "warning", "important", "caution"} {
		tag := "[!" + v + "]"
		if strings.HasPrefix(lower, tag) {
			return v, strings.TrimSpace(content[len(tag):]), true
		}
	}
	return "", "", false
}

func parseTableLines(lines []string) (headers []string, rows [][]string, raw string) {
	raw = strings.Join(lines, "\n")
	for i, line := range lines {
		cells := splitTableRow(line)
		if i == 0 {
			headers = cells
			continue
		}
		if i == 1 && isTableSeparatorRow(cells) {
			continue
		}
		rows = append(rows, cells)
	}
	return headers, rows, raw
}

func splitTableRow(line string) []string {
	trimmed := strings.Trim(line, "| ")
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

func isTableSeparatorRow(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.Trim(c, "-: ")
		if c != "" {
			return false
		}
	}
	return true
}
