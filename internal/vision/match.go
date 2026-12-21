// Package vision matches local contrast and colour signatures at a manual
// click. It sees only the supplied pixels, never the game or desktop.
package vision

import (
	_ "embed"
	"encoding/json"
	"image"
	"math"
)

const grid = 12

// Skip the stack count and tier badge. They are drawn over the item art.
var cells = func() []image.Point {
	var out []image.Point
	for y := 1; y < grid-1; y++ {
		for x := 1; x < grid-1; x++ {
			if x < 6 && y < 4 || x >= 7 && y >= 8 {
				continue
			}
			out = append(out, image.Pt(x, y))
		}
	}
	return out
}()

type signature struct {
	Name  string
	Tiers bool `json:",omitempty"`
	Code  []byte
}

//go:embed marks.json
var codes []byte

type vector [grid * grid * 3]float32
type template struct {
	signature
	v vector
}

var icons = func() []template {
	var ss []signature
	if err := json.Unmarshal(codes, &ss); err != nil {
		panic(err)
	}
	out := make([]template, len(ss))
	for i, s := range ss {
		if len(s.Code) != 3*len(cells) {
			panic("invalid currency descriptor")
		}
		out[i].signature = s
		for j, b := range s.Code {
			out[i].v[j] = float32(int(b) - 128)
		}
		normalize(&out[i].v)
	}
	return out
}()

// Summed area data makes a sample independent of the window resolution.
type pixel struct{ r, g, b int32 }
type area struct {
	data   []pixel
	stride int
	rect   image.Rectangle
}

func buildArea(frame *image.RGBA, r image.Rectangle) area {
	r = r.Intersect(frame.Rect)
	stride := r.Dx() + 1
	a := area{make([]pixel, stride*(r.Dy()+1)), stride, r}
	for y := 0; y < r.Dy(); y++ {
		var sum pixel
		j := frame.PixOffset(r.Min.X, r.Min.Y+y)
		for x := 1; x < stride; x++ {
			sum.r += int32(frame.Pix[j])
			sum.g += int32(frame.Pix[j+1])
			sum.b += int32(frame.Pix[j+2])
			j += 4
			above := a.data[y*stride+x]
			a.data[(y+1)*stride+x] = pixel{sum.r + above.r, sum.g + above.g, sum.b + above.b}
		}
	}
	return a
}

func normalize(v *vector) bool {
	var norm float32
	for i := 0; i < len(cells)*3; i++ {
		norm += v[i] * v[i]
	}
	if norm < 1 {
		return false
	}
	inv := float32(1 / math.Sqrt(float64(norm)))
	for i := 0; i < len(cells)*3; i++ {
		v[i] *= inv
	}
	return true
}

// Zero-mean luminance plus chroma. The game changes the background and
// brightness when hovering, highlighting a filter or selecting a stack.
func (a area) describe(rect image.Rectangle, v *vector) bool {
	if !rect.In(a.rect) || rect.Dx() < grid || rect.Dx() != rect.Dy() {
		return false
	}
	offset := rect.Min.Sub(a.rect.Min)
	var cuts [grid + 1]int
	for i := range cuts {
		cuts[i] = (i*rect.Dx() + grid/2) / grid
	}
	var mean, meanRG, meanBG float32
	for i, c := range cells {
		x0, y0 := offset.X+cuts[c.X], offset.Y+cuts[c.Y]
		x1, y1 := offset.X+cuts[c.X+1], offset.Y+cuts[c.Y+1]
		tl, tr := a.data[y0*a.stride+x0], a.data[y0*a.stride+x1]
		bl, br := a.data[y1*a.stride+x0], a.data[y1*a.stride+x1]
		w := 1 / float32((x1-x0)*(y1-y0))
		r := float32(br.r+tl.r-bl.r-tr.r) * w
		g := float32(br.g+tl.g-bl.g-tr.g) * w
		b := float32(br.b+tl.b-bl.b-tr.b) * w
		l, rg, bg := 0.30*r+0.58*g+0.12*b, 0.65*(r-g), 0.65*(b-g)
		v[3*i], v[3*i+1], v[3*i+2] = l, rg, bg
		mean += l
		meanRG += rg
		meanBG += bg
	}
	n := float32(len(cells))
	mean /= n
	meanRG /= n
	meanBG /= n
	var contrast float32
	for j := 0; j < len(cells)*3; j += 3 {
		v[j] -= mean
		v[j+1] -= meanRG
		v[j+2] -= meanBG
		contrast += v[j] * v[j]
	}
	// A dimmed empty slot can contain a ghost of the correct icon.
	return contrast > n*12*12 && normalize(v)
}

