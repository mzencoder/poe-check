package ledger

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPurchaseAmountAndConversion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	for _, tc := range []struct {
		currency           string
		amount, rate, want int64
		unknown, estimated bool
	}{
		{"Divine Orb", 2*Scale + 123, 0, 2*Scale + 123, false, false},
		{"Divine Orb", 3 * Scale, 42, 3 * Scale, false, false},
		{"Exalted Orb", 0, 0, 0, false, false},
		{"Chaos Orb", 0, 40000, 0, false, false},
		{"Exalted Orb", 20 * Scale, 3047, 60940, false, true},
		{"Chaos Orb", 12*Scale + Scale/2, 40191, 502388, false, true},
		{"Chaos Orb", 1, 499999, 0, false, true},
		{"Chaos Orb", 1, 500000, 1, false, true},
		{"Exalted Orb", math.MaxInt64, Scale, math.MaxInt64, false, true},
		{"Exalted Orb", math.MaxInt64, 0, 0, true, false},
	} {
		must(t, b.Purchase(0, " Sword ", tc.amount, tc.currency, tc.rate))
		b = open(t, path)
		i := b.Find(b.Active)
		if i.Name != "Sword" || i.Base != tc.want || i.BaseEstimated != tc.estimated || i.BaseUnknown != tc.unknown ||
			i.PaidCurrency != tc.currency || i.PaidAmount != tc.amount || i.Total() != tc.want || i.Temporary {
			t.Fatalf("case %+v: %+v", tc, i)
		}
	}
}

func TestPurchasePreservesCopiesAndExpenses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	const seed = "Item Class: Bows\r\nRarity: Magic\r\nBlue Bow\r\nNote: ~price 12 chaos"
	must(t, b.Purchase(0, "Blue Bow", 10*Scale, "Chaos Orb", 42000, seed))
	id := b.Active
	must(t, b.Capture(id, "latest", time.Time{}, ""))
	must(t, b.Spend(id, Entry{Name: "Rune", Quantity: 2, Unit: 6225, Unconfirmed: true}))
	must(t, b.Add("Other", 0))
	active := b.Active
	before := *b.Find(id)
	must(t, b.Purchase(id, "Alias", 15*Scale, "Exalted Orb", 0))
	b = open(t, path)
	i := b.Find(id)
	if len(b.Items) != 2 || b.Active != active || i.Name != "Alias" || i.Seed != seed || i.Snapshot != "latest" || !i.Stale ||
		!i.CapturedAt.Equal(before.CapturedAt) || !reflect.DeepEqual(i.Entries, before.Entries) || i.Total() != 12450 ||
		!i.BaseUnknown || i.BaseEstimated || i.PaidCurrency != "Exalted Orb" || i.PaidAmount != 15*Scale {
		t.Fatal(i)
	}
	if err := b.EstimateBase(id, 999); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	must(t, b.Edit(id, "Edited", 5))
	i = open(t, path).Find(id)
	if i.PaidCurrency != "" || i.PaidAmount != 0 || i.Total() != 12455 || i.BaseEstimated || i.BaseUnknown {
		t.Fatal(i)
	}
	must(t, b.StartTracked("Unknown", 0, true, false, Entry{Name: "Rune", Quantity: 1, Pending: true}, ""))
	must(t, b.Purchase(b.Active, "Confirmed", Scale, "Chaos Orb", 0))
	if b.Find(b.Active).Temporary {
		t.Fatal("confirmed purchase still temporary")
	}
}

func TestPurchaseRenameKeepsOriginalRate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	must(t, b.Purchase(0, "Original", 2*Scale, "Chaos Orb", 40000))
	id := b.Active
	must(t, b.Purchase(id, "Renamed", 2*Scale, "Chaos Orb", 90000))
	must(t, b.Purchase(id, "Offline", 2*Scale, "Chaos Orb", 0))
	b = open(t, path)
	if i := b.Find(id); i.Name != "Offline" || i.Base != 80000 || i.BaseUnknown || !i.BaseEstimated {
		t.Fatal(i)
	}
	must(t, b.Purchase(id, "Changed quantity", 3*Scale, "Chaos Orb", 90000))
	if b.Find(id).Base != 270000 {
		t.Fatal(b.Find(id))
	}
	must(t, b.Purchase(id, "Changed currency", 3*Scale, "Exalted Orb", 0))
	if !b.Find(id).BaseUnknown {
		t.Fatal(b.Find(id))
	}
	must(t, b.Purchase(id, "Known now", 3*Scale, "Exalted Orb", 3000))
	if i := b.Find(id); i.Base != 9000 || i.BaseUnknown || !i.BaseEstimated {
		t.Fatal(i)
	}
}

