package main

import (
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mzencoder/poe-check/internal/exchange"
	"github.com/mzencoder/poe-check/internal/ledger"
)

func TestNoImplicitScreenReads(t *testing.T) {
	tr, _, now := eventTracker(t)
	tr.auto = true
	n := 0
	read := func() (*image.RGBA, error) { n++; return nil, errors.New("not visible") }
	tr.physicalClick(eventSlot(1), true, false, now, read)
	tr.physicalClick(eventSlot(2), false, false, now, read)
	tr.mouseMode = true
	tr.physicalClick(eventSlot(2), false, false, now, read)
	tr.enabled = false
	tr.physicalClick(eventSlot(1), true, false, now, read)
	if n != 0 {
		t.Fatal("captured without opt-in or without a currency action")
	}
	tr.enabled = true
	tr.selected = &mark{pos: eventSlot(2), name: "Divine Orb", left: -1}
	tr.physicalClick(eventSlot(1), true, false, now, read)
	tr.physicalClick(eventSlot(2), false, false, now, read)
	if n != 1 || tr.selected != nil || len(tr.book.Items) != 0 || tr.missed != 1 {
		t.Fatal("failed detection retained a previous selection", n, tr.missed)
	}
}

func TestPurchaseThenPromoteAndCalculate(t *testing.T) {
	const stats = "\n--------\nPhysical Damage: 144-288 (augmented)\nAttacks per Second: 1.50\n--------\nItem Level: 80\n--------\n"
	const prefix = "{ Prefix Modifier \"Heavy\" (Tier: 8) — Physical }\n44(40-49)% increased Physical Damage"
	const blue = "Item Class: Bows\nRarity: Magic\nHeavy Great Bow" + stats + prefix + "\n--------\nNote: ~b/o 24 exalted"
	const rare = "Item Class: Bows\nRarity: Rare\nWind Song\nGreat Bow" + stats + prefix + "\n{ Suffix Modifier \"of the Falcon\" (Tier: 5) }\n+18(17-20) to Dexterity"
	tr, _, _ := eventTracker(t)
	now := time.Now()
	tr.auto = true
	tr.receive(exchangeQuotes(exchange.Snapshot{League: trackerLeague, Hour: closedHour(now), Prices: map[string]float64{"Exalted Orb": .005, "Regal Orb": .002}}), now)
	preview := func(name string) {
		if os.Getenv("TRACKER_PREVIEWS") != "1" {
			return
		}
		old := screen
		defer func() { screen = old }()
		screen = panelState{tracker: tr, trackingPage: true}
		savePNG(t, "dist/craft-lab/"+name+".png", render(1, false, ""))
	}
	tr.enabled = false
	preview("mouse-mode")
	tr.enabled = true
	tr.action("new")
	tr.paste(blue)
	if !tr.form.listing || tr.form.paidIn != 1 || tr.form.values[1] != "24" || len(tr.book.Items) != 0 {
		t.Fatal("offer treated as a paid purchase", tr.form)
	}
	tr.paste("20")
	preview("blue-purchase")
	tr.action("commit")
	if i := tr.book.Find(1); i == nil || i.Seed != blue || i.PaidAmount != 20*ledger.Scale || i.Base != 100000 {
		t.Fatal("purchase not recorded", i, tr.form)
	}
	// No weapon copy was needed between buying the blue item and using
	// both currencies. The rare copy reconciles just this temporary batch.
	tr.action("return")
	tr.bind(eventStack("Regal Orb", 1), eventSlot(0), now)
	tr.bind(eventStack("Divine Orb", 5), eventSlot(1), now)
	mouseUse := func(n int) { tr.click(eventSlot(n), true, false, now); tr.click(eventSlot(6), false, false, now) }
	mouseUse(0)
	mouseUse(1)
	tr.copyWeapon(rare, eventSlot(6), now)
	tr.copyWeapon(rare, eventSlot(6), now)
	i := tr.book.Find(1)
	if len(tr.book.Items) != 1 || i.Snapshot != rare || i.Seed != blue || len(i.Entries) != 2 || i.PaidCurrency != "Exalted Orb" || i.Total() != 1102000 || i.Base != 100000 || !strings.Contains(i.Name, "Wind Song") {
		t.Fatal("promotion lost purchase or double-counted price", tr.book.Items, tr.status)
	}
	tr.action("open/1")
	preview("rare-cost")
	tr.action("edit")
	if tr.form.values[1] != "20" || tr.form.paidIn != 1 {
		t.Fatal("lost original amount")
	}
	tr.action("commit")
	if tr.book.Find(1).Total() != 1102000 {
		t.Fatal("double charged purchase")
	}
}

