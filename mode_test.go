package main

import (
	"os"
	"testing"
)

func TestElementalMode(t *testing.T) {
	old := screen
	defer func() { screen = old }()
	screen = panelState{goal: 80, threshold: 900}
	for _, key := range []string{"AppData", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	if loadCheckKey() || saveCheckKey(true) != nil || !loadCheckKey() || saveCheckKey(false) != nil || loadCheckKey() {
		t.Fatal("check shortcut persistence")
	}
	if loadMode() {
		t.Fatal("expected physical on initial launch")
	}
	onClipboard(sample(t, "elemental-bow-en"))
	if hitTest(sidebarWidth+165, 25) != "phys" || hitTest(sidebarWidth+215, 25) != "ele" {
		t.Fatal("damage controls")
	}
	act("ele")
	if err := saveMode(screen.ele); err != nil || !loadMode() {
		t.Fatal("elemental preference", err)
	}
	r := screen.result
	d := r.rangeAt20(screen.kind())
	if d != (dpsRange{219 * 138, 237 * 138, 258 * 138}) || r.eleOdds.total != 4760 || r.eleOdds.modCount != 2 || r.eleOdds.rollCount != 4 {
		t.Fatalf("bow %+v %+v", d, r.eleOdds)
	}
	if r.celebrates(200) {
		t.Fatal("wrong threshold")
	}
	act("phys")
	if !r.celebrates(200) || screen.result != r || saveMode(false) != nil || loadMode() {
		t.Fatal("mode switch affected weapon or threshold")
	}
	act("ele")
	onClipboard(sample(t, "three-elements-en"))
	r = screen.result
	o := r.eleOdds
	if r.reason != "" || o.modCount != 4 || o.rollCount != 7 || o.total != 21*30*13*20*18*46*5 || o.reaches[80] != 3534672 || o.reaches[100] != 1 || o.reaches[0] != o.total || r.odds.total != 5 {
		t.Fatal(r.reason, o)
	}
	t.Log("3-element crossbow", r.rangeAt20(elemental), o.total, o.reaches[80], chance(o.reaches[80], o.total))
	if os.Getenv("PREVIEWS") == "1" {
		savePNG(t, "dist/elemental.png", render(1, false, ""))
		savePNG(t, "dist/elemental-overlay.png", render(1, true, ""))
	}
	onClipboard(mixedChaos)
	if screen.result.rangeAt20(elemental).now != 3920 || screen.result.eleOdds.total != 16 {
		t.Fatal("chaos/physical leaked into elemental DPS")
	}
	onClipboard(highDPSItem)
	if screen.result.eleOdds.total != 0 || screen.result.rangeAt20(elemental) != (dpsRange{}) || hitTest(sidebarWidth+296, 417) != "" {
		t.Fatal("physical-only item")
	}
}

// Compare every probability bucket with a direct enumeration. A shared
// magnitude, local elemental increase and attack speed each roll only once.
func TestElementalSharedRolls(t *testing.T) {
	b := baseWeapon{speedBase: 100, speedDivisor: 100}
	b.damage[cold] = pair{27, 41}
	b.damage[lightning] = pair{1, 100}
	w := weapon{magnitudes: map[damageType]roll{elemental: {10, 9, 11}}, magnitudeRolls: []magnitudeRoll{{elemental, roll{10, 9, 11}}},
		mods: []modifier{
			{kind: physical, value: roll{12, 1, 10000}, upper: roll{14, 1, 10000}},
			{kind: chaos, value: roll{1, 1, 20}, upper: roll{20, 20, 20}},
			{kind: fire, value: roll{50, 49, 51}, upper: roll{77, 76, 78}, explicit: true, scale: 10},
			{kind: cold, value: roll{20, 20, 20}, upper: roll{30, 30, 30}, explicit: true, scale: 10},
			{kind: lightning, percent: true, value: roll{12, 10, 13}},
			{kind: elemental, percent: true, value: roll{11, 10, 12}},
			{kind: speed, percent: true, value: roll{5, 4, 6}},
		}}
	value := func(s scenario) stats {
		v, ok := w.aggregate(s)
		if !ok {
			t.Fatal("bad fixture")
		}
		return b.apply(v, 20)
	}
	w.seen = value(current)
	d := dpsRange{value(minimum).dps(elemental), w.seen.dps(elemental), value(maximum).dps(elemental)}
	got := distributionFor(w, b, d, elemental)
	var ref divineOdds
	for mag := 109; mag <= 111; mag++ {
		for a := 49; a <= 51; a++ {
			for z := 76; z <= 78; z++ {
				for light := 10; light <= 13; light++ {
					for common := 10; common <= 12; common++ {
						for sp := 4; sp <= 6; sp++ {
							mul := func(v, p int) int { return (v*(100+common+p) + 50) / 100 }
							dmg := mul(a*mag/100, 0) + mul(z*mag/100, 0) + mul(27+20*mag/100, 0) + mul(41+30*mag/100, 0) + mul(1, light) + mul(100, light)
							ref.add(d, dmg*(100+sp), 1)
						}
					}
				}
			}
		}
	}
	for i := 99; i >= 0; i-- {
		ref.reaches[i] += ref.reaches[i+1]
	}
	if got.total != ref.total || got.better != ref.better || got.worse != ref.worse || got.gain != ref.gain || got.reaches != ref.reaches {
		t.Fatalf("got %+v want %+v", got, ref)
	}
}
