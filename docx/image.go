package docx

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"strings"
)

// Canvas provides a fast, zero-dependency pure Go RGBA image canvas for drawing charts,
// progress bars, shapes, labels, and status badges.
type Canvas struct {
	img *image.RGBA
}

// NewCanvas creates a new RGBA image canvas of specified width and height.
func NewCanvas(width, height int, bgColor ...color.Color) *Canvas {
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	bg := color.Color(color.White)
	if len(bgColor) > 0 && bgColor[0] != nil {
		bg = bgColor[0]
	}
	draw.Draw(img, img.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	return &Canvas{img: img}
}

// Image returns the underlying *image.RGBA image for direct embedding in PDFs or pipelines.
func (c *Canvas) Image() *image.RGBA {
	return c.img
}

// DrawRect draws a filled rectangle on the image canvas.
func (c *Canvas) DrawRect(x, y, w, h int, fillColor color.Color) {
	rect := image.Rect(x, y, x+w, y+h)
	draw.Draw(c.img, rect, &image.Uniform{C: fillColor}, image.Point{}, draw.Over)
}

// DrawLine draws an anti-aliased-free crisp Bresenham line between (x1, y1) and (x2, y2).
func (c *Canvas) DrawLine(x1, y1, x2, y2 int, col color.Color) {
	dx := absInt(x2 - x1)
	dy := -absInt(y2 - y1)
	sx := -1
	if x1 < x2 {
		sx = 1
	}
	sy := -1
	if y1 < y2 {
		sy = 1
	}
	err := dx + dy
	for {
		c.setPixel(x1, y1, col)
		if x1 == x2 && y1 == y2 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x1 += sx
		}
		if e2 <= dx {
			err += dx
			y1 += sy
		}
	}
}

// DrawCircle draws a filled or outlined circle centered at (cx, cy).
func (c *Canvas) DrawCircle(cx, cy, radius int, col color.Color, fill bool) {
	if radius <= 0 {
		return
	}
	r2 := radius * radius
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			d2 := dx*dx + dy*dy
			if fill {
				if d2 <= r2 {
					c.setPixel(cx+dx, cy+dy, col)
				}
			} else {
				diff := absInt(d2 - r2)
				if diff <= radius {
					c.setPixel(cx+dx, cy+dy, col)
				}
			}
		}
	}
}

// DrawProgressBar draws a sleek horizontal progress bar with percent clamped to [0, 100].
func (c *Canvas) DrawProgressBar(x, y, w, h int, percent float64, trackColor, fillColor color.Color) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	c.DrawRect(x, y, w, h, trackColor)
	fillW := int(math.Round(float64(w) * (percent / 100.0)))
	if fillW > 0 {
		c.DrawRect(x, y, fillW, h, fillColor)
	}
}

// DrawText renders simple uppercase ASCII text using a tiny embedded 3x5 bitmap font.
// Zero external font file dependencies.
func (c *Canvas) DrawText(x, y int, text string, col color.Color, scale int) {
	if scale <= 0 {
		scale = 1
	}
	upper := strings.ToUpper(text)
	cursorX := x
	for _, r := range upper {
		glyph, ok := miniFont3x5[r]
		if !ok {
			cursorX += 4 * scale
			continue
		}
		for row := 0; row < 5; row++ {
			bits := glyph[row]
			for colIdx := 0; colIdx < 3; colIdx++ {
				if (bits & (1 << (2 - colIdx))) != 0 {
					c.DrawRect(cursorX+colIdx*scale, y+row*scale, scale, scale, col)
				}
			}
		}
		cursorX += 4 * scale
	}
}

// DrawBarChart generates a clean bar chart with title, grid lines, and axes onto the canvas.
func (c *Canvas) DrawBarChart(title string, values []float64, colors []color.Color) {
	c.DrawBarChartLabeled(title, nil, values, colors)
}

