package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// These fields describe a copy of the weapon, not a unique identifier.
type weaponIdentity struct {
	Class, Base, Name, Rarity string
	Level                     int
	Affixes, Fractures        []string
}

var (
	identityHeader      = regexp.MustCompile(`^\{ *((?:(?:fractured|crafted|desecrated|расколот[а-яё]*|ремесленн[а-яё]*|очерн[а-яё]*) )*)(prefix modifier|suffix modifier|префикс|суффикс) +"([^"{}:]{1,100})"(?: *\((?:tier|уровень) *: *([0-9]{1,3}) *\))?(?: *[-—] *[^{}]+)? *\}$`)
	identityRange       = regexp.MustCompile(`\( *[+-]?[0-9]+(?:[.,][0-9]+)? *[-—] *[+-]?[0-9]+(?:[.,][0-9]+)? *\)`)
	identityPunctuation = strings.NewReplacer("\ufeff", "", "’", "'", "“", `"`, "”", `"`, "–", "-", "−", "-", "\\--------", "--------")
)

func parseIdentity(raw string) weaponIdentity {
	if len(raw) > 65536 {
		return weaponIdentity{}
	}
	var id weaponIdentity
	var readingName, uncertain, levelSeen bool
	var prefix, suffix, fractured string
	var fixed []string
	finishGroup := func() {
		if fractured != "" && len(fixed) != 0 {
			id.Fractures = append(id.Fractures, fractured+"|"+strings.Join(fixed, "|"))
		}
		fractured, fixed = "", nil
	}
	for _, row := range strings.Split(identityPunctuation.Replace(raw), "\n") {
		line := strings.ToLower(strings.Join(strings.Fields(row), " "))
		if line == "" {
			continue
		}
		if len(line) >= 4 && strings.Trim(line, "-") == "" {
			finishGroup()
			// A warning that the character cannot use this weapon can be
			// separated from the actual name by a second divider.
			if id.Name != "" {
				readingName = false
			}
			continue
		}
		if strings.HasPrefix(line, "{") {
			finishGroup()
			readingName = false
			m := identityHeader.FindStringSubmatch(line)
			if m == nil {
				if strings.Contains(line, "prefix") || strings.Contains(line, "suffix") {
					uncertain = true
				}
				continue
			}
			side, name, tier := "prefix", strings.TrimSpace(m[3]), m[4]
			if name == "" || len(id.Affixes) >= 16 {
				return weaponIdentity{}
			}
			if tier != "" {
				n, _ := strconv.Atoi(tier)
				tier = strconv.Itoa(n)
			}
			if m[2] == "suffix modifier" || m[2] == "суффикс" {
				side = "suffix"
				uncertain = uncertain || suffix != ""
				suffix = name
			} else {
				uncertain = uncertain || prefix != ""
				prefix = name
			}
			key := side + ":" + name + ":" + tier
			id.Affixes = append(id.Affixes, key)
			if strings.Contains(m[1], "fractured") || strings.Contains(m[1], "расколот") {
				fractured = key
			}
			continue
		}
		key, value, property := strings.Cut(line, ":")
		if property {
			value = strings.TrimSpace(value)
			switch strings.TrimSpace(key) {
			case "item class", "класс предмета":
				if id.Class != "" || id.Rarity != "" || len(value) > 120 {
					return weaponIdentity{}
				}
				id.Class = value
				continue
			case "rarity", "редкость":
				if id.Rarity != "" {
					return weaponIdentity{}
				}
				switch value {
				case "normal", "обычный":
					id.Rarity = "normal"
				case "magic", "волшебный":
					id.Rarity = "magic"
					uncertain = value != "magic"
				case "rare", "редкий":
					id.Rarity = "rare"
				case "unique", "уникальный":
					id.Rarity = "unique"
				default:
					return weaponIdentity{}
				}
				readingName = true
				continue
			case "item level", "уровень предмета":
				n, err := strconv.Atoi(value)
				if levelSeen || err != nil || n < 1 || n > 100 {
					return weaponIdentity{}
				}
				id.Level, levelSeen = n, true
				continue
			case "note", "примечание":
				finishGroup()
				continue
			}
		}
		if readingName && !property {
			if strings.HasPrefix(line, "you cannot use this item") || strings.HasPrefix(line, "вы не можете использовать") {
				continue
			}
			if len(line) > 320 {
				return weaponIdentity{}
			}
			if id.Name == "" {
				id.Name = line
			} else if id.Base == "" && (id.Rarity == "rare" || id.Rarity == "unique") {
				id.Base = line
			} else {
				uncertain = true
			}
		}
		if fractured != "" {
			if len(fixed) >= 8 || len(line) > 512 {
				return weaponIdentity{}
			}
			fixed = append(fixed, identityRange.ReplaceAllString(line, ""))
		}
	}
	finishGroup()
	if id.Name == "" {
		return weaponIdentity{}
	}
	switch id.Rarity {
	case "normal":
		id.Base = strings.TrimPrefix(id.Name, "superior ")
	case "magic":
		if !uncertain && (prefix != "" || suffix != "") {
			id.Base = magicIdentityBase(id.Name, prefix, suffix)
		}
	}
	slices.Sort(id.Affixes)
	slices.Sort(id.Fractures)
	return id
}

func magicIdentityBase(name, prefix, suffix string) string {
	var ok bool
	if prefix != "" {
		if name, ok = strings.CutPrefix(name, prefix+" "); !ok {
			return ""
		}
	}
	if suffix != "" {
		if name, ok = strings.CutSuffix(name, " "+suffix); !ok {
			return ""
		}
	}
	return name
}
