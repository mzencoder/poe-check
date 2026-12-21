package ledger

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, path string) *Book {
	t.Helper()
	b, err := New(path)
	must(t, err)
	return b
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return data
}

func TestItemsKeepCreationOrderAndActiveID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "items.json")
	b := open(t, path)
	if len(b.Items) != 0 || b.Active != 0 || b.Find(0) != nil {
		t.Fatal(b)
	}
	var ids []int64
	for i := 0; i < 12; i++ {
		must(t, b.Add("Одинаковый меч", int64(i)*Scale))
		ids = append(ids, b.Active)
	}
	must(t, b.Select(ids[1]))
	must(t, b.Spend(ids[1], Entry{Name: "Divine Orb", Quantity: 2, Unit: Scale}))
	b = open(t, path)
	if b.Active != ids[1] || len(b.Items) != len(ids) {
		t.Fatal(b)
	}
	for i, item := range b.Items {
		if item.ID != ids[i] || item.ID <= 0 || i > 0 && item.ID <= ids[i-1] {
			t.Fatalf("unexpected IDs: %v", b.Items)
		}
		want := int64(i) * Scale
		if i == 1 {
			want += 2 * Scale
		}
		if b.Find(item.ID).Total() != want {
			t.Fatal(item)
		}
	}
	must(t, b.Add("Одинаковый меч", 0))
	if b.Active <= ids[len(ids)-1] {
		t.Fatal(b.Active)
	}
}

func TestHistoryAndSingleRemoval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	must(t, b.AddBase("Меч", 2*Scale, false, true))
	id := b.Active
	at := time.Date(2026, 12, 19, 20, 1, 15, 123, time.FixedZone("MSK", 3*3600))
	must(t, b.Spend(id, Entry{Name: "Whetstone", Quantity: 20, Unit: 6225, At: at, Estimated: true}))
	must(t, b.Spend(id, Entry{Name: "Whetstone", Quantity: 40, Unit: 7000}))
	must(t, b.Spend(id, Entry{Name: "Whetstone", Quantity: 1, Unit: 5000}))
	b = open(t, path)
	if i := b.Find(id); i.Total() != 2409500 || !i.BaseEstimated || !i.Entries[0].At.Equal(at) || i.Entries[2].At.IsZero() {
		t.Fatal(i)
	}
	must(t, b.RemoveEntry(id, 1))
	must(t, b.Edit(id, "Свой меч", 3*Scale))
	i := open(t, path).Find(id)
	if i.Name != "Свой меч" || i.Total() != 3129500 || i.BaseEstimated || i.BaseUnknown || len(i.Entries) != 2 ||
		i.Entries[0].Unit != 6225 || !i.Entries[0].Estimated || i.Entries[1].Unit != 5000 || i.Entries[1].Estimated {
		t.Fatal(i)
	}
}

func TestDoneItemsStayReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	must(t, b.Add("Bow", 0))
	id := b.Active
	e := Entry{Name: "Divine", Quantity: 1, Unit: Scale}
	must(t, b.Spend(id, e))
	must(t, b.SetDone(id, true))
	if b.Active != id {
		t.Fatal(b.Active)
	}
	must(t, b.Add("Other", 0))
	must(t, b.Select(id))
	b = open(t, path)
	before := read(t, path)
	for _, err := range []error{b.Spend(id, e), b.Edit(id, "Edited", 5), b.RemoveEntry(id, 0)} {
		if !errors.Is(err, ErrDone) {
			t.Fatal(err)
		}
	}
	if b.Active != id || !b.Find(id).Done || b.Find(id).Total() != Scale || !bytes.Equal(before, read(t, path)) {
		t.Fatal(b)
	}
	must(t, b.SetDone(id, false))
	must(t, b.Spend(id, e))
	if i := open(t, path).Find(id); i.Done || i.Total() != 2*Scale {
		t.Fatal(i)
	}
}

func TestResolveOnlyPendingOpenEntriesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	const name = "Iron Rune"
	for j := 0; j < 3; j++ {
		must(t, b.AddBase("Bow", 0, true, false))
		must(t, b.Spend(b.Active, Entry{Name: name, Quantity: 2, Pending: true}))
		must(t, b.Spend(b.Active, Entry{Name: name, Quantity: 1, Unit: 0}))
		must(t, b.Spend(b.Active, Entry{Name: name, Quantity: 1, Unit: 678, Estimated: true}))
		must(t, b.Spend(b.Active, Entry{Name: "Other", Quantity: 1, Pending: true}))
	}
	id := b.Active
	must(t, b.SetDone(id, true))
	b = open(t, path)
	at := b.Items[0].Entries[0].At
	before := read(t, path)
	must(t, b.Resolve(map[string]int64{"iron rune": 100, name: 0, "Other": -100}))
	if !bytes.Equal(before, read(t, path)) {
		t.Fatal("nonpositive or unmatched quote changed the file")
	}
	must(t, b.Resolve(map[string]int64{name: 123}))
	must(t, b.Resolve(map[string]int64{name: 456}))
	b = open(t, path)
	if b.Active != id || !b.Items[0].Entries[0].At.Equal(at) {
		t.Fatal(b)
	}
	for _, i := range b.Items {
		e := i.Entries
		if !i.BaseUnknown || e[1].Unit != 0 || e[1].Estimated || e[2].Unit != 678 || !e[3].Pending {
			t.Fatal(i)
		}
		if i.ID == id {
			if i.Total() != 678 || !e[0].Pending || e[0].Estimated {
				t.Fatal(i)
			}
		} else if i.Total() != 924 || e[0].Pending || !e[0].Estimated || e[0].Unit != 123 {
			t.Fatal(i)
		}
	}
	must(t, b.SetDone(id, false))
	must(t, b.Resolve(map[string]int64{name: 456}))
	must(t, b.Edit(id, "Bow", 0))
	if i := open(t, path).Find(id); i.Total() != 1590 || i.BaseEstimated || i.BaseUnknown {
		t.Fatal(i)
	}
}

func TestInvalidAmountsAndOverflowRollback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	must(t, b.Add("A", 0))
	must(t, b.Spend(b.Active, Entry{Name: "Rune", Quantity: 1, Pending: true}))
	must(t, b.Add("B", math.MaxInt64-1))
	id := b.Active
	must(t, b.Spend(id, Entry{Name: "Rune", Quantity: 1, Unit: 1}))
	must(t, b.Spend(id, Entry{Name: "Rune", Quantity: 1, Pending: true}))
	before := read(t, path)
	for _, err := range []error{
		b.Resolve(map[string]int64{"Rune": 1}),
		b.Spend(id, Entry{Name: "Rune", Quantity: 1, Unit: 1}),
		b.Spend(b.Items[0].ID, Entry{Name: "Rune", Quantity: 2, Unit: math.MaxInt64}),
		b.Edit(id, "Edited", math.MaxInt64),
	} {
		if !errors.Is(err, ErrOverflow) {
			t.Fatal(err)
		}
	}
	for _, err := range []error{
		b.Add(" ", 0), b.Add("D", -1), b.Edit(id, "B", -1),
		b.Spend(id, Entry{Name: "Rune", Quantity: 0}),
		b.Spend(id, Entry{Name: "Rune", Quantity: -1, Unit: 1}),
		b.Spend(id, Entry{Name: "Rune", Quantity: 1, Unit: -1}),
		b.Spend(id, Entry{Name: "", Quantity: 1}),
		b.Select(0), b.SetDone(999, true), b.RemoveEntry(id, -1), b.RemoveEntry(id, 2),
	} {
		if err == nil {
			t.Fatal("accepted invalid change")
		}
	}
	if !bytes.Equal(before, read(t, path)) || len(b.Items) != 2 || b.Active != id ||
		!b.Items[0].Entries[0].Pending || b.Find(id).Total() != math.MaxInt64 || b.Find(id).Name != "B" {
		t.Fatal(b)
	}
}

func TestRejectCorruptFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	for _, invalid := range []string{
		"", "{", "null", "{}", `{"version":2,"items":[],"active":0}`,
		`{"version":1,"items":[],"active":0}{}`,
		`{"version":1,"items":[],"active":7}`,
		`{"version":1,"items":[{"id":1,"name":"X"},{"id":1,"name":"Y"}],"active":1}`,
		`{"version":1,"items":[{"id":1,"name":"X","base":-1}],"active":1}`,
		`{"version":1,"items":[{"id":1,"name":"X","entries":[{"name":"Y","quantity":1}]}],"active":1}`,
	} {
		must(t, os.WriteFile(path, []byte(invalid), 0600))
		if b, err := New(path); err == nil || b != nil || string(read(t, path)) != invalid {
			t.Fatalf("accepted or rewrote %q", invalid)
		}
	}
}

func TestStaleOrFailedWriteDoesNotPublishChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "items.json")
	b := open(t, path)
	must(t, b.Add("A", 5))
	must(t, b.Spend(b.Active, Entry{Name: "A", Quantity: 1, Unit: 2}))
	must(t, b.Spend(b.Active, Entry{Name: "B", Quantity: 1, Unit: 3}))
	other := open(t, path)
	must(t, other.Add("B", 1))
	if err := b.Add("stale", 1); !errors.Is(err, ErrChanged) || len(b.Items) != 1 || open(t, path).Items[1].Name != "B" {
		t.Fatalf("overwrote a newer book: %v", err)
	}
	must(t, os.WriteFile(path, []byte("{"), 0600))
	if err := b.RemoveEntry(b.Active, 0); !errors.Is(err, ErrChanged) || string(read(t, path)) != "{" ||
		b.Items[0].Entries[0].Name != "A" || b.Items[0].Total() != 10 {
		t.Fatalf("did not roll back removal: %v", err)
	}
	files, err := os.ReadDir(dir)
	must(t, err)
	if len(files) != 1 {
		t.Fatal(files)
	}
	// Force the first save to fail on all platforms, even as root.
	parent := filepath.Join(dir, "missing")
	newBook := open(t, filepath.Join(parent, "items.json"))
	must(t, os.WriteFile(parent, []byte("file"), 0600))
	if err := newBook.Add("A", 0); err == nil || len(newBook.Items) != 0 || newBook.Active != 0 {
		t.Fatal(newBook)
	}
}

func TestStartIsAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	must(t, b.Add("Existing", Scale))
	previous := b.Active
	before := read(t, path)
	for _, e := range []Entry{
		{Name: "Bad quantity", Quantity: 0},
		{Name: "Too expensive", Quantity: 1, Unit: math.MaxInt64},
	} {
		if err := b.Start("Sword", Scale, false, false, e); err == nil ||
			b.Active != previous || len(b.Items) != 1 || !bytes.Equal(before, read(t, path)) {
			t.Fatalf("failed initial expense left a new item: %v, %+v", err, b.Items)
		}
	}
	e := Entry{Name: " Divine Orb ", Quantity: 1, Unit: Scale}
	must(t, b.Start(" Sword ", 26*Scale, false, true, e))
	b = open(t, path)
	i := b.Find(b.Active)
	if len(b.Items) != 2 || b.Active == previous || i.Name != "Sword" || !i.BaseEstimated ||
		i.Total() != 27*Scale || len(i.Entries) != 1 || i.Entries[0].Name != "Divine Orb" ||
		i.Entries[0].At.IsZero() || i.Stale {
		t.Fatal(i)
	}
	other := open(t, path)
	must(t, other.Add("Other item", 0))
	before = read(t, path)
	if err := b.Start("Another sword", 0, true, false, e); !errors.Is(err, ErrChanged) ||
		b.Active != i.ID || len(b.Items) != 2 || !bytes.Equal(before, read(t, path)) {
		t.Fatalf("stale writer published a partial purchase: %v, %+v", err, b.Items)
	}
}

