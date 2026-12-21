package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mzencoder/poe-check/internal/ledger"
)

const trackerRows = 5

type expense struct {
	name               string
	sum, qty           int64
	pending, estimated bool
}

func groupedCosts(i *ledger.Item) []expense {
	var rows []expense
	index := make(map[string]int)
	for j := len(i.Entries) - 1; j >= 0; j-- {
		e := i.Entries[j]
		key := strings.ToLower(e.Name)
		k, ok := index[key]
		if !ok {
			k = len(rows)
			index[key] = k
			rows = append(rows, expense{name: e.Name})
		}
		row := &rows[k]
		row.sum += int64(e.Quantity) * e.Unit
		row.qty += int64(e.Quantity)
		row.estimated = row.estimated || e.Estimated
		row.pending = row.pending || e.Pending
	}
	return rows
}

func (t *tracker) list() (items []*ledger.Item, active, finished int, total string) {
	var sum int64
	var missing, estimated, overflow bool
	for n := len(t.book.Items) - 1; n >= 0; n-- {
		i := &t.book.Items[n]
		if i.Done {
			finished++
		} else {
			active++
		}
		if i.Done != t.archive {
			continue
		}
		items = append(items, i)
		amount, part, est := cost(*i)
		if sum > math.MaxInt64-amount {
			overflow = true
		} else {
			sum += amount
		}
		missing = missing || part
		estimated = estimated || est
	}
	total = shownCost(sum, missing, estimated)
	slices.SortStableFunc(items, func(a, b *ledger.Item) int {
		return lastExpense(b).Compare(lastExpense(a))
	})
	if overflow {
		total = "Сумма вне диапазона"
	}
	return
}

func (t *tracker) pageCount() int {
	n := 0
	switch t.page {
	case "":
		items, _, _, _ := t.list()
		n = len(items)
	case "detail", "log":
		if i := t.book.Find(t.viewID); i != nil {
			if t.page == "detail" {
				n = len(groupedCosts(i))
			} else {
				n = len(i.Entries)
			}
		}
	case "marks":
		n = len(t.marks)
	case "choose":
		if t.choice != nil {
			n = len(t.choice.candidates)
		}
	case "result":
		if i := t.book.Find(t.viewID); i != nil {
			return max(1, (len(resultText(i.Snapshot))+resultLines-1)/resultLines)
		}
	}
	return max(1, (n+trackerRows-1)/trackerRows)
}

type trackerButton struct {
	control
	label  string
	active bool
}

