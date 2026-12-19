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
	screen = panelState{goal: defaultGoal, threshold: defaultThreshold}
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
	if hitTest(285, 25) != "settings" {
		t.Fatal("missing settings")
	}
	act("settings")
	check("settings", false, 1)
	if hitTest(310, 483) != "save" || hitTest(220, 273) != "field" || hitTest(75, 270) != "lower" {
		t.Fatal("missing threshold controls")
	}
	act("raise")
	act("raise")
	act("lower")
	if screen.edit.text != "910" {
		t.Error(screen.edit)
	}
	act("reset")
	if screen.edit.text != "900" {
		t.Error(screen.edit)
	}
	screen.edit.input('1')
	act("cancel")
	if screen.settings || screen.threshold != 900 {
		t.Fatal("cancel applied change")
	}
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
	screen.goal = defaultGoal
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

func TestRollScale(t *testing.T) {
	for _, test := range []struct {
		now      int
		want     string
		position int
	}{
		{900, "Ролл 0%", 0},
		{910, "Ролл 10%", 40},
		{950, "Ролл 50%", 198},
		{995, "Ролл 95%", 376},
		{1000, "Ролл 100%", 396},
	} {
		d := dpsRange{900, test.now, 1000}
		if d.label() != test.want || d.position(396) != test.position {
			t.Errorf("%+v => %s, %d", test, d.label(), d.position(396))
		}
	}
	if got := (dpsRange{10000, 17999, 20000}).label(); got != "Ролл 79.9%" {
		t.Errorf("near miss labelled %s", got)
	}
	d := dpsRange{900, 910, 1000}
	if d.target(0) != 900 || d.target(50) != 950 || d.target(95) != 995 || d.target(100) != 1000 {
		t.Fatal("goals must be relative to roll range")
	}
	fixed := dpsRange{900, 900, 900}
	if fixed.variable() || fixed.label() != "Без разброса" {
		t.Fatal("fixed weapon must not have a roll percentage")
	}
	if (dpsRange{1000, 9999, 10000}).label() == "Ролл 100%" {
		t.Fatal("rounding implied a perfect roll")
	}
}

func TestHeadlineAt20(t *testing.T) {
	r := evaluate(demoItem)
	d := r.dpsAt20()
	if display(d.now) != "744.78" || display(r.now.total()) != "664.18" || d.label() != "Ролл 9.2%" || d.position(396) != 36 || display(d.target(50)) != "790.05" || d.target(95) != 167995 {
		t.Errorf("tempest: %+v %s %d", d, d.label(), d.target(95))
	}
}
