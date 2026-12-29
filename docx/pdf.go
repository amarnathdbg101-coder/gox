package docx

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PDF 1.7 Standard 14 Built-In Core Fonts (zero external font file dependencies).
const (
	FontHelvetica            = "Helvetica"
	FontHelveticaBold        = "Helvetica-Bold"
	FontHelveticaOblique     = "Helvetica-Oblique"
	FontHelveticaBoldOblique = "Helvetica-BoldOblique"
	FontTimes                = "Times-Roman"
	FontTimesBold            = "Times-Bold"
	FontTimesItalic          = "Times-Italic"
	FontTimesBoldItalic      = "Times-BoldItalic"
	FontCourier              = "Courier"
	FontCourierBold          = "Courier-Bold"
	FontCourierOblique       = "Courier-Oblique"
	FontCourierBoldOblique   = "Courier-BoldOblique"
	FontSymbol               = "Symbol"
	FontZapfDingbats         = "ZapfDingbats"
)

// Align defines horizontal text alignment inside boxes and table cells.
type Align int

const (
	// AlignLeft aligns text to the left edge.
	AlignLeft Align = iota
	// AlignCenter centers text horizontally.
	AlignCenter
	// AlignRight aligns text to the right edge.
	AlignRight
)

// PageSize holds page width and height in PDF points (1 inch = 72 points).
type PageSize struct {
	Width  float64
	Height float64
}

// Standard industry page sizes in points.
var (
	PageSizeA4          = PageSize{Width: 595.28, Height: 841.89}
	PageSizeLetter      = PageSize{Width: 612.00, Height: 792.00}
	PageSizeLegal       = PageSize{Width: 612.00, Height: 1008.00}
	PageSizeReceipt80mm = PageSize{Width: 226.77, Height: 600.00}
	PageSizeReceipt58mm = PageSize{Width: 164.41, Height: 500.00}
)

// PDFMetadata stores document properties shown in PDF viewers.
type PDFMetadata struct {
	Title        string
	Author       string
	Subject      string
	Keywords     string
	Creator      string
	CreationDate time.Time
}

// PDFOptions configures a new PDF builder instance.
type PDFOptions struct {
	PageSize    PageSize
	Landscape   bool
	Margin      float64
	Compress    bool
	Metadata    PDFMetadata
	DefaultFont string
	FontSize    float64
}

// TableOptions configures advanced styled tables with auto-pagination.
type TableOptions struct {
	X             float64
	Y             float64
	Headers       []string
	Rows          [][]string
	ColWidths     []float64
	ColAligns     []Align
	HeaderFillRGB [3]int
	HeaderTextRGB [3]int
	ZebraFillRGB  [3]int
	BorderRGB     [3]int
	TextRGB       [3]int
	FontSize      float64
	CellPadding   float64
	BottomMargin  float64
	RepeatHeader  bool
	WrapText      bool
}

type pdfImage struct {
	name      string
	width     int
	height    int
	colorSpace string
	filter    string
	data      []byte
	smask     []byte // optional alpha channel (FlateDecode grayscale)
}

type pdfPage struct {
	contents bytes.Buffer
}

// bufferPool reduces heap allocations during high-throughput PDF generation.
var pdfBufferPool = sync.Pool{
	New: func() any {
		return new(bytes.Buffer)
	},
}

// zlibWriterPool reuses zlib writers for fast FlateDecode stream compression.
var zlibWriterPool = sync.Pool{
	New: func() any {
		zw, _ := zlib.NewWriterLevel(io.Discard, zlib.BestSpeed)
		return zw
	},
}

// PDF is a high-performance native PDF 1.7 vector document builder with zero external dependencies.
type PDF struct {
	width       float64
	height      float64
	margin      float64
	pages       []*pdfPage
	fontSize    float64
	fontName    string
	textColor   string
	fillColor   string
	strokeColor string
	lineWidth   float64
	compress    bool
	metadata    PDFMetadata
	usedFonts   map[string]string
	images      []*pdfImage
	lastY       float64
}

// NewPDF creates a new PDF builder with A4 page dimensions (595.28 x 841.89 points).
// Stream compression is enabled by default for smaller, faster PDF output.
func NewPDF() *PDF {
	return NewPDFWithOptions(PDFOptions{
		PageSize: PageSizeA4,
		Margin:   40,
		Compress: true,
	})
}