func TestMouseCraftScreenshot(t *testing.T) {
	file := os.Getenv("DPS_INVENTORY")
	if file == "" {
		t.Skip("optional local inventory capture")
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(img.Bounds())
	draw.Draw(frame, frame.Rect, img, image.Point{}, draw.Src)
	tr, raw, _ := eventTracker(t)
	tr.auto, tr.mouseMode = true, true
	now := time.Now().UTC().Truncate(time.Hour).Add(10 * time.Second)
	// Fixed fixture rates for deterministic accounting.
	tr.receive(exchangeQuotes(exchange.Snapshot{League: trackerLeague, Hour: closedHour(now), Prices: map[string]float64{"Orb of Annulment": .3, "Preserved Jawbone": .03}}), now)
	n := 0
	click := func(x, y int, right, shift bool) {
		p := gameSlot{x, y, 1280, 605}
		now = now.Add(50 * time.Millisecond)
		tr.physicalClick(p, right, shift, now, func() (*image.RGBA, error) {
			n++
			return weaponClickCrop(frame, p), nil
		})
	}
	click(862, 382, true, false)
	click(930, 371, false, true)
	click(886, 496, false, false)
	click(862, 418, true, false)
	click(908, 442, false, false)
	click(862, 454, true, false)
	click(917, 408, false, false)
	click(257, 134, true, false)
	click(891, 473, false, false)
	if n != 9 || tr.missed != 0 || len(tr.book.Items) != 1 {
		t.Fatal("split weapon or missed recognition", tr.status, n, tr.marks)
	}
	item := tr.book.Find(1)
	if len(item.Entries) != 5 || item.Total() != 3330000 {
		t.Fatal(item)
	}
	for j, want := range []string{"Divine Orb", "Divine Orb", "Orb of Annulment", "Preserved Jawbone", "Divine Orb"} {
		if item.Entries[j].Name != want {
			t.Fatal(item.Entries)
		}
	}
	// Empty faded stack, then a valid currency applied to an empty cell.
	click(257, 88, true, false)
	click(893, 420, false, false)
	click(862, 382, true, false)
	click(1100, 432, false, false)
	if tr.missed != 2 || n != 12 || len(tr.book.Items) != 1 || tr.book.Find(1).Total() != 3330000 {
		t.Fatal(tr.missed, n, tr.book.Items)
	}
	tr.copyWeapon(raw, gameSlot{945, 501, 1280, 605}, now)
	tr.action("open/1")
	tr.action("edit")
	tr.paste("26")
	tr.action("commit")
	if tr.book.Find(1).Total() != 29330000 {
		t.Fatal(tr.book.Items)
	}
	if os.Getenv("TRACKER_PREVIEWS") == "1" {
		old := screen
		defer func() { screen = old }()
		screen = panelState{tracker: tr, trackingPage: true}
		savePNG(t, "dist/craft-lab/craft-example.png", render(1, false, ""))
		tr.action("log")
		savePNG(t, "dist/craft-lab/craft-log.png", render(1, false, ""))
		tr.action("return")
		tr.action("return")
		savePNG(t, "dist/craft-lab/craft-list.png", render(1, false, ""))
	}
}

func TestConfirmPreviewAndKeepShiftSeries(t *testing.T) {
	tr, raw, _ := eventTracker(t)
	now := time.Now()
	tr.auto = true
	source, weapon := eventSlot(0), eventSlot(3)
	tr.bind(eventStack("Divine Orb", 5), source, now)
	ex := strings.Replace(raw, "26 divine", "24 exalted", 1)
	tr.observeOffer(ex, now.Add(-time.Minute))
	owned, _, _ := strings.Cut(ex, "Note:")
	tr.copyWeapon(owned, weapon, now)
	tr.action("new")
	if !tr.form.listing || tr.form.values[1] != "24" || tr.form.paidIn != 1 || tr.form.seed != owned {
		t.Fatal("listing not prefilled", tr.form)
	}
	tr.paste("20")
	tr.action("commit")
	tr.action("return")
	if tr.focus.id != 1 || tr.findMark(weapon).id != 1 || tr.book.Find(1).PaidAmount != 20*ledger.Scale {
		t.Fatal("confirmed payment did not replace pending weapon")
	}
	tr.click(source, true, true, now)
	tr.click(weapon, false, true, now)
	tr.inspectWeapon(owned, weapon, now.Add(time.Second), true)
	tr.click(weapon, false, true, now.Add(2*time.Second))
	if len(tr.book.Items) != 1 || len(tr.book.Find(1).Entries) != 2 || tr.findMark(source).left != 3 || !tr.book.Find(1).Stale {
		t.Fatal("DPS check broke the Shift series", tr.book.Items)
	}
	tr.inspectWeapon(owned, weapon, now.Add(18*time.Second), true)
	if tr.selected != nil {
		t.Fatal("expired selection revived")
	}
}

func TestMouseModePreviewDoesNotPinStacks(t *testing.T) {
	tr, _, now := eventTracker(t)
	tr.mouseMode, tr.auto = true, true
	tr.bind(eventStack("Divine Orb", 10), eventSlot(0), now)
	if len(tr.marks) != 0 || tr.selected != nil {
		t.Fatal("stack was registered as a fallback")
	}
}

// Replay a single local capture with the sword repeated across the inventory.
// Matching art cannot identify instances, so a change of position must follow
// the observed swaps, not the item's icon or whichever card was last copied.
func TestMouseFiveSimilarWeaponsAndSwap(t *testing.T) {
	file := os.Getenv("DPS_INVENTORY")
	if file == "" {
		t.Skip("optional local inventory capture")
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(img.Bounds())
	draw.Draw(frame, frame.Rect, img, image.Point{}, draw.Src)
	var positions [5]gameSlot
	for j := range positions {
		dx := (j*70785 + 500) / 1000
		draw.Draw(frame, image.Rect(879+dx, 365, 950+dx, 506), img, image.Pt(879, 365), draw.Src)
		positions[j] = gameSlot{915 + dx, 435, 1280, 605}
	}
	tr, raw, now := eventTracker(t)
	tr.mouseMode, tr.auto = true, true
	source := gameSlot{862, 382, 1280, 605}
	click := func(p gameSlot, right, shift bool) {
		now = now.Add(50 * time.Millisecond)
		tr.physicalClick(p, right, shift, now, func() (*image.RGBA, error) {
			return weaponClickCrop(frame, p), nil
		})
	}
	click(source, true, true)
	for j, p := range positions {
		click(p, false, true)
		if len(tr.book.Items) != j+1 {
			t.Fatalf("missed weapon %d: %s", j, tr.status)
		}
	}
	click(positions[0], false, false)
	// Pick up A, place it on B and put the displaced weapon back.
	click(positions[0], false, false)
	click(positions[3], false, false)
	click(positions[0], false, false)
	click(source, true, true)
	click(positions[3], false, true)
	tr.inspectWeapon(raw, positions[3], now, true)
	click(positions[3], false, true)
	click(positions[0], false, false)
	for j, n := range []int{4, 1, 1, 2, 1} {
		item := tr.book.Find(int64(j + 1))
		if len(item.Entries) != n || len(tr.book.Items) != 5 || tr.missed != 0 {
			t.Fatalf("weapon #%d has %d applications instead of %d, missed %d, status %s", j+1, len(item.Entries), n, tr.missed, tr.status)
		}
	}
}
