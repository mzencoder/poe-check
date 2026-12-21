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

func TestTrackerPanel(t *testing.T) {
	old := screen
	defer func() { screen = old }()
	tr, raw, _ := eventTracker(t)
	now := time.Now()
	screen = panelState{goal: defaultGoal, tracker: tr}
	if hitTest(90, 198) != "craft" {
		t.Fatal("no tracker button")
	}
	screen.trackingPage = true
	snap := func(name string) {
		t.Helper()
		for _, b := range tr.buttons() {
			if got := hitTest(sidebarWidth+b.x+b.w/2, b.y+b.h/2); got != b.id {
				t.Fatalf("%s: %s clicked as %s", name, b.id, got)
			}
		}
		img := render(1, false, "")
		if os.Getenv("TRACKER_PREVIEWS") == "1" {
			savePNG(t, "dist/craft-lab/"+name+".png", img)
			old := screen.appearance
			screen.English, screen.Light = true, true
			savePNG(t, "dist/craft-lab/en-"+name+".png", render(1, false, ""))
			screen.appearance = old
		}
	}
	tr.enabled = false
	snap("empty")
	tr.enabled = true
	tr.receive(market.Snapshot{At: now, League: trackerLeague, Prices: map[string]float64{"whetstone": 0.006225, "perfect-iron-rune": 1.09, "chaos": 0.036, "exalted": 0.003228}}, now)
	for j, name := range []string{"Carrion Edge", "Storm Blade", "Havoc Bite", "Dusk Razor", "Rift Roar", "Doom Song", "Tempest Thirst"} {
		s := strings.Replace(raw, "Tempest Thirst", name, 1)
		if j != 6 {
			s = strings.Replace(s, "26 divine", fmt.Sprintf("%d divine", j+1), 1)
		}
		tr.bind(s, eventSlot(j), now)
	}
	for j := 0; j < 6; j++ {
		at := now.Add(-time.Duration(6-j) * time.Minute)
		tr.bind(eventStack("Divine Orb", 12), eventSlot(8), at)
		tr.copyWeapon(tr.book.Items[j].Seed, eventSlot(5-j), at)
		tr.click(eventSlot(8), true, true, at)
		for k := 0; k <= j; k++ {
			tr.click(eventSlot(j), false, k < j, at)
		}
		if j != 4 {
			title, _, _ := strings.Cut(tr.book.Find(int64(j+1)).Name, " · ")
			tr.copyWeapon(strings.Replace(raw, "Tempest Thirst", title, 1), eventSlot(j), at.Add(time.Second))
		}
	}
	tr.copyWeapon(raw, eventSlot(3), now)
	for j, name := range []string{"Divine Orb", "Blacksmith's Whetstone", "Perfect Iron Rune", "Chaos Orb", "Exalted Orb"} {
		slot := eventSlot(8 + j)
		tr.bind(eventStack(name, 20), slot, now)
		tr.click(slot, true, true, now)
		for range []int{4, 5, 2, 2, 3}[j] {
			tr.click(eventSlot(6), false, true, now)
		}
	}
	tr.copyWeapon(raw, eventSlot(6), now.Add(time.Second))
	tr.action("check/1")
	tr.action("check/2")
	snap("list")
	tr.action("done")
	snap("done")
	tr.action("work")
	tr.action("open/7")
	snap("costs")
	tr.action("result")
	snap("result")
	tr.action("next")
	snap("result2")
	tr.action("return")
	if len(groupedCosts(tr.book.Find(7))) != 5 {
		t.Fatal("incorrect groups")
	}
	tr.action("log")
	snap("log")
	tr.action("next")
	snap("log2")
	tr.action("delete/15")
	snap("delete")
	tr.action("confirmDelete")
	if len(tr.book.Find(7).Entries) != 15 {
		t.Fatal("failed to remove one expense")
	}
	tr.action("return")
	tr.action("edit")
	snap("edit")
	tr.paste("2,125")
	tr.action("commit")
	if tr.book.Find(7).Base != 2125000 || tr.book.Find(7).BaseEstimated {
		t.Fatal("edit base")
	}
	tr.action("spend")
	tr.paste(eventStack("Divine Orb", 17))
	tr.input('3')
	snap("spend")
	tr.action("commit")
	got := tr.book.Find(7)
	if entry := got.Entries[len(got.Entries)-1]; entry.Quantity != 3 || entry.Unit != ledger.Scale || entry.Name != "Divine Orb" {
		t.Fatal(entry)
	}
	tr.action("check/7")
	if tr.focus.id == 7 || !tr.book.Find(7).Done {
		t.Fatal("should have unbound")
	}
	snap("finished")
	tr.action("check/7")
	tr.action("link")
	if tr.bindID != 7 || tr.page != "" {
		t.Fatal("link")
	}
	tr.bind(raw, eventSlot(6), now)
	if tr.focus.id != 7 || tr.bindID != 0 || len(tr.book.Items) != 7 {
		t.Fatal("missing or duplicate item")
	}
	tr.action("marks")
	snap("marks")
	tr.action("reset")
	snap("reset")
	tr.action("clearMarks")
	if len(tr.marks) != 0 || tr.page != "" {
		t.Fatal("reset")
	}
	tr.action("new")
	tr.paste("Пятая пушка")
	tr.nextField()
	tr.paste("0")
	snap("new")
	tr.action("commit")
	if i := tr.book.Find(8); i == nil || i.Name != "Пятая пушка" || i.Base != 0 || i.BaseUnknown {
		t.Fatal(i)
	}
	tr.bind(raw, eventSlot(1), now)
	tr.bind(eventStack("Divine Orb", 9), eventSlot(0), now)
	screen.bindingInfo = true
	frame := render(1, true, "")
	if os.Getenv("TRACKER_PREVIEWS") == "1" {
		savePNG(t, "dist/craft-lab/overlay.png", frame)
	}
	onClipboard(raw)
	if screen.bindingInfo || screen.result.name != "Tempest Thirst" || !screen.trackingPage {
		t.Fatal("normal DPS copy interrupted tracker")
	}
}

