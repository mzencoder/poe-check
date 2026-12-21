package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mzencoder/poe-check/internal/ledger"
)

// Pick up the currency once and hold Shift until the last target.
func autoSpend(t *testing.T, tr *tracker, stack gameSlot, at time.Time, targets ...gameSlot) {
	t.Helper()
	source := tr.findMark(stack)
	if source == nil || source.left < len(targets) {
		t.Fatal("missing or insufficient stack", stack)
	}
	left := source.left
	tr.click(stack, true, false, at)
	for j, p := range targets {
		tr.click(p, false, j+1 < len(targets), at.Add(time.Duration(j+1)*time.Millisecond))
		if m := tr.findMark(stack); m == nil || m.left != left-j-1 {
			t.Fatalf("use %d on %+v did not debit one orb: %+v, %s", j+1, p, m, tr.status)
		}
	}
}

// Look up the original copy independently of which card the UI displays.
func autoCard(t *testing.T, tr *tracker, seed string, uses ...string) ledger.Item {
	t.Helper()
	var found ledger.Item
	for _, item := range tr.book.Items {
		if item.Seed == seed {
			if found.ID != 0 {
				t.Fatalf("duplicate cards #%d and #%d for %q", found.ID, item.ID, item.Name)
			}
			found = item
		}
	}
	if found.ID == 0 || found.Temporary != (seed == "") || len(found.Entries) != len(uses) {
		t.Fatalf("expected one card with %v, got %+v (%s)", uses, found, tr.status)
	}
	for j, name := range uses {
		if e := found.Entries[j]; e.Name != name || e.Quantity != 1 {
			t.Fatalf("card #%d entry %d: want 1 %s, got %+v", found.ID, j, name, e)
		}
	}
	return found
}

func TestAutoSwitchShiftAndUnknownTarget(t *testing.T) {
	tr, sword, now := eventTracker(t)
	tr.auto = true
	bow := identitySample(t, "hybrid-bow-en")
	stack, a, b, unknown := eventSlot(0), eventSlot(3), eventSlot(7), eventSlot(11)
	tr.copyWeapon(sword, a, now)
	tr.copyWeapon(bow, b, now)
	tr.bind(eventStack("Divine Orb", 10), stack, now)
	if len(tr.book.Items) != 0 || tr.choice != nil {
		t.Fatal("copying two weapons should only prepare them for the first expense")
	}
	autoSpend(t, tr, stack, now, a, b, a)
	if len(tr.book.Items) != 2 {
		t.Fatalf("want two cards after A-B-A, got %d", len(tr.book.Items))
	}
	first := autoCard(t, tr, sword, "Divine Orb", "Divine Orb")
	second := autoCard(t, tr, bow, "Divine Orb")
	if first.Total() != 28*ledger.Scale || second.Total() != ledger.Scale {
		t.Fatal("lost the sword's original price or charged it to the bow")
	}

	autoSpend(t, tr, stack, now.Add(time.Second), unknown, unknown, b)
	if len(tr.book.Items) != 3 {
		t.Fatalf("want one additional temporary card, got %d cards", len(tr.book.Items))
	}
	autoCard(t, tr, "", "Divine Orb", "Divine Orb")
	autoCard(t, tr, sword, "Divine Orb", "Divine Orb")
	autoCard(t, tr, bow, "Divine Orb", "Divine Orb")
}

