// Package ledger records crafting costs in millionths of a Divine Orb.
package ledger

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const Scale = 1_000_000

var (
	ErrDone     = errors.New("ledger: reopen the finished item before editing")
	ErrChanged  = errors.New("ledger: file changed on disk, reopen it first")
	ErrInvalid  = errors.New("ledger: invalid data")
	ErrNotFound = errors.New("ledger: item or entry not found")
	ErrOverflow = errors.New("ledger: value exceeds int64")
)

// Book belongs to the UI thread. Treat its exported fields as read-only.
// Each successful change publishes a new snapshot, invalidating Find pointers.
type Book struct {
	Items  []Item `json:"items"`
	Active int64  `json:"active"`
	lastID int64  // largest issued ID, including discarded temporary items
	path   string
	saved  []byte
}

type Item struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Base          int64     `json:"base"`
	BaseUnknown   bool      `json:"baseUnknown"`
	BaseEstimated bool      `json:"baseEstimated"`
	PaidCurrency  string    `json:"paidCurrency,omitempty"`
	PaidAmount    int64     `json:"paidAmount,omitempty"` // millionths of PaidCurrency
	Done          bool      `json:"done"`
	Entries       []Entry   `json:"entries"`
	Seed          string    `json:"seed,omitempty"` // original copy before crafting
	Temporary     bool      `json:"temporary,omitempty"`
	Snapshot      string    `json:"snapshot,omitempty"`
	CapturedAt    time.Time `json:"capturedAt,omitzero"`
	Stale         bool      `json:"stale,omitempty"`
}

type Entry struct {
	Name        string    `json:"name"`
	Quantity    int       `json:"quantity"`
	Unit        int64     `json:"unit"` // price when spent, never repriced
	At          time.Time `json:"at"`
	Estimated   bool      `json:"estimated"`
	Pending     bool      `json:"pending"`
	Unconfirmed bool      `json:"unconfirmed,omitempty"` // click awaiting identification, independent of price
}

type document struct {
	Version int   `json:"version"`
	LastID  int64 `json:"lastID"`
	*Book
}

// New opens an existing journal or starts an empty one. A missing file is
// created on the first successful change. Never recover a bad file as empty.
func New(path string) (*Book, error) {
	if path == "" {
		return nil, ErrInvalid
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Book{path: path}, nil
	}
	if err != nil {
		return nil, err
	}
	var d document
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if !utf8.Valid(data) || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF ||
		d.Version != 1 || d.Book == nil || d.Items == nil {
		return nil, ErrInvalid
	}
	d.lastID = d.LastID
	// Older journals never deleted items. Their last item therefore holds
	// the highest ID ever issued.
	if d.lastID == 0 && len(d.Items) > 0 {
		d.lastID = d.Items[len(d.Items)-1].ID
	}
	if err := d.validate(); err != nil {
		return nil, err
	}
	d.path, d.saved = path, data
	return d.Book, nil
}

func (b *Book) Find(id int64) *Item {
	for i := range b.Items {
		if b.Items[i].ID == id {
			return &b.Items[i]
		}
	}
	return nil
}

// Total adds known costs, including the base if priced. Pending entries
// carry zero until Resolve supplies a quote. An overflowing item cannot enter
// a Book. Saturate if passed a separately constructed overflowing item.
func (i Item) Total() int64 {
	total, _ := i.checkedTotal()
	return total
}

func (i Item) checkedTotal() (int64, error) {
	total := i.Base
	if total < 0 {
		return 0, ErrInvalid
	}
	for _, e := range i.Entries {
		if e.Quantity <= 0 || e.Unit < 0 {
			return 0, ErrInvalid
		}
		if e.Unit > (math.MaxInt64-total)/int64(e.Quantity) {
			return math.MaxInt64, ErrOverflow
		}
		total += int64(e.Quantity) * e.Unit
	}
	return total, nil
}

func validText(s string) bool { return strings.TrimSpace(s) != "" && utf8.ValidString(s) }

func (i Item) validSnapshot() bool {
	if i.Seed != "" && (len(i.Seed) > 64<<10 || !validText(i.Seed)) {
		return false
	}
	if i.Temporary && (i.Seed != "" || i.Snapshot != "") {
		return false
	}
	if i.Snapshot == "" {
		return !i.Stale && i.CapturedAt.IsZero()
	}
	return len(i.Snapshot) <= 64<<10 && validText(i.Snapshot) && !i.CapturedAt.IsZero()
}

