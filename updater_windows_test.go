package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/mzencoder/poe-check/internal/release"
)

// Only the isolated Windows installer job has both a built Setup and an
// existing, intentionally outdated installation. No production key is used.
func TestVerifiedSetup(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("POECHECK_SETUP_TEST") != "1" {
		t.Skip("Windows updater CI only")
	}
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("dist", release.Installer))
	if err != nil {
		t.Fatal(err)
	}
	key, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	u := &release.Update{Manifest: release.Sign(release.Version, data, priv), Data: data}
	if _, err := runInstaller(dir, u, release.PublicKey(), "1.3.1"); err == nil {
		t.Fatal("untrusted key accepted")
	}
	if _, err := runInstaller(dir, u, key, release.Version); err == nil {
		t.Fatal("same version accepted")
	}
	proc, err := runInstaller(dir, u, key, "1.3.1")
	if err != nil {
		t.Fatal(err)
	}
	state, err := proc.Wait()
	if err != nil || !state.Success() {
		t.Fatalf("Update installation: %v, %v", state, err)
	}
}

func TestBackgroundUpdateOnlyInIdleTray(t *testing.T) {
	p := panelState{tracker: &tracker{}}
	eligible := func() bool { return canApplyHidden(true, p, true, false, false, "") }
	if !eligible() || canApplyHidden(false, p, true, false, false, "") || canApplyHidden(true, p, false, false, false, "") || canApplyHidden(true, p, true, true, false, "") || canApplyHidden(true, p, true, false, true, "") || canApplyHidden(true, p, true, false, false, "tray") {
		t.Fatal("hidden update policy")
	}
	p.portable = true
	if eligible() {
		t.Fatal("unattended portable install")
	}
	p.portable = false
	p.tracker.enabled = true
	if eligible() {
		t.Fatal("interrupting active craft")
	}
	p.tracker.enabled = false
	p.tracker.page = "edit"
	if eligible() {
		t.Fatal("interrupting edit")
	}
	p.tracker.page = ""
	p.threshold = 900
	p.settings = true
	p.edit = editThreshold(740)
	if eligible() {
		t.Fatal("unsaved threshold")
	}
}

func TestInstallClickRequestsRestart(t *testing.T) {
	oldScreen, oldUpdater := screen, updater
	defer func() { screen, updater = oldScreen, oldUpdater }()
	screen = panelState{updateReady: true}
	updater.dir = t.TempDir()
	updater.pending = &release.Update{}
	updater.restart = ""
	perform(hitTest(350, 196))
	if updater.restart != "open" {
		t.Fatal("install did not request a visible restart")
	}
}
