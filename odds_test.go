package main

import (
	"math"
	"strings"
	"testing"
)

func TestDivineOdds(t *testing.T) {
	// Independent exhaustive counts at 20% quality. The two endpoints of
	// added physical damage roll separately. Ignore all elemental rolls.
	for _, tc := range []struct {
		item                        string
		phys                        dpsRange
		all, roll80, up, down, mean float64
		position                    int
		tip                         string
	}{
		{"tempest-thirst", dpsRange{95480, 97185, 117000}, 15660, 513, 15598, 58, 529.654746, 8, "Есть смысл крутить"},
		{"magnitude-2216-en", dpsRange{323190, 391020, 403968}, 54720, 1476, 674, 54027, 1809.657611, 84, "Сохрани этот ролл"},
		{"elemental-bow-en", dpsRange{41538, 43884, 46506}, 135, 14, 66, 63, 219.634667, 47, "Есть смысл крутить"},
		{"hybrid-bow-en", dpsRange{37366, 41040, 42592}, 600, 46, 94, 498, 199.8, 70, "Лучше оставить"},
		{"crossbow-ru", dpsRange{79061, 86944, 92752}, 2400, 102, 769, 1612, 428.3696875, 58, "Лучше оставить"},
	} {
		r := evaluate(sample(t, tc.item))
		d, o := r.physicalAt20(), r.odds
		if r.reason != "" || d != tc.phys {
			t.Fatalf("%s: physical range %+v, reason %q", tc.item, d, r.reason)
		}
		if o.total != tc.all || o.reaches[80] != tc.roll80 || o.better != tc.up || o.worse != tc.down {
			t.Fatalf("%s: got %.0f total, %.0f reached roll 80, %.0f better, %.0f worse", tc.item, o.total, o.reaches[80], o.better, o.worse)
		}
		if mean := (float64(d.now) + o.gain/o.total) / 200; math.Abs(mean-tc.mean) > .000001 {
			t.Errorf("%s: mean DPS %f", tc.item, mean)
		}
		if got := d.position(100); got != tc.position {
			t.Errorf("%s: roll position %d%%, want %d%%", tc.item, got, tc.position)
		}
		if got, _ := o.advice(d, 80); got != tc.tip {
			t.Errorf("%s: unexpected advice %q", tc.item, got)
		}
		if o.reaches[0] != tc.all || o.reaches[100] < 1 {
			t.Fatalf("%s: %+v", tc.item, o)
		}
		for i := 1; i <= 100; i++ {
			if o.reaches[i] > o.reaches[i-1] {
				t.Errorf("%s: inconsistent odds at goal %d", tc.item, i)
			}
		}
	}
}

func TestOddsWithoutVariablePhysicalDamage(t *testing.T) {
	const dual = `Rarity: Rare
A
B
--------
Fire Damage: 100-200
Cold Damage: 100-200
Attacks per Second: 1.00
--------
{ Prefix Modifier }
Has 0(0-1)% increased Elemental Damage`
	for _, v := range []string{dual, strings.Replace(dual, "Fire Damage:", "Physical Damage: 10-20\nFire Damage:", 1)} {
		r := evaluate(v)
		if r.reason != "" || !r.dpsAt20().variable() || r.physicalAt20().variable() || r.odds.total != 0 {
			t.Fatal(r)
		}
	}
	for _, v := range []string{"not an item", sample(t, "corrupted-spear-ru")} {
		if evaluate(v).odds.total != 0 {
			t.Error("prediction on invalid item")
		}
	}
}

func TestOddsSpeedMagnitude(t *testing.T) {
	// Two speed rolls times six magnitudes produce 1.25, 1.26 and 1.27 APS
	// with multiplicities 5, 5 and 2. Fire rolls cannot alter physical DPS.
	r := evaluate(`Rarity: Rare
A
B
--------
Physical Damage: 10-20
Fire Damage: 12-24
Attacks per Second: 1.25
--------
{ Prefix Modifier — Fire — 20% Increased }
Adds 10(8-12) to 20(16-22) Fire Damage
{ Suffix Modifier — Fire }
20(15-20)% increased Explicit Fire Modifier magnitudes — Unscalable Value
{ Suffix Modifier — Speed — 25% Increased }
20(20-21)% increased Attack Speed
{ Prefix Modifier — Speed }
25(25-30)% increased Explicit Speed Modifier magnitudes — Unscalable Value`)
	o := r.odds
	if r.reason != "" || o.total != 12 || o.better != 7 || o.worse != 0 || o.reaches[80] != 2 {
		t.Fatal(r)
	}
}

func TestOddsBoundary(t *testing.T) {
	var o divineOdds
	d := dpsRange{10000, 17999, 20000}
	o.add(d, 17999, 1)
	o.add(d, 18000, 1)
	o.add(d, 20000, 1)
	if o.reaches[79] != 1 || o.reaches[80] != 1 || o.reaches[100] != 1 || o.better != 2 || o.worse != 0 {
		t.Fatal(o)
	}
	for _, v := range []struct {
		n     float64
		label string
	}{
		{0, "0%"}, {1, "<0,01%"}, {3100, "3,10%"}, {99999, ">99,99%"}, {100000, "100%"},
	} {
		if got := chance(v.n, 100000); got != v.label {
			t.Error(got)
		}
	}
	// An extreme pair of ranges is too expensive. Never present partial odds.
	w := weapon{mods: []modifier{{kind: physical, value: roll{1, 1, 10000}, upper: roll{10000, 1, 10000}}}}
	if got := divineDistribution(w, baseWeapon{speedBase: 100, speedDivisor: 100}, d); got.total != 0 {
		t.Fatal(got)
	}
}

func TestThreeAndFourPhysicalModifiers(t *testing.T) {
	three := sample(t, "tempest-thirst")
	// Replace the fixed fire prefix with a second variable physical percentage.
	four := strings.NewReplacer(
		"198-325", "313-514", "Fire Damage: 137-197 (fire)", "",
		"Fractured Prefix Modifier", "Prefix Modifier", "Elemental, Fire", "Physical",
		"Adds 137(123-143) to 197(187-216) Fire Damage", "100(90-110)% increased Physical Damage",
	).Replace(three)
	for _, tc := range []struct {
		raw         string
		mods, rolls int
		total, hit  float64
	}{
		{three, 3, 4, 15660, 513},
		{four, 4, 5, 328860, 6080},
	} {
		r := evaluate(tc.raw)
		o := r.odds
		if r.reason != "" || o.modCount != tc.mods || o.rollCount != tc.rolls ||
			o.total != tc.total || o.reaches[80] != tc.hit || o.reaches[100] != 1 {
			t.Fatalf("expected %d mods and %d rolls, got %+v (%s)", tc.mods, tc.rolls, o, r.reason)
		}
	}
}
