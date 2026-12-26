package docx

import (
	"bytes"
	"fmt"
	"strings"
)

// PDF 1.7 Standard 14 Built-In Core Fonts (zero external font file dependencies).
const (
	FontHelvetica           = "Helvetica"
	FontHelveticaBold       = "Helvetica-Bold"
	FontHelveticaOblique    = "Helvetica-Oblique"
	FontHelveticaBoldOblique = "Helvetica-BoldOblique"
	FontTimes               = "Times-Roman"
	FontTimesBold           = "Times-Bold"
	FontTimesItalic         = "Times-Italic"
	FontCourier             = "Courier"
	FontCourierBold         = "Courier-Bold"
)

// PDF Document builder implementing native PDF 1.7 vector rendering with 0 external dependencies.
type PDF struct {
	width     float64
	height    float64
	pages     []*pdfPage
	fontSize  float64
	fontName  string
	textColor string
	fillColor string
	usedFonts map[string]string
}

type pdfPage struct {
	contents bytes.Buffer
}

// NewPDF creates a new PDF builder with A4 page dimensions (595.28 x 841.89 points).
func NewPDF() *PDF {
	p := &PDF{
		width:     595.28,
		height:    841.89,
		fontSize:  12,
		fontName:  FontHelvetica,
		textColor: "0 0 0",
		fillColor: "1 1 1",
		usedFonts: map[string]string{FontHelvetica: "F1"},
	}
	p.AddPage()
	return p
}

// NewReceiptPDF creates a narrow thermal receipt PDF (80mm width = 226 points).
func NewReceiptPDF() *PDF {
	p := &PDF{
		width:     226.77, // 80mm
		height:    600.0,
		fontSize:  9,
		fontName:  FontCourier,
		textColor: "0 0 0",
		fillColor: "1 1 1",
		usedFonts: map[string]string{FontCourier: "F1"},
	}
	p.AddPage()
	return p
}

// AddPage appends a new blank page to the PDF.
func (p *PDF) AddPage() {
	page := &pdfPage{}
	fontKey := p.getFontKey(p.fontName)
	fmt.Fprintf(&page.contents, "BT /%s %.1f Tf %s rg ET\n", fontKey, p.fontSize, p.textColor)
	p.pages = append(p.pages, page)
}

// PageCount returns total number of pages.
func (p *PDF) PageCount() int {
	return len(p.pages)
}

// SetFont sets active font name (e.g. FontHelveticaBold, FontCourier).
func (p *PDF) SetFont(name string) {
	if name != "" {
		p.fontName = name
		p.getFontKey(name)
	}
}

// SetFontSize sets active font size in points.
func (p *PDF) SetFontSize(size float64) {
	if size > 0 {
		p.fontSize = size
	}
}

// SetTextColor sets text color using RGB values (0-255).
func (p *PDF) SetTextColor(r, g, b int) {
	p.textColor = fmt.Sprintf("%.2f %.2f %.2f", float64(r)/255.0, float64(g)/255.0, float64(b)/255.0)
}

// SetFillColor sets shape fill color using RGB values (0-255).
func (p *PDF) SetFillColor(r, g, b int) {
	p.fillColor = fmt.Sprintf("%.2f %.2f %.2f", float64(r)/255.0, float64(g)/255.0, float64(b)/255.0)
}

// DrawText draws text at coordinate (x, y) from top-left origin.
func (p *PDF) DrawText(x, y float64, text string) {
	if len(p.pages) == 0 {
		p.AddPage()
	}
	page := p.pages[len(p.pages)-1]
	pdfY := p.height - y
	escaped := escapePDFText(text)
	fontKey := p.getFontKey(p.fontName)

	fmt.Fprintf(&page.contents, "BT /%s %.1f Tf %s rg %.2f %.2f Td (%s) Tj ET\n", fontKey, p.fontSize, p.textColor, x, pdfY, escaped)
}

// DrawLine draws a vector line from (x1, y1) to (x2, y2).
func (p *PDF) DrawLine(x1, y1, x2, y2 float64) {
	if len(p.pages) == 0 {
		p.AddPage()
	}
	page := p.pages[len(p.pages)-1]
	py1 := p.height - y1
	py2 := p.height - y2
	fmt.Fprintf(&page.contents, "%s RG %.2f %.2f m %.2f %.2f l S\n", p.textColor, x1, py1, x2, py2)
}

// DrawRect draws a rectangle at (x, y) with width w and height h.
func (p *PDF) DrawRect(x, y, w, h float64, fill bool) {
	if len(p.pages) == 0 {
		p.AddPage()
	}
	page := p.pages[len(p.pages)-1]
	py := p.height - y - h
	if fill {
		fmt.Fprintf(&page.contents, "%s rg %.2f %.2f %.2f %.2f re f\n", p.fillColor, x, py, w, h)
	} else {
		fmt.Fprintf(&page.contents, "%s RG %.2f %.2f %.2f %.2f re s\n", p.textColor, x, py, w, h)
	}
}

