package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"testing"
)

func weaponClickCrop(frame *image.RGBA, p gameSlot) *image.RGBA {
	dx, dy := p.H*16/100, p.H*26/100
	return frame.SubImage(image.Rect(p.X-dx, p.Y-dy, p.X+dx, p.Y+dy)).(*image.RGBA)
}

func TestWeaponBoxPrivateSample(t *testing.T) {
	path := os.Getenv("POECHECK_WEAPON_JPEG")
	if path == "" {
		t.Skip("optional local inventory sample")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal("cannot open the local sample")
	}
	defer f.Close()
	src, err := jpeg.Decode(f)
	if err != nil || src.Bounds().Size() != image.Pt(1280, 605) {
		t.Fatal("expected a 1280x605 JPEG sample")
	}
	frame := image.NewRGBA(src.Bounds())
	draw.Draw(frame, frame.Bounds(), src, image.Point{}, draw.Src)
	var reference image.Rectangle
	for _, x := range []int{881, 891, 905, 918, 930, 947} {
		for _, y := range []int{367, 381, 404, 426, 436, 461, 475, 490, 503} {
			p := gameSlot{x, y, 1280, 605}
			for _, crop := range []*image.RGBA{frame, weaponClickCrop(frame, p)} {
				box, ok := weaponBox(crop, p)
				if !ok || !box.In(image.Rect(877, 363, 953, 509)) || !image.Rect(881, 367, 949, 505).In(box) {
					t.Fatalf("missed the sword at %v in %v: %v", p, crop.Bounds(), box)
				}
				if !reference.Empty() && box != reference {
					t.Fatalf("changing the click moved the sword from %v to %v", reference, box)
				}
				reference = box
			}
		}
	}
	// Eight cells of this inventory hold the sword. The others include
	// three vertically aligned stacks and several more on the last row.
	for row := range 5 {
		for col := range 12 {
			p := gameSlot{862 + col*354/10, 382 + row*354/10, 1280, 605}
			want := (col == 1 || col == 2) && row < 4
			box, ok := weaponBox(weaponClickCrop(frame, p), p)
			if ok != want || ok && box != reference {
				t.Errorf("cell %d,%d: got %v, want sword=%v", col, row, box, want)
			}
		}
	}
	center := gameSlot{210, 267, 1280, 605}
	socket := weaponGrid{frame: weaponClickCrop(frame, center)}
	if r, ok := socket.currencySocket(center); !ok || !image.Rect(186, 215, 237, 321).In(r) {
		t.Fatalf("missed empty currency socket: %v", r)
	}
	// This particular currency tab contains no weapon. Exercise its uneven
	// spacing, stacks and empty center with the same crop as a real click.
	for y := 72; y < 473; y += 13 {
		for x := 15; x < 423; x += 13 {
			p := gameSlot{x, y, 1280, 605}
			if got, ok := weaponBox(weaponClickCrop(frame, p), p); ok {
				t.Fatalf("currency tab false positive at %v: %v", p, got)
			}
		}
	}
}

func syntheticInventory(width, height, cols, rows int, tint color.RGBA, lines, connected bool) (*image.RGBA, image.Rectangle) {
	frame := image.NewRGBA(image.Rect(0, 0, width, height))
	g := rightInventory(frame, gameSlot{W: width, H: height})
	return frame, drawTestGrid(g, 3, 1, cols, rows, tint, lines, connected)
}

func drawTestGrid(g weaponGrid, col, row, cols, rows int, tint color.RGBA, lines, connected bool) image.Rectangle {
	fill := func(box image.Rectangle, c color.RGBA) {
		draw.Draw(g.frame, box, image.NewUniform(c), image.Point{}, draw.Src)
	}
	grid := image.Rect(g.x[0], g.y[0], g.x[len(g.x)-1], g.y[len(g.y)-1])
	fill(grid, color.RGBA{5, 6, 5, 255})
	item := image.Rect(g.x[col], g.y[row], g.x[col+cols], g.y[row+rows])
	fill(item, tint)
	if lines {
		border := color.RGBA{30, 30, 30, 255}
		for _, x := range g.x {
			fill(image.Rect(x, grid.Min.Y, x+1, grid.Max.Y), border)
		}
		for _, y := range g.y {
			fill(image.Rect(grid.Min.X, y, grid.Max.X, y+1), border)
		}
	}
	ink := color.RGBA{164, 139, 86, 255}
	if connected {
		x, y := (item.Min.X+item.Max.X)/2, item.Min.Y+g.pitch
		margin := g.pitch / 6
		fill(image.Rect(x-margin, item.Min.Y+margin, x+margin, item.Max.Y-margin), ink)
		fill(image.Rect(item.Min.X+margin, y-margin, item.Max.X-margin, y+margin), ink)
	} else {
		// Adjacent stacks share the exact same backing and foreground.
		for y := row; y < row+rows; y++ {
			for x := col; x < col+cols; x++ {
				fill(image.Rect(g.x[x], g.y[y], g.x[x+1], g.y[y+1]).Inset(g.pitch/7), ink)
			}
		}
	}
	return item
}

