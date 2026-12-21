package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mzencoder/poe-check/internal/ledger"
	"github.com/mzencoder/poe-check/internal/market"
)

func eventTracker(t *testing.T) (*tracker, string, time.Time) {
	t.Helper()
	b, err := ledger.New(filepath.Join(t.TempDir(), "crafts.json"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/tempest-thirst.txt")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC)
	return &tracker{book: b, enabled: true}, string(raw), now
}

func eventSlot(n int) gameSlot {
	return gameSlot{X: 260 + n*70, Y: 700, W: 1920, H: 1080}
}

func eventStack(name string, count int) string {
	return fmt.Sprintf("Item Class: Stackable Currency\nRarity: Currency\n%s\n--------\nStack Size: %d/20", name, count)
}

func TestTrackerEventsSixCopiesAndThreeStacks(t *testing.T) {
	tr, raw, now := eventTracker(t)
	tr.receive(market.Snapshot{League: trackerLeague, At: now, Prices: map[string]float64{"whetstone": .006225}}, now)
	var ids [6]int64
	for i := range ids {
		tr.bind(raw, eventSlot(i), now)
		ids[i] = tr.book.Active
		if len(tr.book.Items) != i+1 || tr.focus.id != ids[i] {
			t.Fatalf("copy %d: %+v", i, tr.focus)
		}
	}
	a, b, stones := eventSlot(6), eventSlot(7), eventSlot(8)
	tr.bind(eventStack("Divine Orb", 4), a, now)
	tr.bind(eventStack("Divine Orb", 2), b, now)
	tr.bind(eventStack("Blacksmith’s Whetstone", 3), stones, now)
	selectCopy := func(j int) {
		tr.copyWeapon(raw, eventSlot(0), now)
		tr.chooseWeapon(ids[j])
		if tr.focus.id != ids[j] || len(tr.book.Items) != len(ids) {
			t.Fatal("wrong selection or duplicate")
		}
	}
	selectCopy(0)
	tr.click(a, true, false, now)
	tr.click(eventSlot(1), false, true, now)
	tr.click(eventSlot(2), false, true, now)
	for _, j := range []int{1, 2, 3} {
		selectCopy(j)
		tr.click(a, true, false, now)
		tr.click(eventSlot(1), false, false, now)
	}
	if tr.selected != nil || tr.findMark(a).left != 0 || tr.findMark(a).used != 4 || tr.findMark(b).left != 2 {
		t.Fatal(tr.marks)
	}
	tr.click(a, true, false, now)
	tr.click(eventSlot(3), false, false, now)
	tr.click(b, true, false, now)
	tr.click(eventSlot(3), false, false, now)
	tr.click(eventSlot(3), false, false, now) // no selection left
	selectCopy(4)
	tr.click(b, true, false, now)
	tr.click(eventSlot(4), false, false, now)
	selectCopy(5)
	tr.click(stones, true, false, now)
	tr.click(eventSlot(5), false, true, now)
	tr.click(eventSlot(5), false, false, now)
	if tr.findMark(stones).left != 1 || tr.findMark(b).left != 0 || tr.selected != nil {
		t.Fatal(tr.marks)
	}
	for i, extra := range []int64{2 * ledger.Scale, ledger.Scale, ledger.Scale, ledger.Scale, ledger.Scale, 12450} {
		w := tr.book.Find(ids[i])
		if w.Base != 26*ledger.Scale || !w.BaseEstimated || w.BaseUnknown || w.Total() != w.Base+extra {
			t.Fatalf("copy %d: %+v", i, w)
		}
		for _, e := range w.Entries {
			if e.Quantity != 1 || !e.At.Equal(now) || e.Estimated != (i == 5) || e.Pending {
				t.Fatal(i, e)
			}
		}
	}
}

func TestTrackerEventsCancelTimeoutPauseAndResize(t *testing.T) {
	tr, raw, now := eventTracker(t)
	w, s, other := eventSlot(0), eventSlot(1), eventSlot(2)
	tr.enabled = false
	tr.bind(raw, w, now)
	if len(tr.marks) != 0 || len(tr.book.Items) != 0 {
		t.Fatal("bound a weapon while paused")
	}
	tr.enabled = true
	tr.bind(raw, w, now)
	tr.bind(eventStack("Divine Orb", 7), s, now)
	for _, elapsed := range []time.Duration{16 * time.Second, -time.Nanosecond} {
		tr.click(s, true, false, now)
		tr.click(w, false, true, now.Add(elapsed))
	}
	for _, misclick := range []struct {
		p     gameSlot
		right bool
	}{
		{other, true}, {s, false}, {w, true}, {gameSlot{}, false},
	} {
		tr.click(s, true, false, now)
		tr.click(misclick.p, misclick.right, true, now)
		tr.click(w, false, false, now)
	}
	tr.click(s, true, false, now)
	tr.enabled = false
	tr.click(w, false, false, now)
	tr.enabled = true
	tr.click(w, false, false, now)
	if tr.selected != nil || len(tr.book.Items[0].Entries) != 0 || tr.findMark(s).left != 7 {
		t.Fatal(tr.marks, tr.book.Items)
	}
	// A small offset is a hit. Changing the window geometry clears all
	// marks so the same coordinates cannot book against the wrong item.
	closeTo := w
	closeTo.X += 3
	tr.click(s, true, false, now)
	tr.click(closeTo, false, true, now.Add(time.Second))
	resized := w
	resized.W += 100
	tr.click(resized, false, true, now.Add(2*time.Second))
	if len(tr.marks) != 0 || tr.selected != nil || len(tr.book.Items[0].Entries) != 1 {
		t.Fatal(tr.marks, tr.book.Items)
	}
}

func TestTrackerEventsReconcileStack(t *testing.T) {
	tr, raw, now := eventTracker(t)
	w, s := eventSlot(0), eventSlot(1)
	tr.bind(raw, w, now)
	tr.bind(eventStack("Divine Orb", 7), s, now)
	tr.click(s, true, false, now)
	tr.click(w, false, true, now)
	tr.click(w, false, true, now)
	tr.bind(eventStack("Divine Orb", 5), s, now)
	if tr.selected != nil || !strings.Contains(tr.info, "совпал") || !strings.Contains(tr.info, "2") ||
		tr.findMark(s).left != 5 || tr.findMark(s).used != 0 {
		t.Fatal(tr.info, tr.marks)
	}
	tr.click(s, true, false, now)
	tr.click(w, false, false, now)
	tr.bind(eventStack("Divine Orb", 3), s, now)
	if !strings.Contains(tr.info, "4") || !strings.Contains(tr.info, "3") || tr.findMark(s).left != 3 ||
		tr.findMark(s).used != 0 || len(tr.book.Items[0].Entries) != 3 {
		t.Fatal(tr.info, tr.marks, tr.book.Items)
	}
}

func TestTrackerEventsDoneAndRebind(t *testing.T) {
	tr, raw, now := eventTracker(t)
	old, other, spot, s := eventSlot(0), eventSlot(1), eventSlot(2), eventSlot(3)
	tr.bind(raw, old, now)
	id := tr.book.Active
	tr.bind(raw, other, now)
	otherID := tr.book.Active
	stack := eventStack("Divine Orb", 4)
	tr.bind(stack, s, now)
	tr.toggle(id)
	tr.action("open/" + fmt.Sprint(id))
	tr.action("link")
	if tr.bindID != 0 || tr.book.Find(id).Done == false {
		t.Fatal("selected a finished item")
	}
	tr.toggle(id)
	tr.action("link")
	tr.click(s, true, false, now)
	tr.click(old, false, false, now)
	if tr.findMark(s).left != 4 || tr.bindID != id {
		t.Fatal("charged before confirmation")
	}
	tr.copyWeapon(raw, spot, now)
	if tr.focus.id != id || tr.bindID != 0 || len(tr.book.Items) != 2 {
		t.Fatal("incorrect manual choice")
	}
	tr.click(s, true, false, now)
	tr.click(other, false, false, now)
	tr.reset()
	if len(tr.marks) != 0 || len(tr.book.Find(id).Entries) != 1 || len(tr.book.Find(otherID).Entries) != 0 {
		t.Fatal(tr.marks, tr.book.Items)
	}
}

func TestTrackerEventsOfflinePricesAndRefresh(t *testing.T) {
	tr, raw, now := eventTracker(t)
	w, div, stones := eventSlot(0), eventSlot(1), eventSlot(2)
	noNote, _, _ := strings.Cut(raw, "Note:")
	tr.bind(noNote, w, now)
	id := tr.book.Active
	tr.bind(eventStack("Divine Orb", 1), div, now)
	tr.bind(eventStack("Blacksmith's Whetstone", 2), stones, now)
	for _, s := range []gameSlot{div, stones} {
		tr.click(s, true, false, now)
		tr.click(w, false, false, now)
	}
	item := tr.book.Find(id)
	if !item.BaseUnknown || item.BaseEstimated || item.Total() != ledger.Scale || len(item.Entries) != 2 ||
		item.Entries[0].Pending || item.Entries[0].Estimated || !item.Entries[1].Pending {
		t.Fatal(item)
	}
	for _, q := range []market.Snapshot{
		{League: "Other", At: now}, {League: trackerLeague, At: now.Add(-time.Hour)},
		{League: trackerLeague, At: now.Add(time.Second)}, {League: trackerLeague},
	} {
		q.Prices = map[string]float64{"whetstone": 10}
		tr.receive(q, now)
		if !tr.book.Find(id).Entries[1].Pending {
			t.Fatal(q)
		}
	}
	tr.receive(market.Snapshot{League: trackerLeague, At: now, Prices: map[string]float64{"whetstone": .006225}}, now)
	later := now.Add(time.Hour)
	tr.receive(market.Snapshot{League: trackerLeague, At: later, Prices: map[string]float64{"whetstone": .010001}}, later)
	tr.click(stones, true, false, later)
	tr.click(w, false, false, later)
	item = tr.book.Find(id)
	total, missing, estimated := cost(*item)
	if total != 1016226 || !missing || !estimated || len(item.Entries) != 3 ||
		item.Entries[1].Unit != 6225 || item.Entries[1].Pending || !item.Entries[1].Estimated ||
		!item.Entries[1].At.Equal(now) || item.Entries[2].Unit != 10001 || !item.Entries[2].At.Equal(later) {
		t.Fatal(item)
	}
}

func TestTrackerEventsPurchaseNotes(t *testing.T) {
	tr, raw, now := eventTracker(t)
	noNote, _, _ := strings.Cut(raw, "Note:")
	if _, ok := tr.baseQuote(noNote+"Note: ~price 100 exalted", now); ok {
		t.Fatal("priced Exalted Orbs without a rate")
	}
	// Divine is the unit of account and needs no quote, even offline.
	if price, ok := tr.baseQuote(raw, now); !ok || price != 26*ledger.Scale {
		t.Fatal(price, ok)
	}
	tr.receive(market.Snapshot{League: trackerLeague, At: now, Prices: map[string]float64{"exalted": .005, "chaos": .04}}, now)
	for i, tc := range []struct {
		note string
		base int64
	}{
		{"Note: ~b/o 81 exalted", 405000},
		{"Note: ~price 12.5 chaos", 500000},
		{"Примечание: ~price 1,25 divine", 1250000},
		{"Note: ~price 1 mirror", 0},
		{"Note: ~price -8 div", 0},
		{"Note: ~price 0 div", 0},
	} {
		tr.bind(noNote+tc.note, eventSlot(i), now)
		got := tr.book.Find(tr.book.Active)
		if got == nil || got.Base != tc.base || got.BaseUnknown != (tc.base == 0) || got.BaseEstimated != (tc.base > 0) {
			t.Fatalf("%s: %+v", tc.note, got)
		}
	}
	// A later market refresh must not revalue the original price.
	tr.receive(market.Snapshot{League: trackerLeague, At: now.Add(time.Hour), Prices: map[string]float64{"exalted": .03, "chaos": .01}}, now.Add(time.Hour))
	if tr.book.Items[0].Base != 405000 || tr.book.Items[1].Base != 500000 {
		t.Fatal(tr.book.Items)
	}
}

func TestTrackerEventsFailedSaveLeavesStackAlone(t *testing.T) {
	tr, raw, now := eventTracker(t)
	path := filepath.Join(t.TempDir(), "history.json")
	b, err := ledger.New(path)
	if err != nil {
		t.Fatal(err)
	}
	tr.book = b
	w, s := eventSlot(0), eventSlot(1)
	tr.bind(raw, w, now)
	tr.bind(eventStack("Divine Orb", 2), s, now)
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	tr.click(s, true, false, now)
	tr.click(w, false, true, now)
	stack := tr.findMark(s)
	if len(b.Items[0].Entries) != 0 || tr.selected != nil || stack.left != 2 || stack.used != 0 || tr.status == "" {
		t.Fatal(b.Items, stack, tr.status)
	}
}
