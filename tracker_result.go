package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/mzencoder/poe-check/internal/ledger"
)

const unlabelled = "Новая база"

type previewBase struct {
	name string
	key  weaponKey
	raw  string
}

func (p gameSlot) near(q gameSlot) bool {
	if p.W != q.W || p.H != q.H {
		return false
	}
	r := max(6, min(p.W*9/16, p.H)/58)
	dx, dy := p.X-q.X, p.Y-q.Y
	return dx*dx+dy*dy <= r*r
}

func weaponTitle(name, base string) string {
	if base == "" {
		return name
	}
	return name + " · " + base
}

// Before the first weapon copy, keep each anonymous batch separate.
func (t *tracker) firstUse(p gameSlot, e ledger.Entry) *mark {
	if !t.saved(t.book.StartTracked(unlabelled, 0, true, false, e, "")) {
		return nil
	}
	id := t.book.Active
	if t.page == "" {
		t.archive = false
		t.offset = 0
	}
	t.marks = append(t.marks, mark{pos: p, weaponSelection: weaponSelection{id: id}})
	return &t.marks[len(t.marks)-1]
}

func (t *tracker) pendingNote(id int64, note string, known bool) {
	if note == "" {
		return
	}
	if !known {
		if t.unpriced == nil {
			t.unpriced = make(map[int64]string)
		}
		t.unpriced[id] = strings.Clone(note)
	}
}

func lastExpense(i *ledger.Item) time.Time {
	if len(i.Entries) == 0 {
		return time.Time{}
	}
	return i.Entries[len(i.Entries)-1].At
}

func lastUse(i *ledger.Item) string {
	if len(i.Entries) == 0 {
		return "Трат пока нет"
	}
	last := i.Entries[len(i.Entries)-1]
	return tr("Последняя трата   ") + last.At.Local().Format("02.01.06   15:04:05")
}

const resultLines = 10

// Character wrapping keeps the complete copied modifiers accessible,
// including unusually long advanced headers.
func resultText(raw string) []string {
	var out []string
	for _, s := range strings.Split(spaces.Replace(raw), "\n") {
		s = strings.Join(strings.Fields(s), " ")
		if s == "" || separator.MatchString(s) {
			continue
		}
		r := []rune(s)
		for len(r) > 44 {
			n := 44
			for n > 25 && r[n] != ' ' {
				n--
			}
			if n == 25 {
				n = 44
			}
			out = append(out, string(r[:n]))
			r = []rune(strings.TrimSpace(string(r[n:])))
		}
		out = append(out, string(r))
	}
	return out
}

func (c *canvas) resultPage(t *tracker, i *ledger.Item) {
	c.rawText(24, 78, 396, 18, true, gold, left, fmt.Sprintf("#%d   %s", i.ID, i.Name))
	c.text(24, 106, 396, 14, true, white, left, lastUse(i))
	if i.Snapshot == "" {
		c.box(24, 151, 396, 205, 10, raised)
		c.text(24, 194, 396, 19, true, gold, center, "Нет снимка оружия")
		hint := tr("Нажми Ctrl+C над оружием. Программа сохранит его моды и DPS.")
		if i.Done {
			hint = tr("Для нового снимка верни оружие в работу и нажми Ctrl+C на нём.")
		}
		c.wrap(245, hint)
		return
	}
	r := evaluate(i.Snapshot)
	now := r.now.dps(screen.kind())
	prefix := tr("Снимок")
	hue := mint
	if i.Stale {
		prefix = tr("Устарел")
		hue = coral
	}
	c.text(24, 136, 190, 14, true, hue, left, prefix+"   "+i.CapturedAt.Local().Format("02.01   15:04:05"))
	c.text(213, 136, 207, 14, true, light, right, screen.label(tr("Физ. DPS   "), tr("Стих. DPS   "))+display(now))
	quality := fmt.Sprintf(tr("Качество %d%%"), r.quality)
	if r.reason == "" {
		quality = tr("При 20%   ") + display(r.rangeAt20(screen.kind()).now) + " " + screen.dpsLabel()
	}
	c.text(24, 162, 210, 14, false, light, left, quality)
	c.text(233, 162, 187, 14, false, light, right, tr("Общий DPS   ")+display(r.now.total()))
	c.box(24, 182, 396, 1, 0, rule)
	lines := resultText(i.Snapshot)
	for j := 0; j < resultLines && j+t.offset*resultLines < len(lines); j++ {
		line := lines[j+t.offset*resultLines]
		color := light
		if strings.HasPrefix(line, "{") {
			color = gold
		}
		size := 14
		for size > 9 && c.textWidth(line, size, false) > 396 {
			size--
		}
		c.rawText(24, 202+j*20, 396, size, false, color, left, line)
	}
	label := "Моды из последней копии"
	if i.Stale {
		label = tr("После траты нужен Ctrl+C")
	}
	c.text(24, 414, 270, 14, true, hue, left, label)
}
