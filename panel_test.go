package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"math"
	"os"
	"testing"
)

//go:embed testdata/tempest-thirst.txt
var demoItem string

//go:embed testdata/magnitude-2216-en.txt
var highDPSItem string

func TestPanel(t *testing.T) {
	old := screen
	defer func() { screen = old }()
	screen = panelState{goal: defaultGoal, threshold: defaultThreshold, updateStatus: "Установлена последняя версия"}
	act("settings")
	if hitTest(80, 100) != "settings" || hitTest(80, 198) != "craft" {
		t.Fatal("missing navigation")
	}
	check := func(name string, overlay bool, scale float64) {
		t.Helper()
		frame := render(scale, overlay, "")
		width := mainWidth
		if overlay {
			width = panelWidth
		}
		if frame.Rect.Dx() != int(math.Round(float64(width)*scale)) || frame.Rect.Dy() != int(math.Round(float64(screen.height(overlay))*scale)) || frame.RGBAAt(0, 0).A != 0 || frame.RGBAAt(80, 80).A != 255 {
			t.Fatalf("bad render %s", name)
		}
		if os.Getenv("PREVIEWS") == "1" {
			savePNG(t, "dist/"+name+".png", frame)
		}
	}
	check("start", false, 1)
	check("settings", false, 1)
	screen.edit = editThreshold(920)
	for _, scale := range []float64{0.75, 1, 1.25, 1.5, 2} {
		check("settings-scale", false, scale)
		for _, b := range settingsControls {
			if b.y+b.h > panelHeight || b.x+b.w > panelWidth || hitTest(sidebarWidth+b.x+b.w/2, b.y+b.h/2) != b.id {
				t.Fatal(b)
			}
		}
	}
	screen.edit = editThreshold(900)
	screen.updateReady = true
	screen.updateStatus = "Обновление 1.6.3"
	check("update-ready", false, 1)
	if screen.height(false) != panelHeight || hitTest(sidebarWidth+355, 421) != "updates" {
		t.Fatal("update button")
	}
	screen.updateReady = false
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
	if !screen.settings || screen.threshold != 900 {
		t.Fatal("cancel applied change")
	}
	act("calculator")
	onClipboard(demoItem)
	if screen.result.reason != "" {
		t.Error(screen)
	}
	check("example", false, 1)
	screen.updateReady = true
	if hitTest(90, 404) != "install" || hitTest(sidebarWidth+150, 482) != "" {
		t.Fatal("result controls")
	}
	check("result-update", false, 1)
	screen.updateReady = false
	act("calculator")
	onClipboard(demoItem)
	if screen.result.now.total() != 132835 {
		t.Error(screen)
	}
	check("overlay", true, 1.5)
	if hitTest(sidebarWidth+296, 417) != "less" || hitTest(sidebarWidth+388, 417) != "more" {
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
	onClipboard(mixedChaos)
	check("chaos", true, 1)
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
	d := r.physicalAt20()
	if display(d.now) != "485.93" || display(r.now.total()) != "664.18" || d.label() != "Ролл 7.9%" || d.position(396) != 31 || display(d.target(50)) != "531.20" || d.target(95) != 115924 {
		t.Errorf("tempest: %+v %s %d", d, d.label(), d.target(95))
	}
}

const mixedChaos = `Rarity: Rare
A
B
--------
Physical Damage: 10-20
Fire Damage: 5-7
Cold Damage: 1-3
Lightning Damage: 1-11
Chaos Damage: 2-36
Attacks per Second: 1.40
--------
{ Prefix Modifier }
Adds 5(3-6) to 7(7-10) Fire Damage`

func TestDamageBreakdown(t *testing.T) {
	old := screen
	defer func() { screen = old }()
	for _, tc := range []struct {
		item, phys, ele, chaosDPS, total string
	}{
		{demoItem, "485.93", "258.85", "0.00", "744.78"},
		{sample(t, "elemental-bow-en"), "219.42", "163.53", "0.00", "382.95"},
		{sample(t, "hybrid-bow-en"), "205.20", "30.60", "0.00", "235.80"},
		{sample(t, "crossbow-ru"), "434.72", "100.32", "0.00", "535.04"},
		{highDPSItem, "1955.10", "0.00", "0.00", "1955.10"},
		{mixedChaos, "25.20", "19.60", "26.60", "71.40"},
	} {
		onClipboard(tc.item)
		r := screen.result
		s := r.at20[current]
		if r.reason != "" || display(s.dps(physical)) != tc.phys || display(s.dps(elemental)) != tc.ele || display(s.dps(chaos)) != tc.chaosDPS || display(s.total()) != tc.total {
			t.Fatalf("%s: wrong DPS breakdown %+v (%s)", r.name, s, r.reason)
		}
		// The panel and the in-game overlay must both show the current
		// projection even when actual quality or the max roll differs.
		expected := newCanvas(panelWidth, panelHeight, 1)
		expected.box(0, 0, panelWidth, panelHeight, 0, bg)
		expected.damageBreakdown(s, 178)
		for _, overlay := range []bool{false, true} {
			frame := render(1, overlay, "")
			for y := 164; y <= 192; y++ {
				dx := 0
				if !overlay {
					dx = sidebarWidth
				}
				a, b := frame.PixOffset(dx+24, y), frame.PixOffset(dx+420, y)
				if !bytes.Equal(frame.Pix[a:b], expected.Pix[expected.PixOffset(24, y):expected.PixOffset(420, y)]) {
					t.Fatalf("%s: wrong damage row at y=%d, overlay=%v", r.name, y, overlay)
				}
			}
		}
	}
}
