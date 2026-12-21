package market

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type mockTransport func(*http.Request) *http.Response

func (f mockTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r), nil
}

func reply(code int, body string) *http.Response {
	return &http.Response{
		StatusCode: code,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func sample(r *http.Request) *http.Response {
	switch r.URL.Query().Get("type") {
	case "":
		return reply(200, `[{"id":"New League"},{"id":"Standard"}]`)
	case "Currency":
		return reply(200, `{"core":{"primary":"exalted"},"lines":[
			{"id":"divine","primaryValue":200},{"id":"chaos","primaryValue":10},
			{"id":"whetstone","primaryValue":2},{"id":"artificers","primaryValue":4}]}`)
	case "Runes":
		return reply(200, `{"core":{"primary":"chaos"},"lines":[{"id":"perfect-iron-rune","primaryValue":40}]}`)
	case "Essences":
		return reply(200, `{"core":{"primary":"divine"},"lines":[
			{"id":"greater-essence-of-abrasion","primaryValue":0.1},
			{"id":"greater-essence-of-haste","primaryValue":0.2}]}`)
	case "Abyss", "SoulCores", "Forgemarks":
		id := r.URL.Query().Get("type")
		return reply(200, `{"core":{"primary":"divine"},"lines":[{"id":"`+id+`","primaryValue":1}]}`)
	case "Ritual":
		return reply(200, `{"core":{"primary":"divine"},
			"items":[{"id":"omen-of-greater-exaltation","name":"Omen of Greater Exaltation"}],
			"lines":[{"id":"omen-of-greater-exaltation","primaryValue":0.3}]}`)
	}
	return reply(404, "")
}

func TestFetchAndRevalidate(t *testing.T) {
	var calls int
	c := Client{transport: mockTransport(func(r *http.Request) *http.Response {
		calls++
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "poe.ninja" ||
			r.Body != nil || r.UserAgent() != "DivineDPS/1.4-dev (contact: https://github.com/mzencoder/poe-check)" {
			t.Fatalf("unexpected request %v", r)
		}
		if r.URL.String() != baseURL+"leagues" {
			if r.URL.Path != "/poe2/api/economy/exchange/current/overview" ||
				len(r.URL.Query()) != 2 || r.URL.Query().Get("league") != "New League" {
				t.Fatalf("unexpected URL %s", r.URL)
			}
		}
		tag := "W/" + r.URL.Path + r.URL.Query().Get("type")
		if calls > 8 {
			if r.Header.Get("If-None-Match") != tag {
				t.Fatalf("missing validator for %s", r.URL)
			}
			return reply(304, "")
		}
		res := sample(r)
		res.Header.Set("ETag", tag)
		return res
	})}
	want := map[string]float64{"divine": 1, "exalted": .005, "chaos": .05, "whetstone": .01,
		"artificers": .02, "perfect-iron-rune": 2, "greater-essence-of-abrasion": .1, "greater-essence-of-haste": .2,
		"omen-of-greater-exaltation": .3, "Abyss": 1, "SoulCores": 1, "Forgemarks": 1}
	get := func(league string) Snapshot {
		s, err := c.Fetch(t.Context(), league)
		if err != nil || s.League != "New League" || !slices.Equal(s.Leagues, []string{"New League", "Standard"}) ||
			!maps.Equal(s.Prices, want) || s.At.IsZero() {
			t.Fatalf("unexpected snapshot %+v, %v", s, err)
		}
		return s
	}
	first := get("")
	first.Leagues[0] = "changed"
	first.Prices["divine"] = 42
	if !get("New League").At.Equal(first.At) || calls != 8 {
		t.Fatal("snapshot not reused")
	}
	m := c.markets["New League"]
	for _, next := range []*time.Time{&c.leagues.next, &m.currency.next, &m.runes.next, &m.essences.next, &m.ritual.next, &m.abyss.next, &m.soulCores.next, &m.forgemarks.next} {
		if time.Until(*next) < 59*time.Minute {
			t.Fatalf("unexpected cache expiry %v", next)
		}
		*next = time.Time{}
	}
	get("")
	if calls != 16 {
		t.Fatalf("expected 8 conditional requests, total calls %d", calls)
	}
}

func TestLeagueIsolationAndPartialResults(t *testing.T) {
	var calls int
	c := Client{transport: mockTransport(func(r *http.Request) *http.Response {
		calls++
		if r.URL.Query().Get("league") == "Standard" && r.URL.Query().Get("type") == "Currency" {
			return reply(503, "")
		}
		return sample(r)
	})}
	for _, invalid := range []string{"new league", "Standard ", "Other&league=Standard"} {
		s, err := c.Fetch(t.Context(), invalid)
		if err == nil || len(s.Leagues) != 2 || s.League != "" || calls != 1 {
			t.Fatalf("accepted invalid league %q", invalid)
		}
	}
	if _, err := c.Fetch(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err := c.Fetch(t.Context(), "Standard")
		if err == nil || !strings.Contains(err.Error(), "Currency") || !strings.Contains(err.Error(), "Runes") ||
			s.League != "Standard" || len(s.Prices) != 6 || s.Prices["greater-essence-of-haste"] != .2 || s.At.IsZero() {
			t.Fatalf("unexpected fallback %+v, %v", s, err)
		}
	}
	if calls != 15 {
		t.Fatalf("backoff ignored, got %d calls", calls)
	}
}

func TestNoStalePricesAfterBadResponse(t *testing.T) {
	c := Client{transport: mockTransport(sample)}
	if _, err := c.Fetch(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	c.markets["New League"].runes.next = time.Time{}
	c.transport = mockTransport(func(*http.Request) *http.Response {
		return reply(200, `{"core":{"primary":"divine"},"lines":[{"id":"x","primaryValue":0}]}`)
	})
	s, err := c.Fetch(t.Context(), "")
	if err == nil || s.Prices["perfect-iron-rune"] != 0 || s.Prices["whetstone"] != .01 {
		t.Fatalf("stale prices returned: %+v, %v", s, err)
	}
}

func TestRejectInvalidAndRedirectedResponses(t *testing.T) {
	for _, body := range []string{"", "null", "[]", `[{"id":""}]`, strings.Repeat(" ", 32<<10) + `[{"id":"X"}]`} {
		c := Client{transport: mockTransport(func(*http.Request) *http.Response { return reply(200, body) })}
		if _, err := c.Fetch(t.Context(), ""); err == nil {
			t.Fatal("accepted invalid league response")
		}
	}
	for _, code := range []int{302, 304, 429} {
		var calls int
		c := Client{transport: mockTransport(func(*http.Request) *http.Response {
			calls++
			res := reply(code, "")
			res.Header.Set("Location", "https://example.com/")
			res.Header.Set("Retry-After", "7200")
			return res
		})}
		if _, err := c.Fetch(t.Context(), ""); err == nil || calls != 1 {
			t.Fatalf("unexpected handling of HTTP %d: calls %d, err %v", code, calls, err)
		}
		if code == 429 && time.Until(c.pause) < 119*time.Minute {
			t.Fatal("ignored Retry-After")
		}
	}
}

func TestInvalidPrices(t *testing.T) {
	for _, body := range []string{
		`{}`, `{"lines":[{"id":"a","primaryValue":1}]}`,
		`{"core":{"primary":"chaos"},"lines":[{"id":"a","primaryValue":1}]}`,
		`{"core":{"primary":"divine"},"lines":[{"id":"divine","primaryValue":3}]}`,
		`{"core":{"primary":"divine"},"lines":[{"id":"x","primaryValue":1},{"id":"x","primaryValue":2}]}`,
		`{"core":{"primary":"divine"},"lines":[{"id":"x","primaryValue":-1}]}`,
		`{"core":{"primary":"exalted"},"lines":[{"id":"divine","primaryValue":1e-310}]}`,
	} {
		x, err := parseTable([]byte(body))
		if err == nil {
			_, err = x.convert(true, nil, nil)
		}
		if err == nil {
			t.Errorf("accepted invalid currency response %s", body)
		}
	}
}

func TestConcurrentCallsAndCancellation(t *testing.T) {
	var calls int
	c := Client{transport: mockTransport(func(r *http.Request) *http.Response {
		calls++
		return sample(r)
	})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Fetch(ctx, ""); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatal("canceled fetch sent requests")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := c.Fetch(t.Context(), ""); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if calls != 8 {
		t.Fatalf("concurrent requests were duplicated: %d", calls)
	}
}

func TestLive(t *testing.T) {
	if os.Getenv("DIVINEDPS_CHECK_MARKET") != "1" {
		t.Skip("set DIVINEDPS_CHECK_MARKET=1 to check public poe.ninja data")
	}
	var c Client
	s, err := c.Fetch(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"whetstone", "perfect-iron-rune", "artificers", "divine", "exalted", "chaos",
		"greater-essence-of-abrasion", "greater-essence-of-haste"} {
		if s.Prices[id] <= 0 {
			t.Errorf("missing quote for %s", id)
		}
	}
	for _, name := range []string{"Exalted Orb", "Perfect Exalted Orb", "Blacksmith's Whetstone", "Perfect Iron Rune", "Greater Essence of Haste", "Omen of Greater Exaltation"} {
		if v, ok := s.Quote(name); !ok || v <= 0 {
			t.Errorf("missing quote by name %q", name)
		}
	}
	t.Logf("%s: %d prices in divine orbs, %d names", s.League, len(s.Prices), len(s.Names))
}
