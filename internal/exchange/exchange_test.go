package exchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	league    = "Conquerors of Wraeclast"
	whetstone = currency + "CurrencyWeaponQuality"
	chaos     = currency + "CurrencyRerollRare"
	lesser    = soulCore + "RuneEnhanceLesser"
)

func pair(a, b string, qty, paid uint64) market {
	return market{League: league, ID: a + "|" + b, Pair: []string{a, b}, Volume: map[string]uint64{a: qty, b: paid}}
}

func TestPricesFromGGGVolumes(t *testing.T) {
	// Audited against https://web.poecdn.com/api/currency-exchange/poe2/1797789600.
	// Direct and two-leg prices intentionally differ for the Whetstone.
	markets := []market{
		pair(divineID, exaltedID, 15744, 5167805),
		pair(whetstone, divineID, 18222, 151),
		pair(exaltedID, whetstone, 59136, 35063),
		pair(lesser, exaltedID, 372, 2338),
		pair(divineID, lesser, 0, 0),
		pair(divineID, soulCore+"RuneEnhancePerfect", 728, 525),
		pair(currency+"CurrencyGreaterEssencePhysical", divineID, 386, 18),
		pair(divineID, currency+"CurrencyAddModToRare3", 10415, 5668),
		pair(chaos, divineID, 5884239, 236491),
	}
	got := prices(markets, league)
	want := map[string]float64{
		"Divine Orb": 1, "Exalted Orb": 15744.0 / 5167805,
		"Blacksmith's Whetstone":      151.0 / 18222,
		"Lesser Iron Rune":            2338.0 / 372 * 15744 / 5167805,
		"Perfect Iron Rune":           728.0 / 525,
		"Greater Essence of Abrasion": 18.0 / 386,
		"Perfect Exalted Orb":         10415.0 / 5668,
		"Chaos Orb":                   236491.0 / 5884239,
	}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for name, rate := range want {
		if math.Abs(got[name]-rate) > 1e-12 {
			t.Errorf("%s: got %g, want %g", name, got[name], rate)
		}
	}
}

func TestPricesRejectUnknownSparseAndAmbiguousPairs(t *testing.T) {
	other := pair(divineID, exaltedID, 50, 10000)
	other.League = "HC " + league
	badID := pair(whetstone, divineID, 2000, 15)
	badID.ID = chaos + "|" + divineID
	badVolume := pair(whetstone, divineID, 2000, 15)
	badVolume.Volume = map[string]uint64{chaos: 2000, divineID: 15}
	got := prices([]market{
		other, pair(whetstone, exaltedID, 2000, 1500), // no cross-league conversion
		pair(chaos, divineID, 1000, 45), pair(divineID, chaos, 47, 1000),
		pair(lesser, divineID, 4, 50), pair(currency+"CurrencyCorrupt", divineID, 40000, 4),
		pair(currency+"CurrencyAddModToRare2", divineID, 5, math.MaxUint64),
		pair(currency+"CurrencyAddModToMagic2", divineID, math.MaxUint64, 5),
		pair(chaos, lesser, 100, 100), pair(currency+"UnknownOrb", divineID, 100, 100),
		badID, badVolume, {League: league, Pair: []string{chaos}},
	}, league)
	if len(got) != 1 || got["Divine Orb"] != 1 {
		t.Fatal(got)
	}
}