// DrawBarChartLabeled generates a bar chart with title, optional X-axis labels, grid lines, and axes.
func (c *Canvas) DrawBarChartLabeled(title string, labels []string, values []float64, colors []color.Color) {
	bounds := c.img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	if len(values) == 0 {
		return
	}

	topPad := 24
	if title != "" {
		topPad = 40
		c.DrawText(24, 14, title, color.RGBA{R: 15, G: 23, B: 42, A: 255}, 2)
	}
	bottomPad := 24
	if len(labels) > 0 {
		bottomPad = 36
	}
	leftPad := 24
	rightPad := 20

	plotW := width - leftPad - rightPad
	plotH := height - topPad - bottomPad
	if plotW <= 10 || plotH <= 10 {
		return
	}

	// Horizontal grid lines
	gridColor := color.RGBA{R: 226, G: 232, B: 240, A: 255}
	for i := 0; i <= 4; i++ {
		gy := topPad + (plotH*i)/4
		c.DrawLine(leftPad, gy, leftPad+plotW, gy, gridColor)
	}

	// Axes
	axisColor := color.RGBA{R: 100, G: 116, B: 139, A: 255}
	c.DrawLine(leftPad, topPad, leftPad, topPad+plotH, axisColor)
	c.DrawLine(leftPad, topPad+plotH, leftPad+plotW, topPad+plotH, axisColor)

	maxVal := values[0]
	for _, v := range values {
		if v > maxVal {
			maxVal = v
		}
	}
	if maxVal <= 0 {
		maxVal = 1.0
	}

	gap := 14
	barWidth := (plotW - gap*(len(values)+1)) / len(values)
	if barWidth < 6 {
		barWidth = 6
		gap = 4
	}

	defaultColor := color.Color(color.RGBA{R: 37, G: 99, B: 235, A: 255})
	for i, val := range values {
		if val < 0 {
			val = 0
		}
		barH := int((val / maxVal) * float64(plotH-6))
		bx := leftPad + gap + i*(barWidth+gap)
		by := topPad + plotH - barH

		barCol := defaultColor
		if i < len(colors) && colors[i] != nil {
			barCol = colors[i]
		}
		c.DrawRect(bx, by, barWidth, barH, barCol)

		if i < len(labels) && labels[i] != "" {
			c.DrawText(bx, topPad+plotH+8, labels[i], color.RGBA{R: 71, G: 85, B: 105, A: 255}, 1)
		}
	}
}

// DrawLineChart plots a crisp connected line series with data-point markers.
func (c *Canvas) DrawLineChart(title string, values []float64, lineColor color.Color) {
	if len(values) == 0 {
		return
	}
	if lineColor == nil {
		lineColor = color.RGBA{R: 37, G: 99, B: 235, A: 255}
	}
	bounds := c.img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	topPad := 36
	bottomPad := 24
	leftPad := 24
	rightPad := 20
	if title != "" {
		c.DrawText(leftPad, 14, title, color.RGBA{R: 15, G: 23, B: 42, A: 255}, 2)
	}

	plotW := width - leftPad - rightPad
	plotH := height - topPad - bottomPad
	if plotW <= 10 || plotH <= 10 {
		return
	}

	gridColor := color.RGBA{R: 226, G: 232, B: 240, A: 255}
	for i := 0; i <= 4; i++ {
		gy := topPad + (plotH*i)/4
		c.DrawLine(leftPad, gy, leftPad+plotW, gy, gridColor)
	}
	axisColor := color.RGBA{R: 100, G: 116, B: 139, A: 255}
	c.DrawLine(leftPad, topPad, leftPad, topPad+plotH, axisColor)
	c.DrawLine(leftPad, topPad+plotH, leftPad+plotW, topPad+plotH, axisColor)

	maxVal := values[0]
	minVal := values[0]
	for _, v := range values {
		if v > maxVal {
			maxVal = v
		}
		if v < minVal {
			minVal = v
		}
	}
	span := maxVal - minVal
	if span <= 0 {
		span = 1
	}

	stepX := float64(plotW)
	if len(values) > 1 {
		stepX = float64(plotW) / float64(len(values)-1)
	}

	var prevX, prevY int
	for i, v := range values {
		px := leftPad + int(math.Round(float64(i)*stepX))
		py := topPad + plotH - int(math.Round(((v-minVal)/span)*float64(plotH-8))) - 4
		if i > 0 {
			c.DrawLine(prevX, prevY, px, py, lineColor)
		}
		c.DrawCircle(px, py, 3, lineColor, true)
		prevX, prevY = px, py
	}
}

