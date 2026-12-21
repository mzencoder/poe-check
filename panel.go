package main

import (
	_ "embed"
	"fmt"
	"image"
	"strings"
	"time"
)

//go:embed testdata/tempest-thirst.txt
var demoItem string

//go:embed testdata/magnitude-2216-en.txt
var highDPSItem string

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
	coral       = 0xff9d94
	defaultGoal = 80
)

type panelState struct {
	ele, updateReady, portable bool
	result                     report
	tracker                    *tracker
	trackingPage               bool
	bindingInfo                bool
	receipt                    string
	receiptID                  int64
	demo                       bool
	highDemo                   bool
	goal                       int
	threshold                  int
	settings                   bool
	edit                       thresholdEdit
	updateStatus               string
}

var screen = panelState{goal: defaultGoal, threshold: defaultThreshold}

func onClipboard(text string) {
	screen.bindingInfo = false
	screen.receipt = ""
	screen.receiptID = 0
	screen.result = evaluate(text)
	if t := screen.tracker; t != nil && t.enabled && screen.result.now.aps > 0 {
		t.observeOffer(text, time.Now())
	}
	screen.demo = false
}

func act(action string) {
	switch action {
	case "phys", "ele":
		screen.ele = action == "ele"
		if screen.demo {
			screen.highDemo = false
			screen.result = evaluate(screen.label(demoItem, eleDemo))
		}
	case "demo":
		if screen.ele {
			screen.highDemo = false
			screen.demo = true
			screen.result = evaluate(eleDemo)
			return
		}
		screen.highDemo = screen.demo && !screen.highDemo && !screen.ele
		if screen.highDemo {
			screen.result = evaluate(highDPSItem)
		} else {
			screen.result = evaluate(demoItem)
		}
		screen.demo = true
	case "less":
		screen.goal = max(50, screen.goal-1)
	case "more":
		screen.goal = min(100, screen.goal+1)
	case "settings":
		screen.settings = true
		screen.edit = editThreshold(screen.threshold)
	case "cancel":
		screen.settings = false
	case "field":
		screen.edit.selected = true
	case "reset":
		screen.edit = editThreshold(defaultThreshold)
	case "raise":
		screen.edit.step(10)
	case "lower":
		screen.edit.step(-10)
	}
}

type control struct {
	id         string
	x, y, w, h int
}

var windowControls = []control{
	{"minimize", 350, 8, 38, 34}, {"close", 390, 8, 38, 34},
}
var controls = []control{
	{"less", 278, 399, 36, 36}, {"more", 370, 399, 36, 36},
	{"demo", 24, 462, 132, 42}, {"paste", 166, 462, 154, 42},
	{"settings", 251, 10, 94, 30}, {"craft", 330, 462, 90, 42},
	{"phys", 144, 11, 50, 28}, {"ele", 194, 11, 50, 28},
}

func hitTest(x, y int) string {
	active := controls
	if screen.settings {
		active = settingsControls
	} else if screen.trackingPage && screen.tracker != nil {
		active = screen.tracker.controls()
	}
	for _, group := range [][]control{windowControls, active} {
		for _, b := range group {
			if x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h {
				if (b.id == "less" || b.id == "more") && !screen.result.rangeAt20(screen.kind()).variable() {
					return ""
				}
				return b.id
			}
		}
	}
	return ""
}

