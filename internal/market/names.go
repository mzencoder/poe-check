package market

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

type marketItem struct {
	ID, Name string
}

func itemName(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "’", "'")
}

// Match by ID, never by position in the two arrays or by guessing a slug.
// For example, Rune of Liberation is listed under rune-of-acrobatics.
func (s Snapshot) indexNames(items []marketItem, prices map[string]float64) {
	for _, item := range items {
		name := itemName(item.Name)
		if name == "" || prices[item.ID] <= 0 {
			continue
		}
		if previous, found := s.Names[name]; found && previous != item.ID {
			s.Names[name] = "" // ambiguous, including across categories
			continue
		}
		s.Names[name] = item.ID
	}
}

// Stable IDs used by the crafting UI also work in price-only snapshots.
var craftingIDs = map[string]string{
	"Exalted Orb":                 "exalted",
	"Greater Exalted Orb":         "greater-exalted-orb",
	"Perfect Exalted Orb":         "perfect-exalted-orb",
	"Chaos Orb":                   "chaos",
	"Greater Chaos Orb":           "greater-chaos-orb",
	"Perfect Chaos Orb":           "perfect-chaos-orb",
	"Blacksmith's Whetstone":      "whetstone",
	"Artificer's Orb":             "artificers",
	"Iron Rune":                   "iron-rune",
	"Greater Iron Rune":           "greater-iron-rune",
	"Perfect Iron Rune":           "perfect-iron-rune",
	"Greater Essence of Abrasion": "greater-essence-of-abrasion",
	"Greater Essence of Haste":    "greater-essence-of-haste",
	"Omen of Greater Exaltation":  "omen-of-greater-exaltation",
}

// Quote returns Divine Orbs per single item, not the total for a stack.
// Divine Orb is the unit of account and never requires a market request.
func (s Snapshot) Quote(name string) (float64, bool) {
	name = itemName(name)
	if name == "Divine Orb" {
		return 1, true
	}
	id := s.Names[name]
	if len(s.Names) == 0 {
		id = craftingIDs[name]
	}
	price := s.Prices[id]
	if id == "" || !(price > 0) || math.IsInf(price, 0) {
		return 0, false
	}
	return price, true
}

var (
	stackName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9'’ -]{0,119}$`)
	stackSize = regexp.MustCompile(`^Stack Size:\s*([0-9]{1,6})\s*/\s*([0-9]{1,6})$`)
)

// ReadStack accepts a single English item copy. Require the actual stack
// quantity, since guessing one for an incomplete copy would skew spending.
func ReadStack(text string) (name string, quantity int, ok bool) {
	if len(text) > 64<<10 {
		return "", 0, false
	}
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(text, "\ufeff")), "\n")
	if len(lines) < 5 || strings.TrimSpace(lines[1]) != "Rarity: Currency" || strings.TrimSpace(lines[3]) != "--------" {
		return "", 0, false
	}
	switch strings.TrimSpace(lines[0]) {
	case "Item Class: Stackable Currency", "Item Class: Currency", "Item Class: Socketable",
		"Item Class: Socketables", "Item Class: Augments", "Item Class: Runes",
		"Item Class: Essences", "Item Class: Omens", "Item Class: Abyssal Bones",
		"Item Class: Soul Cores", "Item Class: Forgemarks":
	default:
		return "", 0, false
	}
	name = itemName(lines[2])
	if !stackName.MatchString(name) {
		return "", 0, false
	}
	for _, raw := range lines[4:] {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "Item Class:") || strings.HasPrefix(line, "Rarity:") {
			return "", 0, false
		}
		if !strings.HasPrefix(line, "Stack Size:") {
			continue
		}
		m := stackSize.FindStringSubmatch(line)
		if m == nil || quantity != 0 {
			return "", 0, false
		}
		quantity, _ = strconv.Atoi(m[1])
		capacity, _ := strconv.Atoi(m[2])
		if quantity < 1 || quantity > capacity {
			return "", 0, false
		}
	}
	if quantity == 0 {
		return "", 0, false
	}
	return name, quantity, true
}
