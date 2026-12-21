package main

import (
	"testing"
	"time"

	"github.com/mzencoder/poe-check/internal/exchange"
	"github.com/mzencoder/poe-check/internal/ledger"
)

func TestTrackerExchangeUTCAndPendingHistory(t *testing.T) {
	tr, _, _ := eventTracker(t)
	hour := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	now := hour.Add(119 * time.Minute).In(time.FixedZone("half-hour", 19800))
	next := hour.Add(2 * time.Hour)
	const name = "Blacksmith’s Whetstone"
	if err := tr.book.Start("Bow", 0, true, false, ledger.Entry{Name: name, Quantity: 2, At: now, Pending: true, Unconfirmed: true}); err != nil {
		t.Fatal(err)
	}
	id := tr.book.Active
	tr.pendingNote(id, "Note: ~price 20 exalted", false)
	if !tr.beginExchange(now) || tr.beginExchange(now) || !tr.loading {
		t.Fatal("expected a single in-flight request")
	}
	tr.receive(exchangeQuotes(exchange.Snapshot{
		League: trackerLeague, Hour: hour,
		Prices: map[string]float64{"Exalted Orb": .003047, "Blacksmith's Whetstone": 151.0 / 18222, "Artificer’s Orb": .007147},
	}), now)
	if tr.loading || !tr.pricesFresh(now) || !tr.exchangeHour.Equal(hour) || tr.beginExchange(next.Add(-time.Nanosecond)) {
		t.Fatal(tr.loading, tr.exchangeHour, tr.quotes)
	}
	item := tr.book.Find(id)
	if item.Base != 60940 || !item.BaseEstimated || item.BaseUnknown || item.Entries[0].Unit != 8287 ||
		item.Entries[0].Pending || !item.Entries[0].Estimated || !item.Entries[0].Unconfirmed || !item.Entries[0].At.Equal(now) {
		t.Fatal(item)
	}
	for _, s := range []string{"Artificer's Orb", "Artificer’s Orb", "Artificerʼs Orb", "Artificer＇s Orb"} {
		if got, ok := tr.rate(s, now); !ok || got != 7147 {
			t.Fatalf("%s: %d %v", s, got, ok)
		}
	}
	if _, ok := tr.rate(name, next); ok || tr.pricesFresh(next) || !tr.beginExchange(next) {
		t.Fatal("the previous UTC hour leaked into a new one")
	}
	tr.receive(exchangeQuotes(exchange.Snapshot{League: trackerLeague, Hour: hour.Add(time.Hour),
		Prices: map[string]float64{"Exalted Orb": .01, "Blacksmith's Whetstone": .02}}), next)
	if got, ok := tr.rate(name, next); !ok || got != 20000 || tr.book.Find(id).Total() != 60940+2*8287 {
		t.Fatal("new prices rewrote past expenses", got, ok, tr.book.Find(id))
	}
}

func TestTrackerExchangeRejectsStaleOrFailedResults(t *testing.T) {
	hour := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	now := hour.Add(time.Hour + 30*time.Minute)
	prices := map[string]float64{"Chaos Orb": .04}
	for _, q := range []exchange.Snapshot{
		{}, {League: trackerLeague, Hour: hour},
		{League: trackerLeague, Hour: hour.Add(-time.Hour), Prices: prices},
		{League: trackerLeague, Hour: hour.Add(time.Hour), Prices: prices},
		{League: "Standard", Hour: hour, Prices: prices},
	} {
		tr, _, _ := eventTracker(t)
		if err := tr.book.Start("Bow", 0, false, false, ledger.Entry{Name: "Chaos Orb", Quantity: 1, Pending: true}); err != nil {
			t.Fatal(err)
		}
		if !tr.beginExchange(now) {
			t.Fatal("fetch did not start")
		}
		tr.receive(exchangeQuotes(q), now)
		if tr.loading || tr.pricesFresh(now) || !tr.exchangeHour.IsZero() || !tr.book.Items[0].Entries[0].Pending ||
			tr.beginExchange(now.Add(time.Minute)) || !tr.beginExchange(now.Add(10*time.Minute)) {
			t.Fatal("invalid snapshot settled a cost or skipped the retry delay", q, tr)
		}
		if got, ok := tr.rate("Divine Orb", now); !ok || got != ledger.Scale {
			t.Fatal(got, ok)
		}
	}
}

func TestTrackerExchangeHourRollsOverDuringRequest(t *testing.T) {
	tr, _, _ := eventTracker(t)
	now := time.Date(2026, 12, 20, 19, 59, 59, 0, time.UTC)
	if !tr.beginExchange(now) {
		t.Fatal("failed to start")
	}
	late := now.Add(2 * time.Second)
	tr.receive(exchangeQuotes(exchange.Snapshot{League: trackerLeague,
		Hour: time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC), Prices: map[string]float64{"Chaos Orb": .04}}), late)
	if _, ok := tr.rate("Chaos Orb", late); ok || tr.pricesFresh(late) || !tr.beginExchange(late) {
		t.Fatal("late quotes accepted or next request blocked")
	}
}