func TestSnapshotTracksExpensesNotPrices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	first := time.Date(2026, 12, 20, 0, 0, 0, 123, time.UTC)
	must(t, b.Start("New base", 0, true, false, Entry{Name: "Rune", Quantity: 1, Pending: true, At: first}))
	id := b.Active
	const raw = "  Item Class: Bows\r\nRarity: Rare\r\nБуря\r\n"
	at := first.Add(time.Minute)
	must(t, b.Capture(id, raw, at, " Буря "))
	must(t, b.EstimateBase(id, Scale))
	must(t, b.Resolve(map[string]int64{"Rune": 6225}))
	b = open(t, path)
	i := b.Find(id)
	if i.Stale || i.Snapshot != raw || i.Name != "Буря" || !i.CapturedAt.Equal(at) ||
		!i.Entries[0].At.Equal(first) || i.Total() != Scale+6225 || !i.BaseEstimated {
		t.Fatal(i)
	}
	second := at.Add(time.Minute)
	must(t, b.Spend(id, Entry{Name: "Divine Orb", Quantity: 1, Unit: Scale, At: second}))
	b = open(t, path)
	if i := b.Find(id); !i.Stale || i.Snapshot != raw || !i.CapturedAt.Equal(at) {
		t.Fatal(i)
	}
	newRaw := raw + "Physical Damage: 123-456\r\n"
	later := second.Add(time.Hour)
	must(t, b.Capture(id, newRaw, later, ""))
	i = b.Find(id)
	if i.Stale || i.Snapshot != newRaw || !i.CapturedAt.Equal(later) || i.Name != "Буря" ||
		len(i.Entries) != 2 || !i.Entries[len(i.Entries)-1].At.Equal(second) {
		t.Fatal(i)
	}
	if err := b.RemoveEntry(id, 2); !errors.Is(err, ErrNotFound) || b.Find(id).Stale {
		t.Fatal("invalid removal changed snapshot")
	}
	must(t, b.RemoveEntry(id, 1))
	b = open(t, path)
	i = b.Find(id)
	if !i.Stale || i.Snapshot != newRaw || !i.CapturedAt.Equal(later) || len(i.Entries) != 1 || !i.Entries[0].At.Equal(first) {
		t.Fatal(i)
	}
	must(t, b.SetDone(id, true))
	if err := b.Capture(id, raw, later, "Renamed"); !errors.Is(err, ErrDone) || b.Find(id).Snapshot != newRaw {
		t.Fatal(err, b.Find(id))
	}
}

func TestLegacyJournalAndSnapshotLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	const legacy = `{"version":1,"active":7,"items":[{"id":7,"name":"Bow","base":100,
		"baseUnknown":false,"baseEstimated":false,"done":false,"entries":[{"name":"Orb",
		"quantity":1,"unit":15,"at":"2026-12-19T13:14:15Z","estimated":false,"pending":false}]}]}`
	must(t, os.WriteFile(path, []byte(legacy), 0600))
	b := open(t, path)
	if i := b.Find(7); i.Total() != 115 || i.Snapshot != "" || !i.CapturedAt.IsZero() || i.Stale {
		t.Fatal(i)
	}
	must(t, b.RemoveEntry(7, 0))
	if b.Find(7).Stale {
		t.Fatal("a missing snapshot cannot be stale")
	}
	// The limit applies to the UTF-8 bytes before JSON escaping.
	raw := strings.Repeat("Ж", 32768)
	must(t, b.Capture(7, raw, time.Time{}, ""))
	b = open(t, path)
	if i := b.Find(7); i.Snapshot != raw || i.CapturedAt.IsZero() || i.Name != "Bow" {
		t.Fatal("maximum size snapshot not preserved")
	}
	before := read(t, path)
	for _, invalid := range []string{"", " \n", "\xff", raw + "!"} {
		if err := b.Capture(7, invalid, time.Time{}, "Invalid"); !errors.Is(err, ErrInvalid) ||
			b.Find(7).Name != "Bow" || b.Find(7).Snapshot != raw || !bytes.Equal(before, read(t, path)) {
			t.Fatalf("invalid capture not rolled back: %v", err)
		}
	}
}

