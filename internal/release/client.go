package release

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const releases = "https://github.com/mzencoder/poe-check/releases/"

type Update struct {
	Manifest Manifest
	Data     []byte
}

// Check the stable channel anonymously. Only the version and the platform
// are included in the user agent. Never accept a download URL from a feed.
func Latest(ctx context.Context, current string) (*Update, error) {
	client := &http.Client{Timeout: 2 * time.Minute, CheckRedirect: githubRedirect}
	return fetch(ctx, client, current, PublicKey())
}

func githubRedirect(req *http.Request, via []*http.Request) error {
	if len(via) <= 5 && req.URL.Scheme == "https" && req.URL.User == nil {
		switch req.URL.Host {
		case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
	}
	return errors.New("unexpected update redirect")
}

func fetch(ctx context.Context, client *http.Client, current string, key ed25519.PublicKey) (*Update, error) {
	get := func(path string, limit int64) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, releases+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "DivineDPS/"+current+" (Windows x64)")
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("update HTTP status %d", res.StatusCode)
		}
		if res.ContentLength > limit {
			return nil, errors.New("oversize update")
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > limit {
			return nil, errors.New("oversize update")
		}
		return data, nil
	}
	raw, err := get("latest/download/"+ManifestName, 8192)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err = json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if err = m.Verify(key); err != nil {
		return nil, err
	}
	if !Newer(m.Version, current) {
		return nil, nil
	}
	data, err := get("download/v"+m.Version+"/"+Installer, m.Size)
	if err != nil {
		return nil, err
	}
	if !m.Matches(data) {
		return nil, errors.New("installer does not match signed manifest")
	}
	return &Update{Manifest: m, Data: data}, nil
}
