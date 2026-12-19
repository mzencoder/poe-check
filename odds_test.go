package main

import (
	"math"
	"testing"
)

func TestDivineOdds(t *testing.T) {
	// Independent exhaustive counts. Accuracy and other non-DPS rolls
	// cancel out. Fractured rolls and runes are constants.
	for _, tc := range []struct {
		item                      string
		all, hits, up, down, mean float64
		tip                       string
	}{
		{"tempest-thirst", 15660, 485, 15583, 73, 788.504746, "Есть смысл крутить"},
		{"magnitude-2216-en", 54720, 1476, 674, 54027, 1809.657611, "Сохрани этот ролл"},
	} {
		r := evaluate(sample(t, tc.item))
		d, o := r.dpsAt20(), r.odds
		if o.total != tc.all || o.reaches[80] != tc.hits || o.better != tc.up || o.worse != tc.down {
			t.Fatalf("%s: got %.0f total, %.0f reached, %.0f better, %.0f worse", tc.item, o.total, o.reaches[80], o.better, o.worse)
		}
		if mean := (float64(d.now) + o.gain/o.total) / 200; math.Abs(mean-tc.mean) > .000001 {
			t.Errorf("%s: mean DPS %f", tc.item, mean)
		}
		if got, _ := o.advice(d, 80); got != tc.tip {
			t.Error(got)
		}
	}
	for name, total := range map[string]float64{
		"tempest-thirst": 15660, "magnitude-2216-en": 54720,
		"elemental-bow-en": 9 * 15 * 10 * 14 * 2 * 17,
		"hybrid-bow-en":    20 * 10 * 2 * 17 * 3,
		"crossbow-ru":      20 * 5 * 8 * 7 * 43 * 3,
	} {
		o := evaluate(sample(t, name)).odds
		if o.total != total || o.reaches[0] != total || o.reaches[100] < 1 {
			t.Fatalf("%s: %+v", name, o)
		}
		for i := 1; i <= 100; i++ {
			if o.reaches[i] > o.reaches[i-1] {
				t.Errorf("%s: odds increased at goal %d", name, i)
			}
		}
	}
}

// A single % elemental roll is shared by fire and cold. It produces
// two possible outcomes, not four independently scaled pairs.
func TestOddsSharedModifiers(t *testing.T) {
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
	r := evaluate(dual)
	if r.reason != "" || r.odds.total != 2 || r.odds.reaches[80] != 1 || r.odds.better != 1 || r.odds.worse != 0 {
		t.Fatal(r)
	}
	for _, v := range []string{"not an item", sample(t, "corrupted-spear-ru")} {
		if evaluate(v).odds.total != 0 {
			t.Error("prediction on invalid item")
		}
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
	w := weapon{mods: []modifier{{kind: fire, value: roll{1, 1, 10000}, upper: roll{10000, 1, 10000}}}}
	if got := divineDistribution(w, baseWeapon{speedBase: 100, speedDivisor: 100}, d); got.total != 0 {
		t.Fatal(got)
	}
}
