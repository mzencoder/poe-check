package main

import (
	_ "embed"
	"fmt"
	"image"
	"strings"
)

//go:embed testdata/tempest-thirst.txt
var demoItem string

const (
	panelWidth  = 444
	panelHeight = 524
	bg          = 0x11161f
	raised      = 0x1b2330
	rule        = 0x303b4a
	white       = 0xf6f6f7
	light       = 0xd4dce6
	muted       = 0xa2b1c2
	gold        = 0xf5c679
	mint        = 0x70e2c0
)

type panelState struct {
	result report
	demo   bool
	goal   int
}

var screen = panelState{goal: 95}

func onClipboard(text string) {
	screen.result = evaluate(text)
	screen.demo = false
}

func act(action string) {
	switch action {
	case "demo":
		screen.result = evaluate(demoItem)
		screen.demo = true
	case "less":
		screen.goal = max(50, screen.goal-1)
	case "more":
		screen.goal = min(100, screen.goal+1)
	}
}

type control struct {
	id         string
	x, y, w, h int
}

var controls = []control{
	{"minimize", 350, 8, 38, 34}, {"close", 390, 8, 38, 34},
	{"less", 278, 390, 36, 36}, {"more", 370, 390, 36, 36},
	{"demo", 24, 462, 132, 42}, {"paste", 166, 462, 254, 42},
}

func hitTest(x, y int) string {
	for _, b := range controls {
		if x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h {
			if (b.id == "less" || b.id == "more") && (screen.result.reason != "" || screen.result.now.aps == 0) {
				return ""
			}
			return b.id
		}
	}
	return ""
}

func render(scale float64, overlay bool, hover string) *image.RGBA {
	c := newCanvas(panelWidth, panelHeight, scale)
	c.box(0, 0, panelWidth, panelHeight, 17, 0x444c57)
	c.box(1, 1, panelWidth-2, panelHeight-2, 16, bg)
	c.gem(21, 12, 26)
	c.text(56, 25, 175, 17, true, white, left, "Divine DPS")
	c.box(1, 50, 442, 1, 0, rule)
	if overlay {
		c.text(201, 25, 218, 13, true, muted, right, "PATH OF EXILE 2")
	} else {
		if screen.demo {
			c.box(252, 12, 84, 26, 6, 0x382f24)
			c.text(252, 25, 84, 12, true, gold, center, "ПРИМЕР")
		}
		if hover == "minimize" {
			c.box(350, 8, 38, 34, 6, rule)
		}
		if hover == "close" {
			c.box(390, 8, 38, 34, 6, 0x933f47)
		}
		c.box(363, 25, 12, 2, 0, light)
		c.poly(light, 402, 20, 404, 18, 416, 30, 414, 32)
		c.poly(light, 414, 18, 416, 20, 404, 32, 402, 30)
	}
	r := screen.result
	switch {
	case r.reason != "":
		c.failure(r)
	case r.now.aps == 0:
		c.welcome()
	default:
		c.results(r, overlay, hover)
	}
	if overlay {
		c.box(24, 457, 396, 1, 0, rule)
		c.text(24, 485, 396, 14, false, muted, center, "Чтобы обновить расчёт, снова нажми Ctrl+C")
	} else {
		color, cta := raised, gold
		if hover == "demo" {
			color = rule
		}
		if hover == "paste" {
			cta = 0xffdb9c
		}
		c.box(24, 462, 132, 42, 8, color)
		c.text(24, 483, 132, 15, true, light, center, "Пример")
		c.box(166, 462, 254, 42, 8, cta)
		c.text(166, 483, 254, 15, true, bg, center, "Вставить    Ctrl+V")
	}
	return c.RGBA
}

func (c *canvas) welcome() {
	c.gem(196, 81, 52)
	c.text(20, 165, 404, 26, true, white, center, "Проверь оружие")
	c.text(20, 194, 404, 15, false, light, center, "Узнай границы DPS после Divine Orb")
	c.box(24, 226, 396, 124, 11, raised)
	c.text(24, 254, 396, 16, true, white, center, "Наведи курсор на оружие в PoE 2")
	c.box(154, 277, 82, 42, 7, rule)
	c.text(154, 298, 82, 18, true, gold, center, "Ctrl")
	c.text(236, 298, 24, 17, false, muted, center, "+")
	c.box(260, 277, 36, 42, 7, rule)
	c.text(260, 298, 36, 18, true, gold, center, "C")
	c.text(20, 380, 404, 14, false, light, center, "Окно можно свернуть. Результат появится в игре.")
	c.text(20, 407, 404, 13, false, muted, center, "При копировании программа один раз читает текст")
	c.text(20, 426, 404, 13, false, muted, center, "из буфера и считает DPS на этом компьютере.")
}

