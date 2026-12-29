package docx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
)

// ParagraphStyle customizes text formatting for a Word document paragraph.
type ParagraphStyle struct {
	Bold      bool
	Italic    bool
	Underline bool
	ColorHex  string // e.g. "2563EB" (without #)
	SizePt    int    // font size in points (default 11)
	Align     Align
}

// Document generates genuine Microsoft Word Office Open XML (.docx) files with zero external
// dependencies (pure Go stdlib archive/zip).
type Document struct {
	body   strings.Builder
	title  string
	author string
}

// NewDocument creates a new native Microsoft Word (.docx) document builder.
func NewDocument() *Document {
	return &Document{}
}

// SetMetadata sets core Word document title and author metadata.
func (d *Document) SetMetadata(title, author string) *Document {
	d.title = title
	d.author = author
	return d
}

// AddHeading appends a heading (level 1, 2, or 3) to the Word document.
func (d *Document) AddHeading(level int, text string) *Document {
	size := 32 // half-points: 16pt
	color := "0F172A"
	switch {
	case level <= 1:
		size = 40 // 20pt
		color = "1E3A8A"
	case level == 2:
		size = 30 // 15pt
		color = "2563EB"
	default:
		size = 24 // 12pt
		color = "334155"
	}
	fmt.Fprintf(&d.body,
		`<w:p><w:pPr><w:spacing w:before="200" w:after="100"/></w:pPr>`+
			`<w:r><w:rPr><w:b/><w:color w:val="%s"/><w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr>`+
			`<w:t xml:space="preserve">%s</w:t></w:r></w:p>`,
		color, size, size, xmlEscape(text),
	)
	return d
}

// AddParagraph appends a plain body paragraph to the Word document.
func (d *Document) AddParagraph(text string) *Document {
	return d.AddStyledParagraph(text, ParagraphStyle{SizePt: 11})
}

// AddStyledParagraph appends a formatted paragraph with bold/italic/color/alignment.
func (d *Document) AddStyledParagraph(text string, style ParagraphStyle) *Document {
	sizePt := style.SizePt
	if sizePt <= 0 {
		sizePt = 11
	}
	halfPts := sizePt * 2
	colorHex := strings.TrimPrefix(style.ColorHex, "#")
	if colorHex == "" {
		colorHex = "0F172A"
	}

	jc := "left"
	switch style.Align {
	case AlignCenter:
		jc = "center"
	case AlignRight:
		jc = "right"
	}

	var rPr strings.Builder
	if style.Bold {
		rPr.WriteString(`<w:b/>`)
	}
	if style.Italic {
		rPr.WriteString(`<w:i/>`)
	}
	if style.Underline {
		rPr.WriteString(`<w:u w:val="single"/>`)
	}
	fmt.Fprintf(&rPr, `<w:color w:val="%s"/><w:sz w:val="%d"/><w:szCs w:val="%d"/>`, colorHex, halfPts, halfPts)

	fmt.Fprintf(&d.body,
		`<w:p><w:pPr><w:jc w:val="%s"/><w:spacing w:after="120"/></w:pPr>`+
			`<w:r><w:rPr>%s</w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`,
		jc, rPr.String(), xmlEscape(text),
	)
	return d
}

// AddBullet appends a clean bullet-list item paragraph.
func (d *Document) AddBullet(text string) *Document {
	fmt.Fprintf(&d.body,
		`<w:p><w:pPr><w:ind w:left="360"/><w:spacing w:after="80"/></w:pPr>`+
			`<w:r><w:rPr><w:b/><w:color w:val="2563EB"/><w:sz w:val="22"/></w:rPr><w:t xml:space="preserve">•  </w:t></w:r>`+
			`<w:r><w:rPr><w:color w:val="0F172A"/><w:sz w:val="22"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`,
		xmlEscape(text),
	)
	return d
}

// AddDivider appends a horizontal divider line across the page.
func (d *Document) AddDivider() *Document {
	d.body.WriteString(
		`<w:p><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="CBD5E1"/></w:pBdr>` +
			`<w:spacing w:before="80" w:after="120"/></w:pPr></w:p>`,
	)
	return d
}