func TestIdentifyMovesOnlyUnconfirmedClicks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	at := time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC)
	when := func(min int) time.Time { return at.Add(time.Duration(min) * time.Minute) }
	// The first click is confirmed by a copy even though its price is unknown.
	must(t, b.StartTracked("Bow", Scale, false, false,
		Entry{Name: "Earlier", Quantity: 1, Pending: true, Unconfirmed: true, At: when(1)}, "source before"))
	from := b.Active
	must(t, b.Capture(from, "source after", when(2), ""))
	must(t, b.Spend(from, Entry{Name: "Iron Rune", Quantity: 2, Pending: true, Unconfirmed: true, At: when(3)}))
	must(t, b.Spend(from, Entry{Name: "Manual", Quantity: 1, Unit: 25, At: when(4)}))
	must(t, b.Spend(from, Entry{Name: "Unpriced", Quantity: 1, Pending: true, Unconfirmed: true, At: when(7)}))
	must(t, b.Resolve(map[string]int64{"Iron Rune": 100}))
	must(t, b.Register("Bow", 26*Scale, false, true, "target before"))
	to := b.Active
	must(t, b.Spend(to, Entry{Name: "Divine Orb", Quantity: 1, Unit: Scale, Unconfirmed: true, At: when(5)}))
	must(t, b.Spend(to, Entry{Name: "Last", Quantity: 1, Unit: 30, At: when(7)}))
	b = open(t, path)
	must(t, b.Identify(from, to, "target after", when(8), "New bow"))
	b = open(t, path)
	src, dst := b.Find(from), b.Find(to)
	if len(src.Entries) != 2 || src.Entries[0].Name != "Earlier" || !src.Entries[0].Pending || src.Entries[1].Name != "Manual" ||
		src.Total() != Scale+25 || src.Seed != "source before" || src.Snapshot != "source after" || !src.Stale {
		t.Fatal(src)
	}
	if dst.Name != "New bow" || dst.Base != 26*Scale || !dst.BaseEstimated || dst.Total() != 27*Scale+230 ||
		dst.Seed != "target before" || dst.Snapshot != "target after" || !dst.CapturedAt.Equal(when(8)) || dst.Stale || dst.Temporary ||
		len(dst.Entries) != 4 || !dst.Entries[0].Estimated || dst.Entries[0].Pending || !dst.Entries[3].Pending {
		t.Fatal(dst)
	}
	// Preserve the destination's original order on a timestamp tie.
	for j, name := range []string{"Iron Rune", "Divine Orb", "Last", "Unpriced"} {
		if e := dst.Entries[j]; e.Name != name || e.Unconfirmed || !e.At.Equal(when([]int{3, 5, 7, 7}[j])) {
			t.Fatal(j, e)
		}
	}
	// Re-identifying the same pair cannot move a charge twice.
	must(t, b.Identify(from, to, "target again", when(9), ""))
	if len(b.Find(to).Entries) != 4 || len(b.Find(from).Entries) != 2 || b.Find(to).Name != "New bow" {
		t.Fatal(b.Items)
	}
}