// NewPDFWithOptions creates a PDF builder using custom page size, orientation, compression, and metadata.
func NewPDFWithOptions(opts PDFOptions) *PDF {
	size := opts.PageSize
	if size.Width <= 0 || size.Height <= 0 {
		size = PageSizeA4
	}
	w, h := size.Width, size.Height
	if opts.Landscape && h > w {
		w, h = h, w
	}

	margin := opts.Margin
	if margin <= 0 {
		margin = 40
	}

	fontName := opts.DefaultFont
	if fontName == "" {
		fontName = FontHelvetica
	}
	fontSize := opts.FontSize
	if fontSize <= 0 {
		fontSize = 12
	}

	meta := opts.Metadata
	if meta.Creator == "" {
		meta.Creator = "gox/docx"
	}
	if meta.CreationDate.IsZero() {
		meta.CreationDate = time.Now()
	}

	p := &PDF{
		width:       w,
		height:      h,
		margin:      margin,
		fontSize:    fontSize,
		fontName:    fontName,
		textColor:   "0 0 0",
		fillColor:   "1 1 1",
		strokeColor: "0 0 0",
		lineWidth:   0.75,
		compress:    opts.Compress,
		metadata:    meta,
		usedFonts:   map[string]string{fontName: "F1"},
	}
	p.AddPage()
	return p
}

// NewReceiptPDF creates a narrow thermal receipt PDF (80mm width = 226.77 points).
func NewReceiptPDF() *PDF {
	return NewPDFWithOptions(PDFOptions{
		PageSize:    PageSizeReceipt80mm,
		Margin:      14,
		Compress:    true,
		DefaultFont: FontCourier,
		FontSize:    9,
	})
}

// PageDimensions returns the current page width and height in points.
func (p *PDF) PageDimensions() (width, height float64) {
	return p.width, p.height
}

// Margin returns the configured default page margin in points.
func (p *PDF) Margin() float64 {
	return p.margin
}

// LastY returns the last Y coordinate drawn by table or wrapped text helpers.
func (p *PDF) LastY() float64 {
	return p.lastY
}

// SetCompression enables or disables FlateDecode zlib compression for content streams.
func (p *PDF) SetCompression(enabled bool) {
	p.compress = enabled
}

// SetMetadata updates document metadata (Title, Author, Subject, etc.).
func (p *PDF) SetMetadata(meta PDFMetadata) {
	if meta.Creator == "" {
		meta.Creator = "gox/docx"
	}
	if meta.CreationDate.IsZero() {
		meta.CreationDate = time.Now()
	}
	p.metadata = meta
}

// AddPage appends a new blank page to the PDF.
func (p *PDF) AddPage() {
	page := &pdfPage{}
	fontKey := p.getFontKey(p.fontName)
	fmt.Fprintf(&page.contents, "BT /%s %.2f Tf %s rg ET\n", fontKey, p.fontSize, p.textColor)
	p.pages = append(p.pages, page)
	p.lastY = p.margin
}

// PageCount returns the total number of pages in the document.
func (p *PDF) PageCount() int {
	return len(p.pages)
}

// SetFont sets the active Standard-14 font name (e.g. FontHelveticaBold, FontCourier).
func (p *PDF) SetFont(name string) {
	if name != "" {
		p.fontName = name
		p.getFontKey(name)
	}
}

// SetFontSize sets the active font size in points.
func (p *PDF) SetFontSize(size float64) {
	if size > 0 {
		p.fontSize = size
	}
}

// SetTextColor sets text color using RGB values clamped to 0-255.
func (p *PDF) SetTextColor(r, g, b int) {
	p.textColor = formatRGB(r, g, b)
}

// SetFillColor sets shape fill color using RGB values clamped to 0-255.
func (p *PDF) SetFillColor(r, g, b int) {
	p.fillColor = formatRGB(r, g, b)
}

// SetStrokeColor sets line and border stroke color using RGB values clamped to 0-255.
func (p *PDF) SetStrokeColor(r, g, b int) {
	p.strokeColor = formatRGB(r, g, b)
}

// SetLineWidth sets stroke width in points for subsequent lines and borders.
func (p *PDF) SetLineWidth(width float64) {
	if width > 0 {
		p.lineWidth = width
	}
}

// SetLineDash sets a dash pattern (e.g. 4, 2 for dashed line). Pass no args for solid line.
func (p *PDF) SetLineDash(pattern ...float64) {
	page := p.currentPage()
	if len(pattern) == 0 {
		page.contents.WriteString("[] 0 d\n")
		return
	}
	page.contents.WriteByte('[')
	for i, v := range pattern {
		if i > 0 {
			page.contents.WriteByte(' ')
		}
		fmt.Fprintf(&page.contents, "%.2f", v)
	}
	page.contents.WriteString("] 0 d\n")
}

// DrawText draws text at coordinate (x, y) from top-left origin.
func (p *PDF) DrawText(x, y float64, text string) {
	page := p.currentPage()
	pdfY := p.height - y
	escaped := escapePDFText(sanitizePDFText(text))
	fontKey := p.getFontKey(p.fontName)

	fmt.Fprintf(&page.contents, "BT /%s %.2f Tf %s rg %.2f %.2f Td (%s) Tj ET\n",
		fontKey, p.fontSize, p.textColor, x, pdfY, escaped)
	p.lastY = y
}

