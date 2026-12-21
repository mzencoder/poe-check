package main

import (
	"image"
	"image/color"
	"math"
)

// The right inventory has a fixed origin. A stash crop may show only an
// interior part of the grid, so its first and last lines are not borders.
type weaponGrid struct {
	frame   *image.RGBA
	x, y    []int
	pitch   int
	partial bool
}

func rightInventory(frame *image.RGBA, p gameSlot) weaponGrid {
	h := float64(p.H)
	step := h * 0.0585
	g := weaponGrid{frame: frame, x: make([]int, 13), y: make([]int, 6), pitch: int(math.Round(step))}
	for i := range g.x {
		g.x[i] = int(math.Round(float64(p.W) - h*0.72 + float64(i)*step))
	}
	for i := range g.y {
		g.y[i] = int(math.Round(h*0.603 + float64(i)*step))
	}
	return g
}

func (g *weaponGrid) sample(vertical bool, line, along int) color.RGBA {
	if vertical {
		return g.frame.RGBAAt(line, along)
	}
	return g.frame.RGBAAt(along, line)
}

// Measure thin light or dark ridges relative to both sides of the line.
// Sampling along a line is bounded even on high-resolution monitors.
func (g *weaponGrid) ridge(vertical bool, line, start, end, span int) (int, int) {
	brightness := func(i, j int) int {
		c := g.sample(vertical, i, j)
		return (int(c.R) + 2*int(c.G) + int(c.B)) / 4
	}
	bright, dark, n := 0, 0, 0
	for j := start; j < end; j += max(1, (end-start)/160) {
		a, b, c := brightness(line-span, j), brightness(line, j), brightness(line+span, j)
		if b >= max(a, c)+5 {
			bright++
		} else if b <= min(a, c)-5 {
			dark++
		}
		n++
	}
	return bright * 100 / max(1, n), dark * 100 / max(1, n)
}

func (g *weaponGrid) hasLines(vertical bool) bool {
	lines, across := g.x, g.y
	b := g.frame.Bounds()
	start, end, lo, hi := b.Min.Y, b.Max.Y, b.Min.X, b.Max.X
	if !vertical {
		lines, across = across, lines
		start, end, lo, hi = lo, hi, start, end
	}
	start, end = max(start, across[0]), min(end, across[len(across)-1])
	span := max(2, g.pitch/11)
	if end-start < g.pitch {
		return false
	}
	found := 0
	for _, line := range lines {
		for i := max(line-span, lo+span); i <= min(line+span, hi-span-1); i++ {
			bright, dark := g.ridge(vertical, i, start, end, span)
			if max(bright, dark) >= 34 {
				found++
				if found >= 2 {
					return true
				}
				break
			}
		}
	}
	return false
}

// The dark backing can be red, blue or green depending on the item and
// hover state. Ignore neutral empty slots and bright parts of the icon.
func (g *weaponGrid) backing(col, row int) int {
	cell := image.Rect(g.x[col], g.y[row], g.x[col+1], g.y[row+1])
	if !cell.In(g.frame.Bounds()) {
		return 0
	}
	cell = cell.Inset(max(2, g.pitch/12))
	var counts [3]int
	for y := cell.Min.Y; y < cell.Max.Y; y++ {
		for x := cell.Min.X; x < cell.Max.X; x++ {
			c := g.frame.RGBAAt(x, y)
			r, green, b := int(c.R), int(c.G), int(c.B)
			hi, lo := max(r, green, b), min(r, green, b)
			second := r + green + b - hi - lo
			if hi < 14 || hi > 128 || lo > 48 || hi-second < max(8, hi/4) {
				continue
			}
			switch hi {
			case r:
				counts[0]++
			case green:
				counts[1]++
			case b:
				counts[2]++
			}
		}
	}
	for i, n := range counts {
		if n*6 >= cell.Dx()*cell.Dy() && n >= 2*max(counts[(i+1)%3], counts[(i+2)%3]) {
			return i + 1
		}
	}
	return 0
}

// Adjacent stacks often have the same backing. Require a stroke of icon
// art continuing through each internal seam, not just touching either side.
func (g *weaponGrid) crosses(vertical bool, line, start, end int) bool {
	depth := max(2, g.pitch/11)
	run := 0
	for j := start + depth; j < end-depth; j++ {
		ink := 0
		for i := line - depth; i <= line+depth; i++ {
			c := g.sample(vertical, i, j)
			hi, lo := int(max(c.R, c.G, c.B)), int(min(c.R, c.G, c.B))
			if hi > 128 || (hi >= 36 && lo > 20 && 3*lo >= hi) {
				ink++
			}
		}
		if ink*5 < 4*(2*depth+1) {
			run = 0
			continue
		}
		run++
		if run >= max(2, g.pitch/20) {
			return true
		}
	}
	return false
}

