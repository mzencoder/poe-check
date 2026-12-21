package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mzencoder/poe-check/internal/ledger"
)

func historyUse(t *testing.T, tr *tracker, stack, target gameSlot, at time.Time) int64 {
	t.Helper()
	source := tr.findMark(stack)
	if source == nil || source.left < 1 {
		t.Fatal("missing currency stack", stack)
	}
	left := source.left
	tr.click(stack, true, false, at)
	tr.click(target, false, false, at)
	if tr.findMark(stack).left != left-1 || tr.focus.id == 0 || tr.focus.base != nil || tr.choice != nil {
		t.Fatalf("expense did not reach a selected weapon: %+v, %s", tr.focus, tr.status)
	}
	return tr.focus.id
}

func TestIdentityHistoryPromotionAndRestart(t *testing.T) {
	const stats = "\n--------\nPhysical Damage: 144-288 (augmented)\nAttacks per Second: 1.50\n--------\nItem Level: 80\n--------\n"
	const prefix = "{ Prefix Modifier \"Heavy\" (Tier: 8) — Physical }\n44(40-49)% increased Physical Damage"
	const magic = "Item Class: Bows\nRarity: Magic\nHeavy Great Bow" + stats + prefix + "\n--------\nNote: ~b/o 5 divine"
	const rare = "Item Class: Bows\nRarity: Rare\nWind Song\nGreat Bow" + stats + prefix +
		"\n{ Suffix Modifier \"of the Falcon\" (Tier: 5) }\n+18(17-20) to Dexterity"
	path := filepath.Join(t.TempDir(), "crafts.json")
	restart := func() *tracker {
		book, err := ledger.New(path)
		if err != nil {
			t.Fatal(err)
		}
		return &tracker{book: book, enabled: true}
	}
	now := time.Unix(1800000000, 0).UTC()
	tr := restart()
	tr.bind(eventStack("Regal Orb", 2), eventSlot(0), now)
	tr.copyWeapon(magic, eventSlot(1), now)
	if len(tr.book.Items) != 0 || tr.focus.base == nil || tr.focus.base.raw != magic || tr.focus.id != 0 {
		t.Fatal("copying the magic base should only preview it")
	}
	id := historyUse(t, tr, eventSlot(0), eventSlot(6), now)
	item := tr.book.Find(id)
	if item == nil || item.Seed != magic || item.Base != 5*ledger.Scale || len(item.Entries) != 1 || item.Entries[0].Name != "Regal Orb" {
		t.Fatalf("lost original base or first cost: %+v", item)
	}

	// No final copy was made before restart. A Regal changes the name,
	// and the weapon has moved again, so only the saved magic copy helps.
	tr = restart()
	now = now.Add(time.Hour)
	tr.copyWeapon(rare, eventSlot(4), now)
	item = tr.book.Find(id)
	if tr.focus.id != id || tr.choice != nil || item == nil || item.Name != "Wind Song · Great Bow" ||
		item.Seed != magic || item.Snapshot != rare || item.Stale || !item.CapturedAt.Equal(now) || item.Entries[0].Unconfirmed {
		t.Fatalf("failed to recognize promoted weapon: %+v, %s", item, tr.status)
	}
	const alias = "Лук для босса"
	if err := tr.book.Edit(id, alias, 4*ledger.Scale); err != nil {
		t.Fatal(err)
	}
	tr.bind(eventStack("Divine Orb", 2), eventSlot(2), now)
	if historyUse(t, tr, eventSlot(2), eventSlot(5), now) != id || !tr.book.Find(id).Stale {
		t.Fatal("Divine Orb did not mark the same snapshot stale")
	}
	rerolled := strings.NewReplacer("44(40-49)", "49(40-49)", "144-288", "149-298", "+18(", "+19(").Replace(rare)
	tr = restart()
	now = now.Add(time.Hour)
	tr.copyWeapon(rerolled, eventSlot(7), now)
	item = tr.book.Find(id)
	if tr.focus.id != id || len(tr.book.Items) != 1 || item == nil || item.Name != alias || item.Stale || item.Snapshot != rerolled ||
		len(item.Entries) != 2 || item.Total() != 5*ledger.Scale || item.Entries[1].Name != "Divine Orb" || item.Entries[1].Unconfirmed {
		t.Fatalf("lost the saved alias, edited cost or previous expenses: %+v", item)
	}
}

func TestIdentityHistorySwapWeapons(t *testing.T) {
	tr, first, now := eventTracker(t)
	second := strings.Replace(first, "Tempest Thirst", "Tempest Song", 1)
	third := strings.Replace(first, "137(123-143)", "138(123-143)", 1)
	third = strings.Replace(third, "Fire Damage: 137-197", "Fire Damage: 138-197", 1)
	stack := eventSlot(8)
	tr.bind(eventStack("Divine Orb", 10), stack, now)
	var ids [3]int64
	for i, raw := range []string{first, second, third} {
		// Copy all three at the same spot. The third is distinguishable
		// from the first only by its fractured fire damage.
		tr.copyWeapon(raw, eventSlot(1), now)
		if tr.focus.base == nil || tr.focus.id != 0 || tr.choice != nil || len(tr.book.Items) != i {
			t.Fatalf("unexpected selection for copy %d: %+v", i, tr.focus)
		}
		ids[i] = historyUse(t, tr, stack, eventSlot(i+2), now)
		if len(tr.book.Items) != i+1 {
			t.Fatal("merged different weapons")
		}
	}
	tr.copyWeapon(first, eventSlot(3), now)
	if tr.focus.id != ids[0] {
		t.Fatal("location took priority over the weapon")
	}
	tr.click(stack, true, false, now)
	tr.click(eventSlot(4), false, true, now)
	tr.click(eventSlot(6), false, true, now)
	if tr.selected == nil || len(tr.book.Find(ids[0]).Entries) != 3 {
		t.Fatal("a shifted series was split by target coordinates")
	}
	tr.copyWeapon(second, eventSlot(2), now)
	tr.click(eventSlot(1), false, false, now)
	if tr.focus.id != ids[1] || len(tr.book.Find(ids[1]).Entries) != 1 || tr.findMark(stack).left != 5 {
		t.Fatal("weapon switch carried an earlier Shift selection across copies")
	}
	if historyUse(t, tr, stack, eventSlot(3), now) != ids[1] {
		t.Fatal("expense went to the previous weapon")
	}
	tr.copyWeapon(third, eventSlot(2), now)
	if tr.focus.id != ids[2] || len(tr.book.Items) != 3 {
		t.Fatal("failed to return to the third weapon")
	}
	for i, count := range []int{3, 2, 1} {
		item := tr.book.Find(ids[i])
		if len(item.Entries) != count || item.Total() != int64(26+count)*ledger.Scale {
			t.Errorf("incorrect total for weapon %d: %+v", ids[i], item)
		}
	}
}