// DrawTable renders a formatted table at (x, y) with optional zebra striping.
func (p *PDF) DrawTable(x, y float64, headers []string, rows [][]string, colWidths []float64) {
	currY := y
	rowHeight := p.fontSize + 8

	// Draw Header Row
	p.SetFillColor(37, 99, 235) // Primary Blue
	p.SetTextColor(255, 255, 255)
	currX := x
	for i, h := range headers {
		w := colWidths[i]
		p.DrawRect(currX, currY, w, rowHeight, true)
		p.DrawText(currX+4, currY+rowHeight-6, h)
		currX += w
	}
	currY += rowHeight

	// Reset Text Color
	p.SetTextColor(0, 0, 0)

	// Draw Rows with Zebra Striping
	for rowIndex, row := range rows {
		if rowIndex%2 == 0 {
			p.SetFillColor(245, 247, 250) // Soft gray
		} else {
			p.SetFillColor(255, 255, 255) // White
		}

		currX = x
		for i, cell := range row {
			w := colWidths[i]
			p.DrawRect(currX, currY, w, rowHeight, true)
			p.DrawRect(currX, currY, w, rowHeight, false)
			p.DrawText(currX+4, currY+rowHeight-6, cell)
			currX += w
		}
		currY += rowHeight
	}
}

// DrawPageNumbers stamps "Page X of Y" at bottom center footer of every page.
func (p *PDF) DrawPageNumbers() {
	totalPages := len(p.pages)
	origFont := p.fontName
	origSize := p.fontSize
	p.SetFont(FontHelvetica)
	p.SetFontSize(9)
	p.SetTextColor(100, 116, 139)

	for i, page := range p.pages {
		footer := fmt.Sprintf("Page %d of %d", i+1, totalPages)
		pdfY := 20.0
		x := (p.width / 2.0) - 20.0
		fmt.Fprintf(&page.contents, "BT /F1 9.0 Tf 0.39 0.45 0.55 rg %.2f %.2f Td (%s) Tj ET\n", x, pdfY, footer)
	}

	p.SetFont(origFont)
	p.SetFontSize(origSize)
}

// Bytes compiles and returns valid PDF 1.7 binary file bytes.
func (p *PDF) Bytes() []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n")

	offsets := make([]int, 0, 15)
	addObject := func(content string) int {
		offsets = append(offsets, buf.Len())
		objID := len(offsets)
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", objID, content)
		return objID
	}

	// Obj 1: Catalog
	addObject("<< /Type /Catalog /Pages 2 0 R >>")

	// Font Objects
	fontObjMap := make(map[string]int)
	for fontName, fontKey := range p.usedFonts {
		fontObjID := addObject(fmt.Sprintf("<< /Type /Font /Subtype /Type1 /BaseFont /%s >>", fontName))
		fontObjMap[fontKey] = fontObjID
	}

	var fontDictBuf bytes.Buffer
	fontDictBuf.WriteString("<< ")
	for fontKey, objID := range fontObjMap {
		fmt.Fprintf(&fontDictBuf, "/%s %d 0 R ", fontKey, objID)
	}
	fontDictBuf.WriteString(">>")
	fontDictStr := fontDictBuf.String()

	// Obj 3..N: Page Contents & Kids
	pageObjIDs := make([]int, len(p.pages))
	for i, page := range p.pages {
		stream := page.contents.String()
		contentObjID := addObject(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))

		pageObjID := addObject(fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Contents %d 0 R /Resources << /Font %s >> >>",
			p.width, p.height, contentObjID, fontDictStr,
		))
		pageObjIDs[i] = pageObjID
	}

	// Obj 2: Pages Tree
	kids := make([]string, len(pageObjIDs))
	for i, id := range pageObjIDs {
		kids[i] = fmt.Sprintf("%d 0 R", id)
	}
	pagesObjStr := fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(p.pages))

	// Write Pages Obj at ID 2
	offsets = append(offsets, 0)
	copy(offsets[2:], offsets[1:])
	offsets[1] = buf.Len()
	fmt.Fprintf(&buf, "2 0 obj\n%s\nendobj\n", pagesObjStr)

	// XRef Table
	xrefOffset := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}

	// Trailer
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xrefOffset)

	return buf.Bytes()
}

func (p *PDF) getFontKey(fontName string) string {
	if key, ok := p.usedFonts[fontName]; ok {
		return key
	}
	key := fmt.Sprintf("F%d", len(p.usedFonts)+1)
	p.usedFonts[fontName] = key
	return key
}

func escapePDFText(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "(", "\\(")
	s = strings.ReplaceAll(s, ")", "\\)")
	return s
}
