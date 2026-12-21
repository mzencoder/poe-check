package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/png"
	"math"

	xdraw "golang.org/x/image/draw"
)

const (
	celebrationHeight   = 156
	celebrationDuration = 1.0
	gruntDelay          = 0.14
)

//go:embed assets/pig.png
var pigPNG []byte

//go:embed assets/grunt.wav
var gruntWAV []byte

//go:embed assets/king.png
var kingPNG []byte

//go:embed assets/biker.png
var bikerPNG []byte

//go:embed assets/cheery.wav
var cheeryWAV []byte

//go:embed assets/bass.wav
var bassWAV []byte
var soundClips = [...][]byte{gruntWAV, cheeryWAV, bassWAV}
var pigImages = [...][]byte{pigPNG, kingPNG, bikerPNG}
var pigNames = [...]string{"Кепка", "Король", "Байкер"}
var soundNames = [...]string{"Обычный", "Задорный", "Бас"}

func (r report) celebrates(threshold int) bool {
	// Use exactly the same hundredths as the displayed number, including
	// a possible half-cent rounding up to 900.00.
	return threshold > 0 && r.reason == "" && (r.rangeAt20(screen.kind()).now+1)/2 >= threshold*100
}

// Keep separate thumbnail and animation caches at the current DPI.
var thumbnails [len(pigImages)]*image.RGBA
var sprites [len(pigImages)]*image.RGBA

func pigImage(i, h int, cache *[len(pigImages)]*image.RGBA) *image.RGBA {
	if img := cache[i]; img != nil && img.Rect.Dy() == h {
		return img
	}
	src, err := png.Decode(bytes.NewReader(pigImages[i]))
	if err != nil {
		panic(err)
	}
	b := src.Bounds()
	w := roundRatio(b.Dx()*h, b.Dy())
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(img, img.Bounds(), src, b, draw.Src, nil)
	cache[i] = img
	return img
}
func pigAtHeight(h int) *image.RGBA { return pigImage(screen.Pig, h, &sprites) }

type firework struct {
	x, y, start, radius float64
	primary, secondary  int
}

var fireworks = []firework{
	{97, 70, .15, 68, 0xffbb39, 0xff6756},
	{346, 64, .21, 63, 0x4bdaff, 0xb88bff},
	{55, 100, .46, 52, 0x53ffca, 0x64beff},
	{387, 98, .50, 55, 0xff69af, 0xffb956},
	{138, 49, .58, 43, 0xf276ff, 0xffc749},
	{297, 46, .63, 42, 0xffb240, 0xff6a42},
}

// Soft, additive particles on a transparent, premultiplied layer. No
// screenshots, sampling of the desktop or full-screen flash are involved.
func (c *canvas) spark(x, y, r, opacity float64, rgb int) {
	if opacity <= 0 {
		return
	}
	x *= c.scale
	y *= c.scale
	r = math.Max(.8, r*c.scale)
	x0, x1 := max(0, int(x-r)), min(c.Rect.Dx(), int(x+r+1))
	y0, y1 := max(0, int(y-r)), min(c.Rect.Dy(), int(y+r+1))
	rr := 1 / (r * r)
	for v := y0; v < y1; v++ {
		dy := float64(v) + 0.5 - y
		for u := x0; u < x1; u++ {
			dx := float64(u) + 0.5 - x
			t := 1 - (dx*dx+dy*dy)*rr
			if t <= 0 {
				continue
			}
			a := int(math.Min(1, opacity*t*t) * 255)
			i := v*c.Stride + u*4
			p := c.Pix[i : i+4]
			p[0] = uint8(min(255, int(p[0])+a*(rgb>>16)/255))
			p[1] = uint8(min(255, int(p[1])+a*((rgb>>8)&255)/255))
			p[2] = uint8(min(255, int(p[2])+a*(rgb&255)/255))
			p[3] = uint8(min(255, int(p[3])+a))
		}
	}
}