func TestIdentityHistoryIdenticalWeaponsRequireChoice(t *testing.T) {
	tr, raw, now := eventTracker(t)
	a, b, stack := eventSlot(1), eventSlot(2), eventSlot(3)
	tr.bind(raw, a, now)
	first := tr.book.Active
	tr.bind(raw, b, now)
	second := tr.book.Active
	tr.bind(eventStack("Divine Orb", 5), stack, now)
	tr.copyWeapon(raw, b, now)
	if tr.choice == nil || len(tr.choice.candidates) != 2 || !slices.Contains(tr.choice.candidates, first) ||
		!slices.Contains(tr.choice.candidates, second) {
		t.Fatalf("position or active ID decided an ambiguous match: %+v", tr.choice)
	}
	tr.chooseWeapon(999)
	tr.click(stack, true, false, now)
	tr.click(a, false, false, now)
	if tr.choice == nil || tr.findMark(stack).left != 5 || len(tr.book.Find(first).Entries)+len(tr.book.Find(second).Entries) != 0 {
		t.Fatal("spent before a valid choice")
	}
	tr.chooseWeapon(first)
	if tr.choice != nil || tr.focus.id != first || historyUse(t, tr, stack, b, now) != first ||
		len(tr.book.Find(first).Entries) != 1 || len(tr.book.Find(second).Entries) != 0 {
		t.Fatal("choice did not override the previous position")
	}
	tr.copyWeapon(raw, a, now)
	if tr.choice == nil {
		t.Fatal("previous selection must not break the next tie")
	}
	tr.chooseWeapon(0)
	if tr.choice != nil || tr.focus.base == nil || len(tr.book.Items) != 2 {
		t.Fatal("choosing a new copy billed it before the first expense")
	}
	if id := historyUse(t, tr, stack, a, now); id == first || id == second || len(tr.book.Items) != 3 {
		t.Fatal("choosing a new copy merged it into history")
	}
}

func TestIdentityHistoryFinishedWeapon(t *testing.T) {
	tr, raw, now := eventTracker(t)
	stack := eventSlot(0)
	tr.bind(eventStack("Divine Orb", 5), stack, now)
	tr.copyWeapon(raw, eventSlot(1), now)
	id := historyUse(t, tr, stack, eventSlot(2), now)
	tr.toggle(id)
	if !tr.book.Find(id).Done || tr.focused() {
		t.Fatal("closing the weapon should also remove its selection")
	}
	tr.copyWeapon(raw, eventSlot(2), now)
	if tr.choice != nil || tr.focus.base == nil || tr.focus.id != 0 {
		t.Fatal("a closed weapon was silently selected")
	}
	if historyUse(t, tr, stack, eventSlot(1), now) == id {
		t.Fatal("new expense charged to closed weapon")
	}
	old := tr.book.Find(id)
	if old == nil || !old.Done || len(old.Entries) != 1 || old.Total() != 27*ledger.Scale || len(tr.book.Items) != 2 {
		t.Fatalf("closed history changed: %+v", old)
	}
}

func TestIdentityHistoryRecoverAnonymousCosts(t *testing.T) {
	tr, raw, now := eventTracker(t)
	stack, before, after := eventSlot(0), eventSlot(2), eventSlot(5)
	tr.bind(eventStack("Divine Orb", 5), stack, now)
	tr.copyWeapon(raw, before, now)
	id := historyUse(t, tr, stack, before, now)
	tr.copyWeapon(raw, before, now)
	tr.clearWeapon()

	// A click on a moved item might precede the next copy. Keep it
	// separate until we learn which weapon is under the cursor.
	now = now.Add(time.Minute)
	tr.click(stack, true, false, now)
	tr.click(after, false, false, now)
	tmp := tr.book.Active
	if tmp == id || !tr.book.Find(tmp).Temporary || len(tr.book.Find(id).Entries) != 1 {
		t.Fatal("an anonymous click was charged to an existing weapon")
	}
	rerolled := strings.Replace(raw, "36(34-51)", "39(34-51)", 1)
	tr.copyWeapon(rerolled, after, now)
	tr.copyWeapon(rerolled, before, now)
	item := tr.book.Find(id)
	if tr.focus.id != id || len(tr.book.Items) != 1 || tr.book.Find(tmp) != nil || item == nil ||
		item.Snapshot != rerolled || len(item.Entries) != 2 || !item.Entries[1].At.Equal(now) ||
		item.Entries[1].Unconfirmed || item.Total() != 28*ledger.Scale || tr.findMark(stack).left != 3 {
		t.Fatalf("anonymous expense lost or counted twice: %+v", item)
	}
}