func (t *tracker) buttons() []trackerButton {
	var buttons []trackerButton
	add := func(id, title string, x, y, w, h int, lit bool) {
		buttons = append(buttons, trackerButton{control{id, x, y, w, h}, title, lit})
	}
	if t.book == nil {
		add("back", "К DPS", 24, 462, 396, 42, false)
		return buttons
	}
	i := t.book.Find(t.viewID)
	switch t.page {
	case "":
		title := "Включить учёт"
		if t.auto {
			title = "Крафт мышью"
		}
		if t.enabled {
			title = "Пауза"
		}
		add("record", title, 272, 61, 148, 34, !t.enabled)
		ls, active, done, _ := t.list()
		add("work", fmt.Sprintf("В работе · %d", active), 24, 127, 190, 34, !t.archive)
		add("done", fmt.Sprintf("Готово · %d", done), 222, 127, 198, 34, t.archive)
		for j := 0; j < trackerRows && trackerRows*t.offset+j < len(ls); j++ {
			id := strconv.FormatInt(ls[trackerRows*t.offset+j].ID, 10)
			y := 192 + j*41
			add("open/"+id, "", 24, y, 352, 38, false)
			add("check/"+id, "", 380, y, 40, 38, false)
		}
		add("back", "К DPS", 24, 462, 86, 42, false)
		if t.bindID != 0 {
			add("cancelLink", "Отмена привязки", 120, 462, 166, 42, true)
		} else {
			add("marks", "Оружие и стопки", 120, 462, 166, 42, false)
		}
		add("new", "+ База", 296, 462, 124, 42, false)
	case "choose":
		if t.choice != nil {
			for j := 0; j < trackerRows && j+trackerRows*t.offset < len(t.choice.candidates); j++ {
				id := t.choice.candidates[j+trackerRows*t.offset]
				add("pick/"+strconv.FormatInt(id, 10), "", 24, 166+45*j, 396, 41, false)
			}
		}
		add("return", "Отмена", 24, 462, 147, 42, false)
		add("pick/0", "Новый крафт", 181, 462, 239, 42, false)
	case "marks":
		add("return", "К списку", 24, 462, 174, 42, false)
		add("auto", "По клику", 162, 105, 122, 34, t.auto)
		add("manual", "По Ctrl+C", 292, 105, 128, 34, !t.auto)
		if t.focused() {
			add("release", "Снять выбор", 291, 61, 129, 34, false)
		}
		if len(t.marks) > 0 {
			add("reset", "Сбросить привязки", 208, 462, 212, 42, false)
		}
	case "detail", "log":
		if i == nil {
			break
		}
		if t.page == "detail" {
			add("check/"+strconv.FormatInt(i.ID, 10), "", 380, 62, 40, 38, false)
			if !i.Done {
				add("edit", "Изменить", 24, 145, 116, 34, false)
				if t.focus.id == i.ID {
					add("release", "Снять выбор", 148, 145, 128, 34, false)
				} else {
					add("link", "Продолжить", 148, 145, 128, 34, false)
				}
				add("spend", "+ Расход", 284, 145, 136, 34, false)
			}
			add("return", "К списку", 24, 462, 118, 42, false)
			add("log", "Журнал", 151, 462, 120, 42, false)
			add("result", "Результат", 280, 462, 140, 42, i.Snapshot != "" && !i.Stale)
		} else {
			if !i.Done {
				for j := 0; j < trackerRows && j+trackerRows*t.offset < len(i.Entries); j++ {
					index := len(i.Entries) - 1 - j - trackerRows*t.offset
					add("delete/"+strconv.Itoa(index), "×", 386, 135+j*52, 34, 36, false)
				}
			}
			add("return", "К оружию", 24, 462, 396, 42, false)
		}
	case "result":
		add("return", "К оружию", 24, 462, 396, 42, false)
	case "new", "edit", "spend":
		add("field/0", "", 24, 137, 396, 42, false)
		if t.page == "spend" {
			add("field/1", "", 24, 225, 129, 42, false)
			add("field/2", "", 166, 225, 254, 42, false)
		} else {
			add("field/1", "", 24, 225, 396, 42, false)
			for j, currency := range paymentCurrency {
				add("payment/"+strconv.Itoa(j), paymentLabel(currency), 24+j*135, 278, 126, 35, t.form.paidIn == j)
			}
		}
		add("return", "Отмена", 24, 462, 156, 42, false)
		save := "Сохранить"
		if t.form.listing {
			save = "Подтвердить цену"
		}
		add("commit", save, 190, 462, 230, 42, true)
	case "delete", "reset":
		add("return", "Отмена", 24, 462, 156, 42, false)
		if t.page == "delete" {
			add("confirmDelete", "Удалить расход", 190, 462, 230, 42, false)
		} else {
			add("clearMarks", "Сбросить привязки", 190, 462, 230, 42, false)
		}
	}
	if t.pageCount() > 1 {
		add("prev", "‹", 300, 400, 34, 28, false)
		add("next", "›", 386, 400, 34, 28, false)
	}
	return buttons
}

func (t *tracker) controls() []control {
	out := []control{controls[4]}
	for _, b := range t.buttons() {
		out = append(out, b.control)
	}
	return out
}