// DrawTextAligned draws text aligned horizontally within [x, x+width].
func (p *PDF) DrawTextAligned(x, y, width float64, text string, align Align) {
	textW := p.EstimateTextWidth(text)
	tx := x
	switch align {
	case AlignCenter:
		tx = x + (width-textW)/2
	case AlignRight:
		tx = x + width - textW
	}
	if tx < x {
		tx = x
	}
	p.DrawText(tx, y, text)
}

// DrawTextWrapped wraps text to fit inside maxWidth and returns the next Y coordinate.
func (p *PDF) DrawTextWrapped(x, y, maxWidth, lineHeight float64, text string) float64 {
	if lineHeight <= 0 {
		lineHeight = p.fontSize * 1.35
	}
	lines := p.wrapTextLines(text, maxWidth)
	currY := y
	for _, line := range lines {
		p.DrawText(x, currY, line)
		currY += lineHeight
	}
	p.lastY = currY
	return currY
}

// EstimateTextWidth estimates rendered text width in points for Standard-14 fonts.
func (p *PDF) EstimateTextWidth(text string) float64 {
	clean := sanitizePDFText(text)
	factor := 0.52
	if strings.Contains(p.fontName, "Courier") {
		factor = 0.60
	} else if strings.Contains(p.fontName, "Bold") {
		factor = 0.55
	} else if strings.Contains(p.fontName, "Times") {
		factor = 0.48
	}

	var units float64
	for _, r := range clean {
		switch r {
		case 'i', 'l', 'I', '!', '.', ',', ':', ';', '\'', '|':
			units += factor * 0.52
		case 'm', 'w', 'M', 'W', '@', '%':
			units += factor * 1.45
		case ' ':
			units += factor * 0.55
		default:
			if r >= 'A' && r <= 'Z' {
				units += factor * 1.15
			} else {
				units += factor
			}
		}
	}
	return units * p.fontSize
}

// DrawLine draws a vector line from (x1, y1) to (x2, y2).
func (p *PDF) DrawLine(x1, y1, x2, y2 float64) {
	page := p.currentPage()
	py1 := p.height - y1
	py2 := p.height - y2
	fmt.Fprintf(&page.contents, "%.2f w %s RG %.2f %.2f m %.2f %.2f l S\n",
		p.lineWidth, p.strokeColor, x1, py1, x2, py2)
}

// DrawRect draws a rectangle at (x, y) with width w and height h.
func (p *PDF) DrawRect(x, y, w, h float64, fill bool) {
	page := p.currentPage()
	py := p.height - y - h
	if fill {
		fmt.Fprintf(&page.contents, "%s rg %.2f %.2f %.2f %.2f re f\n", p.fillColor, x, py, w, h)
	} else {
		fmt.Fprintf(&page.contents, "%.2f w %s RG %.2f %.2f %.2f %.2f re S\n", p.lineWidth, p.strokeColor, x, py, w, h)
	}
}