func TestLedgerWorkflow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	book, err := ledger.New(path)
	if err != nil {
		t.Fatal(err)
	}
	tr := &tracker{book: book, enabled: true}
	for range 11 {
		tr.action("new")
		tr.paste("Меч")
		tr.nextField()
		tr.paste("0.5")
		tr.action("commit")
		tr.action("return")
	}
	if len(book.Items) != 11 || tr.pageCount() != 3 {
		t.Fatal(len(book.Items))
	}
	tr.action("prev")
	if tr.offset != 2 {
		t.Fatal("pagination")
	}
	tr.action("check/1")
	if tr.offset != 0 || tr.pageCount() != 2 {
		t.Fatal("pagination failed to shrink")
	}
	tr.action("open/6")
	tr.action("spend")
	tr.paste("Сфера")
	tr.nextField()
	tr.input('5')
	tr.nextField()
	tr.paste("0,025")
	tr.action("commit")
	tr.action("check/6")
	second, err := ledger.New(path)
	if err != nil || !second.Find(6).Done || second.Find(6).Total() != 625000 || second.Find(5).Total() != 500000 {
		t.Fatal(second, err)
	}
}

func TestTrackerParseMoney(t *testing.T) {
	for s, n := range map[string]int64{"0": 0, "1": 1000000, "10.9": 10900000, ",005": 5000, "0.000001": 1} {
		if got, ok := parseMoney(s); !ok || got != n {
			t.Errorf("%q = %d, %v", s, got, ok)
		}
	}
	for _, s := range []string{"", "-1", "1e5", "1,5,0", "4.3333333", "NaN", "1000000000"} {
		if _, ok := parseMoney(s); ok {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestObservePurchaseAndGuardPositions(t *testing.T) {
	tr, raw, now := eventTracker(t)
	without, _, _ := strings.Cut(raw, "Note:")
	tr.observeOffer(raw, now)
	tr.bind(without, eventSlot(0), now.Add(time.Minute))
	tr.bind(without, eventSlot(1), now.Add(time.Minute))
	if a, b := tr.book.Find(1), tr.book.Find(2); !a.BaseEstimated || a.Base != 26*ledger.Scale || !b.BaseUnknown {
		t.Fatal(a, b)
	}
	tr.observeOffer(raw, now)
	tr.bind(without, eventSlot(2), now.Add(11*time.Minute))
	if !tr.book.Find(3).BaseUnknown {
		t.Fatal("expired Note")
	}
	tr.copyWeapon(strings.Replace(without, "Holy Longsword", "Different base", 1), eventSlot(0), now)
	if tr.focus.base == nil || tr.focus.id != 0 {
		t.Fatal("wrong weapon selected")
	}
	tr.bind(eventStack("Divine Orb", 5), eventSlot(5), now)
	tr.bindID = 1
	resized := eventSlot(4)
	resized.W += 50
	tr.copyWeapon(raw, resized, now)
	if tr.focus.id != 1 || len(tr.book.Items) != 3 || len(tr.marks) != 0 {
		t.Fatal("resize caused a duplicate", tr.marks)
	}
}

func TestWaitForRateAndKeepEditTarget(t *testing.T) {
	tr, raw, now := eventTracker(t)
	ex := strings.Replace(raw, "26 divine", "20 exalted", 1)
	tr.bind(ex, eventSlot(0), now)
	if !tr.book.Find(1).BaseUnknown {
		t.Fatal("no rates yet")
	}
	tr.receive(market.Snapshot{League: trackerLeague, At: now, Prices: map[string]float64{"exalted": 0.005}}, now)
	if i := tr.book.Find(1); i.Base != 100000 || !i.BaseEstimated || i.BaseUnknown {
		t.Fatal(i)
	}
	tr.action("open/1")
	tr.action("edit")
	tr.paste("-12")
	if tr.form.error == "" || tr.form.values[1] != "20" || tr.form.paidIn != 1 || !tr.form.listing {
		t.Fatal("invalid paste", tr.form)
	}
	tr.action("payment/0")
	tr.paste("1,125")
	tr.bind(raw, eventSlot(1), now)
	tr.action("commit")
	if tr.book.Find(1).Base != 1125000 || tr.book.Find(2).Base != 26*ledger.Scale {
		t.Fatal("edit changed new item")
	}
}