// PNGBytes encodes the image canvas into PNG format bytes.
func (c *Canvas) PNGBytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, c.img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// JPEGBytes encodes the image canvas into JPEG format bytes (quality 1..100).
func (c *Canvas) JPEGBytes(quality int) ([]byte, error) {
	if quality <= 0 || quality > 100 {
		quality = 85
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, c.img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SavePNG writes the canvas as a PNG image file on disk.
func (c *Canvas) SavePNG(path string) error {
	data, err := c.PNGBytes()
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (c *Canvas) setPixel(x, y int, col color.Color) {
	if image.Pt(x, y).In(c.img.Bounds()) {
		c.img.Set(x, y, col)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// miniFont3x5 is a compact 3x5 bitmap font covering A-Z, 0-9, and basic punctuation.
var miniFont3x5 = map[rune][5]byte{
	'A': {0b010, 0b101, 0b111, 0b101, 0b101},
	'B': {0b110, 0b101, 0b110, 0b101, 0b110},
	'C': {0b011, 0b100, 0b100, 0b100, 0b011},
	'D': {0b110, 0b101, 0b101, 0b101, 0b110},
	'E': {0b111, 0b100, 0b110, 0b100, 0b111},
	'F': {0b111, 0b100, 0b110, 0b100, 0b100},
	'G': {0b011, 0b100, 0b101, 0b101, 0b011},
	'H': {0b101, 0b101, 0b111, 0b101, 0b101},
	'I': {0b111, 0b010, 0b010, 0b010, 0b111},
	'J': {0b001, 0b001, 0b001, 0b101, 0b010},
	'K': {0b101, 0b101, 0b110, 0b101, 0b101},
	'L': {0b100, 0b100, 0b100, 0b100, 0b111},
	'M': {0b101, 0b111, 0b111, 0b101, 0b101},
	'N': {0b101, 0b111, 0b111, 0b111, 0b101},
	'O': {0b010, 0b101, 0b101, 0b101, 0b010},
	'P': {0b110, 0b101, 0b110, 0b100, 0b100},
	'Q': {0b010, 0b101, 0b101, 0b111, 0b011},
	'R': {0b110, 0b101, 0b110, 0b101, 0b101},
	'S': {0b011, 0b100, 0b010, 0b001, 0b110},
	'T': {0b111, 0b010, 0b010, 0b010, 0b010},
	'U': {0b101, 0b101, 0b101, 0b101, 0b111},
	'V': {0b101, 0b101, 0b101, 0b101, 0b010},
	'W': {0b101, 0b101, 0b111, 0b111, 0b101},
	'X': {0b101, 0b101, 0b010, 0b101, 0b101},
	'Y': {0b101, 0b101, 0b010, 0b010, 0b010},
	'Z': {0b111, 0b001, 0b010, 0b100, 0b111},
	'0': {0b111, 0b101, 0b101, 0b101, 0b111},
	'1': {0b010, 0b110, 0b010, 0b010, 0b111},
	'2': {0b111, 0b001, 0b111, 0b100, 0b111},
	'3': {0b111, 0b001, 0b111, 0b001, 0b111},
	'4': {0b101, 0b101, 0b111, 0b001, 0b001},
	'5': {0b111, 0b100, 0b111, 0b001, 0b111},
	'6': {0b111, 0b100, 0b111, 0b101, 0b111},
	'7': {0b111, 0b001, 0b001, 0b001, 0b001},
	'8': {0b111, 0b101, 0b111, 0b101, 0b111},
	'9': {0b111, 0b101, 0b111, 0b001, 0b111},
	'-': {0b000, 0b000, 0b111, 0b000, 0b000},
	'.': {0b000, 0b000, 0b000, 0b000, 0b010},
	':': {0b000, 0b010, 0b000, 0b010, 0b000},
	'/': {0b001, 0b001, 0b010, 0b100, 0b100},
	'%': {0b101, 0b001, 0b010, 0b100, 0b101},
	' ': {0b000, 0b000, 0b000, 0b000, 0b000},
}