// DrawRoundedRect draws a rectangle with rounded corners using cubic Bezier curves.
func (p *PDF) DrawRoundedRect(x, y, w, h, r float64, fill bool) {
	if r <= 0 {
		p.DrawRect(x, y, w, h, fill)
		return
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	const k = 0.5522847498 // Bezier circle approximation constant
	py := p.height - y - h
	kr := k * r

	page := p.currentPage()
	if fill {
		fmt.Fprintf(&page.contents, "%s rg ", p.fillColor)
	} else {
		fmt.Fprintf(&page.contents, "%.2f w %s RG ", p.lineWidth, p.strokeColor)
	}

	fmt.Fprintf(&page.contents,
		"%.2f %.2f m %.2f %.2f l "+
			"%.2f %.2f %.2f %.2f %.2f %.2f c "+
			"%.2f %.2f l "+
			"%.2f %.2f %.2f %.2f %.2f %.2f c "+
			"%.2f %.2f l "+
			"%.2f %.2f %.2f %.2f %.2f %.2f c "+
			"%.2f %.2f l "+
			"%.2f %.2f %.2f %.2f %.2f %.2f c ",
		x+r, py, x+w-r, py,
		x+w-r+kr, py, x+w, py+r-kr, x+w, py+r,
		x+w, py+h-r,
		x+w, py+h-r+kr, x+w-r+kr, py+h, x+w-r, py+h,
		x+r, py+h,
		x+r-kr, py+h, x, py+h-r+kr, x, py+h-r,
		x, py+r,
		x, py+r-kr, x+r-kr, py, x+r, py,
	)

	if fill {
		page.contents.WriteString("f\n")
	} else {
		page.contents.WriteString("S\n")
	}
}

// DrawCircle draws a vector circle centered at (cx, cy) with the given radius.
func (p *PDF) DrawCircle(cx, cy, radius float64, fill bool) {
	if radius <= 0 {
		return
	}
	const k = 0.5522847498
	py := p.height - cy
	kr := k * radius
	page := p.currentPage()

	if fill {
		fmt.Fprintf(&page.contents, "%s rg ", p.fillColor)
	} else {
		fmt.Fprintf(&page.contents, "%.2f w %s RG ", p.lineWidth, p.strokeColor)
	}

	fmt.Fprintf(&page.contents,
		"%.2f %.2f m "+
			"%.2f %.2f %.2f %.2f %.2f %.2f c "+
			"%.2f %.2f %.2f %.2f %.2f %.2f c "+
			"%.2f %.2f %.2f %.2f %.2f %.2f c "+
			"%.2f %.2f %.2f %.2f %.2f %.2f c ",
		cx+radius, py,
		cx+radius, py+kr, cx+kr, py+radius, cx, py+radius,
		cx-kr, py+radius, cx-radius, py+kr, cx-radius, py,
		cx-radius, py-kr, cx-kr, py-radius, cx, py-radius,
		cx+kr, py-radius, cx+radius, py-kr, cx+radius, py,
	)

	if fill {
		page.contents.WriteString("f\n")
	} else {
		page.contents.WriteString("S\n")
	}
}

// DrawBadge renders a compact pill-shaped status badge (e.g. "PAID", "OVERDUE", "PRO").
func (p *PDF) DrawBadge(x, y float64, label string, bgRGB, textRGB [3]int) {
	origFill := p.fillColor
	origText := p.textColor
	origFont := p.fontName
	origSize := p.fontSize

	p.SetFont(FontHelveticaBold)
	p.SetFontSize(8.5)
	textW := p.EstimateTextWidth(label)
	bw := textW + 16
	bh := 18.0

	p.SetFillColor(bgRGB[0], bgRGB[1], bgRGB[2])
	p.DrawRoundedRect(x, y, bw, bh, 4, true)

	p.SetTextColor(textRGB[0], textRGB[1], textRGB[2])
	p.DrawTextAligned(x, y+12.2, bw, label, AlignCenter)

	p.fillColor = origFill
	p.textColor = origText
	p.fontName = origFont
	p.fontSize = origSize
}

// DrawImageJPEG embeds raw JPEG bytes directly into the PDF (fast zero-reencode DCTDecode).
func (p *PDF) DrawImageJPEG(jpegBytes []byte, x, y, w, h float64) error {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(jpegBytes))
	if err != nil {
		return fmt.Errorf("docx/pdf: invalid jpeg image: %w", err)
	}
	cs := "/DeviceRGB"
	if cfg.ColorModel == color.GrayModel {
		cs = "/DeviceGray"
	}
	imgObj := &pdfImage{
		name:       fmt.Sprintf("Im%d", len(p.images)+1),
		width:      cfg.Width,
		height:     cfg.Height,
		colorSpace: cs,
		filter:     "/DCTDecode",
		data:       append([]byte(nil), jpegBytes...),
	}
	p.images = append(p.images, imgObj)
	p.placeImage(imgObj.name, x, y, w, h)
	return nil
}

// DrawImagePNG decodes a PNG image and embeds it as FlateDecode RGB (with alpha SMask if needed).
func (p *PDF) DrawImagePNG(pngBytes []byte, x, y, w, h float64) error {
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return fmt.Errorf("docx/pdf: invalid png image: %w", err)
	}
	return p.DrawImage(img, x, y, w, h)
}

// DrawImage embeds any Go image.Image directly into the PDF using fast FlateDecode compression.
func (p *PDF) DrawImage(img image.Image, x, y, w, h float64) error {
	bounds := img.Bounds()
	iw, ih := bounds.Dx(), bounds.Dy()
	if iw <= 0 || ih <= 0 {
		return fmt.Errorf("docx/pdf: image has invalid dimensions %dx%d", iw, ih)
	}

	rgb := make([]byte, iw*ih*3)
	alpha := make([]byte, iw*ih)
	hasAlpha := false

	idx := 0
	aIdx := 0
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			c := color.NRGBAModel.Convert(img.At(px, py)).(color.NRGBA)
			rgb[idx] = c.R
			rgb[idx+1] = c.G
			rgb[idx+2] = c.B
			idx += 3
			alpha[aIdx] = c.A
			if c.A < 255 {
				hasAlpha = true
			}
			aIdx++
		}
	}

	compressedRGB, err := compressZlib(rgb)
	if err != nil {
		return fmt.Errorf("docx/pdf: compress image rgb: %w", err)
	}

	var smask []byte
	if hasAlpha {
		smask, err = compressZlib(alpha)
		if err != nil {
			return fmt.Errorf("docx/pdf: compress image alpha: %w", err)
		}
	}

	imgObj := &pdfImage{
		name:       fmt.Sprintf("Im%d", len(p.images)+1),
		width:      iw,
		height:     ih,
		colorSpace: "/DeviceRGB",
		filter:     "/FlateDecode",
		data:       compressedRGB,
		smask:      smask,
	}
	p.images = append(p.images, imgObj)
	p.placeImage(imgObj.name, x, y, w, h)
	return nil
}

