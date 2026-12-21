package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAutoStartWithoutRegisteredWeapons(t *testing.T) {
	tr, raw, now := eventTracker(t)
	stack := eventSlot(8)
	tr.bind(eventStack("Divine Orb", 10), stack, now)
	tr.click(stack, true, true, now)
	if len(tr.book.Items) != 0 {
		t.Fatal("selecting a currency created a craft")
	}
	for j := range 7 {
		at := now.Add(time.Duration(j) * time.Second)
		tr.click(eventSlot(j), false, true, at)
		if len(tr.book.Items) != j+1 || tr.findMark(stack).left != 9-j {
			t.Fatal("shift chain", j, tr.book.Items)
		}
		i := tr.book.Items[j]
		if i.Name != unlabelled || !i.BaseUnknown || len(i.Entries) != 1 || i.Entries[0].Name != "Divine Orb" || !i.Entries[0].At.Equal(at) {
			t.Fatal(i)
		}
	}
	tr.click(eventSlot(1), false, false, now.Add(8*time.Second))
	if tr.findMark(stack).left != 2 || len(tr.book.Items) != 7 || len(tr.book.Find(2).Entries) != 2 {
		t.Fatal("wrong weapon charged")
	}
	after := now.Add(15 * time.Second)
	if receipt := tr.copyWeapon(raw, eventSlot(1), after); !strings.Contains(receipt, "#2") {
		t.Fatal(receipt)
	}
	i := tr.book.Find(2)
	if i.Snapshot != raw || i.Stale || !strings.Contains(i.Name, "Tempest Thirst") || !i.CapturedAt.Equal(after) || !i.BaseUnknown || tr.book.Find(1).Snapshot != "" {
		t.Fatal(i)
	}
	if !strings.HasSuffix(lastUse(i), now.Add(8*time.Second).Local().Format("15:04:05")) {
		t.Fatal("the last expense time was lost")
	}
	tr.click(stack, true, false, after)
	tr.click(eventSlot(1), false, false, after)
	if !tr.book.Find(2).Stale {
		t.Fatal("an old roll passed as final")
	}
	second := strings.Replace(raw, "36(34-51)", "39(34-51)", 1)
	tr.copyWeapon(second, eventSlot(1), after.Add(time.Second))
	if i = tr.book.Find(2); i.Snapshot != second || i.Stale || !strings.Contains(i.Name, "Tempest Thirst") {
		t.Fatal(i)
	}
	tr.toggle(2)
	tr.click(stack, true, false, after)
	tr.click(eventSlot(1), false, false, after)
	if !tr.book.Find(2).Done || len(tr.book.Find(2).Entries) != 3 || tr.book.Find(2).Snapshot != second || len(tr.book.Items) != 8 || tr.findMark(eventSlot(1)).id != 8 {
		t.Fatal("closed weapon charged again")
	}
}

func TestAutoStartWithBaseAndKnownPrice(t *testing.T) {
	tr, raw, now := eventTracker(t)
	stack := eventSlot(6)
	tr.bind(eventStack("Divine Orb", 5), stack, now)
	for j := 0; j < 5; j++ {
		text := strings.NewReplacer("Tempest Thirst", fmt.Sprintf("Sword %d", j), "26 divine", fmt.Sprintf("%d divine", j+1)).Replace(raw)
		tr.observeOffer(text, now)
		tr.copyWeapon(text, eventSlot(j), now)
		if len(tr.book.Items) != j {
			t.Fatal("checking prices started a craft")
		}
		tr.click(stack, true, false, now)
		tr.click(eventSlot(5-j), false, false, now)
		item := tr.book.Find(tr.book.Active)
		if item.Base != int64(j+1)*1000000 || !item.BaseEstimated || item.Snapshot != "" || item.Total() != int64(j+2)*1000000 {
			t.Fatal(item)
		}
	}
	if tr.selected != nil || tr.findMark(stack).left != 0 {
		t.Fatal("overdrew stack")
	}
}

func TestUnmatchedResultIsNotStored(t *testing.T) {
	tr, raw, now := eventTracker(t)
	tr.bind(eventStack("Divine Orb", 5), eventSlot(6), now)
	tr.click(eventSlot(6), true, false, now)
	tr.click(eventSlot(0), false, false, now)
	for _, s := range []string{"not an item", eventStack("Divine Orb", 5), strings.Repeat("x", 70000)} {
		tr.copyWeapon(s, eventSlot(0), now)
	}
	tr.copyWeapon(raw, eventSlot(1), now)
	if len(tr.book.Items) != 1 || tr.book.Find(1).Snapshot != "" {
		t.Fatal("unrelated copy attributed to weapon")
	}
}