func TestWeaponBoxFootprints(t *testing.T) {
	for _, tc := range []struct {
		w, h, cols, rows int
		tint             color.RGBA
	}{
		{1280, 720, 1, 3, color.RGBA{4, 6, 28, 255}},
		{1920, 1080, 1, 4, color.RGBA{6, 60, 16, 255}},
		{1280, 605, 2, 3, color.RGBA{48, 4, 4, 255}},
		{2560, 1440, 2, 4, color.RGBA{6, 18, 59, 255}},
	} {
		frame, item := syntheticInventory(tc.w, tc.h, tc.cols, tc.rows, tc.tint, true, true)
		for _, pt := range []image.Point{item.Min.Add(image.Pt(1, 1)), item.Min.Add(item.Size().Div(2)), item.Max.Sub(image.Pt(2, 2))} {
			p := gameSlot{pt.X, pt.Y, tc.w, tc.h}
			if got, ok := weaponBox(weaponClickCrop(frame, p), p); !ok || got != item {
				t.Errorf("click %v in %v: got %v, want %v", pt, frame.Bounds(), got, item)
			}
		}
	}
}

func TestWeaponBoxUncertain(t *testing.T) {
	blue := color.RGBA{3, 5, 38, 255}
	for _, tc := range []struct {
		name             string
		tint             color.RGBA
		lines, connected bool
	}{
		{"single-cell stacks", blue, true, false},
		{"no grid", blue, false, true},
		{"no colored backing", color.RGBA{7, 7, 7, 255}, true, true},
	} {
		frame, item := syntheticInventory(1280, 720, 2, 4, tc.tint, tc.lines, tc.connected)
		p := gameSlot{item.Min.X + 10, item.Min.Y + 10, 1280, 720}
		if got, ok := weaponBox(weaponClickCrop(frame, p), p); ok {
			t.Errorf("%s: returned %v", tc.name, got)
		}
	}
	frame, item := syntheticInventory(1280, 720, 2, 4, blue, true, true)
	p := gameSlot{item.Min.X + 10, item.Min.Y + 10, 1280, 720}
	clipped := frame.SubImage(image.Rect(0, 0, 1280, item.Max.Y-35)).(*image.RGBA)
	for _, crop := range []*image.RGBA{nil, clipped} {
		if got, ok := weaponBox(crop, p); ok {
			t.Errorf("returned %v for an incomplete frame", got)
		}
	}
	p.X = 50
	if _, ok := weaponBox(frame, p); ok {
		t.Fatal("matched a remote weapon for a left-panel click")
	}
}

func TestWeaponBoxStash(t *testing.T) {
	for _, tt := range []struct {
		w, h, n              int
		left, top, size      int
		col, row, cols, rows int
	}{
		{1280, 605, 12, 11, 67, 417, 4, 4, 2, 4},
		{1920, 1080, 12, 24, 176, 759, 0, 0, 1, 3},
		{1920, 1080, 12, 24, 142, 759, 10, 8, 2, 4},
		{1280, 605, 24, 9, 83, 417, 7, 5, 1, 4},
		{1920, 1080, 24, 21, 121, 746, 20, 16, 2, 3},
		{2560, 1440, 24, 32, 175, 1020, 22, 20, 2, 4},
	} {
		frame := image.NewRGBA(image.Rect(0, 0, tt.w, tt.h))
		g := weaponGrid{frame: frame, pitch: tt.size / tt.n}
		for i := 0; i <= tt.n; i++ {
			d := (i*tt.size + tt.n/2) / tt.n
			g.x = append(g.x, tt.left+d)
			g.y = append(g.y, tt.top+d)
		}
		for _, connected := range []bool{true, false} {
			r := drawTestGrid(g, tt.col, tt.row, tt.cols, tt.rows, color.RGBA{0, 6, 36, 255}, true, connected)
			for _, pt := range []image.Point{r.Min.Add(image.Pt(2, 2)), r.Min.Add(r.Size().Div(2)), r.Max.Sub(image.Pt(2, 2))} {
				p := gameSlot{pt.X, pt.Y, tt.w, tt.h}
				got, ok := weaponBox(weaponClickCrop(frame, p), p)
				if ok != connected || ok && got != r {
					t.Errorf("%d×%d stash click %v: got %v, want %v, connected=%v", tt.n, tt.n, pt, got, r, connected)
				}
			}
		}
	}
}

func TestWeaponBoxCurrencySocket(t *testing.T) {
	socket := image.Rect(183, 212, 240, 324)
	for _, test := range []string{"empty", "single orb", "tall item", "missing border"} {
		frame := image.NewRGBA(image.Rect(0, 0, 1280, 605))
		fill := func(r image.Rectangle, c color.RGBA) {
			draw.Draw(frame, r, image.NewUniform(c), image.Point{}, draw.Src)
		}
		if test != "missing border" {
			fill(image.Rect(183, 212, 241, 325), color.RGBA{85, 83, 70, 255})
		}
		fill(image.Rect(184, 213, 240, 324), color.RGBA{5, 5, 6, 255})
		if test != "empty" {
			fill(socket.Inset(5), color.RGBA{4, 41, 12, 255})
			top, bottom := 221, 315
			if test == "single orb" {
				top, bottom = 251, 285
			}
			fill(image.Rect(202, top, 221, bottom), color.RGBA{180, 158, 76, 255})
		}
		for _, pt := range []image.Point{{191, 228}, {212, 268}, {228, 300}, {159, 260}, {251, 248}} {
			p := gameSlot{pt.X, pt.Y, 1280, 605}
			got, ok := weaponBox(weaponClickCrop(frame, p), p)
			if ok != (test == "tall item" && pt.In(socket)) || ok && got != socket {
				t.Errorf("%s at %v returned %v", test, p, got)
			}
		}
	}
}