// DrawCanvas embeds a docx Canvas (charts, badges, graphics) directly into the PDF.
func (p *PDF) DrawCanvas(c *Canvas, x, y, w, h float64) error {
	if c == nil || c.img == nil {
		return fmt.Errorf("docx/pdf: canvas is nil")
	}
	return p.DrawImage(c.img, x, y, w, h)
}

func (p *PDF) placeImage(name string, x, y, w, h float64) {
	page := p.currentPage()
	py := p.height - y - h
	fmt.Fprintf(&page.contents, "q %.2f 0 0 %.2f %.2f %.2f cm /%s Do Q\n", w, h, x, py, name)
}

// DrawTable renders a formatted table with zebra striping and auto-pagination.
// Backwards compatible with existing callers and safe against short colWidths slices.
func (p *PDF) DrawTable(x, y float64, headers []string, rows [][]string, colWidths []float64) {
	p.DrawTableStyled(TableOptions{
		X:             x,
		Y:             y,
		Headers:       headers,
		Rows:          rows,
		ColWidths:     colWidths,
		HeaderFillRGB: [3]int{37, 99, 235},
		HeaderTextRGB: [3]int{255, 255, 255},
		ZebraFillRGB:  [3]int{245, 247, 250},
		BorderRGB:     [3]int{226, 232, 240},
		TextRGB:       [3]int{15, 23, 42},
		FontSize:      p.fontSize,
		CellPadding:   5,
		BottomMargin:  p.margin,
		RepeatHeader:  true,
		WrapText:      true,
	})
}

// DrawTableStyled renders an industry-grade table supporting colors, alignment, text wrapping,
// borders, and automatic page breaks with repeated headers. Returns the final Y position.
func (p *PDF) DrawTableStyled(opts TableOptions) float64 {
	origFont := p.fontName
	origSize := p.fontSize
	origFill := p.fillColor
	origText := p.textColor
	origStroke := p.strokeColor
	origLineW := p.lineWidth

	defer func() {
		p.fontName = origFont
		p.fontSize = origSize
		p.fillColor = origFill
		p.textColor = origText
		p.strokeColor = origStroke
		p.lineWidth = origLineW
	}()

	fontSize := opts.FontSize
	if fontSize <= 0 {
		fontSize = 10
	}
	pad := opts.CellPadding
	if pad <= 0 {
		pad = 5
	}
	bottomMargin := opts.BottomMargin
	if bottomMargin <= 0 {
		bottomMargin = p.margin
	}
	lineHeight := fontSize * 1.3

	// Determine column count safely
	numCols := len(opts.Headers)
	for _, row := range opts.Rows {
		if len(row) > numCols {
			numCols = len(row)
		}
	}
	if numCols == 0 {
		return opts.Y
	}

	colWidths := make([]float64, numCols)
	defaultW := (p.width - 2*p.margin) / float64(numCols)
	for i := 0; i < numCols; i++ {
		if i < len(opts.ColWidths) && opts.ColWidths[i] > 0 {
			colWidths[i] = opts.ColWidths[i]
		} else {
			colWidths[i] = defaultW
		}
	}

	getAlign := func(i int) Align {
		if i < len(opts.ColAligns) {
			return opts.ColAligns[i]
		}
		return AlignLeft
	}

	drawHeader := func(currY float64) float64 {
		p.SetFont(FontHelveticaBold)
		p.SetFontSize(fontSize)
		headerH := fontSize + pad*2 + 2

		currX := opts.X
		p.SetFillColor(opts.HeaderFillRGB[0], opts.HeaderFillRGB[1], opts.HeaderFillRGB[2])
		p.SetTextColor(opts.HeaderTextRGB[0], opts.HeaderTextRGB[1], opts.HeaderTextRGB[2])
		for i := 0; i < numCols; i++ {
			w := colWidths[i]
			p.DrawRect(currX, currY, w, headerH, true)
			if i < len(opts.Headers) {
				p.DrawTextAligned(currX+pad, currY+headerH-pad-1, w-pad*2, opts.Headers[i], getAlign(i))
			}
			currX += w
		}
		return currY + headerH
	}

	currY := opts.Y
	if len(opts.Headers) > 0 {
		headerH := fontSize + pad*2 + 2
		if currY+headerH > p.height-bottomMargin {
			p.AddPage()
			currY = p.margin
		}
		currY = drawHeader(currY)
	}

	p.SetLineWidth(0.5)
	for rowIndex, row := range opts.Rows {
		p.SetFont(origFont)
		p.SetFontSize(fontSize)

		// Compute wrapped lines per cell and row height
		cellLines := make([][]string, numCols)
		maxLines := 1
		for i := 0; i < numCols; i++ {
			text := ""
			if i < len(row) {
				text = row[i]
			}
			if opts.WrapText {
				lines := p.wrapTextLines(text, colWidths[i]-pad*2)
				if len(lines) == 0 {
					lines = []string{""}
				}
				cellLines[i] = lines
				if len(lines) > maxLines {
					maxLines = len(lines)
				}
			} else {
				cellLines[i] = []string{text}
			}
		}

		rowH := float64(maxLines)*lineHeight + pad*1.6
		if currY+rowH > p.height-bottomMargin {
			p.AddPage()
			currY = p.margin
			if opts.RepeatHeader && len(opts.Headers) > 0 {
				currY = drawHeader(currY)
			}
		}

		if rowIndex%2 == 0 {
			p.SetFillColor(opts.ZebraFillRGB[0], opts.ZebraFillRGB[1], opts.ZebraFillRGB[2])
		} else {
			p.SetFillColor(255, 255, 255)
		}
		p.SetStrokeColor(opts.BorderRGB[0], opts.BorderRGB[1], opts.BorderRGB[2])
		p.SetTextColor(opts.TextRGB[0], opts.TextRGB[1], opts.TextRGB[2])

		currX := opts.X
		for i := 0; i < numCols; i++ {
			w := colWidths[i]
			p.DrawRect(currX, currY, w, rowH, true)
			p.DrawRect(currX, currY, w, rowH, false)

			textY := currY + pad + fontSize*0.85
			for _, line := range cellLines[i] {
				p.DrawTextAligned(currX+pad, textY, w-pad*2, line, getAlign(i))
				textY += lineHeight
			}
			currX += w
		}
		currY += rowH
	}

	p.lastY = currY
	return currY
}