func similarity(a, b *vector) float32 {
	var s float32
	for i := 0; i < len(cells)*3; i++ {
		s += a[i] * b[i]
	}
	return s
}

type candidate struct {
	id    int
	score float32
	rect  image.Rectangle
}

func consider(c *candidate, score float32, r image.Rectangle) {
	if score > c.score {
		c.score = score
		c.rect = r
	}
}
func square(x, y, d int) image.Rectangle { return image.Rect(x-d/2, y-d/2, x-d/2+d, y-d/2+d) }

// Search only patches containing the point pressed, then refine the best
// few matches at pixel precision. A neighbour is never a fallback match.
func search(frame *image.RGBA, p image.Point, size int) (candidate, candidate) {
	var top, runner candidate
	if frame == nil || !p.In(frame.Rect) || size < 20 || size > 768 || len(icons) == 0 {
		return top, runner
	}
	r := size * 13 / 10
	a := buildArea(frame, image.Rect(p.X-r, p.Y-r, p.X+r+1, p.Y+r+1))
	best := make([]candidate, len(icons))
	for i := range best {
		best[i].id = i
	}
	step := max(2, size/11)
	var v vector
	for _, d := range []int{size, size * 90 / 100, size * 110 / 100} {
		k := (d/2 - 1) / step
		for j := -k; j <= k; j++ {
			for i := -k; i <= k; i++ {
				rect := square(p.X+i*step, p.Y+j*step, d)
				if !a.describe(rect, &v) {
					continue
				}
				for id := range icons {
					consider(&best[id], similarity(&v, &icons[id].v), rect)
				}
			}
		}
	}
	for round := 0; round < 6; round++ {
		b := candidate{}
		for _, c := range best {
			if c.score > b.score {
				b = c
			}
		}
		if b.score < 0.44 {
			break
		}
		best[b.id].score = 0
		for jump := max(1, step/2); ; jump = max(1, jump/2) {
			start := b.rect
			for dx := -jump; dx <= jump; dx += jump {
				for dy := -jump; dy <= jump; dy += jump {
					for ds := -jump; ds <= jump; ds += jump {
						side := start.Dx() + ds
						rect := square(start.Min.X+start.Dx()/2+dx, start.Min.Y+start.Dy()/2+dy, side)
						if side >= size*82/100 && side <= size*118/100 && p.In(rect) && a.describe(rect, &v) {
							consider(&b, similarity(&v, &icons[b.id].v), rect)
						}
					}
				}
			}
			if jump == 1 {
				break
			}
		}
		if b.score > top.score {
			runner, top = top, b
		} else if b.score > runner.score {
			runner = b
		}
	}
	return top, runner
}

// Empty currency-tab slots can display the same artwork at low brightness.
// Require bright neutral text or highlights where the stack count appears.
func occupied(frame *image.RGBA, r image.Rectangle) bool {
	n := 0
	for y := r.Min.Y; y < r.Min.Y+r.Dy()/3; y++ {
		for x := r.Min.X; x < r.Min.X+r.Dx()*2/5; x++ {
			c := frame.RGBAAt(x, y)
			if min(c.R, c.G, c.B) > 90 {
				n++
			}
		}
	}
	return n >= max(3, r.Dx()*r.Dx()/420)
}

// Currency returns the exact English name or an empty string on ambiguity.
// height is the client height, not the height of the captured crop.
func Currency(frame *image.RGBA, click image.Point, height int) string {
	best, other := search(frame, click, (height*585+5000)/10000)
	if best.score < 0.855 || best.score-other.score < 0.055 || !occupied(frame, best.rect) {
		return ""
	}
	item := icons[best.id]
	if !item.Tiers {
		return item.Name
	}
	tier, ok := readTier(frame, best.rect)
	if !ok || tier < 1 || tier > 3 {
		return ""
	}
	return [...]string{"", "", "Greater ", "Perfect "}[tier] + item.Name
}
