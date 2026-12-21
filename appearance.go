package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type appearance struct {
	English bool
	Light   bool
	Pig     int
	Sound   int
}

const appearanceFile = "appearance.json"

func loadAppearance() appearance {
	path, err := thresholdPath()
	if err != nil {
		return appearance{}
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), appearanceFile))
	var a appearance
	if err != nil || json.Unmarshal(data, &a) != nil || a.Pig < 0 || a.Pig >= len(pigNames) || a.Sound < 0 || a.Sound >= len(soundNames) {
		return appearance{}
	}
	return a
}
func (a appearance) save() error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return savePreference(appearanceFile, string(data))
}

func tr(s string) string {
	if !screen.English {
		return s
	}
	if v, ok := english[s]; ok {
		return v
	}
	return s
}

// Notifications can remain visible while the user changes languages.
// Localize the fixed fragments at display time, leaving game data intact.
var statusFragments = strings.NewReplacer(
	"Крафт #", "Craft #", "Снимок сохранён", "Snapshot saved", "Отдельный крафт #", "Separate craft #", " · база ", " · base ",
	"Выбрано · ", "Selected · ", "В стопке ", "Stack size: ", " шт.", " units", " за шт.", " each", "Цена пока неизвестна", "Price unknown",
	"Ожидалось ", "Expected ", ", в стопке ", ", found ", ". Сверь журнал.", ". Check log.",
	"Остаток совпал · учтено ", "Stack verified · used ", " снова в работе. Нажми Ctrl+C на пушке.", " reopened. Press Ctrl+C on the weapon.",
	" готово. Затраты зафиксированы.", " complete. Costs finalized.", "Для #", "For #", " нажми Ctrl+C на оружии.", " press Ctrl+C on the weapon.",
	"нет цены", "no price", "Обновление ", "Update ", "Установка в Windows · ", "Install on Windows · ",
)

func statusText(s string) string {
	if !screen.English {
		return s
	}
	if v, ok := english[s]; ok {
		return v
	}
	return statusFragments.Replace(s)
}

var dayPalette = map[int]int{
	bg: 0xfdfdfc, raised: 0xedf1f5, rule: 0xd3dce4, white: 0x152338, light: 0x314358, muted: 0x506178,
	gold: 0x8c4a0c, mint: 0x006c57, coral: 0xb33145, 0x8bcfff: 0x155f9b, 0xd4a5ff: 0x7442a9,
	0x444c57: 0xb7c4d2, 0x161e2a: 0xf2f5f8, 0x342e26: 0xf8e8d4, 0xffdb9c: 0x753700,
	0x9feeda: 0x005542, 0x374963: 0xc2def8, 0x304360: 0xdce9f5, 0x933f47: 0xf9ccd0,
}

func themeColor(color int) int {
	if screen.Light {
		if v, ok := dayPalette[color]; ok {
			return v
		}
	}
	return color
}
