package market

import (
	"math"
	"net/http"
	"strings"
	"testing"
)

func TestQuoteByMarketName(t *testing.T) {
	c := Client{transport: mockTransport(func(r *http.Request) *http.Response {
		switch r.URL.Query().Get("type") {
		case "Currency":
			return reply(200, `{"core":{"primary":"exalted"},"lines":[
				{"id":"divine","primaryValue":200},{"id":"chaos","primaryValue":10},
				{"id":"perfect-exalted-orb","primaryValue":80},
				{"id":"whetstone","primaryValue":2},{"id":"artificers","primaryValue":4}],
				"items":[{"id":"artificers","name":"Artificer's Orb"},{"id":"whetstone","name":"Blacksmith's Whetstone"},
				{"id":"divine","name":"Divine Orb"},{"id":"perfect-exalted-orb","name":"Perfect Exalted Orb"},
				{"id":"exalted","name":"Exalted Orb"},{"id":"chaos","name":"Chaos Orb"},
				{"id":"unquoted","name":"Unpriced Orb"}]}`)
		case "Runes":
			return reply(200, `{"core":{"primary":"chaos"},"lines":[
				{"id":"perfect-iron-rune","primaryValue":40},{"id":"rune-of-acrobatics","primaryValue":20}],
				"items":[{"id":"rune-of-acrobatics","name":"Rune of Liberation"},
				{"id":"perfect-iron-rune","name":"Perfect Iron Rune"}]}`)
		case "Essences":
			return reply(200, `{"core":{"primary":"divine"},
				"lines":[{"id":"greater-essence-of-haste","primaryValue":0.2}],
				"items":[{"id":"greater-essence-of-haste","name":"Greater Essence of Haste"}]}`)
		}
		return sample(r)
	})}
	s, err := c.Fetch(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]float64{
		"Divine Orb": 1, "Exalted Orb": .005, "Chaos Orb": .05, "Perfect Exalted Orb": .4,
		"Blacksmith’s Whetstone": .01, "Artificer’s Orb": .02, "Perfect Iron Rune": 2,
		"Rune of Liberation": 1, "Greater Essence of Haste": .2, "Omen of Greater Exaltation": .3,
	} {
		if got, ok := s.Quote(name); !ok || got != want {
			t.Errorf("%s: got %g, %t, want %g", name, got, ok, want)
		}
	}
	for _, name := range []string{"", "Unpriced Orb", "Greater Exalted Orb", "Exalted", "chaos", "Iron Rune",
		"Perfect  Iron Rune", "Rune of Acrobatics", "Divine Orbs", "20 Divine Orb", "Artificers Orb"} {
		if _, ok := s.Quote(name); ok {
			t.Errorf("unexpected price for %q", name)
		}
	}
	s.Names["Perfect Iron Rune"] = "divine"
	again, err := c.Fetch(t.Context(), "")
	if err != nil || again.Names["Perfect Iron Rune"] != "perfect-iron-rune" {
		t.Fatalf("caller damaged cached names: %v", err)
	}
}

func TestQuoteUnavailableOrAmbiguous(t *testing.T) {
	if v, ok := (Snapshot{}).Quote("Divine Orb"); !ok || v != 1 {
		t.Fatal("Divine Orb needs no exchange rate")
	}
	s := Snapshot{Prices: map[string]float64{"exalted": .005, "chaos": .04}}
	if v, ok := s.Quote("Exalted Orb"); !ok || v != .005 {
		t.Fatal("price-only snapshot lost a known currency")
	}
	for _, price := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		s.Prices["chaos"] = price
		if _, ok := s.Quote("Chaos Orb"); ok {
			t.Fatalf("accepted invalid price %v", price)
		}
	}
	s.Names = make(map[string]string)
	s.Prices["other"] = 4
	s.indexNames([]marketItem{{"exalted", "Exalted Orb"}, {"other", "Exalted Orb"}}, s.Prices)
	if _, ok := s.Quote("Exalted Orb"); ok {
		t.Fatal("accepted ambiguous display name")
	}
}

const stackCopy = "Item Class: Stackable Currency\nRarity: Currency\nExalted Orb\n--------\nStack Size: 7/20\n--------\nRight click this item to use it."

func TestReadStack(t *testing.T) {
	for _, tc := range []struct {
		class, name, size, wantName string
		quantity                    int
	}{
		{"Stackable Currency", "Exalted Orb", "7/20", "Exalted Orb", 7},
		{"Stackable Currency", "Blacksmith’s Whetstone", "1 / 20", "Blacksmith's Whetstone", 1},
		{"Stackable Currency", "Greater Essence of Haste", "10/10", "Greater Essence of Haste", 10},
		{"Socketable", "Perfect Iron Rune", "2/10", "Perfect Iron Rune", 2},
		{"Omens", "Omen of Greater Exaltation", "3/10", "Omen of Greater Exaltation", 3},
	} {
		raw := strings.NewReplacer("Stackable Currency", tc.class, "Exalted Orb", tc.name, "7/20", tc.size).Replace(stackCopy)
		raw = "\ufeff" + strings.ReplaceAll(raw, "\n", "\r\n") + "\r\n"
		name, n, ok := ReadStack(raw)
		if !ok || name != tc.wantName || n != tc.quantity {
			t.Errorf("%s: got %q x%d, %t", tc.name, name, n, ok)
		}
	}
}

func TestRejectInvalidStack(t *testing.T) {
	for _, invalid := range []string{
		"", "7 Exalted Orb", "Stack Size: 7/20", stackCopy + "\n" + stackCopy,
		stackCopy + "\nStack Size: 9/20", stackCopy + strings.Repeat("X", 64<<10),
		strings.Replace(stackCopy, "Stackable Currency", "Bows", 1),
		strings.Replace(stackCopy, "Rarity: Currency", "Rarity: Rare", 1),
		strings.Replace(stackCopy, "Exalted Orb", "", 1),
		strings.Replace(stackCopy, "Stack Size:", "Physical Damage:", 1),
	} {
		if _, _, ok := ReadStack(invalid); ok {
			t.Errorf("accepted unrelated text (%d bytes)", len(invalid))
		}
	}
	for _, size := range []string{"0/20", "21/20", "-1/20", "1/0", "7", "1.5/20", "123456789012345/20"} {
		if _, _, ok := ReadStack(strings.Replace(stackCopy, "7/20", size, 1)); ok {
			t.Errorf("accepted stack %s", size)
		}
	}
}