// Reject a subrectangle cut out of a longer or wider icon. If the crop
// hides a possible continuation at an outer seam we cannot decide.
func (g *weaponGrid) matches(x, y, w, h int, shades *[24][24]int) bool {
	left, top, right, bottom := g.x[x], g.y[y], g.x[x+w], g.y[y+h]
	cols, rows := len(g.x)-1, len(g.y)-1
	area := image.Rect(left, top, right, bottom).Inset(-max(2, g.pitch/11))
	skip := 0
	if !g.partial {
		area = area.Intersect(image.Rect(g.x[0], g.y[0], g.x[cols], g.y[rows]))
		skip = 1
	}
	if !area.In(g.frame.Bounds()) {
		return false
	}
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			if shades[j][i] == 0 || shades[j][i] != shades[y][x] {
				return false
			}
		}
	}
	for j := max(skip, y); j <= min(rows-skip, y+h); j++ {
		if g.crosses(false, g.y[j], left, right) != (j > y && j < y+h) {
			return false
		}
	}
	for i := max(skip, x); i <= min(cols-skip, x+w); i++ {
		if g.crosses(true, g.x[i], top, bottom) != (i > x && i < x+w) {
			return false
		}
	}
	return true
}

func (g *weaponGrid) find(pt image.Point) (image.Rectangle, bool) {
	cols, rows := len(g.x)-1, len(g.y)-1
	var shades [24][24]int
	for y := range rows {
		for x := range cols {
			shades[y][x] = g.backing(x, y)
		}
	}
	var found image.Rectangle
	for h := 3; h <= 4; h++ {
		for w := 1; w <= 2; w++ {
			for y := 0; y+h <= rows; y++ {
				for x := 0; x+w <= cols; x++ {
					box := image.Rect(g.x[x], g.y[y], g.x[x+w], g.y[y+h])
					if !pt.In(box) || !g.matches(x, y, w, h, &shades) {
						continue
					}
					if !found.Empty() {
						return image.Rectangle{}, false
					}
					found = box
				}
			}
		}
	}
	return found, !found.Empty()
}

// Find actual separators rather than assuming a particular stash header
// height. Collapse both sides of a single bevel into its strongest ridge.
func (g *weaponGrid) separators(area image.Rectangle, vertical bool, height int) []int {
	span := max(2, height/240)
	first, last, start, end := area.Min.X, area.Max.X, area.Min.Y, area.Max.Y
	if !vertical {
		first, last, start, end = start, end, first, last
	}
	var peaks []int
	best := 0
	for i := first + span; i < last-span; i++ {
		bright, dark := g.ridge(vertical, i, start, end, span)
		score := max(bright, dark)
		if score < 34 {
			continue
		}
		if len(peaks) == 0 || i-peaks[len(peaks)-1] > 2*span {
			peaks = append(peaks, i)
			best = score
		} else if score > best {
			peaks[len(peaks)-1], best = i, score
		}
	}
	// At a corner of the regular stash the icon can cover most of a
	// separator. Only recover it between two strong lines two cells apart,
	// and only if a shorter ridge is actually visible at the midpoint.
	// Never subdivide a normal cell into two speculative quad cells.
	var lines []int
	for i, edge := range peaks {
		if i > 0 {
			space := edge - peaks[i-1]
			if space*600 >= height*65 && space*600 <= height*73 {
				mid := edge - space/2
				best, at := 11, -1
				for k := mid - span/2; k <= mid+span/2; k++ {
					bright, dark := g.ridge(vertical, k, start, end, span)
					if score := max(bright, dark); score > best {
						best, at = score, k
					}
				}
				if at >= 0 {
					lines = append(lines, at)
				}
			}
		}
		lines = append(lines, edge)
	}
	return lines
}

// Both square tabs occupy roughly the width of the inventory (0.70 H).
// Use consecutive observed lines only. Skipping every other line would
// turn four cells of a quad tab into a single regular cell.
func stashRun(peaks []int, at, height, cells int) []int {
	next := 0
	for next < len(peaks) && peaks[next] <= at {
		next++
	}
	lo, hi := height*65/(100*cells), (height*73+100*cells-1)/(100*cells)
	gapOK := func(i int) bool {
		d := peaks[i] - peaks[i-1]
		return d >= lo && d <= hi
	}
	if next == 0 || next == len(peaks) || !gapOK(next) {
		return nil
	}
	a, b := next-1, next
	for a > 0 && gapOK(a) {
		a--
	}
	for b+1 < len(peaks) && gapOK(b+1) {
		b++
	}
	if b-a > cells {
		return nil
	}
	return peaks[a : b+1]
}

