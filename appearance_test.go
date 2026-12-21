package main

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestAppearance(t *testing.T) {
	old := screen
	defer func() { screen = old }()
	for _, k := range []string{"AppData", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(k, t.TempDir())
	}
	screen = panelState{threshold: 900, goal: 80, updateStatus: "Установлена последняя версия"}
	onClipboard(demoItem)
	for _, en := range []bool{false, true} {
		for _, day := range []bool{false, true} {
			a := appearance{English: en, Light: day, Pig: 1, Sound: 2}
			if err := a.save(); err != nil || loadAppearance() != a {
				t.Fatal("preferences", err)
			}
			screen.appearance = a
			for _, page := range []string{"settings", "pig", "calculator", "overlay"} {
				if page != "overlay" {
					act(page)
				}
				frame := render(1, page == "overlay", "")
				if os.Getenv("PREVIEWS") == "1" {
					savePNG(t, fmt.Sprintf("dist/%s-%t-%t.png", page, en, day), frame)
				}
			}
			act("pig")
			screen.edit = editThreshold(901)
			for _, b := range pigControls {
				if got := hitTest(sidebarWidth+b.x+b.w/2, b.y+b.h/2); got != b.id {
					t.Fatalf("%s got %s", b.id, got)
				}
			}
			screen.edit = editThreshold(900)
			if screen.English && (strings.Contains(statusText("Обновление 1.6.3"), "Обновление") || tr("История крафта") != "Craft history") {
				t.Fatal("translation")
			}
			for _, fg := range []int{white, muted, light, gold, coral, mint, 0x8bcfff, 0xd4a5ff} {
				for _, back := range []int{bg, raised, 0x161e2a} {
					a, b := lum(themeColor(fg)), lum(themeColor(back))
					if (max(a, b)+.05)/(min(a, b)+.05) < 4.5 {
						t.Errorf("low contrast %x on %x, light %t", fg, back, day)
					}
				}
			}
		}
	}
	for i := range pigImages {
		screen.Pig = i
		if celebrationFrame(1, .35).RGBAAt(222, 80).A < 220 {
			t.Fatal("empty pig", i)
		}
	}
}
func lum(c int) float64 {
	v := func(n int) float64 {
		x := float64(n&255) / 255
		if x <= .04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	return .2126*v(c>>16) + .7152*v(c>>8) + .0722*v(c)
}
func TestLocaleFormats(t *testing.T) {
	tokens := regexp.MustCompile(`%([+.0-9]*[dsf]|%)`)
	for ru, en := range english {
		if fmt.Sprint(tokens.FindAllString(ru, -1)) != fmt.Sprint(tokens.FindAllString(en, -1)) {
			t.Errorf("format mismatch %s %s", ru, en)
		}
	}
}
