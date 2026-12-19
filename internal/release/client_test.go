package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (f mockTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestFetch(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, otherSigner, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("test installer")
	signed := Sign("1.4.0", data, private)
	type reply struct {
		status int
		body   []byte
		length int64
	}
	ok := func(b []byte) reply { return reply{http.StatusOK, b, int64(len(b))} }
	feed := func(m Manifest) reply {
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return ok(b)
	}
	check := func(t *testing.T, current string, replies ...reply) (*Update, error) {
		t.Helper()
		urls := [...]string{
			"https://github.com/mzencoder/poe-check/releases/latest/download/divine-dps-update.json",
			"https://github.com/mzencoder/poe-check/releases/download/v1.4.0/DivineDPS-Setup.exe",
		}
		calls := 0
		client := &http.Client{Transport: mockTransport(func(req *http.Request) (*http.Response, error) {
			if calls >= len(replies) || req.Method != http.MethodGet || req.URL.String() != urls[calls] {
				t.Fatalf("unexpected request %d: %s %s", calls+1, req.Method, req.URL)
			}
			r := replies[calls]
			calls++
			if r.status == 0 {
				return nil, errors.New("offline")
			}
			return &http.Response{StatusCode: r.status, ContentLength: r.length, Body: io.NopCloser(bytes.NewReader(r.body))}, nil
		})}
		update, err := fetch(t.Context(), client, current, public)
		if calls != len(replies) {
			t.Fatalf("got %d requests, want %d", calls, len(replies))
		}
		return update, err
	}

	valid := feed(signed)
	update, err := check(t, "1.3.9", valid, ok(data))
	if err != nil || update == nil || update.Manifest != signed || !bytes.Equal(update.Data, data) {
		t.Fatalf("valid release: update=%v err=%v", update, err)
	}
	for _, current := range []string{"1.4.0", "1.4.1", "1.10.0", "2.0.0"} {
		if update, err := check(t, current, valid); err != nil || update != nil {
			t.Fatalf("installed %s: update=%v err=%v", current, update, err)
		}
	}

	changed, badSig, tooBig := signed, signed, signed
	changed.Version = "1.4.1"
	badSig.Signature = hex.EncodeToString(make([]byte, ed25519.SignatureSize))
	// Sign the out-of-range size to test the bound independently of authenticity.
	tooBig.Size = MaxSize + 1
	tooBig.Signature = hex.EncodeToString(ed25519.Sign(private, tooBig.message()))
	padded := append(bytes.Clone(valid.body), bytes.Repeat([]byte(" "), 8193-len(valid.body))...)
	for name, replies := range map[string][]reply{
		"manifest unavailable":         {{}},
		"manifest HTTP error":          {{status: 404, body: valid.body}},
		"invalid JSON":                 {ok([]byte("{"))},
		"manifest over limit":          {ok(padded)},
		"streamed manifest over limit": {{200, padded, -1}},
		"modified manifest":            {feed(changed)},
		"untrusted signer":             {feed(Sign("1.4.0", data, otherSigner))},
		"invalid signature":            {feed(badSig)},
		"invalid version":              {feed(Sign("1.4.0-beta", data, private))},
		"empty installer":              {feed(Sign("1.4.0", nil, private))},
		"installer over limit":         {feed(tooBig)},
		"installer unavailable":        {valid, {}},
		"installer HTTP error":         {valid, {status: 503, body: data}},
		"modified installer":           {valid, ok([]byte("Test installer"))},
		"truncated installer":          {valid, ok(data[:len(data)-1])},
		"declared extra bytes":         {valid, {200, data, signed.Size + 1}},
		"streamed extra bytes":         {valid, {200, append(bytes.Clone(data), '!'), -1}},
	} {
		t.Run(name, func(t *testing.T) {
			if update, err := check(t, "1.3.9", replies...); err == nil || update != nil {
				t.Fatalf("expected rejection, got update=%v err=%v", update, err)
			}
		})
	}
}

func TestNewer(t *testing.T) {
	if !Newer("1.10.0", "1.9.9") || !Newer("65535.0.0", "1.0.0") || Newer("1.4.0", "1.4.0") {
		t.Fatal("expected strictly increasing numeric versions")
	}
	for _, v := range []string{"", "1.2", "1.2.3.4", "v1.2.3", "1.2.3-beta", "01.2.3", "1.-2.3", "1.2.+3", "1.2.65536"} {
		if Newer(v, "0.0.0") || Newer("65535.65535.65535", v) {
			t.Errorf("accepted invalid version %q", v)
		}
	}
}

func TestGitHubRedirect(t *testing.T) {
	for _, tc := range []struct {
		url   string
		hops  int
		allow bool
	}{
		{"https://github.com/file", 1, true},
		{"https://objects.githubusercontent.com/file", 2, true},
		{"https://release-assets.githubusercontent.com/file", 5, true},
		{"https://github.com/file", 6, false},
		{"http://github.com/file", 1, false},
		{"https://github.com.example.org/file", 1, false},
		{"https://user@github.com/file", 1, false},
	} {
		req, err := http.NewRequest(http.MethodGet, tc.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := githubRedirect(req, make([]*http.Request, tc.hops)); (err == nil) != tc.allow {
			t.Errorf("redirect to %s after %d hops: %v", tc.url, tc.hops, err)
		}
	}
}
