package vision

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func loadFrame(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	im, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	rgba := image.NewRGBA(im.Bounds())
	draw.Draw(rgba, rgba.Rect, image.NewUniform(color.RGBA{12, 12, 16, 255}), image.Point{}, draw.Src)
	draw.Draw(rgba, rgba.Rect, im, image.Point{}, draw.Over)
	return rgba
}

// Recreate the compact recognition signatures from local reference icons.
// No unmodified item art or screenshots are included in the executable.
func TestGenerateSignatures(t *testing.T) {
	dir := os.Getenv("DPS_ICONS")
	if dir == "" {
		t.Skip("set DPS_ICONS to a reference directory")
	}
	src, err := os.ReadFile(filepath.Join(dir, "sources.json"))
	if err != nil {
		t.Fatal(err)
	}
	var specs map[string]struct {
		Local      string
		SameIconAs []string
	}
	if err = json.Unmarshal(src, &specs); err != nil {
		t.Fatal(err)
	}
	var ss []signature
	for name, m := range specs {
		if len(m.SameIconAs) != 0 && (strings.HasPrefix(name, "Greater ") || strings.HasPrefix(name, "Perfect ")) {
			continue
		}
		im := loadFrame(t, filepath.Join(dir, m.Local))
		var v vector
		if !buildArea(im, im.Rect).describe(im.Rect, &v) {
			t.Fatalf("bad reference %s", name)
		}
		var code []byte
		for _, x := range v[:len(cells)*3] {
			code = append(code, byte(min(255, max(0, 128+int(math.Round(425*float64(x)))))))
		}
		ss = append(ss, signature{name, len(m.SameIconAs) != 0, code})
	}
	slices.SortFunc(ss, func(a, b signature) int { return strings.Compare(a.Name, b.Name) })
	data, err := json.MarshalIndent(ss, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile("marks.json", append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	t.Log(len(ss), "signatures")
}

func TestInventoryExample(t *testing.T) {
	file := os.Getenv("DPS_INVENTORY")
	if file == "" {
		t.Skip("optional local inventory capture")
	}
	frame := loadFrame(t, file)
	for _, tc := range []struct {
		x, y int
		name string
	}{
		{862, 382, "Divine Orb"}, {862, 418, "Orb of Annulment"}, {862, 454, "Preserved Jawbone"},
		{257, 134, "Divine Orb"}, {257, 88, ""}, {897, 437, ""}, {919, 419, ""}, {965, 436, ""}, {567, 289, ""},
	} {
		p := image.Pt(tc.x, tc.y)
		one, two := search(frame, p, 35)
		got := Currency(frame, p, 605)
		t.Logf("%v %s %.3f %s %.3f %v -> %q", p, icons[one.id].Name, one.score, icons[two.id].Name, two.score, one.rect, got)
		if got != tc.name {
			t.Errorf("%v want %q got %q", p, tc.name, got)
		}
	}
}