func (c *canvas) failure(r report) {
	c.text(24, 111, 396, 21, true, gold, center, r.name)
	if r.now.aps != 0 {
		c.text(24, 169, 396, 38, true, white, center, display(r.now.total())+" DPS")
	}
	c.box(24, 214, 396, 144, 10, raised)
	c.text(28, 248, 388, 17, true, gold, center, "Прогноз недоступен")
	c.wrap(287, r.reason)
	c.text(20, 402, 404, 14, false, muted, center, "Поддерживаются описания оружия из PoE 2.")
}

func (c *canvas) results(r report, overlay bool, hover string) {
	c.text(24, 78, 396, 21, true, gold, left, r.name)
	info := []string{}
	if r.base != "" {
		info = append(info, r.base)
	}
	bonus := "Без рун"
	if r.runes {
		bonus = "Руны учтены"
	}
	if r.runePhys > 0 {
		bonus = fmt.Sprintf("Руны +%d%% физ. урона", r.runePhys)
	}
	info = append(info, bonus)
	c.text(24, 102, 396, 14, false, muted, left, strings.Join(info, "   ·   "))
	now, lo, hi := r.now.total(), r.min.total(), r.max.total()
	c.text(22, 146, 238, 37, true, white, left, display(now)+" DPS")
	c.text(260, 135, 160, 17, true, mint, right, fmt.Sprintf("%.1f%% от макс.", 100*float64(now)/float64(hi)))
	c.text(260, 158, 160, 14, false, muted, right, fmt.Sprintf("Качество %d%%", r.quality))
	c.box(24, 184, 396, 6, 3, rule)
	dx := 396
	if hi > lo {
		dx = roundRatio((now-lo)*396, hi-lo)
	}
	if dx > 5 {
		c.box(24, 184, dx, 6, 3, mint)
	}
	c.box(17+dx, 180, 14, 14, 7, bg)
	c.box(19+dx, 182, 10, 10, 5, mint)
	c.text(24, 210, 197, 15, true, light, left, "Мин.  "+display(lo))
	c.text(224, 210, 196, 15, true, gold, right, "Макс.  "+display(hi))
	c.box(24, 237, 396, 123, 10, raised)
	col := func(y int, label, a, b, d string, color int, bold bool) {
		c.text(37, y, 98, 14, bold, color, left, label)
		c.text(136, y, 83, 14, bold, color, right, a)
		c.text(223, y, 90, 14, bold, color, right, b)
		c.text(317, y, 90, 14, bold, color, right, d)
	}
	col(255, "Параметр", "Мин.", "Сейчас", "Макс.", muted, false)
	c.box(37, 270, 370, 1, 0, rule)
	col(288, fmt.Sprintf("Кач. %d%%", r.quality), display(lo), display(now), display(hi), white, true)
	if r.quality < 20 {
		col(314, "При 20% кач.", display(r.at20[minimum].total()), display(r.at20[current].total()), display(r.at20[maximum].total()), gold, true)
	} else {
		col(314, "Физ. DPS", display(r.min.dps(physical)), display(r.now.dps(physical)), display(r.max.dps(physical)), light, false)
	}
	col(340, "Атак / сек.", display(2*r.min.aps), display(2*r.now.aps), display(2*r.max.aps), light, false)
	target := r.target(screen.goal)
	// Match the delta to the two displayed values, rounded to hundredths.
	hint := "До цели " + display(max(0, (target+1)/2-(now+1)/2)*2) + " DPS"
	hue := light
	if now >= target {
		hint = "Цель достигнута"
		hue = mint
	}
	if now == hi {
		hint = "Максимальный ролл DPS"
		hue = mint
	}
	if lo == hi {
		hint = "DPS не изменится"
		hue = muted
	}
	c.text(26, 393, 242, 16, true, white, left, "Цель "+display(target)+" DPS")
	c.text(26, 419, 242, 14, false, hue, left, hint)
	if overlay {
		c.text(268, 406, 150, 15, true, muted, right, fmt.Sprintf("%d%% от макс.", screen.goal))
	} else {
		for _, b := range controls[2:4] {
			bgColor := raised
			if b.id == hover {
				bgColor = rule
			}
			c.box(b.x, b.y, b.w, b.h, 7, bgColor)
			c.box(b.x+12, b.y+17, 12, 2, 0, light)
			if b.id == "more" {
				c.box(b.x+17, b.y+12, 2, 12, 0, light)
			}
		}
		c.text(314, 408, 56, 16, true, white, center, fmt.Sprintf("%d%%", screen.goal))
	}
}