func (c *canvas) trackerPanel(t *tracker, hover string) {
	if t.book == nil {
		c.text(24, 160, 396, 20, true, coral, center, t.status)
		c.wrap(223, "Файл сохранён без изменений. Проверь %APPDATA%\\DivineDPS\\crafts.json и перезапусти приложение.")
	} else {
		i := t.book.Find(t.viewID)
		switch t.page {
		case "":
			c.trackerList(t, hover)
		case "detail", "log":
			if i != nil {
				c.itemPanel(t, i)
			}
		case "marks":
			c.markPanel(t)
		case "choose":
			if t.choice != nil {
				c.choicePanel(t)
			}
		case "result":
			if i != nil {
				c.resultPage(t, i)
			}
		case "new", "spend", "edit":
			c.expenseForm(t)
		case "delete", "reset":
			title, desc := "Сбросить привязки?", "Суммы и оружие сохранятся. Для дальнейшего учёта отметь ячейки заново."
			if t.page == "delete" && i != nil && t.offset < len(i.Entries) {
				e := i.Entries[t.offset]
				title = "Удалить запись о расходе?"
				desc = fmt.Sprintf("#%d   ·   %d × %s   ·   %s", i.ID, e.Quantity, e.Name, shownCost(e.Unit*int64(e.Quantity), e.Pending, e.Estimated))
			}
			c.text(24, 170, 396, 21, true, white, center, title)
			c.wrap(225, desc)
		}
		if n := t.pageCount(); n > 1 {
			c.text(335, 414, 50, 13, true, light, center, fmt.Sprintf("%d/%d", t.offset+1, n))
		}
	}
	for _, b := range t.buttons() {
		switch {
		case strings.HasPrefix(b.id, "check/"):
			id, _ := strconv.ParseInt(b.id[6:], 10, 64)
			done := t.book.Find(id).Done
			outline, fill := muted, bg
			if b.id == hover {
				outline = gold
			}
			if done {
				outline, fill = mint, mint
			}
			c.box(b.x+9, b.y+8, 22, 22, 5, outline)
			c.box(b.x+11, b.y+10, 18, 18, 4, fill)
			if done {
				c.poly(bg, b.x+13, b.y+19, b.x+15, b.y+17, b.x+19, b.y+21, b.x+25, b.y+13, b.x+27, b.y+15, b.x+19, b.y+25)
			}
		case b.active:
			fill := gold
			if b.id == hover {
				fill = 0xffdb9c
			}
			c.box(b.x, b.y, b.w, b.h, 7, fill)
			c.text(b.x, b.y+b.h/2, b.w, 15, true, bg, center, b.label)
		case b.label != "":
			c.button(b.control, b.label, hover, 15)
		}
	}
}

