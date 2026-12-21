package main

import (
	"image"
	"image/draw"
	"strconv"

	"github.com/mzencoder/poe-check/internal/release"
)

var settingsControls = []control{
	{"plain", 186, 82, 94, 34}, {"alt", 282, 82, 136, 34},
	{"phys", 186, 170, 114, 34}, {"ele", 302, 170, 116, 34},
	{"ru", 186, 250, 114, 34}, {"en", 302, 250, 116, 34},
	{"dark", 186, 329, 114, 34}, {"light", 302, 329, 116, 34},
	{"updates", 292, 401, 128, 40},
}
var pigControls = []control{
	{"cap", 24, 93, 124, 134}, {"king", 160, 93, 124, 134}, {"biker", 296, 93, 124, 134},
	{"lower", 186, 254, 48, 42}, {"field", 240, 254, 124, 42}, {"raise", 370, 254, 48, 42},
	{"reset", 186, 310, 112, 32}, {"save", 304, 310, 114, 32},
	{"classic", 24, 412, 124, 36}, {"cheery", 160, 412, 124, 36}, {"bass", 296, 412, 124, 36},
	{"play", 292, 464, 128, 38},
}

type navItem struct{ id, title string }

var navigation = []navItem{{"settings", "Настройки"}, {"calculator", "Расчёт DPS"}, {"craft", "История крафта"}, {"pig", "Свинка"}}

func sidebarControls() []control {
	buttons := []control{{"quit", 16, 463, 170, 40}}
	for i, n := range navigation {
		buttons = append(buttons, control{n.id, 14, 79 + 49*i, 174, 42})
	}
	if screen.updateReady && (!screen.settings || screen.pigPage || screen.trackingPage) {
		buttons = append(buttons, control{"install", 16, 386, 170, 36})
	}
	return buttons
}
func (c *canvas) sidebar(hover string) {
	c.divineOrb(13, 11, 45)
	c.text(62, 27, 135, 19, true, white, left, "Divine DPS")
	c.text(63, 47, 114, 12, false, muted, left, "v"+release.Version)
	selected := "calculator"
	if screen.settings {
		selected = "settings"
	}
	if screen.pigPage {
		selected = "pig"
	}
	if screen.trackingPage {
		selected = "craft"
	}
	for _, b := range sidebarControls() {
		if b.id == "install" {
			c.text(16, 365, 170, 14, true, mint, center, statusText(screen.updateStatus))
			c.button(b, "Установить", hover, 14)
			continue
		}
		ink := light
		if selected == b.id {
			ink = gold
			c.box(b.x, b.y, b.w, b.h, 8, 0x342e26)
			c.box(b.x, b.y+11, 3, 20, 1, gold)
		} else if hover == b.id {
			c.box(b.x, b.y, b.w, b.h, 8, rule)
		}
		x, y := 26, b.y+b.h/2
		label := "Выйти"
		for _, n := range navigation {
			if n.id == b.id {
				label = n.title
			}
		}
		switch b.id {
		case "settings":
			for i, d := range []int{4, 11, 7} {
				c.box(x, y-6+i*6, 16, 2, 1, ink)
				c.box(x+d-2, y-8+i*6, 5, 6, 2, ink)
			}
		case "calculator":
			for i, h := range []int{7, 15, 11} {
				c.box(x+i*6, y+8-h, 4, h, 1, ink)
			}
		case "pig":
			c.box(x, y-5, 17, 11, 5, ink)
			c.box(x+2, y-3, 13, 7, 3, 0x161e2a)
			c.box(x+5, y-1, 2, 4, 1, ink)
			c.box(x+10, y-1, 2, 4, 1, ink)
		case "craft":
			for i := 0; i < 3; i++ {
				c.box(x, y-6+i*6, 3, 3, 1, ink)
				c.box(x+5, y-6+i*6, 12, 2, 1, ink)
			}
		case "quit":
			c.box(x, y-7, 2, 15, 1, ink)
			c.box(x+4, y, 12, 2, 0, ink)
			c.poly(ink, x+11, y-4, x+17, y+1, x+11, y+6)
		}
		c.text(55, y, 132, 15, true, ink, left, label)
	}
	c.box(18, 449, 166, 1, 0, rule)
}
func (p panelState) checkKey() string {
	if p.altCheck {
		return "Ctrl+Alt+C"
	}
	return "Ctrl+C"
}
func (c *canvas) button(b control, title, hover string, size int) {
	fill, ink := raised, light
	if hover == b.id {
		fill = rule
	}
	if b.id == "save" {
		fill, ink = gold, bg
		if hover == b.id {
			fill = 0xffdb9c
		}
		if _, ok := screen.edit.value(); b.id == "save" && !ok {
			fill, ink = rule, muted
		}
	}
	if b.id == "install" || b.id == "updates" && screen.updateReady {
		fill, ink = mint, bg
		if hover == b.id {
			fill = 0x9feeda
		}
	}
	c.box(b.x, b.y, b.w, b.h, 7, fill)
	c.text(b.x, b.y+b.h/2, b.w, size, true, ink, center, title)
}