func (b *Book) validate() error {
	var last int64
	for _, i := range b.Items {
		if i.ID <= last || !validText(i.Name) || i.BaseUnknown && (i.Base != 0 || i.BaseEstimated) {
			return ErrInvalid
		}
		if !i.validSnapshot() || !i.validPurchase() {
			return ErrInvalid
		}
		last = i.ID
		if _, err := i.checkedTotal(); err != nil {
			return err
		}
		for _, e := range i.Entries {
			if !validText(e.Name) || e.At.IsZero() || e.Pending && (e.Unit != 0 || e.Estimated) {
				return ErrInvalid
			}
		}
	}
	if b.lastID < last || (len(b.Items) > 0 || b.Active != 0) && b.Find(b.Active) == nil {
		return ErrInvalid
	}
	return nil
}

func (b *Book) Add(name string, base int64) error {
	return b.AddBase(name, base, false, false)
}

func (b *Book) AddBase(name string, base int64, unknown, estimated bool) error {
	return b.Register(name, base, unknown, estimated, "")
}

// Register stores an optional pre-craft copy without recording an expense.
func (b *Book) Register(name string, base int64, unknown, estimated bool, seed string) error {
	return b.add(Item{Name: name, Base: base, BaseUnknown: unknown, BaseEstimated: estimated,
		Seed: seed, Entries: []Entry{}})
}

// Start records the purchase and the first expense together. If either is
// invalid or saving fails, the current item stays selected.
func (b *Book) Start(name string, base int64, unknown, estimated bool, e Entry) error {
	return b.add(Item{Name: name, Base: base, BaseUnknown: unknown, BaseEstimated: estimated,
		Entries: []Entry{prepareEntry(e)}})
}

// StartTracked is the automatic counterpart to Start. Only unidentified
// items created here can be discarded after moving the clicks elsewhere.
func (b *Book) StartTracked(name string, base int64, unknown, estimated bool, e Entry, seed string) error {
	return b.add(Item{Name: name, Base: base, BaseUnknown: unknown, BaseEstimated: estimated,
		Seed: seed, Temporary: seed == "", Entries: []Entry{prepareEntry(e)}})
}

// Drafts own their item slice. Clone a nested entry slice before mutating it.
func (b *Book) draft() *Book {
	next := *b
	next.Items = slices.Clone(b.Items)
	return &next
}

func (b *Book) add(item Item) error {
	next := b.draft()
	if err := next.insert(item); err != nil {
		return err
	}
	return b.commit(next)
}

func (b *Book) insert(item Item) error {
	if b.lastID == math.MaxInt64 {
		return ErrOverflow
	}
	b.lastID++
	item.ID, item.Name = b.lastID, strings.TrimSpace(item.Name)
	b.Items = append(b.Items, item)
	b.Active = item.ID
	return nil
}

func (b *Book) Select(id int64) error {
	if b.Find(id) == nil {
		return ErrNotFound
	}
	next := b.draft()
	next.Active = id
	return b.commit(next)
}

func (b *Book) SetDone(id int64, done bool) error {
	return b.change(id, true, func(i *Item) error {
		i.Done = done
		return nil
	})
}

func (b *Book) Edit(id int64, name string, base int64) error {
	return b.change(id, false, func(i *Item) error {
		i.Name, i.Base = strings.TrimSpace(name), base
		i.BaseUnknown, i.BaseEstimated = false, false
		i.PaidCurrency, i.PaidAmount = "", 0
		i.Temporary = false
		return nil
	})
}

// EstimateBase fills an outstanding quote without replacing an entered price.
func (b *Book) EstimateBase(id, price int64) error {
	return b.change(id, false, func(i *Item) error {
		if !i.BaseUnknown || i.PaidCurrency != "" || price <= 0 {
			return ErrInvalid
		}
		i.Base, i.BaseUnknown, i.BaseEstimated = price, false, true
		return nil
	})
}

// Capture stores only the item text supplied by the caller, preserving line
// endings and whitespace. It never changes the expense timestamps.
func (b *Book) Capture(id int64, raw string, at time.Time, rename string) error {
	if id == 0 {
		return ErrNotFound
	}
	return b.Identify(0, id, raw, at, rename)
}

