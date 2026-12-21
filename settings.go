package main

import (
	"image"
	"image/draw"

	"github.com/mzencoder/poe-check/internal/release"
)

var settingsControls = []control{
	{"lower", 55, 246, 66, 54}, {"field", 131, 246, 182, 54}, {"raise", 323, 246, 66, 54},
	{"reset", 130, 356, 184, 32},
	{"cancel", 24, 462, 132, 42}, {"save", 166, 462, 254, 42},
	{"updates", 307, 404, 113, 36}, {"quit", 16, 10, 106, 30},
}

func (c *canvas) button(b control, title, hover string, size int) {
	fill, ink := raised, light
	if hover == b.id {
		fill = rule
	}
	if b.id == "save" || b.id == "paste" {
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
	c.button(settingsControls[7], "Выйти", hover, 14)
	sprite := pigAtHeight(c.px(94))
	pos := image.Pt((c.Rect.Dx()-sprite.Rect.Dx())/2, c.px(67))
	draw.Draw(c.RGBA, sprite.Bounds().Add(pos), sprite, image.Point{}, draw.Over)
	c.text(24, 184, 396, 23, true, white, center, "Порог свинки")
	c.text(24, 215, 396, 15, false, muted, center, screen.label("Физический DPS · качество 20%", "Стихийный DPS"))
	c.button(settingsControls[0], "−10", hover, 18)
	c.button(settingsControls[2], "+10", hover, 18)
	field := settingsControls[1]
	c.box(field.x, field.y, field.w, field.h, 8, gold)
	c.box(field.x+1, field.y+1, field.w-2, field.h-2, 7, bg)
	if screen.edit.selected && screen.edit.text != "" {
		c.box(143, 255, 96, 36, 5, 0x374963)
	}
	c.text(143, 273, 96, 27, true, white, center, screen.edit.text)
	c.text(244, 273, 56, 16, true, gold, center, "DPS")
	if _, ok := screen.edit.value(); !ok {
		c.text(24, 327, 396, 15, true, coral, center, "Введи число от 1 до 99 999")
	}
	c.button(settingsControls[3], "Вернуть 900 "+screen.dpsLabel(), hover, 14)
	c.box(24, 397, 396, 1, 0, rule)
	c.text(24, 414, 273, 15, true, white, left, "Divine DPS "+release.Version)
	c.text(24, 434, 273, 14, false, muted, left, screen.updateStatus)
	action := "Проверить"
	if screen.updateReady {
		action = "Установить"
	}
	if screen.portable && !screen.updateReady {
		action = "Установка…"
	}
	c.button(settingsControls[6], action, hover, 14)
	c.button(settingsControls[4], "Отмена", hover, 15)
	c.button(settingsControls[5], "Сохранить", hover, 15)
}
