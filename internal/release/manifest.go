// Package release defines the signed update format shared by the Windows
// client and the offline release tool. Never ship a signing key in the app.
package release

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	Version      = "1.6.2"
	Installer    = "DivineDPS-Setup.exe"
	ManifestName = "divine-dps-update.json"
	MaxSize      = 64 << 20
)

type Manifest struct {
	Version   string `json:"version"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
}

func version(s string) ([3]int, bool) {
	var result [3]int
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return result, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > 65535 || strconv.Itoa(n) != part {
			return result, false
		}
		result[i] = n
	}
	return result, true
}

// Only stable X.Y.Z versions greater than the installed version may run.
func Newer(candidate, current string) bool {
	a, aOK := version(candidate)
	b, bOK := version(current)
	if !aOK || !bOK {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func (m Manifest) message() []byte {
	return []byte(fmt.Sprintf("DivineDPS/windows-x64/v1\n%s\n%d\n%s\n", m.Version, m.Size, m.SHA256))
}

func (m Manifest) Verify(key ed25519.PublicKey) error {
	_, valid := version(m.Version)
	sig, err := hex.DecodeString(m.Signature)
	hash, hashErr := hex.DecodeString(m.SHA256)
	if !valid || m.Size < 1 || m.Size > MaxSize || hashErr != nil || len(hash) != sha256.Size || err != nil ||
		len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, m.message(), sig) {
		return errors.New("invalid update manifest or signature")
	}
	return nil
}

func (m Manifest) Matches(data []byte) bool {
	return int64(len(data)) == m.Size && fmt.Sprintf("%x", sha256.Sum256(data)) == m.SHA256
}

func Sign(version string, data []byte, key ed25519.PrivateKey) Manifest {
	m := Manifest{Version: version, Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
	m.Signature = hex.EncodeToString(ed25519.Sign(key, m.message()))
	return m
}
