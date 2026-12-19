package main

//go:generate go run github.com/akavel/rsrc@v0.10.2 -ico assets/divine.ico -arch amd64

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

type canvas struct {
	*image.RGBA
	scale float64
}

func newCanvas(width, height int, scale float64) *canvas {
	return &canvas{image.NewRGBA(image.Rect(0, 0, int(math.Round(float64(width)*scale)), int(math.Round(float64(height)*scale)))), scale}
}

func tint(hex int) *image.Uniform {
	return image.NewUniform(color.RGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255})
}

func (c *canvas) px(v int) int { return int(math.Round(float64(v) * c.scale)) }

func (c *canvas) box(x, y, w, h, r, col int) {
	rect := image.Rect(c.px(x), c.px(y), c.px(x+w), c.px(y+h))
	if r == 0 {
		draw.Draw(c, rect, tint(col), image.Point{}, draw.Src)
		return
	}
	z := vector.NewRasterizer(rect.Dx(), rect.Dy())
	a, b, d := float32(rect.Dx()), float32(rect.Dy()), float32(c.px(r))
	f := d * 0.447715
	z.MoveTo(d, 0)
	z.LineTo(a-d, 0)
	z.CubeTo(a-f, 0, a, f, a, d)
	z.LineTo(a, b-d)
	z.CubeTo(a, b-f, a-f, b, a-d, b)
	z.LineTo(d, b)
	z.CubeTo(f, b, 0, b-f, 0, b-d)
	z.LineTo(0, d)
	z.CubeTo(0, f, f, 0, d, 0)
	z.ClosePath()
	z.Draw(c.RGBA, rect, tint(col), image.Point{})
}

func (c *canvas) poly(col int, points ...int) {
	lo, top, hi, bottom := points[0], points[1], points[0], points[1]
	for i := 0; i < len(points); i += 2 {
		lo, hi = min(lo, points[i]), max(hi, points[i])
		top, bottom = min(top, points[i+1]), max(bottom, points[i+1])
	}
	rect := image.Rect(c.px(lo), c.px(top), c.px(hi), c.px(bottom))
	z := vector.NewRasterizer(rect.Dx(), rect.Dy())
	for i := 0; i < len(points); i += 2 {
		x, y := float32(c.px(points[i])-rect.Min.X), float32(c.px(points[i+1])-rect.Min.Y)
		if i == 0 {
			z.MoveTo(x, y)
		} else {
			z.LineTo(x, y)
		}
	}
	z.ClosePath()
	z.Draw(c.RGBA, rect, tint(col), image.Point{})
}

// A faceted stone drawn at the target DPI. The same geometry is reused
// for the window icon and the in-game header.
func (c *canvas) gem(x, y, size int) {
	facet := func(col int, pts ...int) {
		for i := range pts {
			pts[i] = roundRatio(pts[i]*size, 32)
			if i%2 == 0 {
				pts[i] += x
			} else {
				pts[i] += y
			}
		}
		c.poly(col, pts...)
	}
	facet(0x916039, 16, 0, 30, 13, 16, 32, 2, 13)
	facet(0xffdb94, 16, 0, 10, 13, 2, 13)
	facet(0xffeac3, 16, 0, 22, 13, 10, 13)
	facet(0xcf8b43, 16, 0, 30, 13, 22, 13)
	facet(0xfab856, 2, 13, 10, 13, 16, 32)
	facet(0xd99850, 10, 13, 22, 13, 16, 32)
	facet(0x8a542d, 22, 13, 30, 13, 16, 32)
}

func loadFace(ttf []byte) *opentype.Font {
	f, err := opentype.Parse(ttf)
	if err != nil {
		panic(err)
	}
	return f
}

var regularFont, boldFont = loadFace(goregular.TTF), loadFace(gobold.TTF)

type fontKey struct {
	height int
	bold   bool
}

var faces = map[fontKey]font.Face{}

// Render and event handling both run on the Windows message thread.
func (c *canvas) face(size int, bold bool) font.Face {
	key := fontKey{max(1, c.px(size)), bold}
	if f := faces[key]; f != nil {
		return f
	}
	base := regularFont
	if bold {
		base = boldFont
	}
	f, err := opentype.NewFace(base, &opentype.FaceOptions{Size: float64(key.height), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	if len(faces) > 100 {
		for _, old := range faces {
			old.Close()
		}
		clear(faces)
	}
	faces[key] = f
	return f
}

const (
	left = iota
	center
	right
)

func (c *canvas) text(x, y, width, size int, bold bool, col, align int, s string) {
	f := c.face(size, bold)
	d := font.Drawer{Dst: c.RGBA, Src: tint(col), Face: f}
	w := c.px(width)
	if d.MeasureString(s).Ceil() > w {
		r := []rune(s)
		lo, hi := 0, len(r)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if d.MeasureString(string(r[:mid])+"…").Ceil() > w {
				hi = mid - 1
			} else {
				lo = mid
			}
		}
		s = string(r[:lo]) + "…"
	}
	start := c.px(x)
	switch align {
	case center:
		start += (w - d.MeasureString(s).Ceil()) / 2
	case right:
		start += w - d.MeasureString(s).Ceil()
	}
	d.Dot = fixed.P(start, c.px(y)+(f.Metrics().Ascent-f.Metrics().Descent).Round()/2)
	d.DrawString(s)
}

func (c *canvas) wrap(y int, s string) {
	line := ""
	f := c.face(15, false)
	for _, word := range strings.Fields(s) {
		if font.MeasureString(f, line+" "+word).Ceil() > c.px(366) && line != "" {
			c.text(39, y, 366, 15, false, light, center, line)
			line = ""
			y += 23
		}
		line = strings.TrimSpace(line + " " + word)
	}
	c.text(39, y, 366, 15, false, light, center, line)
}

func (c *canvas) textWidth(text string, size int, bold bool) int {
	return int(math.Round(float64(font.MeasureString(c.face(size, bold), text).Ceil()) / c.scale))
}
