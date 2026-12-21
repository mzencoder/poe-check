// Package market reads only public PoE 2 economy overviews from poe.ninja.
package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	baseURL   = "https://poe.ninja/poe2/api/economy/"
	userAgent = "DivineDPS/1.4-dev (contact: https://github.com/mzencoder/poe-check)"
	freshFor  = time.Hour
	backoff   = 10 * time.Minute
)

// Snapshot contains only the quoted item IDs. Check for presence before use.
type Snapshot struct {
	League  string
	Leagues []string
	At      time.Time          // oldest successful price check, including HTTP 304
	Prices  map[string]float64 // Divine Orbs per single item
	Names   map[string]string  // exact English item name to poe.ninja ID
}

// Client is ready to use at its zero value. Reuse it across checks and leagues.
type Client struct {
	once      sync.Once
	slot      chan struct{}
	transport http.RoundTripper
	leagues   resource[[]string]
	markets   map[string]*market
	pause     time.Time
}

type market struct {
	currency   resource[table]
	runes      resource[table]
	essences   resource[table]
	ritual     resource[table]
	abyss      resource[table]
	soulCores  resource[table]
	forgemarks resource[table]
}

type resource[T any] struct {
	data T
	etag string
	at   time.Time
	next time.Time
	err  error
}

type table struct {
	primary string
	values  map[string]float64
	items   []marketItem
}

// Fetch selects the first (current challenge) league when league is empty.
// On error the snapshot retains successful categories from this league only.
func (c *Client) Fetch(ctx context.Context, league string) (Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Serialize cache fills, letting a caller cancel while another fetch runs.
	c.once.Do(func() {
		c.slot = make(chan struct{}, 1)
		c.markets = make(map[string]*market)
	})
	select {
	case c.slot <- struct{}{}:
		defer func() { <-c.slot }()
	case <-ctx.Done():
		return Snapshot{}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}

	if err := c.leagues.refresh(ctx, c, "leagues", 32<<10, parseLeagues); err != nil {
		return Snapshot{}, fmt.Errorf("poe.ninja leagues: %w", err)
	}
	s := Snapshot{Leagues: slices.Clone(c.leagues.data)}
	for id := range c.markets {
		if !slices.Contains(s.Leagues, id) {
			delete(c.markets, id)
		}
	}
	if league == "" {
		league = s.Leagues[0]
	} else if !slices.Contains(s.Leagues, league) {
		return s, errors.New("unknown poe.ninja league")
	}
	s.League = league
	m := c.markets[league]
	if m == nil {
		m = new(market)
		c.markets[league] = m
	}
	path := "exchange/current/overview?league=" + url.QueryEscape(league) + "&type="
	s.Prices = make(map[string]float64)
	s.Names = make(map[string]string)
	var rates map[string]float64
	var problems []error
	for _, category := range []struct {
		name  string
		cache *resource[table]
	}{
		{"Currency", &m.currency},
		{"Runes", &m.runes},
		{"Essences", &m.essences},
		{"Ritual", &m.ritual},
		{"Abyss", &m.abyss},
		{"SoulCores", &m.soulCores},
		{"Forgemarks", &m.forgemarks},
	} {
		name, cache := category.name, category.cache
		var prices map[string]float64
		err := cache.refresh(ctx, c, path+name, 1<<20, parseTable)
		if err == nil {
			prices, err = cache.data.convert(name == "Currency", rates, s.Prices)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("poe.ninja %s: %w", name, err))
			continue
		}
		if name == "Currency" {
			rates = prices
		}
		maps.Copy(s.Prices, prices)
		s.indexNames(cache.data.items, prices)
		if s.At.IsZero() || cache.at.Before(s.At) {
			s.At = cache.at
		}
	}
	return s, errors.Join(problems...)
}

func (r *resource[T]) refresh(ctx context.Context, c *Client, path string, limit int64, parse func([]byte) (T, error)) error {
	now := time.Now()
	if now.Before(r.next) {
		return r.err
	}
	if now.Before(c.pause) {
		return errors.New("poe.ninja retry deferred")
	}
	data, etag, err := c.get(ctx, path, limit, r.etag)
	if err == nil && data != nil {
		var parsed T
		parsed, err = parse(data)
		if err == nil {
			r.data, r.etag = parsed, etag
		}
	}
	if err == nil {
		r.at = time.Now()
		r.next = r.at.Add(freshFor)
		r.err = nil
	} else if ctx.Err() == nil {
		r.next, r.err = time.Now().Add(backoff), err
	}
	return err
}

