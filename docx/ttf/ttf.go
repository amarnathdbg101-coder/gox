// Package ttf provides a Unicode / TrueType (including Devanagari & mixed-script) PDF engine
// as an opt-in sub-module of gox/docx so the core gox module remains 100% zero-dependency.
package ttf

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/signintech/gopdf"
)

// Rect defines a page or box size in PDF points (1 inch = 72 points).
type Rect = gopdf.Rect

// Standard page sizes in PDF points.
var (
	PageSizeA4          = *gopdf.PageSizeA4
	PageSizeA5          = *gopdf.PageSizeA5
	PageSizeLetter      = *gopdf.PageSizeLetter
	PageSizeThermal80mm = Rect{W: 226.77, H: 600.0}
)

// Alignment flags matching horizontal and vertical cell positioning.
const (
	AlignLeft   = gopdf.Left
	AlignCenter = gopdf.Center
	AlignRight  = gopdf.Right
	AlignTop    = gopdf.Top
	AlignMiddle = gopdf.Middle
	AlignBottom = gopdf.Bottom
)

// Options configures a new Unicode TTF PDF document.
type Options struct {
	PageSize Rect
	// AddFirstPage adds an initial blank page automatically (default true when using New).
	AddFirstPage bool
}

// PDF wraps gopdf with clean, reusable helpers for mixed-script (Latin + Devanagari/Unicode)
// rendering, vector shapes, rounded cards, badges, images, and streaming output.
type PDF struct {
	doc          *gopdf.GoPdf
	pageSize     Rect
	devaRegName  string
	devaBoldName string
	latinRegName string
	latinBold    string
	pageCount    int
}

// New creates a new Unicode TTF PDF document with the given page size and adds page 1.
func New(pageSize Rect) *PDF {
	if pageSize.W <= 0 || pageSize.H <= 0 {
		pageSize = PageSizeA4
	}
	doc := &gopdf.GoPdf{}
	doc.Start(gopdf.Config{PageSize: pageSize})
	doc.AddPage()
	return &PDF{
		doc:       doc,
		pageSize:  pageSize,
		pageCount: 1,
	}
}

// Wrap wraps an existing *gopdf.GoPdf instance so callers can migrate incrementally
// while gaining WriteCell mixed-script rendering and layout helpers.
func Wrap(doc *gopdf.GoPdf) *PDF {
	return &PDF{
		doc:          doc,
		latinRegName: "noto-reg",
		latinBold:    "noto-bold",
		devaRegName:  "noto-deva-reg",
		devaBoldName: "noto-deva-bold",
		pageCount:    1,
	}
}

// Underlying returns the wrapped *gopdf.GoPdf instance for low-level custom drawing.
func (p *PDF) Underlying() *gopdf.GoPdf {
	return p.doc
}

// PageSize returns the document page dimensions in points.
func (p *PDF) PageSize() Rect {
	return p.pageSize
}

// PageCount returns the number of pages added to the document.
func (p *PDF) PageCount() int {
	return p.pageCount
}

// AddPage appends a new page using the document's configured page size.
func (p *PDF) AddPage() {
	p.doc.AddPage()
	p.pageCount++
}

// RegisterFont registers an embedded TTF font in memory under the given logical name.
func (p *PDF) RegisterFont(name string, ttfData []byte) error {
	if err := p.doc.AddTTFFontData(name, ttfData); err != nil {
		return fmt.Errorf("docx/ttf: register font %q: %w", name, err)
	}
	return nil
}

// RegisterMixedScriptFonts registers regular & bold Latin + Devanagari fonts for automatic
// mixed-script switching inside WriteCell.
func (p *PDF) RegisterMixedScriptFonts(latinReg, latinBold, devaReg, devaBold []byte) error {
	if err := p.RegisterFont("noto-reg", latinReg); err != nil {
		return err
	}
	if err := p.RegisterFont("noto-bold", latinBold); err != nil {
		return err
	}
	if err := p.RegisterFont("noto-deva-reg", devaReg); err != nil {
		return err
	}
	if err := p.RegisterFont("noto-deva-bold", devaBold); err != nil {
		return err
	}
	p.latinRegName = "noto-reg"
	p.latinBold = "noto-bold"
	p.devaRegName = "noto-deva-reg"
	p.devaBoldName = "noto-deva-bold"
	return nil
}

