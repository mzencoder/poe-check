// Package exchange reads historical Path of Exile 2 trades from GGG's
// public Currency Exchange API. It does not query current listings.
// https://www.pathofexile.com/developer/docs/reference#currencyexchange
package exchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mzencoder/poe-check/internal/release"
)

const (
	endpoint  = "https://web.poecdn.com/api/currency-exchange/poe2/"
	userAgent = "OAuth DivineDPS/" + release.Version + " (contact: https://github.com/mzencoder/poe-check)"
	maxBytes  = 16 << 20 // decompressed response
)

type Snapshot struct {
	Hour   time.Time // UTC start of the completed trading hour
	League string
	Prices map[string]float64 // exact English name -> Divine Orbs per unit
}

type market struct {
	League string            `json:"league"`
	ID     string            `json:"market_id"`
	Pair   []string          `json:"market_pair"`
	Volume map[string]uint64 `json:"volume_traded"`
}

type digest struct {
	Next    int64    `json:"next_change_id"`
	Markets []market `json:"markets"`
}

// Each pair appears once per league. Market order follows an internal hash,
// so the direction must come from the volume keys, never array positions.
func prices(markets []market, league string) map[string]float64 {
	direct, viaExalted := make(map[string]float64), make(map[string]float64)
	for _, m := range markets {
		if m.League != league || len(m.Pair) != 2 || len(m.Volume) != 2 ||
			m.ID != "" && m.ID != m.Pair[0]+"|"+m.Pair[1] {
			continue
		}
		item, quote := m.Pair[0], m.Pair[1]
		if item == divineID || item == exaltedID && quote != divineID {
			item, quote = quote, item
		}
		if item == quote || names[item] == "" || (quote != divineID && quote != exaltedID) {
			continue
		}
		qty, paid := m.Volume[item], m.Volume[quote]
		// Exclude empty markets and thin samples. These are counts of items
		// exchanged, not numbers of individual trades.
		if qty < 5 || paid < 5 {
			continue
		}
		rates := direct
		if quote == exaltedID {
			rates = viaExalted
		}
		if _, duplicate := rates[item]; duplicate {
			rates[item] = 0
			continue
		}
		rates[item] = float64(paid) / float64(qty)
	}
	out := map[string]float64{"Divine Orb": 1}
	for id, rate := range direct {
		if usable(rate) {
			out[names[id]] = rate
		}
	}
	// Both legs must come from this same hour and league.
	if ex := direct[exaltedID]; usable(ex) {
		for id, rate := range viaExalted {
			if price := rate * ex; out[names[id]] == 0 && usable(price) {
				out[names[id]] = price
			}
		}
	}
	return out
}

// Keep prices within the ledger's precision and the tracker's input range.
func usable(price float64) bool { return price >= 1e-6 && price <= 1e8 }

type source struct {
	mu        sync.Mutex
	transport http.RoundTripper
	notBefore time.Time
}

var official source

// Fetch requests only the last completed UTC hour. The caller caches
// successful snapshots until the next UTC boundary.
func Fetch(ctx context.Context, league string, now time.Time) (Snapshot, error) {
	return official.fetch(ctx, league, now)
}

func (s *source) fetch(ctx context.Context, league string, now time.Time) (Snapshot, error) {
	if strings.TrimSpace(league) == "" || now.IsZero() {
		return Snapshot{}, errors.New("exchange: missing league or time")
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if !s.mu.TryLock() {
		return Snapshot{}, errors.New("exchange: request in progress")
	}
	defer s.mu.Unlock()
	if now.Before(s.notBefore) {
		return Snapshot{}, fmt.Errorf("exchange: retry after %s", s.notBefore.UTC().Format(time.RFC3339))
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	boundary := now.UTC().Truncate(time.Hour)
	hour := boundary.Add(-time.Hour)
	data, err := s.load(ctx, hour, now)
	if err != nil {
		if ctx.Err() != context.Canceled {
			s.pauseUntil(now.Add(10 * time.Minute))
		}
		return Snapshot{}, err
	}
	// GGG directs clients at the end of the stream to wait until the
	// next hourly boundary. Never guess which hour a digest represents.
	if data.Next == hour.Unix() {
		s.pauseUntil(boundary.Add(time.Hour))
		return Snapshot{}, errors.New("exchange: no newer digest yet")
	}
	if data.Next != boundary.Unix() || data.Markets == nil {
		s.pauseUntil(now.Add(10 * time.Minute))
		return Snapshot{}, errors.New("exchange: invalid digest")
	}
	p := prices(data.Markets, league)
	if len(p) <= 1 {
		s.pauseUntil(boundary.Add(time.Hour))
		return Snapshot{}, errors.New("exchange: insufficient trades for this league")
	}
	return Snapshot{Hour: hour, League: league, Prices: p}, nil
}

func (s *source) load(ctx context.Context, hour, now time.Time) (digest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+strconv.FormatInt(hour.Unix(), 10), nil)
	if err != nil {
		return digest{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	client := http.Client{Transport: s.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return digest{}, err
	}
	defer res.Body.Close()
	s.respectLimits(res.Header, now)
	if res.StatusCode != http.StatusOK {
		return digest{}, fmt.Errorf("exchange: HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return digest{}, err
	}
	if len(body) > maxBytes {
		return digest{}, errors.New("exchange: response too large")
	}
	var d digest
	if err := json.Unmarshal(body, &d); err != nil {
		return digest{}, fmt.Errorf("exchange: %w", err)
	}
	return d, nil
}

func (s *source) pauseUntil(at time.Time) {
	if at.After(s.notBefore) {
		s.notBefore = at
	}
}

// See https://www.pathofexile.com/developer/docs/index#ratelimits.
func (s *source) respectLimits(h http.Header, now time.Time) {
	after := h.Get("Retry-After")
	if seconds, err := strconv.ParseUint(after, 10, 32); err == nil {
		s.pauseUntil(now.Add(time.Duration(seconds) * time.Second))
	} else if at, err := http.ParseTime(after); err == nil {
		s.pauseUntil(at)
	}
	for _, rule := range strings.Split(h.Get("X-Rate-Limit-Rules"), ",") {
		rule = strings.TrimSpace(rule)
		if rule == "" {
			continue
		}
		key := "X-Rate-Limit-" + rule
		limits := strings.Split(h.Get(key), ",")
		for j, state := range strings.Split(h.Get(key+"-State"), ",") {
			if j >= len(limits) {
				break
			}
			var limit, window, penalty, used, span, wait uint32
			if _, err := fmt.Sscanf(strings.TrimSpace(state), "%d:%d:%d", &used, &span, &wait); err != nil {
				continue
			}
			if _, err := fmt.Sscanf(strings.TrimSpace(limits[j]), "%d:%d:%d", &limit, &window, &penalty); err == nil && used >= limit {
				wait = max(wait, span, window)
			}
			if wait > 0 {
				s.pauseUntil(now.Add(time.Duration(wait) * time.Second))
			}
		}
	}
}