// DrawPageNumbers stamps "Page X of Y" at the bottom center of every page.
func (p *PDF) DrawPageNumbers() {
	p.DrawPageNumbersFormat("Page %d of %d")
}

// DrawPageNumbersFormat stamps a custom page counter format (e.g. "%d / %d") at the bottom center.
func (p *PDF) DrawPageNumbersFormat(format string) {
	totalPages := len(p.pages)
	if totalPages == 0 {
		return
	}
	origFont := p.fontName
	origSize := p.fontSize
	p.SetFont(FontHelvetica)
	p.SetFontSize(9)
	fontKey := p.getFontKey(FontHelvetica)

	for i, page := range p.pages {
		footer := fmt.Sprintf(format, i+1, totalPages)
		textW := p.EstimateTextWidth(footer)
		x := (p.width - textW) / 2.0
		pdfY := 20.0
		fmt.Fprintf(&page.contents, "BT /%s 9.00 Tf 0.39 0.45 0.55 rg %.2f %.2f Td (%s) Tj ET\n",
			fontKey, x, pdfY, escapePDFText(sanitizePDFText(footer)))
	}

	p.SetFont(origFont)
	p.SetFontSize(origSize)
}

// SaveToFile writes the compiled PDF directly to disk.
func (p *PDF) SaveToFile(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("docx/pdf: create file %q: %w", path, err)
	}
	_, writeErr := p.WriteTo(f)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// Bytes compiles and returns valid PDF 1.7 binary file bytes.
func (p *PDF) Bytes() []byte {
	buf := pdfBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer pdfBufferPool.Put(buf)

	_, _ = p.WriteTo(buf)
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out
}

