// Offline publisher tool. The private key never leaves the release machine.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/mzencoder/poe-check/internal/release"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: sign-update init | <directory with the current installer>")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	path := filepath.Join(dir, "DivineDPS", "signing", "update.key")
	if os.Args[1] == "init" {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			log.Fatal(err)
		}
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			log.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			log.Fatal(err)
		}
		if _, err = f.Write(priv.Seed()); err != nil {
			log.Fatal(err)
		}
		if err = f.Close(); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Public verification key", hex.EncodeToString(pub))
		return
	}
	seed, err := os.ReadFile(path)
	if err != nil || len(seed) != ed25519.SeedSize {
		log.Fatal("Missing or unreadable local signing key")
	}
	key := ed25519.NewKeyFromSeed(seed)
	data, err := os.ReadFile(filepath.Join(os.Args[1], release.Installer))
	if err != nil {
		log.Fatal(err)
	}
	m := release.Sign(release.Version, data, key)
	if err := m.Verify(release.PublicKey()); err != nil {
		log.Fatal("Signature does not match the key trusted by the client")
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(os.Args[1], release.ManifestName), append(b, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Signed %s %s\n", m.Version, m.SHA256)
}