func TestIdentifyDiscardedIDNeverReusedAfterUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	const legacy = `{"version":1,"active":21,"items":[{"id":21,"name":"Bow","base":100,
		"entries":[{"name":"old","quantity":1,"unit":15,"at":"2026-12-19T13:14:15Z"}]}]}`
	must(t, os.WriteFile(path, []byte(legacy), 0600))
	b := open(t, path)
	e := Entry{Name: "Orb", Quantity: 1, Unit: 50, Unconfirmed: true}
	must(t, b.StartTracked("Unknown", 0, true, false, e, ""))
	removed := b.Active
	if removed <= 21 || !b.Find(removed).Temporary || b.Find(21).Entries[0].Unconfirmed {
		t.Fatal(b.Items)
	}
	b = open(t, path)
	must(t, b.Identify(removed, 21, "copy", time.Time{}, ""))
	b = open(t, path)
	if b.Active != 21 || len(b.Items) != 1 || b.Find(removed) != nil || b.Find(21).Total() != 165 {
		t.Fatal(b.Active, b.Items)
	}
	must(t, b.Add("Bow", 0))
	if b.Active <= removed {
		t.Fatalf("ID %d reused after removing %d", b.Active, removed)
	}
}

func TestIdentifyNewSameAndNoSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	e := Entry{Name: "Divine Orb", Quantity: 1, Unit: Scale, Unconfirmed: true}
	must(t, b.Identify(0, 0, "copied", time.Time{}, "New weapon"))
	first := b.Active
	if i := b.Find(first); i.Name != "New weapon" || !i.BaseUnknown || i.Temporary || i.Snapshot != "copied" || len(i.Entries) != 0 {
		t.Fatal(i)
	}
	must(t, b.StartTracked("Temporary", 0, true, false, e, ""))
	from := b.Active
	must(t, b.Identify(from, from, "same ID", time.Time{}, ""))
	if i := b.Find(from); i.Temporary || len(i.Entries) != 1 || i.Entries[0].Unconfirmed || i.Name != "Temporary" {
		t.Fatal(i)
	}
	must(t, b.Spend(from, e))
	must(t, b.Identify(from, 0, "new copy", time.Time{}, "Separate weapon"))
	b = open(t, path)
	newID := b.Active
	if newID <= from || len(b.Items) != 3 || b.Find(from).Total() != Scale || b.Find(first).Total() != 0 {
		t.Fatal(b.Active, b.Items)
	}
	if i := b.Find(newID); i.Snapshot != "new copy" || i.Total() != Scale || !i.BaseUnknown || i.Entries[0].Unconfirmed {
		t.Fatal(i)
	}
	must(t, b.Spend(newID, e))
	must(t, b.Identify(0, newID, "fresh", time.Time{}, "Updated"))
	if i := b.Find(newID); i.Name != "Updated" || i.Entries[1].Unconfirmed || i.Stale {
		t.Fatal(i)
	}
	must(t, b.StartTracked("Unidentified", 0, true, false, e, ""))
	temp := b.Active
	must(t, b.Identify(temp, 0, "another", time.Time{}, "Another weapon"))
	if b.Active <= temp || b.Find(temp) != nil || b.Find(b.Active).Total() != Scale || len(b.Items) != 4 {
		t.Fatal(b.Active, b.Items)
	}
}

func TestIdentifyRetainsMeaningfulSources(t *testing.T) {
	b := open(t, filepath.Join(t.TempDir(), "items.json"))
	must(t, b.Add("Target", 0))
	to := b.Active
	e := Entry{Name: "Orb", Quantity: 1, Unit: 500, Unconfirmed: true}
	for _, kind := range []string{"manual", "edited", "seeded", "paid", "free", "captured"} {
		switch kind {
		case "manual":
			must(t, b.Start("Manual", 0, true, false, e))
		case "edited":
			must(t, b.StartTracked("Unknown", 0, true, false, e, ""))
			must(t, b.Edit(b.Active, "My name", 0))
			if b.Find(b.Active).Temporary {
				t.Fatal("edit left a temporary item")
			}
		case "seeded":
			must(t, b.StartTracked("Known", 0, true, false, e, "original"))
		case "paid":
			must(t, b.StartTracked("Unknown", 0, true, false, e, ""))
			must(t, b.EstimateBase(b.Active, 100))
		case "free":
			must(t, b.StartTracked("Unknown", 0, false, false, e, ""))
		case "captured":
			must(t, b.StartTracked("Unknown", 0, true, false, e, ""))
			must(t, b.Capture(b.Active, "snapshot", time.Time{}, ""))
			must(t, b.Spend(b.Active, e))
		}
		from := b.Active
		must(t, b.Identify(from, to, "target", time.Time{}, ""))
		if b.Find(from) == nil || b.Active != from {
			t.Fatalf("lost %s source %d", kind, from)
		}
	}
	if b.Find(to).Total() != 3000 {
		t.Fatal(b.Items)
	}
}

