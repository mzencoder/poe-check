package vision

import (
	"image"
	"image/draw"
	"os"
	"testing"
)

// Test an independent, unfiltered stash. The depleted slots display
// watermark icons for the same items, but cannot supply currency.
func TestCurrencyStash(t *testing.T) {
	path := os.Getenv("DPS_REF")
	if path == "" {
		t.Skip("optional full-size reference of the currency tab")
	}
	frame := loadFrame(t, path)
	for _, tc := range []struct {
		x, y int
		want string
	}{
		{74, 77, "Orb of Transmutation"}, {155, 77, ""}, {236, 77, ""}, {344, 77, "Orb of Alchemy"}, {434, 77, "Vaal Orb"}, {524, 77, "Orb of Annulment"},
		{632, 77, "Lesser Jeweller's Orb"}, {713, 77, "Greater Jeweller's Orb"}, {794, 77, ""},
		{74, 167, "Orb of Augmentation"}, {155, 167, ""}, {236, 167, "Perfect Orb of Augmentation"},
		{344, 167, "Orb of Chance"}, {434, 167, ""}, {524, 167, "Divine Orb"}, {794, 167, "Artificer's Orb"},
		{74, 257, "Regal Orb"}, {155, 257, "Greater Regal Orb"}, {236, 257, ""}, {389, 257, ""}, {479, 257, ""},
		{74, 347, "Exalted Orb"}, {155, 347, ""}, {236, 347, ""},
		{74, 437, "Chaos Orb"}, {155, 437, "Greater Chaos Orb"}, {236, 437, "Perfect Chaos Orb"},
		{614, 284, "Arcanist's Etcher"}, {704, 284, "Armourer's Scrap"}, {794, 284, "Blacksmith's Whetstone"},
		{704, 374, "Glassblower's Bauble"}, {794, 374, "Gemcutter's Prism"}, {794, 491, "Scroll of Wisdom"},
		{299, 608, ""}, {389, 608, "Regal Shard"}, {479, 608, ""}, {569, 608, "Artificer's Shard"},
	} {
		got := Currency(frame, image.Pt(tc.x, tc.y), 1200)
		if got != tc.want {
			t.Errorf("%v got %q", tc, got)
		}
	}
}
func TestIconsMoveWithCurrency(t *testing.T) {
	path := os.Getenv("DPS_INVENTORY")
	if path == "" {
		t.Skip("optional local inventory capture")
	}
	src := loadFrame(t, path)
	for _, name := range []struct {
		y    int
		want string
	}{{365, "Divine Orb"}, {400, "Orb of Annulment"}, {436, "Preserved Jawbone"}} {
		for _, at := range []image.Point{{105, 125}, {764, 261}, {1209, 487}} {
			// Arbitrary frame origins can arise when the crop touches a window edge.
			frame := image.NewRGBA(image.Rectangle{Min: at.Sub(image.Pt(50, 50)), Max: at.Add(image.Pt(90, 90))})
			draw.Draw(frame, image.Rectangle{Min: at, Max: at.Add(image.Pt(36, 36))}, src, image.Pt(844, name.y), draw.Src)
			for _, off := range []image.Point{{5, 6}, {17, 18}, {27, 9}, {30, 30}} {
				if got := Currency(frame, at.Add(off), 605); got != name.want {
					t.Fatalf("%v %v want %q got %q", at, off, name.want, got)
				}
			}
		}
	}
}
func TestAbstainsOnEmptyFrames(t *testing.T) {
	if len(icons) < 86 {
		t.Fatal("missing currency signatures")
	}
	blank := image.NewRGBA(image.Rect(20, 40, 130, 180))
	for _, r := range []*image.RGBA{nil, blank} {
		if name := Currency(r, image.Pt(50, 95), 605); name != "" {
			t.Fatal(name)
		}
	}
}
