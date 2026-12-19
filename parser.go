package main

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	separator  = regexp.MustCompile("^-{4,}$")
	damagePair = regexp.MustCompile("^([0-9]+) *[-—] *([0-9]+)(?: *[(]([a-zа-яё]+)[)])*$")
	speedLine  = regexp.MustCompile("^([0-9]+)(?:[.,]([0-9]{1,2}))?(?: *[(][^)]*[)])?$")
	rollValue  = regexp.MustCompile("([0-9]+)(?:[(]([0-9]+) *[-—] *([0-9]+)[)])?")
	scaleValue = regexp.MustCompile("([0-9]+)% (?:increased|увеличение) *[}]$")
	spaces     = strings.NewReplacer("\u00a0", "", "\u202f", "", "\u2009", "", "−", "-", "–", "-", "\ufeff", "", "\\--------", "--------", "\r", "")
)

var damageLabels = map[string]damageType{
	"physical damage": physical, "физический урон": physical,
	"fire damage": fire, "урон от огня": fire,
	"cold damage": cold, "урон от холода": cold,
	"lightning damage": lightning, "урон от молнии": lightning,
	"chaos damage": chaos, "урон хаосом": chaos, "урон от хаоса": chaos,
	"elemental damage": elemental, "урон от стихий": elemental,
}
var elements = map[string]damageType{
	"fire": fire, "огонь": fire, "cold": cold, "холод": cold,
	"lightning": lightning, "молния": lightning,
}
var addedDamage = map[string]damageType{
	"adds # to # physical damage": physical, "добавляет от # до # физического урона": physical,
	"adds # to # fire damage": fire, "добавляет от # до # урона от огня": fire,
	"adds # to # cold damage": cold, "добавляет от # до # урона от холода": cold,
	"adds # to # lightning damage": lightning, "добавляет от # до # урона от молнии": lightning,
	"adds # to # chaos damage": chaos, "добавляет от # до # урона хаосом": chaos,
}
var increases = map[string]damageType{
	"#% increased physical damage": physical, "#% увеличение физического урона": physical,
	"#% increased attack speed": speed, "#% повышение скорости атаки": speed,
	"has #% increased elemental damage": elemental,
	"has #% increased fire damage":      fire, "has #% increased cold damage": cold,
	"has #% increased lightning damage": lightning, "has #% increased chaos damage": chaos,
}
var magnitudeTags = map[string]damageType{
	"physical": physical, "speed": speed, "elemental": elemental, "fire": fire,
	"cold": cold, "lightning": lightning, "chaos": chaos, "elemental damage": elemental,
}

func containsAny(s string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

// Only non-negative, reasonably sized item stats enter the arithmetic.
func number(s string) int {
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 || v > 100000 {
		return -1
	}
	return v
}

func (w *weapon) readDamage(kind damageType, value string) bool {
	for _, part := range strings.Split(value, ",") {
		m := damagePair.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			return false
		}
		k := kind
		if kind == elemental {
			var ok bool
			k, ok = elements[m[3]]
			if !ok {
				return false
			}
		}
		p := pair{number(m[1]), number(m[2])}
		if p.low < 0 || p.high < p.low || w.seen.damage[k] != (pair{}) {
			return false
		}
		w.seen.damage[k] = p
	}
	return true
}

type group struct {
	header, fixed, explicit bool
	runeMod                 bool
	scale                   int
}

func modGroup(line string) group {
	g := group{
		header: true, fixed: containsAny(line, "fractured", "расколот", "rune modifier", "enchant", "руна", "чары"),
		runeMod:  containsAny(line, "rune modifier", "руна"),
		explicit: !containsAny(line, "implicit", "собственн", "rune", "enchant", "чары", "руна"),
	}
	if match := scaleValue.FindStringSubmatch(line); match != nil {
		g.scale = number(match[1])
	}
	return g
}

func readRoll(m []string, fixed bool) (roll, bool) {
	v := number(m[1])
	r := roll{v, v, v}
	if v < 0 || v > 10000 {
		return r, false
	}
	if !fixed && m[2] != "" {
		r[minimum], r[maximum] = number(m[2]), number(m[3])
		if r[minimum] < 0 || r[minimum] > v || v > r[maximum] || r[maximum] > 10000 {
			return r, false
		}
	}
	return r, true
}

const noRanges = "Нужен расширенный текст с диапазонами. Скопируй оружие через Ctrl+Alt+C."
const unsupported = "В описании есть неподдерживаемый мод урона или скорости."