func (c *Client) get(ctx context.Context, path string, limit int64, etag string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	client := http.Client{
		Transport: c.transport,
		Timeout:   12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified && etag != "" {
		return nil, etag, nil
	}
	if res.StatusCode != http.StatusOK {
		if res.StatusCode == http.StatusTooManyRequests || (res.StatusCode == http.StatusServiceUnavailable && res.Header.Get("Retry-After") != "") {
			c.pause = retryAt(res.Header.Get("Retry-After"))
		}
		return nil, "", fmt.Errorf("HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, "", err
	}
	if len(raw) == 0 || int64(len(raw)) > limit {
		return nil, "", errors.New("invalid response size")
	}
	return raw, res.Header.Get("ETag"), nil
}

func retryAt(header string) time.Time {
	now := time.Now()
	until, err := http.ParseTime(header)
	if seconds, e := strconv.ParseUint(header, 10, 32); e == nil {
		until = now.Add(time.Duration(seconds) * time.Second)
	} else if err != nil {
		return now.Add(backoff)
	}
	if until.Before(now.Add(backoff)) {
		return now.Add(backoff)
	}
	return until
}

func parseLeagues(data []byte) ([]string, error) {
	var list []struct{ ID string }
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	if len(list) == 0 || len(list) > 64 {
		return nil, errors.New("invalid league count")
	}
	ids := make([]string, 0, len(list))
	for _, l := range list {
		if strings.TrimSpace(l.ID) == "" || slices.Contains(ids, l.ID) {
			return nil, errors.New("invalid league ID")
		}
		ids = append(ids, l.ID)
	}
	return ids, nil
}

func parseTable(data []byte) (table, error) {
	var overview struct {
		Core  struct{ Primary string }
		Items []marketItem
		Lines []struct {
			ID           string
			PrimaryValue float64
		}
	}
	if err := json.Unmarshal(data, &overview); err != nil {
		return table{}, err
	}
	if strings.TrimSpace(overview.Core.Primary) == "" || len(overview.Lines) == 0 {
		return table{}, errors.New("missing primary or prices")
	}
	values := make(map[string]float64, len(overview.Lines))
	for _, line := range overview.Lines {
		if strings.TrimSpace(line.ID) == "" || values[line.ID] != 0 || line.PrimaryValue <= 0 {
			return table{}, errors.New("invalid price line")
		}
		values[line.ID] = line.PrimaryValue
	}
	return table{primary: overview.Core.Primary, values: values, items: overview.Items}, nil
}

// Convert a whole category before merging, so a bad quote can't leak into a result.
func (t table) convert(currency bool, rates, existing map[string]float64) (map[string]float64, error) {
	// Each primaryValue is primary currency per item. The divisor is
	// primary currency per Divine Orb, which can differ across categories.
	divisor := 1.0
	if t.primary != "divine" {
		if currency {
			divisor = t.values["divine"]
		} else if rates[t.primary] > 0 {
			divisor = 1 / rates[t.primary]
		} else {
			return nil, errors.New("unknown price currency")
		}
	}
	if divisor <= 0 || math.IsInf(1/divisor, 0) {
		return nil, errors.New("invalid Divine Orb rate")
	}
	prices := make(map[string]float64, len(t.values))
	if currency {
		if v, ok := t.values[t.primary]; ok && v != 1 {
			return nil, errors.New("invalid primary currency rate")
		}
		prices[t.primary] = 1 / divisor
	}
	for id, value := range t.values {
		if _, ok := existing[id]; ok {
			return nil, errors.New("duplicate price ID")
		}
		v := value / divisor
		if v <= 0 || math.IsInf(v, 0) || math.IsNaN(v) {
			return nil, errors.New("invalid converted price")
		}
		prices[id] = v
	}
	return prices, nil
}