func TestAutoSwitchMoveAndSwap(t *testing.T) {
	tr, sword, now := eventTracker(t)
	tr.auto = true
	bow := identitySample(t, "hybrid-bow-en")
	stack, a, b, dest := eventSlot(0), eventSlot(3), eventSlot(7), eventSlot(11)
	tr.bind(eventStack("Divine Orb", 10), stack, now)
	tr.copyWeapon(sword, a, now)
	tr.copyWeapon(bow, b, now)
	autoSpend(t, tr, stack, now, a, b)

	now = now.Add(time.Second)
	tr.click(a, false, false, now)
	tr.click(dest, false, false, now)
	autoSpend(t, tr, stack, now, dest)
	autoCard(t, tr, sword, "Divine Orb", "Divine Orb")
	autoCard(t, tr, bow, "Divine Orb")

	// Pick up the sword, replace the bow with it and put the bow down
	// in the vacated slot. Neither weapon has been copied again.
	now = now.Add(time.Second)
	for _, p := range []gameSlot{dest, b, dest} {
		tr.click(p, false, false, now)
	}
	autoSpend(t, tr, stack, now, b, dest, b)
	if len(tr.book.Items) != 2 {
		t.Fatalf("moves split the two crafts into %d cards", len(tr.book.Items))
	}
	autoCard(t, tr, sword, "Divine Orb", "Divine Orb", "Divine Orb", "Divine Orb")
	autoCard(t, tr, bow, "Divine Orb", "Divine Orb")

	// The initial position is now empty, even though it held the sword.
	autoSpend(t, tr, stack, now.Add(time.Second), a)
	autoCard(t, tr, "", "Divine Orb")
}

func TestAutoSwitchDragAndForget(t *testing.T) {
	tr, sword, now := eventTracker(t)
	tr.auto = true
	stack, a, dest := eventSlot(0), eventSlot(3), eventSlot(7)
	tr.bind(eventStack("Divine Orb", 4), stack, now)
	tr.copyWeapon(sword, a, now)
	tr.click(a, false, false, now)
	tr.dropDragged(dest)
	if len(tr.book.Items) != 0 {
		t.Fatal("dragging a preview created an empty card")
	}
	autoSpend(t, tr, stack, now, dest)
	autoCard(t, tr, sword, "Divine Orb")

	tr.forgetAt(dest)
	autoSpend(t, tr, stack, now.Add(time.Second), dest)
	autoCard(t, tr, sword, "Divine Orb")
	autoCard(t, tr, "", "Divine Orb")
}

func TestAutoSwitchPromotion(t *testing.T) {
	const stats = "\n--------\nPhysical Damage: 144-288 (augmented)\nAttacks per Second: 1.50\n--------\nItem Level: 80\n--------\n"
	const prefix = "{ Prefix Modifier \"Heavy\" (Tier: 8) — Physical }\n44(40-49)% increased Physical Damage"
	const magic = "Item Class: Bows\nRarity: Magic\nHeavy Great Bow" + stats + prefix
	const rare = "Item Class: Bows\nRarity: Rare\nWind Song\nGreat Bow" + stats + prefix +
		"\n{ Suffix Modifier \"of the Falcon\" (Tier: 5) }\n+18(17-20) to Dexterity"
	tr, sword, now := eventTracker(t)
	tr.auto = true
	regal, divine, a, b := eventSlot(0), eventSlot(1), eventSlot(4), eventSlot(8)
	tr.bind(eventStack("Regal Orb", 2), regal, now)
	tr.bind(eventStack("Divine Orb", 5), divine, now)
	tr.copyWeapon(magic, a, now)
	tr.copyWeapon(sword, b, now)
	autoSpend(t, tr, regal, now, a)
	id := autoCard(t, tr, magic, "Regal Orb").ID
	autoSpend(t, tr, divine, now.Add(time.Second), b)
	tr.copyWeapon(rare, a, now.Add(2*time.Second))
	upgraded := autoCard(t, tr, magic, "Regal Orb")
	if upgraded.ID != id || upgraded.Snapshot != rare || upgraded.Stale || tr.choice != nil {
		t.Fatalf("promotion failed to update card #%d: %+v, %s", id, upgraded, tr.status)
	}
	autoSpend(t, tr, divine, now.Add(3*time.Second), b, a, b)
	autoCard(t, tr, sword, "Divine Orb", "Divine Orb", "Divine Orb")
	bow := autoCard(t, tr, magic, "Regal Orb", "Divine Orb")
	if len(tr.book.Items) != 2 || bow.ID != id || bow.Snapshot != rare || !bow.Stale {
		t.Fatal("post-promotion spend lost the original bow or its last snapshot")
	}
}