func (w *weapon) readMod(line string, g group) string {
	// Socket letters alone never imply an installed rune or its effect.
	isRune := g.runeMod || containsAny(line, "(rune)", "(руна)")
	w.runes = w.runes || isRune
	fixed := g.fixed || isRune || containsAny(line, "(fractured)", "(enchant)", "(расколотое)")
	unscalable := containsAny(line, "unscalable value", "неизменяемое значение")
	if unscalable {
		line, _, _ = strings.Cut(line, " — ")
	}
	for _, suffix := range []string{" (rune)", " (fractured)", " (enchant)", " (implicit)", " (crafted)", " (desecrated)", " (руна)", " (расколотое)"} {
		line = strings.TrimSuffix(line, suffix)
	}
	template := rollValue.ReplaceAllString(line, "#")
	k, flat := addedDamage[template]
	p, inc := increases[template]
	mag := strings.HasPrefix(template, "#% increased explicit ") && strings.HasSuffix(template, " modifier magnitudes")
	if !flat && !inc && !mag {
		// Global attack/spell modifiers do not affect the weapon tooltip.
		if containsAny(line, "modifier magnitude", "значений добавленных", "reduced attack speed", "reduced physical damage", "local damage", "quality does not", "quality instead", "less attack speed", "more attack speed", "less physical damage", "more physical damage", "no physical damage") ||
			(strings.HasPrefix(line, "adds ") && strings.HasSuffix(line, " damage") && !containsAny(line, "spell", " to attacks")) ||
			containsAny(line, "снижение скорости атаки", "уменьшение физического урона", "не наносит физический урон") ||
			strings.HasPrefix(line, "добавляет от ") || strings.HasSuffix(line, " увеличение физического урона") || strings.HasSuffix(line, " повышение скорости атаки") ||
			strings.HasSuffix(line, " increased physical damage") || strings.HasSuffix(line, " increased attack speed") {
			return unsupported
		}
		return ""
	}
	if !g.header && !fixed && !strings.Contains(line, "(") {
		return noRanges
	}
	values := rollValue.FindAllStringSubmatch(line, -1)
	if len(values) == 0 {
		return unsupported
	}
	v, ok := readRoll(values[0], fixed)
	if !ok {
		return unsupported
	}
	if mag {
		tag := strings.TrimSuffix(strings.TrimPrefix(template, "#% increased explicit "), " modifier magnitudes")
		if tag == "critical" || tag == "mana" {
			return ""
		}
		kind, ok := magnitudeTags[tag]
		if !ok || v[maximum] > 100 {
			return unsupported
		}
		sum := w.magnitudes[kind]
		for s := range v {
			sum[s] += v[s]
		}
		w.magnitudes[kind] = sum
		if v[minimum] != v[maximum] {
			w.magnitudeRolls = append(w.magnitudeRolls, magnitudeRoll{kind, v})
		}
		return ""
	}
	mod := modifier{kind: k, percent: inc, value: v, explicit: g.explicit, unscalable: unscalable, scale: g.scale}
	if unscalable {
		mod.scale = 0
	}
	if flat {
		if len(values) != 2 {
			return unsupported
		}
		mod.upper, ok = readRoll(values[1], fixed)
		if !ok {
			return unsupported
		}
	} else {
		mod.kind = p
		if isRune && p == physical {
			w.runePhys += v[current]
		}
		if v[maximum] > 1000 {
			return unsupported
		}
	}
	if len(w.mods) > 32 {
		return unsupported
	}
	w.mods = append(w.mods, mod)
	return ""
}

func parseWeapon(text string) weapon {
	w := weapon{magnitudes: make(map[damageType]roll)}
	if len(text) > 65536 {
		return weapon{reason: "Слишком длинное описание."}
	}
	var g group
	var readingName, advanced, raritySeen, fractured, marked, broken bool
	var blocked string
	for _, raw := range strings.Split(spaces.Replace(text), "\n") {
		raw = strings.Join(strings.Fields(raw), " ")
		if raw == "" {
			continue
		}
		line := strings.ToLower(raw)
		if separator.MatchString(line) {
			if w.name != "" {
				readingName = false
			}
			g = group{}
			continue
		}
		key, value, prop := strings.Cut(line, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if prop && (key == "rarity" || key == "редкость") {
			if raritySeen {
				return weapon{reason: "Скопируй только один предмет."}
			}
			readingName, raritySeen = true, true
			continue
		}
		if readingName && !prop && !strings.HasPrefix(line, "{") {
			if containsAny(line, "you cannot use", "вы не можете использовать") {
				continue
			}
			if w.name == "" {
				w.name = raw
			} else {
				w.base = raw
			}
			continue
		}
		if strings.HasPrefix(line, "{") {
			g = modGroup(line)
			advanced = true
			marked = marked || containsAny(line, "fractured", "расколот")
			if g.scale < 0 || g.scale > 500 || containsAny(line, "% reduced", "% уменьшение") {
				w.reason = unsupported
			}
			continue
		}
		if prop {
			switch key {
			case "quality", "качество":
				v, _, ok := strings.Cut(value, "%")
				w.quality = number(strings.TrimPrefix(v, "+"))
				broken = broken || !ok || w.quality < 0 || w.quality > 100
			case "attacks per second", "атак в секунду":
				m := speedLine.FindStringSubmatch(value)
				if m == nil || w.seen.aps != 0 {
					broken = true
					continue
				}
				w.seen.aps = number(m[1])*100 + number((m[2] + "00")[:2])
				broken = broken || w.seen.aps < 1 || w.seen.aps > 2000
			default:
				if k, ok := damageLabels[key]; ok {
					broken = broken || !w.readDamage(k, value)
				}
			}
			continue
		}
		switch {
		case line == "fractured item" || strings.HasPrefix(line, "расколотый предмет"):
			fractured = true
		case line == "corrupted" || line == "twice corrupted" || line == "mirrored" || line == "sanctified" || line == "unmodifiable" || line == "split mirrored" ||
			containsAny(line, "осквернено", "отражено", "освящено", "неизменяемый"):
			blocked = "Этот предмет нельзя изменить обычной Divine Orb."
		case strings.HasPrefix(line, "unidentified") || strings.HasPrefix(line, "неопознано"):
			blocked = "Сначала опознай оружие."
		default:
			if reason := w.readMod(line, g); reason != "" {
				w.reason = reason
			}
		}
	}
	switch {
	case broken:
		return weapon{reason: "Не удалось разобрать характеристики. Скопируй предмет заново."}
	case w.seen.aps == 0 || w.seen.total() <= 0 || !raritySeen:
		return weapon{reason: "Нужен текст оружия с уроном и Attacks per Second."}
	case blocked != "":
		w.reason = blocked
	case fractured && !marked:
		w.reason = "Не удалось определить закреплённые моды."
	case !advanced:
		w.reason = noRanges
	}
	return w
}