// WriteTo streams a valid PDF 1.7 document with properly indexed XRef table to w.
// Implements io.WriterTo.
func (p *PDF) WriteTo(w io.Writer) (int64, error) {
	if len(p.pages) == 0 {
		p.AddPage()
	}

	out := pdfBufferPool.Get().(*bytes.Buffer)
	out.Reset()
	defer pdfBufferPool.Put(out)

	// PDF 1.7 header with binary marker comment (recommended by PDF spec)
	out.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")

	// Pre-allocate deterministic object IDs so EVERY reference matches its exact XRef entry!
	// Obj 1: Catalog
	// Obj 2: Pages Tree
	// Obj 3: Info Metadata
	// Next: Font objects (sorted by font key)
	// Next: Image XObjects (and optional SMask objects)
	// Next: Page Content Streams + Page objects
	nextID := 4

	// Deterministic sorted font keys
	type fontEntry struct {
		key  string
		name string
		id   int
	}
	fonts := make([]fontEntry, 0, len(p.usedFonts))
	for name, key := range p.usedFonts {
		fonts = append(fonts, fontEntry{key: key, name: name})
	}
	sort.Slice(fonts, func(i, j int) bool { return fonts[i].key < fonts[j].key })
	for i := range fonts {
		fonts[i].id = nextID
		nextID++
	}

	// Image IDs
	type imageEntry struct {
		img     *pdfImage
		id      int
		smaskID int
	}
	imgEntries := make([]imageEntry, len(p.images))
	for i, img := range p.images {
		entry := imageEntry{img: img, id: nextID}
		nextID++
		if len(img.smask) > 0 {
			entry.smaskID = nextID
			nextID++
		}
		imgEntries[i] = entry
	}

	// Page & Content IDs
	contentIDs := make([]int, len(p.pages))
	pageIDs := make([]int, len(p.pages))
	for i := range p.pages {
		contentIDs[i] = nextID
		nextID++
		pageIDs[i] = nextID
		nextID++
	}

	totalObjs := nextID - 1
	offsets := make([]int, totalObjs+1) // 1-indexed object offsets

	writeObj := func(id int, body string) {
		offsets[id] = out.Len()
		fmt.Fprintf(out, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	writeStreamObj := func(id int, dict string, stream []byte) {
		offsets[id] = out.Len()
		fmt.Fprintf(out, "%d 0 obj\n%s\nstream\n", id, dict)
		out.Write(stream)
		out.WriteString("\nendstream\nendobj\n")
	}

	// 1: Catalog
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")

	// 2: Pages Tree
	var kidsBuf strings.Builder
	for i, pid := range pageIDs {
		if i > 0 {
			kidsBuf.WriteByte(' ')
		}
		kidsBuf.WriteString(strconv.Itoa(pid))
		kidsBuf.WriteString(" 0 R")
	}
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kidsBuf.String(), len(pageIDs)))

	// 3: Info Metadata
	var infoBuf strings.Builder
	infoBuf.WriteString("<< ")
	if p.metadata.Title != "" {
		fmt.Fprintf(&infoBuf, "/Title (%s) ", escapePDFText(sanitizePDFText(p.metadata.Title)))
	}
	if p.metadata.Author != "" {
		fmt.Fprintf(&infoBuf, "/Author (%s) ", escapePDFText(sanitizePDFText(p.metadata.Author)))
	}
	if p.metadata.Subject != "" {
		fmt.Fprintf(&infoBuf, "/Subject (%s) ", escapePDFText(sanitizePDFText(p.metadata.Subject)))
	}
	if p.metadata.Keywords != "" {
		fmt.Fprintf(&infoBuf, "/Keywords (%s) ", escapePDFText(sanitizePDFText(p.metadata.Keywords)))
	}
	fmt.Fprintf(&infoBuf, "/Creator (%s) ", escapePDFText(sanitizePDFText(p.metadata.Creator)))
	fmt.Fprintf(&infoBuf, "/Producer (gox/docx native PDF 1.7 engine) ")
	if !p.metadata.CreationDate.IsZero() {
		fmt.Fprintf(&infoBuf, "/CreationDate (D:%s) ", p.metadata.CreationDate.UTC().Format("20060102150405Z"))
	}
	infoBuf.WriteString(">>")
	writeObj(3, infoBuf.String())

	// Font objects
	var fontDict strings.Builder
	fontDict.WriteString("<< ")
	for _, f := range fonts {
		writeObj(f.id, fmt.Sprintf("<< /Type /Font /Subtype /Type1 /BaseFont /%s /Encoding /WinAnsiEncoding >>", f.name))
		fmt.Fprintf(&fontDict, "/%s %d 0 R ", f.key, f.id)
	}
	fontDict.WriteString(">>")

	// Image XObjects
	var xobjDict strings.Builder
	if len(imgEntries) > 0 {
		xobjDict.WriteString(" /XObject << ")
		for _, ie := range imgEntries {
			smaskRef := ""
			if ie.smaskID > 0 {
				smaskDict := fmt.Sprintf(
					"<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>",
					ie.img.width, ie.img.height, len(ie.img.smask),
				)
				writeStreamObj(ie.smaskID, smaskDict, ie.img.smask)
				smaskRef = fmt.Sprintf(" /SMask %d 0 R", ie.smaskID)
			}
			dict := fmt.Sprintf(
				"<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 /Filter %s%s /Length %d >>",
				ie.img.width, ie.img.height, ie.img.colorSpace, ie.img.filter, smaskRef, len(ie.img.data),
			)
			writeStreamObj(ie.id, dict, ie.img.data)
			fmt.Fprintf(&xobjDict, "/%s %d 0 R ", ie.img.name, ie.id)
		}
		xobjDict.WriteString(">>")
	}

	resources := fmt.Sprintf("<< /Font %s%s >>", fontDict.String(), xobjDict.String())

	// Pages & Content Streams
	for i, page := range p.pages {
		rawStream := page.contents.Bytes()
		streamData := rawStream
		filterAttr := ""
		if p.compress {
			if compressed, err := compressZlib(rawStream); err == nil && len(compressed) < len(rawStream) {
				streamData = compressed
				filterAttr = " /Filter /FlateDecode"
			}
		}

		contentDict := fmt.Sprintf("<< /Length %d%s >>", len(streamData), filterAttr)
		writeStreamObj(contentIDs[i], contentDict, streamData)

		pageDict := fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Contents %d 0 R /Resources %s >>",
			p.width, p.height, contentIDs[i], resources,
		)
		writeObj(pageIDs[i], pageDict)
	}

	// XRef Table (strictly 20-byte entries per PDF spec)
	xrefOffset := out.Len()
	fmt.Fprintf(out, "xref\n0 %d\n0000000000 65535 f \n", totalObjs+1)
	for id := 1; id <= totalObjs; id++ {
		fmt.Fprintf(out, "%010d 00000 n \n", offsets[id])
	}

	// Trailer
	fmt.Fprintf(out, "trailer\n<< /Size %d /Root 1 0 R /Info 3 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		totalObjs+1, xrefOffset)

	n, err := w.Write(out.Bytes())
	return int64(n), err
}

