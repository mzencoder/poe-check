package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestIdentityPickAndPause(t *testing.T) {
	old := screen
	defer func() { screen = old }()
	tr, raw, _ := eventTracker(t)
	now := time.Now()
	screen = panelState{goal: defaultGoal, tracker: tr, trackingPage: true}
	stack := eventSlot(8)
	tr.bind(eventStack("Divine Orb", 20), stack, now)
	for j := 1; j <= 6; j++ {
		start := now.Add(-time.Duration(7-j) * time.Hour)
		tr.prepareWeapon(raw, "Tempest Thirst · Holy Longsword", eventSlot(j))
		if j == 6 {
			tr.bind(eventStack("Divine Orb", 20), stack, start)
		}
		for n := 0; n < j; n++ {
			tr.click(stack, true, false, start)
			tr.click(eventSlot(j), false, false, start)
		}
		if j == 6 {
			tr.bind(eventStack("Divine Orb", 20), stack, start)
		}
	}
	tr.copyWeapon(raw, eventSlot(2), now)
	if tr.choice == nil || tr.page != "choose" || len(tr.choice.candidates) != 6 || tr.pageCount() != 2 {
		t.Fatalf("expected ambiguity, got %+v", tr.choice)
	}
	if got := hitTest(sidebarWidth+43, 185); got != "pick/1" {
		t.Fatal(got)
	}
	if os.Getenv("TRACKER_PREVIEWS") == "1" {
		savePNG(t, "dist/craft-lab/choices.png", render(1, false, ""))
	}
	tr.click(stack, true, false, now)
	tr.click(eventSlot(1), false, false, now)
	if tr.findMark(stack).left != 20 {
		t.Fatal("unresolved selection consumed a resource")
	}
	tr.action("next")
	tr.action(hitTest(sidebarWidth+43, 185))
	if tr.choice != nil || tr.focus.id != 6 || tr.page != "" {
		t.Fatal("could not select on page two")
	}
	tr.click(stack, true, false, now)
	tr.click(eventSlot(0), false, false, now)
	if tr.book.Find(6).Total() != 33_000_000 || tr.book.Find(1).Total() != 27_000_000 {
		t.Fatal("charged wrong weapon after selecting")
	}
	if os.Getenv("TRACKER_PREVIEWS") == "1" {
		savePNG(t, "dist/craft-lab/selected.png", render(1, false, ""))
	}
	tr.copyWeapon(raw, eventSlot(1), now)
	tr.action("pick/0")
	if tr.focus.base == nil || len(tr.book.Items) != 6 {
		t.Fatal("new craft started before first expense")
	}
	tr.click(stack, true, false, now)
	tr.click(eventSlot(1), false, false, now)
	if len(tr.book.Items) != 7 || tr.focus.id != 7 {
		t.Fatal("explicit new craft lost")
	}
}

func TestCaptureAnonymousBatchAfterMoving(t *testing.T) {
	tr, raw, now := eventTracker(t)
	stack := eventSlot(6)
	tr.bind(eventStack("Divine Orb", 10), stack, now)
	tr.copyWeapon(raw, eventSlot(1), now)
	tr.click(stack, true, false, now)
	tr.click(eventSlot(2), false, false, now)
	tr.copyWeapon(raw, eventSlot(3), now)
	tr.clearWeapon()
	tr.click(stack, true, false, now)
	tr.click(eventSlot(1), false, false, now)
	if i := tr.book.Find(2); i == nil || !i.Temporary {
		t.Fatal(i)
	}
	tr.copyWeapon(raw, eventSlot(1), now)
	if len(tr.book.Items) != 1 || tr.focus.id != 1 || tr.book.Find(1).Total() != 28_000_000 {
		t.Fatal(tr.book.Items)
	}
	tr.copyWeapon(raw, eventSlot(4), now)
	if len(tr.book.Items) != 1 || tr.book.Find(1).Total() != 28_000_000 {
		t.Fatal("duplicate expense after copy")
	}
}

func TestRejectMismatchedIdentities(t *testing.T) {
	_, raw, _ := eventTracker(t)
	base := parseIdentity(raw)
	for _, edit := range [][2]string{{"Holy Longsword", "Other Longsword"}, {"Item Level: 81", "Item Level: 80"}, {"Two Hand Swords", "Bows"}, {"137(123-143)", "138(123-143)"}, {"Tempest Thirst", "Storm Edge"}} {
		other := parseIdentity(strings.Replace(raw, edit[0], edit[1], 1))
		if rank := identityMatch(base, other); rank != different {
			t.Errorf("%v incorrectly matched as %d", edit, rank)
		}
	}
	for i := 1; i < 12; i++ {
		next := strings.NewReplacer("36(34-51)", fmt.Sprintf("%d(34-51)", 36+i), "36% increased Physical Damage (rune)", "40% increased Physical Damage (rune)").Replace(raw)
		if rank := identityMatch(base, parseIdentity(next)); rank != sameAffixes {
			t.Errorf("different roll %d -> %d", i, rank)
		}
	}
}