func render(scale float64, overlay bool, hover string) *image.RGBA {
	c := newCanvas(panelWidth, panelHeight, scale)
	c.box(0, 0, panelWidth, panelHeight, 17, 0x444c57)
	c.box(1, 1, panelWidth-2, panelHeight-2, 16, bg)
	if overlay || !screen.settings {
		c.gem(14, 12, 26)
		c.text(46, 25, 94, 16, true, white, left, "Divine DPS")
	}
	c.box(1, 50, 442, 1, 0, rule)
	recording := screen.tracker != nil && screen.tracker.enabled
	if overlay {
		if recording {
			title, ink := "УЧЁТ ВКЛЮЧЁН", mint
			switch {
			case screen.tracker.choice != nil:
				title, ink = "НУЖЕН ВЫБОР", gold
			case screen.tracker.focus.id != 0:
				title = fmt.Sprintf("КРАФТ #%d", screen.tracker.focus.id)
			case screen.tracker.focus.base != nil:
				title = "НОВЫЙ КРАФТ"
			}
			c.text(201, 25, 218, 13, true, ink, right, title)
		} else {
			c.text(201, 25, 218, 13, true, muted, right, "PATH OF EXILE 2")
		}
	} else {
		if !screen.settings {
			if !screen.trackingPage {
				c.modeSwitch(hover)
			}
			c.button(controls[4], "Настройки", hover, 14)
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
		if screen.settings {
			c.settingsPage(hover)
			return c.RGBA
		}
	}
	if overlay && screen.bindingInfo && screen.tracker != nil {
		c.bindingResult(screen.tracker)
		return c.RGBA
	}
	if !overlay && screen.trackingPage && screen.tracker != nil {
		c.trackerPanel(screen.tracker, hover)
		return c.RGBA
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
		if screen.receipt != "" {
			c.text(24, 485, 396, 14, true, mint, center, screen.receipt)
		} else {
			c.text(24, 485, 396, 14, false, muted, center, "Клик вне окна закроет его    ·    Ctrl+C обновит")
		}
	} else {
		example := "Пример"
		if screen.demo && !screen.highDemo && !screen.ele {
			example = "Пример 1955"
		}
		c.button(controls[2], example, hover, 15)
		c.button(controls[3], "Вставить  Ctrl+V", hover, 15)
		c.button(controls[5], "Затраты", hover, 15)
	}
	return c.RGBA
}

func (c *canvas) welcome() {
	c.gem(196, 81, 52)
	c.text(20, 165, 404, 26, true, white, center, "Проверь оружие")
	c.text(20, 194, 404, 15, false, light, center, screen.label("Узнай границы физического DPS после Divine Orb", "Огонь, холод и молния после Divine Orb"))
	c.box(24, 226, 396, 124, 11, raised)
	c.text(24, 254, 396, 16, true, white, center, "Наведи курсор на оружие в PoE 2")
	c.box(154, 277, 82, 42, 7, rule)
	c.text(154, 298, 82, 18, true, gold, center, "Ctrl")
	c.text(236, 298, 24, 17, false, muted, center, "+")
	c.box(260, 277, 36, 42, 7, rule)
	c.text(260, 298, 36, 18, true, gold, center, "C")
	c.text(20, 376, 404, 16, true, mint, center, "Крафтишь несколько пушек?")
	c.text(20, 404, 404, 14, false, light, center, "Для учёта открой «Затраты» → «Крафт мышью».")
	c.text(20, 426, 404, 13, false, muted, center, "Крафти обычными кликами. Перед боем поставь на паузу.")
}

func (c *canvas) failure(r report) {
	c.text(24, 94, 396, 21, true, gold, center, r.name)
	if r.now.aps != 0 {
		c.text(24, 133, 396, 19, true, white, center, fmt.Sprintf("При качестве %d%% · %s "+screen.dpsLabel(), r.quality, display(r.now.dps(screen.kind()))))
		c.damageBreakdown(r.now, 174)
	}
	c.box(24, 214, 396, 144, 10, raised)
	c.text(28, 248, 388, 17, true, gold, center, "Прогноз недоступен")
	c.wrap(287, r.reason)
	c.text(20, 402, 404, 14, false, muted, center, "Поддерживаются описания оружия из PoE 2.")
}

func (d dpsRange) label() string {
	if !d.variable() {
		return "Без разброса"
	}
	p := d.position(1000)
	// Never round a near miss up to the displayed whole-percent goal.
	if p%10 == 0 && d.now < d.target(p/10) {
		p--
	}
	if p%10 == 0 {
		return fmt.Sprintf("Ролл %d%%", p/10)
	}
	return fmt.Sprintf("Ролл %d.%d%%", p/10, p%10)
}

// Use the very same stats as the headline. Only the fallback screen
// uses the actual tooltip quality because it cannot project to 20%.
func (c *canvas) damageBreakdown(s stats, y int) {
	secondary, ice := elemental, 0x8bcfff
	const violet = 0xd4a5ff
	if screen.ele {
		secondary, ice = physical, gold
	}
	label := screen.label("Стих.", "Физ.")
	if s.dps(chaos) > 0 {
		for i, part := range []struct {
			label string
			value int
			color int
		}{{"Всего", s.total(), light}, {label, s.dps(secondary), ice}, {"Хаос", s.dps(chaos), violet}} {
			x := 24 + i*136
			c.text(x, y, 42, 14, false, muted, left, part.label)
			c.text(x+42, y, 82, 20, true, part.color, right, display(part.value))
		}
		return
	}
	c.text(24, y, 88, 16, false, muted, left, "Общ. DPS")
	c.text(110, y, 96, 23, true, light, right, display(s.total()))
	c.box(221, y-10, 1, 20, 0, rule)
	c.text(238, y, 80, 16, false, muted, left, label+" DPS")
	c.text(318, y, 102, 23, true, ice, right, display(s.dps(secondary)))
}

func (c *canvas) results(r report, overlay bool, hover string) {
	if screen.ele {
		c.text(24, 74, 214, 21, true, gold, left, r.name)
		c.text(238, 74, 182, 13, false, muted, right, "Огонь + холод + молния")
	} else if r.quality != 20 {
		c.text(24, 74, 214, 21, true, gold, left, r.name)
		c.text(238, 74, 182, 13, false, muted, right, fmt.Sprintf("При %d%% · %s "+screen.dpsLabel(), r.quality, display(r.now.dps(screen.kind()))))
	} else {
		c.text(24, 74, 396, 21, true, gold, left, r.name)
	}
	info := []string{}
	if !overlay && screen.demo {
		info = append(info, "Пример")
	}
	if !overlay && screen.tracker != nil && screen.tracker.enabled {
		info = append(info, "Учёт")
	}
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
	c.text(24, 97, 396, 14, false, muted, left, strings.Join(info, "   ·   "))
	d := r.rangeAt20(screen.kind())
	now, lo, hi := d.now, d.lo, d.hi
	number := display(now)
	size := 37
	for size > 22 && c.textWidth(number, size, true) > 155 {
		size--
	}
	c.text(22, 136, 155, size, true, white, left, number)
	c.text(31+c.textWidth(number, size, true), 141, 98, 19, true, light, left, screen.dpsLabel())
	c.text(260, 125, 160, 20, true, mint, right, d.label())
	c.text(260, 148, 160, 14, false, gold, right, "При качестве 20%")
	c.damageBreakdown(r.at20[current], 178)
	c.box(24, 204, 396, 6, 3, rule)
	if d.variable() {
		dx := d.position(396)
		if dx > 5 {
			c.box(24, 204, dx, 6, 3, mint)
		}
		c.box(221, 201, 2, 12, 0, muted)
		c.box(23+roundRatio(396*screen.goal, 100), 200, 2, 14, 0, gold)
		c.box(17+dx, 200, 14, 14, 7, bg)
		c.box(19+dx, 202, 10, 10, 5, mint)
		c.text(24, 229, 135, 15, true, light, left, "0% · "+display(lo))
		c.text(159, 229, 126, 14, false, muted, center, "50% · "+display(d.target(50)))
		c.text(285, 229, 135, 15, true, gold, right, "100% · "+display(hi))
	} else {
		c.text(24, 229, 396, 15, false, muted, center, "Минимум и максимум совпадают")
	}
	if !d.variable() {
		c.box(24, 251, 396, 132, 10, raised)
		if d.hi == 0 {
			c.text(24, 299, 396, 18, true, white, center, screen.label("Нет физического урона", "Нет стихийного урона"))
			c.text(24, 333, 396, 15, false, muted, center, "Шанс для выбранного урона не рассчитывается.")
			return
		}
		c.text(24, 299, 396, 18, true, white, center, "Divine Orb не изменит "+screen.dpsLabel())
		c.text(24, 333, 396, 15, false, muted, center, "Все роллы дают тот же урон в этом режиме.")
		return
	}
	c.oddsPanel(screen.selectedOdds(r), d, screen.goal)
	target := d.target(screen.goal)
	// Match the delta to the two displayed values, rounded to hundredths.
	hint := "До цели " + display(max(0, (target+1)/2-(now+1)/2)*2) + " DPS"
	hue := light
	if now >= target {
		hint = "Цель достигнута"
		hue = mint
	}
	if now == hi {
		hint = "Максимальный " + screen.dpsLabel()
		hue = mint
	}
	c.text(26, 405, 242, 16, true, white, left, "Цель "+display(target)+" "+screen.dpsLabel())
	c.text(26, 429, 242, 14, false, hue, left, hint)
	if overlay {
		c.text(268, 417, 150, 16, true, gold, right, fmt.Sprintf("Цель %d%%", screen.goal))
	} else {
		for _, b := range controls[:2] {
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
		c.text(314, 417, 56, 16, true, white, center, fmt.Sprintf("%d%%", screen.goal))
	}
}
