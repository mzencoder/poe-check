package release

import (
	"context"
	"os"
	"testing"
	"time"
)

// Optional post-release test. Exercise the exact anonymous GitHub download
// and signature checks used by Windows. Never execute the downloaded file.
func TestPublishedUpdate(t *testing.T) {
	if os.Getenv("DIVINEDPS_CHECK_RELEASE") != "1" {
		t.Skip("opt-in published release check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if current, err := Latest(ctx, Version); err != nil || current != nil {
		t.Fatalf("current version check failed: %v", err)
	}
	update, err := Latest(ctx, "1.3.1")
	if err != nil {
		t.Fatal(err)
	}
	if update == nil || update.Manifest.Version != Version {
		t.Fatal("unexpected stable release")
	}
	t.Logf("verified public download %s, %d bytes, SHA-256 %s", Version, len(update.Data), update.Manifest.SHA256)
}
