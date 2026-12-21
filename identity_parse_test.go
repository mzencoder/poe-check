package main

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func identitySample(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestParseIdentityExamples(t *testing.T) {
	for _, tt := range []struct {
		file, class, name, base, rarity string
		level, affixes, fractures       int
	}{
		{"tempest-thirst", "two hand swords", "tempest thirst", "holy longsword", "rare", 81, 6, 2},
		{"hybrid-bow-en", "bows", "thunder wake", "artillery bow", "rare", 52, 4, 0},
		{"elemental-bow-en", "bows", "hoarfrost echo", "warmonger bow", "rare", 82, 4, 1},
		{"magnitude-2216-en", "quarterstaves", "gale bough", "dreaming quarterstaff", "rare", 83, 5, 1},
		{"crossbow-ru", "самострелы", "буревой затвор", "мастерский самострел", "rare", 79, 4, 0},
		{"corrupted-spear-ru", "копья", "страж грозы", "величественное копьё", "unique", 82, 0, 0},
	} {
		t.Run(tt.file, func(t *testing.T) {
			raw := identitySample(t, tt.file)
			got := parseIdentity(raw)
			if got.Class != tt.class || got.Name != tt.name || got.Base != tt.base || got.Rarity != tt.rarity ||
				got.Level != tt.level || len(got.Affixes) != tt.affixes || len(got.Fractures) != tt.fractures ||
				!slices.IsSorted(got.Affixes) || !slices.IsSorted(got.Fractures) {
				t.Fatalf("unexpected identity %+v", got)
			}
			alternate := "\ufeff" + strings.NewReplacer("\n", "  \r\n\t", " ", "\u00a0  ", "'", "’").Replace(strings.ToUpper(raw))
			if other := parseIdentity(alternate); !reflect.DeepEqual(got, other) {
				t.Errorf("case or whitespace changed identity: %+v", other)
			}
		})
	}
}

func TestParseIdentityMagicToRare(t *testing.T) {
	const stats = "\n--------\nPhysical Damage: 51-95\nAttacks per Second: 1.50\n--------\nRequires: Level 58\nItem Level: 80\n--------\n"
	const suffix = "{ Suffix Modifier \"of Ease\" (Tier: 4) — Attack, Speed }\n9(8-10)% increased Attack Speed\n"
	const prefix = "{ Fractured Prefix Modifier \"Heavy\" (Tier: 8) — Physical }\n44(40-49)% increased Physical Damage\n"
	const extra = "{ Crafted Prefix Modifier \"Flaring\" (Tier: 1) }\nAdds 15 to 20 Physical Damage\n"
	const head = "Item Class: Bows\nRarity: "
	normal := parseIdentity(head + "Normal\nSuperior Great Bow" + stats)
	magic := parseIdentity(head + "Magic\nHeavy Great Bow of Ease" + stats + suffix + prefix)
	rare := parseIdentity(head + "Rare\nWind Song\nGreat Bow" + stats + prefix + extra + suffix)
	if normal.Rarity != "normal" || normal.Base != "great bow" || magic.Name != "heavy great bow of ease" ||
		magic.Rarity != "magic" || magic.Base != normal.Base || rare.Base != normal.Base || rare.Level != 80 || magic.Level != 80 {
		t.Fatalf("normal %+v, magic %+v, rare %+v", normal, magic, rare)
	}
	if !slices.Equal(magic.Affixes, []string{"prefix:heavy:8", "suffix:of ease:4"}) ||
		!slices.Equal(rare.Affixes, []string{"prefix:flaring:1", "prefix:heavy:8", "suffix:of ease:4"}) ||
		!slices.Equal(magic.Fractures, rare.Fractures) || len(magic.Fractures) != 1 {
		t.Fatalf("unexpected affix keys: %+v -> %+v", magic, rare)
	}
}

func TestParseIdentityMagicBoundaries(t *testing.T) {
	const prefix = "{ Prefix Modifier \"Heavy\" (Tier: 8) }\n"
	const suffix = "{ Suffix Modifier \"of Speed\" — Speed }\n"
	for _, tc := range []struct{ name, headers, base string }{
		{"Heavy Bow", prefix, "bow"},
		{"Long Bow of Speed", suffix, "long bow"},
		{"Heavy Bow of Speed", suffix + prefix, "bow"},
		{"Heavy Heavy Bow", prefix, "heavy bow"},
		{"Heavy Bow", "", ""},
		{"Heavyweight Bow", prefix, ""},
		{"Bow of Speeding", suffix, ""},
		{"Heavy Bow of Ease", prefix + suffix, ""},
		{"Heavy Bow of Speed", prefix + prefix + suffix, ""},
		{"Heavy Bow of Speed", prefix + "{ Suffix Modifier }", ""},
		{"Heavy Bow", "{ Implicit Modifier \"Heavy\" }", ""},
		{"Heavy Bow", "{ Rune Modifier \"Heavy\" }", ""},
		{"Heavy Bow", "{ Prefix Modifier \"Heavy\" (Tier: x) }", ""},
	} {
		raw := "Item Class: Bows\nRarity: Magic\n" + tc.name + "\n--------\n" + tc.headers
		if got := parseIdentity(raw); got.Name != strings.ToLower(tc.name) || got.Base != tc.base {
			t.Errorf("%s %q: got %+v, want base %q", tc.name, tc.headers, got, tc.base)
		}
	}
}

func TestParseIdentityFixedAndVariableValues(t *testing.T) {
	raw := identitySample(t, "tempest-thirst")
	want := parseIdentity(raw)
	ordinary := strings.NewReplacer("36(34-51)", "51(34-51)", "24(23-25)", "25(23-25)",
		"36% increased Physical Damage (rune)", "40% increased Physical Damage (rune)", "26 divine", "50 chaos").Replace(raw)
	if got := parseIdentity(ordinary); !reflect.DeepEqual(got, want) {
		t.Fatalf("variable rolls, runes or price changed identity: %+v", got)
	}
	for _, change := range [][2]string{{"137(123-143)", "138(123-143)"}, {"197(187-216)", "198(187-216)"}, {"Trigger Blood Pool", "Trigger Another Skill"}} {
		got := parseIdentity(strings.Replace(raw, change[0], change[1], 1))
		if !slices.Equal(got.Affixes, want.Affixes) || slices.Equal(got.Fractures, want.Fractures) {
			t.Errorf("missed fixed change %q: %+v", change, got)
		}
	}
	if got := parseIdentity(strings.Replace(raw, `"Flaring" (Tier: 1)`, `"Flaring" (Tier: 2)`, 1)); slices.Equal(got.Affixes, want.Affixes) {
		t.Error("tier change went unnoticed")
	}
}

func TestParseIdentityRejectsAmbiguousCopies(t *testing.T) {
	raw := identitySample(t, "elemental-bow-en")
	for _, text := range []string{"", "no item", "Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 1/10",
		raw + "\n" + raw, raw + "\nItem Level: 82", raw + strings.Repeat("x", 65536)} {
		if got := parseIdentity(text); !reflect.DeepEqual(got, weaponIdentity{}) {
			t.Errorf("unexpected identity: %+v", got)
		}
	}
}
