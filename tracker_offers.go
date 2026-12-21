package main

import (
	"crypto/sha256"
	"strings"
	"time"
)

// The game need not retain the seller's Note after purchase. Match the
// unchanged item copied before and after purchase. An asking price is always
// labelled as an estimate and can be consumed only once.
type weaponKey [sha256.Size]byte

type offer struct {
	note string
	at   time.Time
}

func offerKey(raw string) weaponKey {
	var lines []string
	for _, s := range strings.Split(spaces.Replace(raw), "\n") {
		s = strings.Join(strings.Fields(s), " ")
		if s != "" && !separator.MatchString(s) && !priceNote.MatchString(s) {
			lines = append(lines, s)
		}
	}
	return sha256.Sum256([]byte(strings.Join(lines, "\n")))
}

func (t *tracker) observeOffer(raw string, now time.Time) {
	if !t.enabled || len(raw) > 65536 {
		return
	}
	note := strings.TrimSpace(priceNote.FindString(raw))
	if note == "" {
		return
	}
	if t.offers == nil || len(t.offers) >= 128 {
		t.offers = make(map[weaponKey]offer)
	}
	t.offers[offerKey(raw)] = offer{strings.Clone(note), now}
}

func (t *tracker) noteFor(raw string, now time.Time) string {
	if note := strings.TrimSpace(priceNote.FindString(raw)); note != "" {
		return note
	}
	o := t.offers[offerKey(raw)]
	if now.Before(o.at) || now.Sub(o.at) > 10*time.Minute {
		return ""
	}
	return o.note
}

// Keep the listing in its original denomination for later confirmation.
// A matched offer carries only a price note, never proof of payment.
func seedWithOffer(raw, note string) string {
	if note != "" && !priceNote.MatchString(raw) && len(raw)+len(note)+1 <= 65536 {
		return raw + "\n" + note
	}
	return raw
}