func (c *canvas) trackerList(t *tracker, hover string) {
	items, _, _, total := t.list()
	color, title := white, "Затраты"
	if t.enabled {
		color, title = mint, "Учёт включён"
		if t.auto {
			title = "Автовыбор оружия"
		}
		if t.mouseMode && t.auto {
			title = "Крафт мышью"
		}
		if t.focused() {
			title, _, _ = strings.Cut(t.focusLabel(), " · ")
		}
	}
	c.text(24, 78, 246, 21, true, color, left, title)
	status := t.exchangeStatus(time.Now())
	c.text(24, 109, 225, 14, false, muted, left, trackerLeague)
	c.text(244, 109, 176, 14, false, muted, right, status)
	c.text(24, 177, 150, 13, true, muted, left, "ОРУЖИЕ")
	c.text(180, 177, 176, 13, true, muted, right, "ВСЕГО")
	c.text(370, 177, 50, 12, true, muted, right, "ГОТОВО")
	if len(items) == 0 {
		c.box(24, 196, 396, 193, 10, raised)
		if t.archive {
			c.text(24, 267, 396, 18, true, white, center, "Нет готовых пушек")
			c.wrap(304, "Поставь галочку справа от оружия, чтобы завершить крафт и сохранить итог.")
		} else {
			c.text(24, 226, 396, 18, true, gold, center, "Как запустить счётчик")
			if t.auto && (t.mouseMode || !t.enabled) {
				c.text(39, 263, 366, 14, false, white, left, "1. Включи «Крафт мышью».")
				c.text(39, 290, 366, 14, false, white, left, "2. ПКМ по валюте, затем ЛКМ по оружию.")
				c.text(39, 317, 366, 14, false, white, left, "3. Ctrl+C на пушке сохранит её имя и DPS.")
				c.text(39, 358, 366, 14, true, gold, left, "Для распознавания убери фильтр в сундуке.")
			} else if t.auto {
				c.text(39, 263, 366, 14, false, white, left, "1. Нажми Ctrl+Alt+C на каждой стопке валюты.")
				c.text(39, 290, 366, 14, false, white, left, "2. Нажми Ctrl+C в центре каждой пушки.")
				c.text(39, 317, 366, 14, false, white, left, "3. Крафти в любом порядке, можно с Shift.")
				c.text(39, 358, 366, 14, false, muted, left, "Ещё один Ctrl+C сохранит моды и DPS.")
			} else {
				c.text(39, 263, 366, 14, false, white, left, "1. Нажми Ctrl+Alt+C на каждой стопке валюты.")
				c.text(39, 290, 366, 14, false, white, left, "2. Выбери пушку через Ctrl+C и крафти.")
				c.text(39, 317, 366, 14, false, white, left, "3. Для смены пушки нажми Ctrl+C на другой.")
				c.text(39, 358, 366, 14, false, muted, left, "Ещё один Ctrl+C сохранит моды и DPS.")
			}
		}
	}
	for j := 0; j < trackerRows && j+trackerRows*t.offset < len(items); j++ {
		i := items[j+trackerRows*t.offset]
		y := 192 + j*41
		fill := raised
		if hover == fmt.Sprintf("open/%d", i.ID) {
			fill = rule
		}
		c.box(24, y, 352, 38, 7, fill)
		tint := muted
		if t.focus.id == i.ID && t.enabled {
			tint = mint
			c.box(24, y+6, 3, 26, 1, mint)
		}
		c.text(33, y+19, 40, 13, true, tint, left, fmt.Sprintf("#%d", i.ID))
		label, _, _ := strings.Cut(i.Name, " · ")
		c.text(75, y+10, 170, 14, true, white, left, label)
		info := "Трат пока нет"
		if at := lastExpense(i); !at.IsZero() {
			info = at.Local().Format("02.01  15:04:05")
			switch {
			case i.Stale:
				info += "   ·   снимок устарел"
			case i.Snapshot != "":
				info += "   ·   снимок есть"
			default:
				info += "   ·   нет снимка"
			}
		}
		c.text(75, y+28, 222, 12, false, muted, left, info)
		c.text(243, y+12, 122, 14, true, gold, right, itemCost(*i))
	}
	c.text(24, 414, 270, 16, true, white, left, "Сумма  "+total)
	status = t.status
	if status == "" {
		status = "Открой строку для детализации затрат."
	}
	if t.bindID != 0 {
		status = fmt.Sprintf("Для крафта #%d нажми Ctrl+C на оружии", t.bindID)
	} else if !t.enabled && t.auto {
		status = "При клике в PoE 2 читается область под курсором."
	} else if t.mouseMode && t.auto && t.missed != 0 {
		status = fmt.Sprintf("Пропусков %d   ·   %s", t.missed, status)
	}
	c.text(24, 441, 396, 14, false, muted, left, status)
}