func (g *weaponGrid) stashGrid(area image.Rectangle, p gameSlot) bool {
	xs := g.separators(area, true, p.H)
	ys := g.separators(area, false, p.H)
	for _, cells := range [...]int{12, 24} {
		x := stashRun(xs, p.X, p.H, cells)
		y := stashRun(ys, p.Y, p.H, cells)
		if len(x) < 3 || len(y) < 5 {
			continue
		}
		dx := float64(x[len(x)-1]-x[0]) / float64(len(x)-1)
		dy := float64(y[len(y)-1]-y[0]) / float64(len(y)-1)
		if math.Abs(dx-dy) > max(1.0, dx*0.04) || min(dx, dy) < 12 {
			continue
		}
		g.x, g.y, g.pitch, g.partial = x, y, int(math.Round((dx+dy)/2)), true
		return true
	}
	return false
}

// The currency tab has one distinctive tall socket. Require all four
// narrow highlights of its frame, near the layout measured in the sample.
// Its neighbors and the empty socket alone are not evidence of an item.
func (g *weaponGrid) currencySocket(p gameSlot) (image.Rectangle, bool) {
	px := func(k int) int { return (p.H*k + 500) / 1000 }
	r := image.Rect(px(303), px(350), px(397), px(536))
	d := max(2, p.H/200)
	if !image.Pt(p.X, p.Y).In(r) || !r.Inset(-2*d).In(g.frame.Bounds()) {
		return image.Rectangle{}, false
	}
	edge := func(vertical bool, line, start, end int) int {
		best, pos := 65, -1
		for i := line - d; i <= line+d; i++ {
			bright, _ := g.ridge(vertical, i, start+d, end-d, d)
			if bright > best {
				best, pos = bright, i
			}
		}
		return pos
	}
	a, b := r.Min, r.Max
	left, right := edge(true, a.X, a.Y, b.Y), edge(true, b.X, a.Y, b.Y)
	top, bottom := edge(false, a.Y, a.X, b.X), edge(false, b.Y, a.X, b.X)
	if min(left, right, top, bottom) < 0 {
		return image.Rectangle{}, false
	}
	r = image.Rect(left, top, right, bottom)
	return r, image.Pt(p.X, p.Y).In(r)
}

func (g *weaponGrid) socketWeapon(p gameSlot) (image.Rectangle, bool) {
	r, ok := g.currencySocket(p)
	if !ok {
		return image.Rectangle{}, false
	}
	// A single orb cannot run through all three quarter-height cuts.
	g.pitch = r.Dy() / 4
	g.x = []int{r.Min.X + g.pitch/4, r.Max.X - g.pitch/4}
	for i := 1; i <= 3; i++ {
		y := r.Min.Y + i*r.Dy()/4
		if !g.crosses(false, y, g.x[0], g.x[1]) {
			return image.Rectangle{}, false
		}
		g.y = append(g.y, y)
	}
	if shade := g.backing(0, 0); shade == 0 || shade != g.backing(0, 1) {
		return image.Rectangle{}, false
	}
	return r, true
}

// Return only an unambiguous tall item under the click, in client pixels.
func weaponBox(frame *image.RGBA, p gameSlot) (image.Rectangle, bool) {
	pt := image.Pt(p.X, p.Y)
	if frame == nil || !p.valid() || !pt.In(frame.Bounds()) || !frame.Bounds().In(image.Rect(0, 0, p.W, p.H)) {
		return image.Rectangle{}, false
	}
	right := rightInventory(frame, p)
	if pt.In(image.Rect(right.x[0], right.y[0], right.x[12], right.y[5])) {
		if !right.hasLines(true) || !right.hasLines(false) {
			return image.Rectangle{}, false
		}
		return right.find(pt)
	}
	area := frame.Bounds().Intersect(image.Rect(0, p.H*8/100, p.H*75/100, p.H*88/100))
	if !pt.In(area) {
		return image.Rectangle{}, false
	}
	left := weaponGrid{frame: frame}
	if left.stashGrid(area, p) {
		return left.find(pt)
	}
	return left.socketWeapon(p)
}