func TestCurrencyMetadata(t *testing.T) {
	seen := map[string]string{}
	for id, name := range names {
		if name == "" || !strings.HasPrefix(id, "Metadata/Items/") || seen[name] != "" {
			t.Fatalf("invalid or duplicate name %s, IDs %s %s", name, id, seen[name])
		}
		seen[name] = id
	}
	for id, name := range map[string]string{
		divineID: "Divine Orb", exaltedID: "Exalted Orb",
		currency + "CurrencyUpgradeToMagic2":     "Greater Orb of Transmutation",
		currency + "CurrencyUpgradeMagicToRare3": "Perfect Regal Orb",
		currency + "CurrencyAddEquipmentSocket":  "Artificer's Orb",
		currency + "CurrencyRerollRare3":         "Perfect Chaos Orb",
		currency + "CurrencyAddModToMagic3":      "Perfect Orb of Augmentation",
		currency + "OmenOnExaltAddTwoMods":       "Omen of Greater Exaltation",
		soulCore + "RuneEnhance":                 "Iron Rune",
	} {
		if names[id] != name {
			t.Errorf("%s: %q, want %q", id, names[id], name)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestFetchOnlyClosedHours(t *testing.T) {
	now := time.Date(2026, 12, 20, 19, 45, 11, 0, time.UTC).In(time.FixedZone("local", 19800))
	for _, empty := range []bool{false, true} {
		n := 0
		s := source{transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			n++
			hour := int64(1797789600)
			if req.Method != "GET" || req.URL.String() != "https://web.poecdn.com/api/currency-exchange/poe2/"+strconv.FormatInt(hour, 10) ||
				req.UserAgent() != userAgent || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Body != nil {
				t.Fatal(req)
			}
			d := digest{Next: hour + 3600, Markets: []market{}}
			if !empty {
				d.Markets = append(d.Markets, pair(chaos, divineID, 1000, 42))
			}
			raw, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			return response(200, string(raw)), nil
		})}
		got, err := s.fetch(t.Context(), league, now)
		if n != 1 || (err != nil) != empty {
			t.Fatalf("calls=%d, error=%v", n, err)
		}
		if err == nil && (got.Hour.Location() != time.UTC || got.Hour.Unix() != 1797789600 ||
			got.League != league || got.Prices["Chaos Orb"] != .042) {
			t.Fatal(got)
		}
	}
}

func TestFetchStopsOnErrorsAndHonoursBackoff(t *testing.T) {
	now := time.Unix(1797793200, 0).UTC()
	for _, tc := range []struct {
		status int
		body   string
		delay  time.Duration
	}{
		{200, `{"next_change_id":1797789600,"markets":[]}`, time.Hour},
		{200, `{"next_change_id":1797796800,"markets":[]}`, 10 * time.Minute},
		{200, `{"next_change_id":1797793200}`, 10 * time.Minute},
		{200, `{"error":`, 10 * time.Minute},
		{302, "", 10 * time.Minute}, {403, "", 10 * time.Minute}, {429, "", 2 * time.Hour}, {503, "", 10 * time.Minute},
	} {
		calls := 0
		s := source{transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			resp := response(tc.status, tc.body)
			if tc.status == 302 {
				resp.Header.Set("Location", "https://example.com/")
			}
			if tc.status == 429 {
				resp.Header.Set("Retry-After", "7200")
			}
			return resp, nil
		})}
		for _, when := range []time.Time{now, now.Add(tc.delay - time.Second)} {
			if got, err := s.fetch(t.Context(), league, when); err == nil || len(got.Prices) > 0 {
				t.Fatal(tc, got, err)
			}
		}
		if calls != 1 || !s.notBefore.Equal(now.Add(tc.delay)) {
			t.Fatal(tc, calls, s.notBefore)
		}
	}
}

func TestRateHeadersAndCanceledRequests(t *testing.T) {
	now := time.Unix(1797793200, 0).UTC()
	s := source{transport: roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected network request")
		return nil, fmt.Errorf("unexpected network request")
	})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.fetch(ctx, league, now); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.fetch(t.Context(), "", now); err == nil {
		t.Fatal("empty league")
	}
	h := make(http.Header)
	h.Set("X-Rate-Limit-Rules", "client, ip")
	h.Set("X-Rate-Limit-Client", "10:5:10, 30:60:60")
	h.Set("X-Rate-Limit-Client-State", "1:5:0, 30:60:0")
	h.Set("X-Rate-Limit-Ip", "20:15:30")
	h.Set("X-Rate-Limit-Ip-State", "5:15:20")
	s.respectLimits(h, now)
	if !s.notBefore.Equal(now.Add(time.Minute)) {
		t.Fatal(s.notBefore)
	}
	h.Set("Retry-After", now.Add(time.Hour).Format(http.TimeFormat))
	s.respectLimits(h, now)
	if !s.notBefore.Equal(now.Add(time.Hour)) {
		t.Fatal(s.notBefore)
	}
}
