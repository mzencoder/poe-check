package main

import (
	"os"
	"strings"
	"testing"
)

func sample(t *testing.T, name string) string {
	t.Helper()
	v, err := os.ReadFile("testdata/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(v)
}

func TestWeaponDPS(t *testing.T) {
	// Expected values are in 1/200 DPS (before formatting).
	for _, tc := range []struct {
		name           string
		low, now, high int
	}{
		{"tempest-thirst", 130900, 132835, 149604},
		{"elemental-bow-en", 64722, 69276, 74244},
		{"hybrid-bow-en", 41769, 47160, 49126},
		{"crossbow-ru", 94112, 107008, 116512},
		{"magnitude-2216-en", 331506, 400520, 413952},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := evaluate(sample(t, tc.name))
			if r.reason != "" || r.min.total() != tc.low || r.now.total() != tc.now || r.max.total() != tc.high {
				t.Fatalf("got %d / %d / %d, want %d / %d / %d. %+v", r.min.total(), r.now.total(), r.max.total(), tc.low, tc.now, tc.high, r)
			}
		})
	}
}

func TestTempestThirst(t *testing.T) {
	raw := sample(t, "tempest-thirst")
	for _, text := range []string{raw, strings.ReplaceAll(strings.ReplaceAll(raw, "--------", "\\--------"), "\n", "\r\n\r\n")} {
		w := parseWeapon(text)
		totals, _ := w.aggregate(current)
		base, ok := recoverBase(w.seen, totals, w.quality)
		if !ok || base.damage[physical] != (pair{79, 131}) || base.speedDivisor != 800 {
			t.Errorf("base %+v", base)
		}
		r := evaluate(text)
		if r.name != "Tempest Thirst" || r.base != "Holy Longsword" || display(r.now.total()) != "664.18" {
			t.Errorf("wrong header %+v", r)
		}
		if r.min.aps != 154 || r.max.aps != 156 || r.min.damage[physical] != (pair{193, 323}) || r.max.damage[physical] != (pair{234, 391}) {
			t.Errorf("phys or speed %+v", r)
		}
		for _, s := range []stats{r.min, r.now, r.max} {
			if s.damage[fire] != (pair{137, 197}) {
				t.Errorf("fractured roll changed %+v", s)
			}
		}
	}
}

func TestNoPrediction(t *testing.T) {
	raw := sample(t, "tempest-thirst")
	for k, v := range map[string]string{
		"inconsistent":      strings.Replace(raw, "198-325", "197-325", 1),
		"missing roll":      strings.Replace(raw, "36(34-51)", "36(38-51)", 1),
		"unknown":           strings.Replace(raw, "36(35-44)% increased Physical Damage", "36(35-44)% more Physical Damage", 1),
		"unmarked fracture": strings.ReplaceAll(raw, "Fractured ", ""),
		"corrupted":         sample(t, "corrupted-spear-ru"),
		"basic":             strings.Split(raw, "{")[0],
		"mirrored":          raw + "\nMirrored",
		"sanctified":        raw + "\nSanctified",
		"unidentified":      raw + "\nUnidentified (Tier 4)",
	} {
		if k == "unmarked fracture" {
			v += "\nFractured Item"
		}
		r := evaluate(v)
		if r.reason == "" || r.min.total() != 0 || r.max.total() != 0 || r.now.total() == 0 {
			t.Errorf("%s %+v", k, r)
		}
	}
	if r := evaluate(sample(t, "corrupted-spear-ru")); r.now.total() != 116480 || r.name != "Страж грозы" {
		t.Error(r)
	}
}

func TestCrossbowAndImplicit(t *testing.T) {
	const crossbow = `Item Class: Crossbows
Rarity: Rare
Frost
Dyad Crossbow
--------
Physical Damage: 10-39
Elemental Damage: 6-11 (cold), 3-60 (lightning)
Attacks per Second: 1.55
Reload Time: 0.80
--------
{ Fractured Prefix Modifier }
Adds 3(1-4) to 60(48-70) Lightning Damage
{ Crafted Prefix Modifier }
Adds 6(5-8) to 11(8-13) Cold Damage
{ Prefix Modifier }
100(90-120)% increased Elemental Damage with Attacks
Gain 20(10-25)% of Damage as Extra Fire Damage
--------
Fractured Item`
	for _, s := range []string{crossbow, strings.Replace(crossbow, "Crafted Prefix", "Implicit", 1)} {
		r := evaluate(s)
		if r.reason != "" || r.min.total() != 19375 || r.now.total() != 19995 || r.max.total() != 20615 {
			t.Error(r)
		}
	}
}

