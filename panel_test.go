package main

import (
	"image"
	"image/png"
	"os"
	"testing"
)

func TestPanel(t *testing.T) {
	old := screen
	defer func() { screen = old }()
	screen = panelState{goal: 95}
	if hitTest(96, 488) != "demo" || hitTest(308, 488) != "paste" || hitTest(292, 402) != "" {
		t.Fatal("bad start controls")
	}
	check := func(name string, overlay bool, scale float64) {
		t.Helper()
		frame := render(scale, overlay, "")
		if frame.Rect.Dx() != int(panelWidth*scale) || frame.Rect.Dy() != int(panelHeight*scale) || frame.RGBAAt(0, 0).A != 0 || frame.RGBAAt(80, 240).A != 255 {
			t.Fatalf("bad render %s", name)
		}
		if os.Getenv("PREVIEWS") == "1" {
			savePNG(t, "dist/"+name+".png", frame)
		}
	}
	check("start", false, 1)
	act("demo")
	if !screen.demo || screen.result.reason != "" {
		t.Error(screen)
	}
	check("example", false, 1)
	onClipboard(demoItem)
	if screen.demo || screen.result.now.total() != 132835 {
		t.Error(screen)
	}
	check("overlay", true, 1.5)
	if hitTest(292, 402) != "less" || hitTest(390, 400) != "more" {
		t.Fatal("missing controls")
	}
	for range 60 {
		act("more")
	}
	if screen.goal != 100 {
		t.Fatal(screen.goal)
	}
	for range 60 {
		act("less")
	}
	if screen.goal != 50 {
		t.Fatal(screen.goal)
	}
	screen.goal = 95
	onClipboard(sample(t, "magnitude-2216-en"))
	check("magnitude", false, 1.25)
	onClipboard(sample(t, "corrupted-spear-ru"))
	check("blocked", false, 1)
	onClipboard("not an item")
	if screen.result.now.total() != 0 || screen.result.reason == "" {
		t.Error("previous weapon still present")
	}
	check("error", false, 1)
}

func savePNG(t *testing.T, name string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll("dist", 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
