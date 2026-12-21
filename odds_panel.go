package main

import (
	"fmt"
	"strings"
)

func decimal(s string) string {
	if screen.English {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
}
func chance(count, total float64) string {
	switch p := count * 100 / total; {
	case count == 0:
		return "0%"
	case count == total:
		return "100%"
	case p < .01:
		return decimal("<0.01%")
	case p >= 99.995:
		return decimal(">99.99%")
	default:
		return decimal(fmt.Sprintf("%.2f%%", p))
	}
}

func (o divineOdds) advice(d dpsRange, goal int) (string, int) {
	switch {
	case d.now >= d.target(goal):
		return "Сохрани этот ролл", mint
	case o.gain > 0 && o.better > o.worse:
		return "Есть смысл крутить", mint
	case o.gain <= 0 && o.worse >= o.better:
		return "Лучше оставить", gold
	default:
		return "Решай по риску", gold
	}
}

func (c *canvas) oddsPanel(o divineOdds, d dpsRange, goal int) {
	c.box(24, 251, 396, 134, 10, raised)
	if o.total == 0 {
		c.text(24, 299, 396, 17, true, gold, center, "Шанс не рассчитан")
		c.text(24, 328, 396, 14, false, light, center, "Слишком сложное сочетание модов")
		return
	}
	success := o.reaches[goal]
	c.text(39, 273, 256, 16, true, white, left, fmt.Sprintf(screen.label(tr("Физ."), tr("Стих."))+tr(" ролл от %d%% за 1 Divine"), goal))
	estimate := chance(success, o.total)
	if !strings.HasPrefix(estimate, "<") && !strings.HasPrefix(estimate, ">") {
		estimate = "≈ " + estimate
	}
	c.text(292, 273, 113, 22, true, gold, right, estimate)
	tries := o.total / success
	hint := fmt.Sprintf(tr("Модов %d  ·  Бросков %d"), o.modCount, o.rollCount)
	if tries < 1000000 {
		avg := decimal(fmt.Sprintf("%.1f", tries))
		hint += tr("  ·  В среднем ") + avg + " Divine"
	}
	c.text(39, 296, 366, 14, false, muted, left, hint)
	c.text(39, 323, 96, 14, false, light, left, screen.label("pDPS", "eDPS")+tr(" выше"))
	c.text(129, 323, 78, 16, true, mint, right, chance(o.better, o.total))
	c.box(221, 316, 1, 15, 0, rule)
	c.text(236, 323, 96, 14, false, light, left, screen.label("pDPS", "eDPS")+tr(" ниже"))
	c.text(326, 323, 79, 16, true, coral, right, chance(o.worse, o.total))
	c.box(39, 342, 366, 1, 0, rule)
	tip, color := o.advice(d, goal)
	c.text(39, 363, 184, 16, true, color, left, tip)
	delta := fmt.Sprintf(tr("В среднем %+.2f ")+screen.dpsLabel(), o.gain/o.total/200)
	c.text(223, 363, 182, 13, false, light, right, delta)
}