func (c *canvas) glint(x, y, r, opacity float64, colour int) {
	c.spark(x, y, r*1.35, opacity*.4, colour)
	for i := -6; i <= 6; i++ {
		z := float64(i) / 6
		a := opacity * (1 - math.Abs(z))
		c.spark(x+r*z*.7, y, 1.3, a, 0xfff9d1)
		c.spark(x, y+r*z, 1.3, a, 0xffffff)
	}
}

func (b firework) paint(c *canvas, seconds float64) {
	age := seconds - b.start
	if age < -.15 || age > .55 {
		return
	}
	// The rocket decelerates toward the center of the burst.
	if age < 0 {
		for i := 0; i < 17; i++ {
			p := (age - float64(i)*.005) / .15
			c.spark(b.x-14*p, b.y+(celebrationHeight-b.y)*p*p, 2.4, 1-float64(i)/17, b.primary)
		}
		return
	}
	fade := math.Min(1, (celebrationDuration-seconds)*9) * math.Min(1, (.55-age)*5)
	c.spark(b.x, b.y, 42, fade*.55*math.Exp(-age*10), b.primary)
	c.glint(b.x, b.y, 13, fade*math.Exp(-age*8), b.secondary)
	for i := 0; i < 32; i++ {
		n := float64(i)
		sin, cos := math.Sincos(n*2*math.Pi/32 + 0.07*math.Sin(n*7+b.x) + b.x)
		length := b.radius * (.75 + .23*math.Sin(n*3.1+b.y) + .07*math.Cos(n*13+b.x))
		colour := b.primary
		if i%2 == 0 {
			colour = b.secondary
		}
		// Drag shortens the streaks as gravity arcs their tips downwards.
		for j := 0; j < 10; j++ {
			t := age - .005*float64(j)
			if t < 0 {
				break
			}
			distance := length * (1 - math.Exp(-7*t))
			x := b.x + cos*distance
			y := b.y + sin*distance + 140*t*t
			a := fade * (1 - .09*float64(j)) * (1 - t)
			c.spark(x, y, 1.75, a, colour)
			if j == 0 {
				c.spark(x, y, 5, .36*a, colour)
				c.spark(x, y, 1.45, a*1.6, 0xfff4ce)
				if i%7 == 0 {
					c.glint(x, y, 5, a*math.Max(0, math.Sin(t*28+n)), colour)
				}
			}
		}
	}
}

func celebrationFrame(scale, seconds float64) *image.RGBA {
	c := newCanvas(panelWidth, celebrationHeight, scale)
	if seconds < 0 || seconds >= celebrationDuration {
		return c.RGBA
	}
	for _, burst := range fireworks {
		burst.paint(c, seconds)
	}

	// A quick upward throw, a small settling bounce, then a drop behind
	// the top edge of the panel. Keep the original photo's proportions.
	y := 9.0 + 2.5*math.Sin(15*seconds)
	if seconds < .29 {
		y = celebrationHeight * math.Pow(1-seconds/.29, 2)
	} else if seconds < .54 {
		t := (seconds - .29) / .25
		y = 12*math.Pow(math.Sin(t*math.Pi*.9), 2) + t*10
	} else if seconds > .78 {
		y += celebrationHeight * math.Pow((seconds-.78)/.22, 2)
	}
	x := float64(panelWidth)/2 + 4*math.Sin(11*seconds)
	c.spark(x, y+93, 100, .48, 0xffb63b)
	pig := pigAtHeight(c.px(160))
	pos := image.Pt(int(math.Round(x*scale))-pig.Rect.Dx()/2, int(math.Round(y*scale)))
	draw.Draw(c.RGBA, pig.Bounds().Add(pos), pig, image.Point{}, draw.Over)
	c.glint(x+43, y+105, 12, math.Max(0, 1-math.Abs(seconds-.39)*9), 0xffd787)
	c.glint(x-19, y+40, 9, math.Max(0, 1-math.Abs(seconds-.64)*11), 0xffefb5)
	return c.RGBA
}