// SetDevanagariFontNames overrides the logical font names used for Devanagari segments.
func (p *PDF) SetDevanagariFontNames(regular, bold string) {
	p.devaRegName = regular
	p.devaBoldName = bold
}

// SetFont sets the active font family and size in points.
func (p *PDF) SetFont(name string, size float64) error {
	return p.doc.SetFont(name, "", size)
}

// SetTextColor sets the active text color (RGB 0-255).
func (p *PDF) SetTextColor(r, g, b uint8) {
	p.doc.SetTextColor(r, g, b)
}

// SetFillColor sets the active fill color (RGB 0-255).
func (p *PDF) SetFillColor(r, g, b uint8) {
	p.doc.SetFillColor(r, g, b)
}

// SetStrokeColor sets the active stroke color (RGB 0-255).
func (p *PDF) SetStrokeColor(r, g, b uint8) {
	p.doc.SetStrokeColor(r, g, b)
}

// SetLineWidth sets the stroke line width in points.
func (p *PDF) SetLineWidth(w float64) {
	p.doc.SetLineWidth(w)
}

// DrawFilledRect draws a solid filled rectangle.
func (p *PDF) DrawFilledRect(x, y, w, h float64, rgb [3]uint8) {
	p.doc.SetFillColor(rgb[0], rgb[1], rgb[2])
	p.doc.RectFromUpperLeftWithStyle(x, y, w, h, "F")
}

// DrawStrokedRect draws a bordered rectangle (with optional fill).
func (p *PDF) DrawStrokedRect(x, y, w, h float64, lineW float64, strokeRGB [3]uint8, fill bool, fillRGB [3]uint8) {
	p.doc.SetLineWidth(lineW)
	p.doc.SetStrokeColor(strokeRGB[0], strokeRGB[1], strokeRGB[2])
	if fill {
		p.doc.SetFillColor(fillRGB[0], fillRGB[1], fillRGB[2])
		p.doc.RectFromUpperLeftWithStyle(x, y, w, h, "FD")
		return
	}
	p.doc.RectFromUpperLeftWithStyle(x, y, w, h, "D")
}

// DrawRoundedRect draws a rounded rectangle with optional fill and stroke.
func (p *PDF) DrawRoundedRect(x, y, w, h, radius float64, style string, rgb [3]uint8) {
	if style == "F" {
		p.doc.SetFillColor(rgb[0], rgb[1], rgb[2])
	} else {
		p.doc.SetStrokeColor(rgb[0], rgb[1], rgb[2])
	}
	_ = p.doc.Rectangle(x, y, x+w, y+h, style, radius, 10)
}

// DrawLine draws a straight vector line between (x1, y1) and (x2, y2).
func (p *PDF) DrawLine(x1, y1, x2, y2, width float64, rgb [3]uint8) {
	p.doc.SetLineWidth(width)
	p.doc.SetStrokeColor(rgb[0], rgb[1], rgb[2])
	p.doc.Line(x1, y1, x2, y2)
}

// DrawImageBytes embeds PNG or JPEG image bytes inside the specified bounding box.
func (p *PDF) DrawImageBytes(imgBytes []byte, x, y, w, h float64) error {
	holder, err := gopdf.ImageHolderByBytes(imgBytes)
	if err != nil {
		return fmt.Errorf("docx/ttf: decode image bytes: %w", err)
	}
	return p.doc.ImageByHolder(holder, x, y, &gopdf.Rect{W: w, H: h})
}

// WriteCell renders text inside (x, y, w, h), automatically switching between Latin/symbols
// and Devanagari fonts when mixed-script text is present. Supports exact horizontal & vertical alignment.
func (p *PDF) WriteCell(x, y, w, h float64, text, fontName string, fontSize float64, color []uint8, align int) {
	WriteMixedCell(p.doc, x, y, w, h, text, fontName, fontSize, color, align, p.devaRegName, p.devaBoldName)
}