func TestFixedAndChaos(t *testing.T) {
	const raw = `Item Class: Bows
Rarity: Magic
Obsidian Bow
--------
Physical Damage: 10-20
Chaos Damage: 2-36 (chaos)
Attacks per Second: 1.40
--------
{ Fractured Prefix Modifier }
Adds 2(1-3) to 36(30-40) Chaos Damage
--------
Fractured Item`
	r := evaluate(raw)
	if r.reason != "" || r.now != r.min || r.now != r.max || r.now.dps(chaos) != 5320 {
		t.Error(r)
	}
}

func FuzzParse(f *testing.F) {
	f.Add("Hello")
	f.Add("Rarity: Rare\nA\n--------\nAttacks per Second: .1")
	for _, n := range []string{"tempest-thirst", "magnitude-2216-en", "crossbow-ru"} {
		b, err := os.ReadFile("testdata/" + n + ".txt")
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(b))
	}
	f.Fuzz(func(t *testing.T, text string) {
		r := evaluate(text)
		if r.reason == "" && (r.now.total() <= 0 || r.now.total() < r.min.total() || r.now.total() > r.max.total()) {
			t.Fatal(r)
		}
	})
}

func TestQualityAndSockets(t *testing.T) {
	// All copies have the same two socket letters. Only actual rune bonuses vary.
	raw := sample(t, "tempest-thirst")
	for _, test := range []struct {
		quality, header, runeText                        string
		runeBonus, now, low, high, twenty, low20, high20 int
	}{
		{"", "198-325", "36% increased Physical Damage (rune)", 36, 132835, 130900, 149604, 148955, 146916, 169104},
		{"", "156-257", "", 0, 115785, 114268, 129948, 128650, 126742, 145704},
		{"Quality: +10% (augmented)\n", "195-320", "18% increased Physical Damage (rune)", 18, 131595, 129668, 148668, 138880, 136752, 157404},
		{"Quality: +20% (augmented)\n", "237-390", "18% increased Physical Damage (rune)\n18% increased Physical Damage (rune)", 36, 148955, 146916, 169104, 148955, 146916, 169104},
		{"Quality: +25% (augmented)\n", "247-406", "36% increased Physical Damage (rune)", 36, 152985, 150920, 173940, 148955, 146916, 169104},
	} {
		text := strings.Replace(raw, "Physical Damage: 198-325", test.quality+"Physical Damage: "+test.header, 1)
		text = strings.Replace(text, "36% increased Physical Damage (rune)", test.runeText, 1)
		r := evaluate(text)
		if r.reason != "" || r.runePhys != test.runeBonus || r.runes != (test.runeBonus > 0) ||
			r.now.total() != test.now || r.min.total() != test.low || r.max.total() != test.high ||
			r.at20[current].total() != test.twenty || r.at20[minimum].total() != test.low20 || r.at20[maximum].total() != test.high20 {
			t.Errorf("%+v => %+v", test, r)
		}
	}
}

func TestFlatAndSpeedRunes(t *testing.T) {
	r := evaluate(`Item Class: Bows
Rarity: Rare
A
B
--------
Physical Damage: 10-20
Fire Damage: 14-21 (fire)
Attacks per Second: 1.26 (augmented)
--------
Sockets: S S
--------
Adds 4 to 5 Fire Damage (rune)
5% increased Attack Speed (rune)
--------
{ Prefix Modifier }
Adds 10(8-12) to 16(14-20) Fire Damage`)
	if r.reason != "" || !r.runes || r.min.damage[fire] != (pair{12, 19}) || r.max.damage[fire] != (pair{16, 25}) ||
		r.at20[maximum].damage[fire] != (pair{16, 25}) || r.at20[maximum].aps != 126 {
		t.Error(r)
	}
}

func TestAttackTimeRounding(t *testing.T) {
	r := evaluate(`Item Class: Daggers
Rarity: Rare
A
B
--------
Physical Damage: 10-20
Attacks per Second: 2.14 (augmented)
--------
{ Suffix Modifier }
16(15-17)% increased Attack Speed`)
	if r.reason != "" || r.min.aps != 213 || r.max.aps != 216 {
		t.Error(r)
	}
}