func TestIdentifyRollsBackBothSides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	e := Entry{Name: "Orb", Quantity: 1, Unit: 1, Unconfirmed: true}
	must(t, b.Start("Target", 0, false, false, e))
	to := b.Active
	must(t, b.StartTracked("Source", 0, true, false, e, ""))
	from := b.Active
	check := func(want error, source, dest int64, raw string) {
		t.Helper()
		before := read(t, path)
		err := b.Identify(source, dest, raw, time.Time{}, "Changed")
		if !errors.Is(err, want) || !bytes.Equal(before, read(t, path)) || b.Active != from || len(b.Items) != 2 ||
			b.Find(from) == nil || !b.Find(from).Entries[0].Unconfirmed || b.Find(to).Name != "Target" ||
			len(b.Find(to).Entries) != 1 || !b.Find(to).Entries[0].Unconfirmed || b.Find(to).Snapshot != "" {
			t.Fatalf("wanted %v, got %v, items %+v", want, err, b.Items)
		}
	}
	check(ErrNotFound, from, 999, "copy")
	check(ErrNotFound, 999, 0, "copy")
	check(ErrInvalid, from, to, "")
	must(t, b.SetDone(from, true))
	check(ErrDone, from, to, "copy")
	must(t, b.SetDone(from, false))
	must(t, b.SetDone(to, true))
	check(ErrDone, from, to, "copy")
	must(t, b.SetDone(to, false))
	must(t, b.Edit(to, "Target", math.MaxInt64-1))
	check(ErrOverflow, from, to, "copy")
	must(t, b.Edit(to, "Target", 0))
	must(t, os.WriteFile(path, []byte("{"), 0600))
	check(ErrChanged, from, to, "copy")
	check(ErrChanged, from, 0, "copy")
}

func TestSeedSizeAndIDExhaustion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.json")
	b := open(t, path)
	seed := strings.Repeat("Ж", 32768)
	must(t, b.Register("Bow", 0, true, false, seed))
	b = open(t, path)
	if i := b.Find(b.Active); i.Seed != seed || i.Snapshot != "" || i.Temporary {
		t.Fatal("seed not preserved")
	}
	e := Entry{Name: "Orb", Quantity: 1, Unconfirmed: true}
	for _, err := range []error{
		b.StartTracked("Bow", 0, true, false, e, seed+"!"),
		b.Register("Bow", 0, true, false, "\xff"),
		b.Register("Bow", 0, true, false, seed+"!"),
	} {
		if !errors.Is(err, ErrInvalid) || len(b.Items) != 1 {
			t.Fatal(err)
		}
	}
	const exhausted = `{"version":1,"active":1,"lastID":9223372036854775807,"items":[{"id":1,"name":"Bow","entries":[]}]}`
	must(t, os.WriteFile(path, []byte(exhausted), 0600))
	b = open(t, path)
	if !errors.Is(b.Add("Bow", 0), ErrOverflow) || !errors.Is(b.Identify(0, 0, "raw", time.Time{}, "Bow"), ErrOverflow) {
		t.Fatal("ID wrapped")
	}
}