func (c *canvas) itemPanel(t *tracker, i *ledger.Item) {
	title := fmt.Sprintf("#%d   %s", i.ID, i.Name)
	size := 20
	for size > 15 && c.textWidth(title, size, true) > 348 {
		size--
	}
	c.text(24, 80, 348, size, true, gold, left, title)
	base := "База   " + shownCost(i.Base, i.BaseUnknown, i.BaseEstimated)
	if i.PaidCurrency != "" {
		base = "База   " + strings.TrimSuffix(money(i.PaidAmount), " D") + " " + paymentLabel(i.PaidCurrency)
	}
	c.text(24, 115, 174, 15, false, light, left, base)
	c.text(195, 114, 225, 19, true, mint, right, "Итого  "+itemCost(*i))
	if t.page == "log" {
		for j := 0; j < trackerRows; j++ {
			index := len(i.Entries) - 1 - j - trackerRows*t.offset
			if index < 0 {
				break
			}
			e := i.Entries[index]
			y := 143 + j*52
			c.text(24, y, 350, 15, true, white, left, fmt.Sprintf("%d × %s", e.Quantity, e.Name))
			c.text(24, y+22, 350, 14, false, muted, left, e.At.Local().Format("02.01  15:04:05")+"    ·    "+shownCost(int64(e.Quantity)*e.Unit, e.Pending, e.Estimated))
		}
		if len(i.Entries) == 0 {
			c.text(24, 245, 396, 16, false, muted, center, "Пока нет расходов")
		}
		c.text(24, 441, 396, 13, false, muted, left, "В журнале показана сумма каждой операции.")
		return
	}
	if i.Done {
		c.text(24, 161, 396, 15, true, mint, left, "Готово   ·   Сними галочку, чтобы продолжить.")
	}
	c.text(24, 198, 195, 13, true, muted, left, "РАСХОДНИК")
	c.text(222, 198, 65, 13, true, muted, right, "ШТ.")
	c.text(287, 198, 133, 13, true, muted, right, "СУММА")
	rows := groupedCosts(i)
	for j := 0; j < trackerRows && j+t.offset*trackerRows < len(rows); j++ {
		r := rows[j+t.offset*trackerRows]
		y := 228 + j*37
		c.text(24, y, 210, 14, true, white, left, r.name)
		c.text(236, y, 51, 14, true, light, right, strconv.FormatInt(r.qty, 10))
		c.text(290, y, 130, 14, false, gold, right, shownCost(r.sum, r.pending, r.estimated))
		c.box(24, y+18, 396, 1, 0, rule)
	}
	if len(rows) == 0 {
		c.text(24, 284, 396, 16, false, muted, center, "Пока нет расходов")
	}
	c.text(24, 414, 272, 13, true, light, left, lastUse(i))
	hint := t.status
	if hint == "" {
		hint = "Для исправления расхода открой журнал."
	}
	if i.BaseUnknown {
		hint = "Цена покупки неизвестна. Нажми «Изменить»."
	}
	if i.Stale || i.Snapshot == "" {
		hint = "Для снимка результата нажми Ctrl+C на оружии."
	}
	if i.Done && (i.Stale || i.Snapshot == "") {
		hint = "Нет снимка после последней траты."
	}
	if i.PaidCurrency != "" && i.PaidCurrency != "Divine Orb" {
		hint = "База по курсу GGG   " + shownCost(i.Base, i.BaseUnknown, i.BaseEstimated)
	} else if i.BaseEstimated {
		hint = "Цена из объявления. Подтверди её в «Изменить»."
	}
	c.text(24, 441, 396, 14, false, muted, left, hint)
}

func (c *canvas) markPanel(t *tracker) {
	c.text(24, 78, 258, 21, true, gold, left, "Оружие и стопки")
	c.text(24, 122, 132, 15, true, white, left, "Выбор оружия")
	hint := "Все траты идут на пушку, выбранную через Ctrl+C."
	if t.auto {
		hint = "Ctrl+C один раз в центре каждой пушки."
	}
	if t.auto && (t.mouseMode || !t.enabled) {
		hint = "ПКМ по стопке, затем ЛКМ по оружию."
	}
	c.text(24, 161, 396, 14, false, light, left, hint)
	for j := 0; j < trackerRows && j+t.offset*trackerRows < len(t.marks); j++ {
		m := t.marks[len(t.marks)-1-j-t.offset*trackerRows]
		y := 184 + j*41
		color := white
		if !m.stack() && m.weaponSelection == t.focus {
			color = mint
		}
		c.text(24, y+12, 264, 14, true, color, left, t.targetLabel(m))
		c.text(288, y+12, 132, 13, false, muted, right, fmt.Sprintf("(%d, %d)", m.pos.X, m.pos.Y))
		c.box(24, y+31, 396, 1, 0, rule)
	}
	if len(t.marks) == 0 {
		c.text(24, 267, 396, 18, false, muted, center, "Нет привязанных ячеек")
	}
	c.text(24, 414, 270, 14, true, gold, left, "При смене вкладки ставь на паузу.")
	note := "Ctrl+Alt+C обновит место и остаток стопки."
	if t.auto && (t.mouseMode || !t.enabled) {
		note = "Иконки читаются при клике. Кадры не сохраняются."
	}
	c.text(24, 441, 396, 14, false, muted, left, note)
}

