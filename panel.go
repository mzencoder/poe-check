package main

import (
	"fmt"
	"image"
	"image/draw"
	"strings"
	"time"
)

const (
	sidebarWidth = 202
	mainWidth    = sidebarWidth + panelWidth
	panelWidth   = 444
	panelHeight  = 524
	bg           = 0x121820
	raised       = 0x1d2733
	rule         = 0x344354
	white        = 0xf6f6f7
	light        = 0xd4dce6
	muted        = 0xa2b1c2
	gold         = 0xf1bd82
	mint         = 0x75d4bc
	coral        = 0xff9d94
	defaultGoal  = 80
)

type panelState struct {
	appearance
	pigPage                    bool
	ele, updateReady, portable bool
	altCheck, editing          bool
	result                     report
	tracker                    *tracker
	trackingPage               bool
	bindingInfo                bool
	receipt                    string
	receiptID                  int64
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

}

func act(action string) {
	switch action {
	case "phys", "ele":
		screen.ele = action == "ele"
	case "less":
		screen.goal = max(50, screen.goal-1)
	case "more":
		screen.goal = min(100, screen.goal+1)
	case "settings", "craft", "calculator", "pig":
		screen.pigPage = action == "pig"
		screen.settings, screen.trackingPage = action == "settings" || screen.pigPage, action == "craft"
		screen.editing = false
		if screen.edit.text == "" {
			screen.edit = editThreshold(screen.threshold)
		}
	case "plain", "alt":
		screen.altCheck = action == "alt"
	case "cancel":
		screen.edit = editThreshold(screen.threshold)
		screen.editing = false
	case "field":
		screen.edit.selected = true
		screen.editing = true
	case "reset":
		screen.edit = editThreshold(defaultThreshold)
	case "raise":
		screen.editing = true
		screen.edit.step(10)
	case "lower":
		screen.editing = true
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
var goalControls = []control{{"less", 278, 399, 36, 36}, {"more", 370, 399, 36, 36}}
var modeControls = []control{{"phys", 144, 11, 50, 28}, {"ele", 194, 11, 50, 28}}

func (p panelState) height(overlay bool) int {
	if overlay {
		if p.bindingInfo {
			return panelHeight
		}
		h := 458
		if p.result.reason != "" {
			h = 306
		} else if !p.result.rangeAt20(p.kind()).variable() {
			h = 338
		}
		if p.receipt != "" {
			h += 44
		}
		return h
	}
	return panelHeight
}

func controlsAt(controls []control, x, y int) string {
	for _, b := range controls {
		if x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h {
			return b.id
		}
	}
	return ""
}
func hitTest(x, y int) string {
	if x < sidebarWidth {
		return controlsAt(sidebarControls(), x, y)
	}
	x -= sidebarWidth
	if id := controlsAt(windowControls, x, y); id != "" {
		return id
	}
	if screen.trackingPage && screen.tracker != nil {
		return controlsAt(screen.tracker.controls(), x, y)
	}
	if screen.settings {
		buttons := settingsControls
		if screen.pigPage {
			buttons = pigControls
		}
		id := controlsAt(buttons, x, y)
		if id == "save" && screen.edit.text == editThreshold(screen.threshold).text {
			return ""
		}
		return id
	}
	if id := controlsAt(modeControls, x, y); id != "" {
		return id
	}
	if screen.result.reason == "" && screen.result.rangeAt20(screen.kind()).variable() {
		return controlsAt(goalControls, x, y)
	}
	return ""
}

func render(scale float64, overlay bool, hover string) *image.RGBA {
	if overlay {
		return renderPage(scale, true, hover)
	}
	c := newCanvas(mainWidth, panelHeight, scale)
	c.box(0, 0, mainWidth, panelHeight, 16, 0x444c57)
	c.box(1, 1, mainWidth-2, panelHeight-2, 15, 0x161e2a)
	page := renderPage(scale, false, hover)
	x := c.Bounds().Dx() - page.Bounds().Dx()
	draw.Draw(c.RGBA, page.Bounds().Add(image.Pt(x, 0)), page, image.Point{}, draw.Over)
	c.box(sidebarWidth, 1, 1, panelHeight-2, 0, rule)
	c.sidebar(hover)
	return c.RGBA
}

func renderPage(scale float64, overlay bool, hover string) *image.RGBA {
	h := screen.height(overlay)
	c := newCanvas(panelWidth, h, scale)
	c.box(0, 0, panelWidth, h, 17, 0x444c57)
	c.box(1, 1, panelWidth-2, h-2, 16, bg)
	if !overlay {
		c.box(0, 1, 22, h-2, 0, bg)
	} else {
		c.divineOrb(9, 7, 36)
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
				title = fmt.Sprintf(tr("КРАФТ #%d"), screen.tracker.focus.id)
			case screen.tracker.focus.base != nil:
				title = "НОВЫЙ КРАФТ"
			}
			c.text(201, 25, 218, 13, true, ink, right, title)
		}
	} else {
		switch {
		case screen.trackingPage:
			c.text(24, 25, 300, 18, true, white, left, "История крафта")
		case screen.pigPage:
			c.text(24, 25, 300, 18, true, white, left, "Свинка")
		case screen.settings:
			c.text(24, 25, 300, 18, true, white, left, "Настройки")
		default:
			c.text(24, 25, 118, 17, true, white, left, "Расчёт DPS")
			c.modeSwitch(hover)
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
		if screen.settings && !screen.trackingPage {
			if screen.pigPage {
				c.pigPage(hover)
			} else {
				c.settingsPage(hover)
			}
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
		if screen.receipt != "" {
			c.box(24, h-44, 396, 1, 0, rule)
			c.text(24, h-23, 396, 14, true, mint, center, statusText(screen.receipt))
		}
	}
	return c.RGBA
}
func (c *canvas) welcome() {
	c.text(24, 239, 396, 21, true, white, center, "Нет результата")
	c.text(24, 276, 396, 16, false, gold, center, screen.checkKey()+tr(" в Path of Exile 2"))
}
func (c *canvas) failure(r report) {
	c.rawText(24, 94, 396, 21, true, gold, center, r.name)
	if r.now.aps != 0 {
		c.text(24, 133, 396, 19, true, white, center, fmt.Sprintf(tr("При качестве %d%% · %s ")+screen.dpsLabel(), r.quality, display(r.now.dps(screen.kind()))))
		c.damageBreakdown(r.now, 174)
	}
	y := 221
	if r.now.aps == 0 {
		y = 152
	}
	c.text(24, y, 396, 18, true, gold, center, "Прогноз недоступен")
	c.wrap(y+33, r.reason)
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
		return fmt.Sprintf(tr("Ролл %d%%"), p/10)
	}
	return fmt.Sprintf(tr("Ролл %d.%d%%"), p/10, p%10)
}

// Use the very same stats as the headline. Only the fallback screen
// uses the actual tooltip quality because it cannot project to 20%.
func (c *canvas) damageBreakdown(s stats, y int) {
	secondary, ice := elemental, 0x8bcfff
	const violet = 0xd4a5ff
	if screen.ele {
		secondary, ice = physical, gold
	}
	label := screen.label(tr("Стих."), tr("Физ."))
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
		c.rawText(24, 74, 214, 21, true, gold, left, r.name)
		c.text(238, 74, 182, 13, false, muted, right, tr("Огонь + холод + молния"))
	} else if r.quality != 20 {
		c.rawText(24, 74, 214, 21, true, gold, left, r.name)
		c.text(238, 74, 182, 13, false, muted, right, fmt.Sprintf(tr("При %d%% · %s ")+screen.dpsLabel(), r.quality, display(r.now.dps(screen.kind()))))
	} else {
		c.rawText(24, 74, 396, 21, true, gold, left, r.name)
	}
	info := []string{}
	if !overlay && screen.tracker != nil && screen.tracker.enabled {
		info = append(info, tr("Учёт"))
	}
	if r.base != "" {
		info = append(info, r.base)
	}
	bonus := tr("Без рун")
	if r.runes {
		bonus = tr("Руны учтены")
	}
	if r.runePhys > 0 {
		bonus = fmt.Sprintf(tr("Руны +%d%% физ. урона"), r.runePhys)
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
		text := tr("Divine Orb не изменит ") + screen.dpsLabel()
		if d.hi == 0 {
			text = screen.label(tr("Нет физического урона"), tr("Нет стихийного урона"))
		}
		c.text(24, 290, 396, 17, true, white, center, text)
		return
	}
	c.oddsPanel(screen.selectedOdds(r), d, screen.goal)
	target := d.target(screen.goal)
	// Match the delta to the two displayed values, rounded to hundredths.
	hint := tr("До цели ") + display(max(0, (target+1)/2-(now+1)/2)*2) + " DPS"
	hue := light
	if now >= target {
		hint = "Цель достигнута"
		hue = mint
	}
	if now == hi {
		hint = tr("Максимальный ") + screen.dpsLabel()
		hue = mint
	}
	c.text(26, 405, 242, 16, true, white, left, tr("Цель ")+display(target)+" "+screen.dpsLabel())
	c.text(26, 429, 242, 14, false, hue, left, hint)
	if overlay {
		c.text(268, 417, 150, 16, true, gold, right, fmt.Sprintf(tr("Цель %d%%"), screen.goal))
	} else {
		for _, b := range goalControls {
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