func (p *PDF) currentPage() *pdfPage {
	if len(p.pages) == 0 {
		p.AddPage()
	}
	return p.pages[len(p.pages)-1]
}

func (p *PDF) getFontKey(fontName string) string {
	if key, ok := p.usedFonts[fontName]; ok {
		return key
	}
	key := fmt.Sprintf("F%d", len(p.usedFonts)+1)
	p.usedFonts[fontName] = key
	return key
}

func (p *PDF) wrapTextLines(text string, maxWidth float64) []string {
	if maxWidth <= 0 || text == "" {
		return []string{text}
	}
	paragraphs := strings.Split(text, "\n")
	var result []string
	for _, para := range paragraphs {
		words := strings.Fields(para)
		if len(words) == 0 {
			result = append(result, "")
			continue
		}
		curr := words[0]
		for _, w := range words[1:] {
			candidate := curr + " " + w
			if p.EstimateTextWidth(candidate) <= maxWidth {
				curr = candidate
			} else {
				result = append(result, curr)
				curr = w
			}
		}
		result = append(result, curr)
	}
	return result
}

func formatRGB(r, g, b int) string {
	return fmt.Sprintf("%.3f %.3f %.3f", clampByte(r)/255.0, clampByte(g)/255.0, clampByte(b)/255.0)
}

func clampByte(v int) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return float64(v)
}

func compressZlib(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zlibWriterPool.Get().(*zlib.Writer)
	zw.Reset(&buf)
	if _, err := zw.Write(data); err != nil {
		zlibWriterPool.Put(zw)
		return nil, err
	}
	if err := zw.Close(); err != nil {
		zlibWriterPool.Put(zw)
		return nil, err
	}
	zlibWriterPool.Put(zw)
	return buf.Bytes(), nil
}

// sanitizePDFText converts common Unicode punctuation/currency symbols into safe WinAnsi/ASCII
// representations so Standard-14 Type1 fonts render cleanly in every PDF viewer.
func sanitizePDFText(s string) string {
	if isASCII(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '₹':
			b.WriteString("Rs. ")
		case '€':
			b.WriteString("EUR ")
		case '£':
			b.WriteByte(0xA3)
		case '¥':
			b.WriteByte(0xA5)
		case '—', '–':
			b.WriteByte('-')
		case '‘', '’':
			b.WriteByte('\'')
		case '“', '”':
			b.WriteByte('"')
		case '•':
			b.WriteByte('*')
		case '…':
			b.WriteString("...")
		case '\u00A0':
			b.WriteByte(' ')
		default:
			if r >= 0x20 && r <= 0xFF {
				b.WriteByte(byte(r))
			} else if r == '\n' || r == '\r' || r == '\t' {
				b.WriteByte(' ')
			} else {
				b.WriteByte('?')
			}
		}
	}
	return b.String()
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func escapePDFText(s string) string {
	if !strings.ContainsAny(s, "\\()\r\n") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString("\\\\")
		case '(':
			b.WriteString("\\(")
		case ')':
			b.WriteString("\\)")
		case '\r', '\n':
			b.WriteByte(' ')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// round2 avoids tiny floating point noise when computing layouts.
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