func (c *canvas) expenseForm(t *tracker) {
	title := "Новая база"
	if t.page == "edit" {
		title = "Данные оружия"
	}
	if t.page == "spend" {
		title = fmt.Sprintf("Расход для #%d", t.viewID)
	}
	c.text(24, 79, 396, 21, true, gold, left, title)
	drawField := func(id, x, y, w int, label string) {
		outline, fill := rule, raised
		if t.form.field == id {
			outline = gold
			if t.form.selected {
				fill = 0x304360
			}
		}
		c.text(x, y-17, w, 14, false, light, left, label)
		c.box(x, y, w, 42, 7, outline)
		c.box(x+1, y+1, w-2, 40, 6, fill)
		text := t.form.values[id]
		if id == t.form.field && !t.form.selected {
			text += "|"
		}
		c.text(x+10, y+21, w-20, 16, true, white, left, text)
	}
	hint := "Для своей базы введи 0."
	if t.page == "spend" {
		drawField(0, 24, 137, 396, "Название на английском или Ctrl+V с предметом")
		drawField(1, 24, 225, 129, "Штук")
		drawField(2, 166, 225, 254, "Цена за 1 в D · пусто для авто")
		hint = "Нет котировки. Запишем количество без цены."
		if t.form.values[2] != "" {
			hint = "Будет использована указанная тобой цена."
		} else if q, ok := t.rate(t.form.values[0], time.Now()); ok {
			hint = "Авто   ·   " + money(q) + " за штуку"
		}
	} else {
		drawField(0, 24, 137, 396, "Название или Ctrl+V с описанием базы")
		drawField(1, 24, 225, 396, "Сколько заплатил за базу")
		if t.form.paidIn != 0 {
			hint = "Без курса GGG сумма останется в исходной валюте."
			if q, ok := t.rate(paymentCurrency[t.form.paidIn], time.Now()); ok {
				hint = "Биржа GGG   ·   " + money(q) + " за 1 " + paymentLabel(paymentCurrency[t.form.paidIn])
			}
		}
		if t.form.listing {
			hint = "Цена из объявления. Сверь с фактической оплатой."
		}
	}
	c.wrap(340, hint)
	c.text(24, 391, 396, 14, false, muted, center, "Tab — следующее поле   ·   Enter — сохранить")
	c.text(24, 423, 396, 14, true, coral, center, t.form.error)
}

func (c *canvas) bindingResult(t *tracker) {
	c.text(24, 93, 396, 15, true, mint, center, "СЧЁТЧИК ЗАТРАТ")
	c.text(24, 133, 396, 21, true, gold, center, t.title)
	c.text(24, 168, 396, 15, false, light, center, t.info)
	c.box(24, 203, 396, 146, 10, raised)
	var items, stacks int
	for _, m := range t.marks {
		if m.stack() {
			stacks++
		} else {
			items++
		}
	}
	note := "Перенёс стопку валюты — обнови её привязку."
	if t.mouseMode && t.auto {
		c.text(35, 235, 374, 18, true, white, center, "Крафт мышью")
		c.text(24, 276, 396, 15, false, light, center, "ПКМ по валюте, затем ЛКМ по оружию.")
		c.text(24, 303, 396, 14, false, muted, center, "При каждом выборе проверяется иконка.")
		c.text(24, 326, 396, 14, false, muted, center, "Ctrl+C сохранит результат в карточке.")
		note = "Если иконка скрыта, добавь расход вручную."
	} else if t.auto {
		title := fmt.Sprintf("Стопки · %d     Оружие · %d", stacks, items)
		c.text(35, 235, 374, 18, true, white, center, title)
		c.text(24, 276, 396, 15, false, light, center, "Нажми Ctrl+C в центре каждой пушки один раз.")
		c.text(24, 303, 396, 14, false, muted, center, "Дальше применяй валюту в любом порядке.")
		c.text(24, 326, 396, 14, false, muted, center, "Цель меняется по клику, в том числе с Shift.")
	} else {
		title := "Выбор оружия по Ctrl+C"
		if t.focused() {
			title = t.focusLabel()
		}
		c.text(35, 235, 374, 18, true, white, center, title)
		c.text(24, 276, 396, 15, false, light, center, "Ctrl+C выберет пушку или обновит снимок")
		c.text(24, 303, 396, 14, false, muted, center, "Оружие можно перемещать. Shift для серии.")
		c.text(24, 326, 396, 14, false, muted, center, "Перед сменой пушки нажми Ctrl+C на новой.")
	}
	c.text(24, 388, 396, 15, true, gold, center, "Оценка по кликам, без проверки успеха")
	c.text(24, 416, 396, 14, false, light, center, note)
	c.box(24, 457, 396, 1, 0, rule)
	c.text(24, 485, 396, 14, false, muted, center, "Клик вне окна закроет его    ·    Ctrl+C покажет DPS")
}