func TestResolvePurchasesFreezesOnlyUnpricedOpenPurchases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	must(t, b.Purchase(0, "A", 2*Scale, "Chaos Orb", 0))
	must(t, b.Purchase(0, "B", 20*Scale, "Exalted Orb", 0))
	must(t, b.Purchase(0, "C", Scale, "Chaos Orb", 52))
	must(t, b.Purchase(0, "D", Scale, "Divine Orb", 0))
	must(t, b.AddBase("Offer", 0, true, false))
	must(t, b.Purchase(0, "Closed", 5*Scale, "Chaos Orb", 0))
	id := b.Active
	must(t, b.SetDone(id, true))
	b = open(t, path)
	before := read(t, path)
	must(t, b.ResolvePurchases(map[string]int64{"Chaos Orb": 0, "Exalted Orb": -1, "": 42}))
	if !bytes.Equal(before, read(t, path)) {
		t.Fatal("unexpected repricing")
	}
	must(t, b.ResolvePurchases(map[string]int64{"Chaos Orb": 40000, "Exalted Orb": 3000}))
	must(t, b.ResolvePurchases(map[string]int64{"Chaos Orb": 999, "Exalted Orb": 999, "Divine Orb": 99}))
	b = open(t, path)
	if b.Active != id {
		t.Fatal(b.Active)
	}
	for j, base := range []int64{80000, 60000, 52, Scale, 0, 0} {
		i := b.Items[j]
		if i.Base != base || i.BaseUnknown != (j >= 4) || i.BaseEstimated != (j < 3) {
			t.Fatal(j, i)
		}
	}
	must(t, b.SetDone(id, false))
	must(t, b.ResolvePurchases(map[string]int64{"Chaos Orb": 60000}))
	if i := open(t, path).Find(id); i.Base != 300000 || i.BaseUnknown || !i.BaseEstimated || i.PaidAmount != 5*Scale {
		t.Fatal(i)
	}
}

func TestPurchaseFailureIsAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	must(t, b.Purchase(0, "First", Scale, "Exalted Orb", 0))
	must(t, b.Purchase(0, "Second", math.MaxInt64, "Chaos Orb", 0))
	id := b.Active
	must(t, b.Spend(id, Entry{Name: "Divine Orb", Quantity: 1, Unit: Scale}))
	before := read(t, path)
	want := open(t, path)
	for _, err := range []error{
		b.Purchase(0, "Bad", math.MaxInt64, "Chaos Orb", math.MaxInt64),
		b.Purchase(0, "Bad", math.MaxInt64, "Chaos Orb", Scale+1),
		b.Purchase(id, "Bad", math.MaxInt64, "Divine Orb", 0),
		b.ResolvePurchases(map[string]int64{"Exalted Orb": 10, "Chaos Orb": Scale}),
	} {
		if !errors.Is(err, ErrOverflow) {
			t.Fatal(err)
		}
	}
	for _, err := range []error{
		b.Purchase(0, " ", 0, "Divine Orb", 0),
		b.Purchase(0, "Bad", 0, "Orb", 0),
		b.Purchase(id, "Bad", -1, "Chaos Orb", 1),
		b.Purchase(id, "Bad", 1, "Exalted Orb", -1),
		b.Purchase(id, "Bad", 1, "Exalted Orb", 0, "overwrite"),
		b.Purchase(0, "Bad", 1, "Exalted Orb", 0, "two", "copies"),
		b.Purchase(0, "Bad", 1, "Exalted Orb", 0, strings.Repeat("X", 65537)),
	} {
		if !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(before, read(t, path)) || !reflect.DeepEqual(b.Items, want.Items) || b.Active != id {
		t.Fatal(b.Items)
	}
	must(t, b.SetDone(id, true))
	if !errors.Is(b.Purchase(id, "Closed", 0, "Chaos Orb", 0), ErrDone) {
		t.Fatal("changed a closed purchase")
	}
	must(t, os.WriteFile(path, []byte("{"), 0600))
	if !errors.Is(b.ResolvePurchases(map[string]int64{"Exalted Orb": 10}), ErrChanged) ||
		!errors.Is(b.Purchase(0, "New", 0, "Chaos Orb", 0), ErrChanged) || len(b.Items) != 2 ||
		!b.Items[0].BaseUnknown || string(read(t, path)) != "{" {
		t.Fatal(b.Items)
	}
}