// WriteMixedCell renders mixed Latin + Devanagari text into any *gopdf.GoPdf instance.
// Useful for zero-overhead drop-in reuse across existing gopdf callers.
func WriteMixedCell(doc *gopdf.GoPdf, x, y, w, h float64, text, fontName string, fontSize float64, color []uint8, align int, devaReg, devaBold string) {
	if doc == nil {
		return
	}
	if len(color) >= 3 {
		doc.SetTextColor(color[0], color[1], color[2])
	}
	if !ContainsDevanagari(text) {
		_ = doc.SetFont(fontName, "", fontSize)
		doc.SetXY(x, y)
		_ = doc.CellWithOption(&gopdf.Rect{W: w, H: h}, text, gopdf.CellOption{Align: align})
		return
	}

	if devaReg == "" {
		devaReg = "noto-deva-reg"
	}
	if devaBold == "" {
		devaBold = "noto-deva-bold"
	}
	devaFont := devaReg
	if strings.Contains(fontName, "bold") {
		devaFont = devaBold
	}

	type textSeg struct {
		text string
		font string
	}
	var segs []textSeg
	var cur strings.Builder
	curDeva := false
	first := true
	for _, r := range text {
		d := IsDevanagariRune(r)
		if first {
			curDeva = d
			first = false
		} else if d != curDeva && r != ' ' {
			f := fontName
			if curDeva {
				f = devaFont
			}
			segs = append(segs, textSeg{text: cur.String(), font: f})
			cur.Reset()
			curDeva = d
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		f := fontName
		if curDeva {
			f = devaFont
		}
		segs = append(segs, textSeg{text: cur.String(), font: f})
	}

	totalW := 0.0
	widths := make([]float64, len(segs))
	for i, seg := range segs {
		_ = doc.SetFont(seg.font, "", fontSize)
		sw, _ := doc.MeasureTextWidth(seg.text)
		widths[i] = sw
		totalW += sw
	}

	startX := x
	if align&gopdf.Center != 0 {
		startX = x + (w-totalW)/2.0
		if startX < x {
			startX = x
		}
	} else if align&gopdf.Right != 0 {
		startX = x + w - totalW
		if startX < x {
			startX = x
		}
	}

	curX := startX
	vAlign := align & (gopdf.Top | gopdf.Middle | gopdf.Bottom)
	for i, seg := range segs {
		_ = doc.SetFont(seg.font, "", fontSize)
		doc.SetXY(curX, y)
		_ = doc.CellWithOption(&gopdf.Rect{W: widths[i] + 1, H: h}, seg.text, gopdf.CellOption{Align: gopdf.Left | vAlign})
		curX += widths[i]
	}
}

// IsDevanagariRune reports whether r belongs to Devanagari Unicode blocks.
func IsDevanagariRune(r rune) bool {
	return (r >= 0x0900 && r <= 0x097F) || (r >= 0xA8E0 && r <= 0xA8FF)
}

// ContainsDevanagari reports whether s contains at least one Devanagari rune.
func ContainsDevanagari(s string) bool {
	for _, r := range s {
		if IsDevanagariRune(r) {
			return true
		}
	}
	return false
}

// DrawBadge draws a compact pill status badge with centered text.
func (p *PDF) DrawBadge(x, y, w, h float64, label, fontName string, fontSize float64, bgRGB, textRGB [3]uint8) {
	p.DrawRoundedRect(x, y, w, h, 3, "F", bgRGB)
	p.WriteCell(x, y, w, h, label, fontName, fontSize, []uint8{textRGB[0], textRGB[1], textRGB[2]}, AlignCenter|AlignMiddle)
}

// Bytes compiles and returns the final PDF binary bytes.
func (p *PDF) Bytes() ([]byte, error) {
	var buf bytes.Buffer
	if _, err := p.doc.WriteTo(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteTo streams the compiled PDF directly to w. Implements io.WriterTo.
func (p *PDF) WriteTo(w io.Writer) (int64, error) {
	return p.doc.WriteTo(w)
}

// SaveToFile writes the compiled PDF directly to disk.
func (p *PDF) SaveToFile(path string) error {
	data, err := p.Bytes()
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
