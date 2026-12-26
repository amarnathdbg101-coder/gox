package docx

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

// Canvas provides a pure Go image canvas for drawing shapes, status badges, and bar charts.
type Canvas struct {
	img *image.RGBA
}

// NewCanvas creates a new RGBA image canvas of specified width and height.
func NewCanvas(width, height int, bgColor ...color.Color) *Canvas {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	bg := color.Color(color.White)
	if len(bgColor) > 0 && bgColor[0] != nil {
		bg = bgColor[0]
	}
	draw.Draw(img, img.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	return &Canvas{img: img}
}

// DrawRect draws a filled rectangle on the image canvas.
func (c *Canvas) DrawRect(x, y, w, h int, fillColor color.Color) {
	rect := image.Rect(x, y, x+w, y+h)
	draw.Draw(c.img, rect, &image.Uniform{C: fillColor}, image.Point{}, draw.Over)
}

// DrawBarChart generates a vector bar chart onto the canvas.
func (c *Canvas) DrawBarChart(title string, values []float64, colors []color.Color) {
	bounds := c.img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	if len(values) == 0 {
		return
	}

	maxVal := values[0]
	for _, v := range values {
		if v > maxVal {
			maxVal = v
		}
	}
	if maxVal <= 0 {
		maxVal = 1.0
	}

	padding := 20
	barWidth := (width - (padding * (len(values) + 1))) / len(values)
	if barWidth <= 0 {
		barWidth = 10
	}

	maxBarHeight := height - 40

	for i, val := range values {
		barH := int((val / maxVal) * float64(maxBarHeight))
		bx := padding + i*(barWidth+padding)
		by := height - padding - barH

		cColor := color.Color(color.RGBA{R: 37, G: 99, B: 235, A: 255})
		if i < len(colors) && colors[i] != nil {
			cColor = colors[i]
		}

		c.DrawRect(bx, by, barWidth, barH, cColor)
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
