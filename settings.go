package main

import (
	"image"
	"image/draw"
)

var settingsControls = []control{
	{"lower", 55, 246, 66, 54}, {"field", 131, 246, 182, 54}, {"raise", 323, 246, 66, 54},
	{"reset", 124, 392, 196, 36},
	{"cancel", 24, 462, 132, 42}, {"save", 166, 462, 254, 42},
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
	c.box(b.x, b.y, b.w, b.h, 7, fill)
	c.text(b.x, b.y+b.h/2, b.w, size, true, ink, center, title)
}

func (c *canvas) settingsPage(hover string) {
	sprite := pigAtHeight(c.px(100))
	pos := image.Pt((c.Rect.Dx()-sprite.Rect.Dx())/2, c.px(71))
	draw.Draw(c.RGBA, sprite.Bounds().Add(pos), sprite, image.Point{}, draw.Over)
	c.text(24, 198, 396, 23, true, white, center, "Когда показывать свинку?")
	c.text(24, 223, 396, 14, false, muted, center, "Свинка, фейерверки и один хрюк")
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
		c.text(24, 323, 396, 15, true, coral, center, "Введи число от 1 до 99 999")
	} else {
		c.text(24, 323, 396, 15, false, light, center, "Введи число с клавиатуры или выбери шаг ±10")
	}
	c.text(24, 351, 396, 14, false, muted, center, "Эффект сработает при этом DPS и выше.")
	c.text(24, 371, 396, 14, false, muted, center, "Берём крупное число при качестве 20%.")
	c.button(settingsControls[3], "Вернуть 900 DPS", hover, 14)
	c.button(settingsControls[4], "Отмена", hover, 15)
	c.button(settingsControls[5], "Сохранить", hover, 15)
}