func (c *canvas) settingsPage(hover string) {
	for _, y := range []int{142, 226, 306, 386} {
		c.box(24, y, 396, 1, 0, rule)
	}
	label := func(y int, title, subtitle string) {
		c.text(24, y-10, 156, 16, true, white, left, title)
		c.text(24, y+12, 156, 13, false, muted, left, subtitle)
	}
	label(99, "Горячие клавиши", "Проверка оружия")
	label(187, "Тип урона", screen.label("Качество 20%", "Огонь, холод, молния"))
	c.text(24, 267, 156, 16, true, white, left, "Язык")
	c.text(24, 346, 156, 16, true, white, left, "Тема")
	for i, title := range []string{"Ctrl+C", "Ctrl+Alt+C", "Физический", "Стихийный", "Русский", "English", "Тёмная", "Светлая"} {
		b := settingsControls[i]
		if i%2 == 0 {
			c.box(184, b.y-2, 236, 38, 8, raised)
		}
		active := []bool{!screen.altCheck, screen.altCheck, !screen.ele, screen.ele, !screen.English, screen.English, !screen.Light, screen.Light}[i]
		ink := muted
		if active {
			ink = bg
			fill := gold
			if i == 3 {
				fill = 0x8bcfff
			}
			c.box(b.x, b.y, b.w, b.h, 6, fill)
		} else if hover == b.id {
			c.box(b.x, b.y, b.w, b.h, 6, rule)
		}
		c.text(b.x, b.y+b.h/2, b.w, 14, true, ink, center, title)
	}
	c.text(24, 410, 262, 16, true, white, left, "Обновления")
	c.wrapStatus()
	action := "Проверить"
	if screen.updateReady {
		action = "Установить"
	} else if screen.portable {
		action = "Установка…"
	}
	c.button(settingsControls[8], action, hover, 14)
}
func (c *canvas) wrapStatus() {
	ink := muted
	if screen.updateReady {
		ink = mint
	}
	c.text(24, 435, 262, 14, false, ink, left, statusText(screen.updateStatus))
}

func (c *canvas) pigPage(hover string) {
	c.text(24, 73, 396, 15, true, white, left, "Образ")
	for i, name := range pigNames {
		b := pigControls[i]
		ink, border := light, raised
		if screen.Pig == i {
			ink, border = gold, gold
		} else if b.id == hover {
			border = muted
		}
		c.box(b.x, b.y, b.w, b.h, 3, border)
		c.box(b.x+1, b.y+1, b.w-2, b.h-2, 2, raised)
		img := pigImage(i, c.px(92), &thumbnails)
		pos := image.Pt(c.px(b.x+b.w/2)-img.Rect.Dx()/2, c.px(b.y+8))
		draw.Draw(c.RGBA, img.Bounds().Add(pos), img, image.Point{}, draw.Over)
		c.text(b.x, b.y+116, b.w, 14, true, ink, center, name)
	}
	c.text(24, 268, 150, 16, true, white, left, "Порог DPS")
	c.text(24, 292, 150, 14, false, muted, left, screen.dpsLabel())
	c.button(pigControls[3], "−10", hover, 14)
	c.button(pigControls[5], "+10", hover, 14)
	border := rule
	if screen.editing {
		border = gold
	}
	if _, ok := screen.edit.value(); !ok {
		border = coral
	}
	c.box(240, 254, 124, 42, 7, border)
	c.box(241, 255, 122, 40, 6, bg)
	if screen.editing && screen.edit.selected {
		c.box(247, 260, 76, 30, 4, 0x374963)
	}
	c.text(246, 275, 78, 21, true, white, center, screen.edit.text)
	c.text(325, 275, 34, 13, true, muted, center, "DPS")
	c.button(pigControls[6], tr("Сброс · ")+strconv.Itoa(defaultThreshold), hover, 13)
	if screen.edit.text == strconv.Itoa(screen.threshold) {
		c.text(304, 326, 114, 14, true, mint, center, "Сохранено")
	} else {
		c.button(pigControls[7], "Сохранить", hover, 14)
	}

	c.box(24, 366, 396, 1, 0, rule)
	c.text(24, 388, 396, 16, true, white, left, "Звук")
	for i, name := range soundNames {
		b := pigControls[8+i]
		if i == screen.Sound {
			c.box(b.x, b.y, b.w, b.h, 3, gold)
			c.text(b.x, b.y+b.h/2, b.w, 14, true, bg, center, name)
		} else {
			c.button(b, name, hover, 14)
		}
	}
	c.button(pigControls[11], "Слушать", hover, 14)
}