// AddPageBreak inserts a hard page break into the Word document.
func (d *Document) AddPageBreak() *Document {
	d.body.WriteString(`<w:p><w:r><w:br w:type="page"/></w:r></w:p>`)
	return d
}

// AddTable appends a styled table with a blue bold header row, borders, and zebra striping.
func (d *Document) AddTable(headers []string, rows [][]string) *Document {
	d.body.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/>` +
		`<w:tblBorders>` +
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/>` +
		`<w:left w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/>` +
		`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/>` +
		`<w:right w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/>` +
		`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="E2E8F0"/>` +
		`<w:insideV w:val="single" w:sz="4" w:space="0" w:color="E2E8F0"/>` +
		`</w:tblBorders></w:tblPr>`)

	if len(headers) > 0 {
		d.body.WriteString(`<w:tr>`)
		for _, h := range headers {
			fmt.Fprintf(&d.body,
				`<w:tc><w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="2563EB"/>`+
					`<w:tcMar><w:top w:w="80" w:type="dxa"/><w:bottom w:w="80" w:type="dxa"/><w:left w:w="120" w:type="dxa"/><w:right w:w="120" w:type="dxa"/></w:tcMar></w:tcPr>`+
					`<w:p><w:r><w:rPr><w:b/><w:color w:val="FFFFFF"/><w:sz w:val="20"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p></w:tc>`,
				xmlEscape(h),
			)
		}
		d.body.WriteString(`</w:tr>`)
	}

	for rIdx, row := range rows {
		bg := "FFFFFF"
		if rIdx%2 == 0 {
			bg = "F8FAFC"
		}
		d.body.WriteString(`<w:tr>`)
		for _, cell := range row {
			fmt.Fprintf(&d.body,
				`<w:tc><w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="%s"/>`+
					`<w:tcMar><w:top w:w="70" w:type="dxa"/><w:bottom w:w="70" w:type="dxa"/><w:left w:w="120" w:type="dxa"/><w:right w:w="120" w:type="dxa"/></w:tcMar></w:tcPr>`+
					`<w:p><w:r><w:rPr><w:color w:val="0F172A"/><w:sz w:val="20"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p></w:tc>`,
				bg, xmlEscape(cell),
			)
		}
		d.body.WriteString(`</w:tr>`)
	}

	d.body.WriteString(`</w:tbl><w:p/>`)
	return d
}

// Bytes compiles and returns genuine Microsoft Word .docx bytes.
func (d *Document) Bytes() ([]byte, error) {
	var buf bytes.Buffer
	if _, err := d.WriteTo(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteTo streams the compiled .docx ZIP archive directly to w. Implements io.WriterTo.
func (d *Document) WriteTo(w io.Writer) (int64, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)

	writeFile := func(name, content string) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write([]byte(content))
		return err
	}

	const contentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`</Types>`
	if err := writeFile("[Content_Types].xml", contentTypes); err != nil {
		return 0, err
	}

	const rels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
		`</Relationships>`
	if err := writeFile("_rels/.rels", rels); err != nil {
		return 0, err
	}

	coreXML := fmt.Sprintf(
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">`+
			`<dc:title>%s</dc:title><dc:creator>%s</dc:creator>`+
			`</cp:coreProperties>`,
		xmlEscape(d.title), xmlEscape(d.author),
	)
	if err := writeFile("docProps/core.xml", coreXML); err != nil {
		return 0, err
	}

	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:body>` + d.body.String() +
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1080" w:right="1080" w:bottom="1080" w:left="1080"/></w:sectPr>` +
		`</w:body></w:document>`
	if err := writeFile("word/document.xml", docXML); err != nil {
		return 0, err
	}

	if err := zw.Close(); err != nil {
		return 0, err
	}

	n, err := w.Write(out.Bytes())
	return int64(n), err
}

// SaveToFile writes the compiled .docx file directly to disk.
func (d *Document) SaveToFile(path string) error {
	data, err := d.Bytes()
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
