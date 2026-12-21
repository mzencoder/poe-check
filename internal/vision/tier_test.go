package vision

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"testing"
)

func TestReadTier(t *testing.T) {
	for _, w := range []int{36, 48, 70, 108} {
		bounds := image.Rect(113, -52, 113+w, -52+w)
		f := image.NewRGBA(bounds.Inset(-4))
		draw.Draw(f, f.Bounds(), image.NewUniform(color.RGBA{8, 8, 27, 255}), image.Point{}, draw.Src)
		for bars := 0; bars <= 4; bars++ {
			if bars > 0 {
				x := bounds.Min.X + (87*w+50)/100 - (bars-1)*((w+6)/12)
				y := bounds.Min.Y + 2*w/3
				r := image.Rect(x-w/48, y, x-w/48+(w+12)/24, y+w/5)
				draw.Draw(f, r, image.NewUniform(color.RGBA{61, 60, 59, 255}), image.Point{}, draw.Src)
			}
			tier, ok := readTier(f, bounds)
			if bars == 1 || bars == 4 {
				if ok {
					t.Errorf("size %d: unexpected tier %d for %d strokes", w, tier, bars)
				}
			} else if !ok || tier != max(bars, 1) {
				t.Errorf("size %d: %d strokes returned %d, %v", w, bars, tier, ok)
			}
		}
	}
}

func TestReadTierInvalid(t *testing.T) {
	f := image.NewRGBA(image.Rect(0, 0, 50, 50))
	for _, r := range []image.Rectangle{{}, image.Rect(0, 0, 16, 16), image.Rect(0, 0, 28, 48), image.Rect(5, 6, 55, 56)} {
		if _, ok := readTier(f, r); ok {
			t.Fatal("invalid rectangle accepted", r)
		}
	}
	if _, ok := readTier(nil, f.Bounds()); ok {
		t.Fatal("accepted a nil frame")
	}
}

func TestReadTierDamagedOrMisaligned(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 100, 100))
	icon := image.Rect(10, 10, 46, 46)
	for _, strokes := range [][]image.Rectangle{
		{image.Rect(30, 24, 32, 31), image.Rect(25, 24, 27, 31)}, // wrong pitch
		{image.Rect(30, 24, 32, 27)},                             // partial mark
		{image.Rect(30, 24, 32, 31), image.Rect(27, 24, 29, 31), image.Rect(24, 24, 26, 27)},
	} {
		draw.Draw(frame, icon, image.Black, image.Point{}, draw.Src)
		for _, stroke := range strokes {
			draw.Draw(frame, stroke.Add(icon.Min), image.White, image.Point{}, draw.Src)
		}
		if got, ok := readTier(frame.SubImage(icon.Inset(-3)).(*image.RGBA), icon); ok {
			t.Errorf("accepted damaged badge %v as tier %d", strokes, got)
		}
	}
}

// Local references are opt-in. The game screenshots stay out of the repo.
func TestReadTierScreenshots(t *testing.T) {
	for _, test := range []struct {
		env  string
		size int
		xs   [3]int
		ys   [5]int
	}{
		{"DPS_INVENTORY", 36, [3]int{30, 71, 112}, [5]int{88, 134, 179, 224, 270}},
		{"DPS_REF", 70, [3]int{74, 155, 236}, [5]int{77, 167, 257, 347, 437}},
	} {
		t.Run(test.env, func(t *testing.T) {
			path := os.Getenv(test.env)
			if path == "" {
				t.Skip("set " + test.env + " to a local screenshot")
			}
			frame := loadFrame(t, path)
			for col, x := range test.xs {
				for _, y := range test.ys {
					checkTierOffsets(t, frame, x, y, test.size, col+1)
				}
			}
		})
	}
}

func checkTierOffsets(t *testing.T, frame *image.RGBA, x, y, size, want int) {
	t.Helper()
	for w := size - 2; w <= size+2; w++ {
		for dx := -2; dx <= 2; dx++ {
			for dy := -2; dy <= 2; dy++ {
				r := square(x+dx, y+dy, w)
				if got, ok := readTier(frame, r); !ok || got != want {
					t.Errorf("center %d,%d size %d shift %d,%d: got %d,%v, want %d", x, y, w, dx, dy, got, ok, want)
					return
				}
			}
		}
	}
}
