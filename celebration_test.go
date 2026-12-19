package main

import (
	"fmt"
	"image"
	"image/draw"
	"os"
	"testing"
)

func TestCelebration(t *testing.T) {
	old := screen
	defer func() { screen = old }()
	screen = panelState{goal: defaultGoal, threshold: defaultThreshold}
	act("demo")
	if screen.result.celebrates(defaultThreshold) {
		t.Fatal("ordinary roll triggered effect")
	}
	act("demo")
	if !screen.result.celebrates(defaultThreshold) || screen.result.physicalAt20().now != 391020 {
		t.Fatalf("expected 1955.10 DPS, got %+v", screen.result)
	}
	for _, tc := range []struct {
		dps  int
		want bool
	}{{89998, false}, {90000, true}, {90001, true}} {
		r := report{}
		r.at20[current] = stats{aps: 2, damage: [kinds]pair{{0, tc.dps}}}
		if r.celebrates(defaultThreshold) != tc.want {
			t.Errorf("wrong threshold for %d", tc.dps)
		}
	}
	r := evaluate(demoItem)
	if !r.celebrates(485) || r.celebrates(486) || r.celebrates(700) {
		t.Error("threshold should use the current 20% roll, not real quality or potential max")
	}
	r.reason = "invalid"
	if r.celebrates(485) {
		t.Error("invalid result triggered an effect")
	}
	if len(gruntWAV) < 44 || string(gruntWAV[:4]) != "RIFF" || string(gruntWAV[8:12]) != "WAVE" || len(gruntWAV) > 44100 {
		t.Error("expected a short PCM grunt")
	}
	if frame := celebrationFrame(1, .35); frame.RGBAAt(panelWidth/2, 80).A < 220 {
		t.Fatal("missing pig")
	}
	if frame := celebrationFrame(1, 1); frame.RGBAAt(panelWidth/2, 80).A != 0 {
		t.Fatal("effect didn't clear")
	}
	if os.Getenv("PREVIEWS") == "1" {
		recordExample(t)
	}
	act("demo")
	if screen.result.celebrates(defaultThreshold) {
		t.Fatal("expected ordinary example again")
	}
}

// Capture the same animation and panel drawn by the program without
// touching the user's desktop. Allow a short lead-in and a pause at the end.
func recordExample(t *testing.T) {
	const scale = 1.5
	if err := os.MkdirAll("dist/frames", 0755); err != nil {
		t.Fatal(err)
	}
	panel := render(scale, true, "")
	for i := 0; i < 60; i++ {
		c := newCanvas(472, 704, scale)
		c.box(0, 0, 472, 704, 0, 0x080c13)
		pos := image.Pt(c.px(14), c.px(celebrationHeight+4))
		draw.Draw(c.RGBA, panel.Bounds().Add(pos), panel, image.Point{}, draw.Over)
		if i >= 6 && i < 36 {
			strip := celebrationFrame(scale, float64(i-6)/30)
			draw.Draw(c.RGBA, strip.Bounds().Add(image.Pt(pos.X, c.px(4))), strip, image.Point{}, draw.Over)
		}
		savePNG(t, fmt.Sprintf("dist/frames/%03d.png", i), c.RGBA)
	}
}