func TestAutoSwitchResumeAfterQuickTransfer(t *testing.T) {
	tr, sword, now := eventTracker(t)
	tr.auto = true
	bow := identitySample(t, "hybrid-bow-en")
	stack, a, b, returned := eventSlot(0), eventSlot(2), eventSlot(4), eventSlot(6)
	tr.bind(eventStack("Divine Orb", 20), stack, now)
	tr.copyWeapon(sword, a, now)
	autoSpend(t, tr, stack, now, a)
	tr.copyWeapon(sword, a, now.Add(time.Second))
	tr.forgetAt(a)
	tr.copyWeapon(bow, b, now.Add(2*time.Second))
	// The sword is back, but we didn't see where it landed. The last
	// expense was on the bow when the player checks the returned sword.
	autoSpend(t, tr, stack, now.Add(3*time.Second), b, returned, returned, b)
	autoCard(t, tr, "", "Divine Orb", "Divine Orb")
	tr.copyWeapon(sword, returned, now.Add(4*time.Second))
	got := autoCard(t, tr, sword, "Divine Orb", "Divine Orb", "Divine Orb")
	if got.ID != 1 || got.Total() != 29*ledger.Scale || len(tr.book.Items) != 2 || tr.findMark(a) != nil {
		t.Fatal("returned weapon did not recover its own costs", got, tr.marks)
	}
	for _, e := range got.Entries {
		if e.Unconfirmed {
			t.Fatal("confirmed click still up for reassignment")
		}
	}
	autoSpend(t, tr, stack, now.Add(5*time.Second), b, returned)
	autoCard(t, tr, sword, "Divine Orb", "Divine Orb", "Divine Orb", "Divine Orb")
	autoCard(t, tr, bow, "Divine Orb", "Divine Orb", "Divine Orb")
}

func TestAutoSwitchAnonymousSwapAndIntermediateCheck(t *testing.T) {
	tr, sword, now := eventTracker(t)
	tr.auto = true
	bow := identitySample(t, "hybrid-bow-en")
	stack, a, b := eventSlot(0), eventSlot(1), eventSlot(2)
	tr.bind(eventStack("Divine Orb", 12), stack, now)
	// No weapon copy at all. The groups must follow the items from day one.
	autoSpend(t, tr, stack, now, a, b, b)
	for _, p := range []gameSlot{a, b, a} {
		tr.click(p, false, false, now)
		tr.dropDragged(p)
	}
	tr.copyWeapon(sword, b, now.Add(time.Second))
	autoSpend(t, tr, stack, now.Add(2*time.Second), b, b, a)
	tr.copyWeapon(bow, a, now.Add(3*time.Second))
	if len(tr.book.Items) != 2 || tr.book.Find(1).Snapshot != sword || !tr.book.Find(1).Stale ||
		tr.book.Find(2).Snapshot != bow || len(tr.book.Find(1).Entries) != 3 || len(tr.book.Find(2).Entries) != 3 {
		t.Fatal("anonymous expenses or intermediate checks split a weapon", tr.book.Items)
	}
	tr.toggle(1)
	if tr.findMark(b) != nil || tr.findMark(a) == nil {
		t.Fatal("closing one craft should only remove that weapon")
	}
	autoSpend(t, tr, stack, now.Add(4*time.Second), b, a)
	if !tr.book.Find(1).Done || len(tr.book.Find(1).Entries) != 3 || len(tr.book.Find(2).Entries) != 4 ||
		len(tr.book.Items) != 3 || !tr.book.Items[2].Temporary {
		t.Fatal("finished card reused")
	}
}