// Identify assigns only unconfirmed clicks to the copied weapon. A zero
// destination explicitly creates a separate weapon with an unknown price.
func (b *Book) Identify(from, to int64, raw string, at time.Time, rename string) error {
	next := b.draft()
	var moved []Entry
	if from != 0 && from != to {
		var err error
		moved, err = next.takeUnconfirmed(from, to)
		if err != nil {
			return err
		}
	}
	if to == 0 {
		if err := next.insert(Item{Name: rename, BaseUnknown: true, Entries: []Entry{}}); err != nil {
			return err
		}
		to = next.Active
	}
	i := next.Find(to)
	if i == nil {
		return ErrNotFound
	}
	if i.Done {
		return ErrDone
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if name := strings.TrimSpace(rename); name != "" {
		i.Name = name
	}
	i.Snapshot, i.CapturedAt, i.Stale, i.Temporary = raw, at, false, false
	i.Entries = append(slices.Clone(i.Entries), moved...)
	if len(moved) != 0 {
		slices.SortStableFunc(i.Entries, func(a, b Entry) int { return a.At.Compare(b.At) })
	}
	for j := range i.Entries {
		i.Entries[j].Unconfirmed = false
	}
	return b.commit(next)
}

// Called only on a draft. Keep a source's stale flag since manual deletions
// after its last snapshot cannot be reconstructed from remaining entries.
func (b *Book) takeUnconfirmed(from, to int64) ([]Entry, error) {
	idx := slices.IndexFunc(b.Items, func(i Item) bool { return i.ID == from })
	if idx < 0 {
		return nil, ErrNotFound
	}
	src := &b.Items[idx]
	if src.Done {
		return nil, ErrDone
	}
	var moved []Entry
	kept := make([]Entry, 0, len(src.Entries))
	for _, e := range src.Entries {
		if e.Unconfirmed {
			moved = append(moved, e)
		} else {
			kept = append(kept, e)
		}
	}
	src.Entries = kept
	if len(moved) > 0 && len(kept) == 0 && src.Temporary && src.BaseUnknown && src.Snapshot == "" {
		b.Items = slices.Delete(b.Items, idx, idx+1)
		if b.Active == from {
			b.Active = to
		}
	}
	return moved, nil
}

func prepareEntry(e Entry) Entry {
	e.Name = strings.TrimSpace(e.Name)
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	return e
}

func (b *Book) Spend(id int64, entry Entry) error {
	return b.change(id, false, func(i *Item) error {
		i.Entries = append(slices.Clone(i.Entries), prepareEntry(entry))
		i.Stale = i.Snapshot != ""
		return nil
	})
}

// Resolve fills missing prices once, atomically across all open items.
// Neither an explicit zero price nor an earlier estimate is pending.
func (b *Book) Resolve(prices map[string]int64) error {
	var next *Book
	for index, item := range b.Items {
		if item.Done {
			continue
		}
		var entries []Entry
		for j, e := range item.Entries {
			unit := prices[e.Name]
			if !e.Pending || unit <= 0 {
				continue
			}
			if entries == nil {
				entries = slices.Clone(item.Entries)
			}
			e.Unit, e.Estimated, e.Pending = unit, true, false
			entries[j] = e
		}
		if entries != nil {
			if next == nil {
				next = b.draft()
			}
			next.Items[index].Entries = entries
		}
	}
	if next == nil {
		return nil
	}
	return b.commit(next)
}

func (b *Book) RemoveEntry(id int64, index int) error {
	return b.change(id, false, func(i *Item) error {
		if index < 0 || index >= len(i.Entries) {
			return ErrNotFound
		}
		i.Entries = slices.Delete(slices.Clone(i.Entries), index, index+1)
		i.Temporary = false
		i.Stale = i.Snapshot != ""
		return nil
	})
}

func (b *Book) change(id int64, allowDone bool, f func(*Item) error) error {
	next := b.draft()
	item := next.Find(id)
	if item == nil {
		return ErrNotFound
	}
	if item.Done && !allowDone {
		return ErrDone
	}
	if err := f(item); err != nil {
		return err
	}
	return b.commit(next)
}

func (b *Book) commit(next *Book) error {
	if err := next.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(document{Version: 1, LastID: next.lastID, Book: next}, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(b.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".ledger-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}

	// Refuse to overwrite a file that became corrupt, was removed, or was
	// updated by another instance since our last successful load/save.
	current, err := os.ReadFile(b.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if (err == nil) != (b.saved != nil) || !bytes.Equal(current, b.saved) {
		return ErrChanged
	}
	if err := os.Rename(f.Name(), b.path); err != nil {
		return err
	}
	next.saved = data
	*b = *next
	return nil
}