func TestAutoSwitchCopiesChoicesAndReset(t *testing.T) {
	tr, raw, now := eventTracker(t)
	tr.auto = true
	stack, a, b, dest := eventSlot(0), eventSlot(1), eventSlot(2), eventSlot(4)
	tr.bind(eventStack("Divine Orb", 10), stack, now)
	tr.bind(raw, a, now)
	tr.bind(raw, b, now)
	autoSpend(t, tr, stack, now, a, b, a)
	tr.copyWeapon(raw, dest, now)
	if tr.choice == nil {
		t.Fatal("two indistinguishable cards must require a choice")
	}
	tr.chooseWeapon(1)
	if tr.findMark(a) != nil || tr.findMark(dest) == nil || tr.findMark(dest).id != 1 || tr.findMark(b).id != 2 {
		t.Fatal("manual choice did not relocate the selected card")
	}
	autoSpend(t, tr, stack, now.Add(time.Second), b, dest)
	if len(tr.book.Find(1).Entries) != 3 || len(tr.book.Find(2).Entries) != 2 {
		t.Fatal("identical weapons were not tracked separately")
	}
	tr.click(b, false, false, now)
	tr.cancelMove()
	if tr.moving() || tr.findMark(b) != nil {
		t.Fatal("interrupted pickup left a stale binding")
	}
	tr.click(stack, true, false, now)
	resized := dest
	resized.W += 32
	tr.click(resized, false, false, now)
	if len(tr.marks) != 0 || tr.selected != nil || tr.focused() || len(tr.book.Find(1).Entries) != 3 {
		t.Fatal("resize should discard only the current layout")
	}
}

func TestAutoSwitchOfferConsumedOnce(t *testing.T) {
	tr, raw, now := eventTracker(t)
	tr.auto = true
	stack, a, b := eventSlot(0), eventSlot(1), eventSlot(2)
	tr.bind(eventStack("Divine Orb", 10), stack, now)
	tr.observeOffer(raw, now)
	plain, _, _ := strings.Cut(raw, "Note:")
	tr.copyWeapon(plain, a, now)
	tr.copyWeapon(plain, b, now)
	autoSpend(t, tr, stack, now, b, a)
	if !tr.book.Find(1).BaseEstimated || tr.book.Find(1).Base != 26*ledger.Scale || !tr.book.Find(2).BaseUnknown {
		t.Fatal("one seller listing billed more than once", tr.book.Items)
	}
}

func TestAutoSwitchPanel(t *testing.T) {
	old := screen
	defer func() { screen = old }()
	tr, raw, now := eventTracker(t)
	tr.auto = true
	screen = panelState{tracker: tr, trackingPage: true, goal: defaultGoal}
	snap := func(name string, overlay bool) {
		t.Helper()
		for _, b := range tr.buttons() {
			if got := hitTest(sidebarWidth+b.x+b.w/2, b.y+b.h/2); got != b.id {
				t.Fatalf("%s got %s want %s", name, got, b.id)
			}
		}
		img := render(1, false, "")
		if overlay {
			screen.bindingInfo = true
			img = render(1, true, "")
			screen.bindingInfo = false
		}
		if os.Getenv("TRACKER_PREVIEWS") == "1" {
			savePNG(t, "dist/craft-lab/"+name+".png", img)
		}
	}
	stack := eventSlot(8)
	tr.bind(eventStack("Divine Orb", 20), stack, now)
	snap("auto-start", false)
	snap("auto-stack", true)
	var passes []gameSlot
	for j, name := range []string{"Tempest Thirst", "Storm Edge", "Havoc Bite", "Carrion Edge", "Storm Blade", "Dusk Razor", "Rift Roar"} {
		s := strings.NewReplacer("Tempest Thirst", name, "26 divine", fmt.Sprintf("%d divine", j+1)).Replace(raw)
		tr.copyWeapon(s, eventSlot(j), now)
		passes = append(passes, eventSlot(j))
	}
	if len(tr.book.Items) != 0 {
		t.Fatal("previews billed before any usage")
	}
	autoSpend(t, tr, stack, now, append(passes, eventSlot(0), eventSlot(2), eventSlot(0))...)
	if len(tr.book.Items) != 7 || len(tr.book.Find(1).Entries) != 3 || len(tr.book.Find(3).Entries) != 2 {
		t.Fatal("long series misrouted")
	}
	snap("auto-list", false)
	tr.action("marks")
	snap("auto-marks", false)
	tr.action("next")
	snap("auto-marks2", false)
	tr.action("manual")
	if tr.auto || tr.focused() || len(tr.marks) != 1 || tr.findMark(stack) == nil || tr.offset != 0 {
		t.Fatal("manual switch retained targets or lost stack")
	}
	tr.action("auto")
	if !tr.auto || tr.focused() || tr.findMark(stack) == nil {
		t.Fatal("auto switch retained focus or lost stack")
	}
}
