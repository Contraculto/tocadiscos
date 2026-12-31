package lastfm

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveGetToken checks that the stored API key and secret are accepted by
// Last.fm. It needs the network, so it only runs with TOCA_LASTFM_TEST=1.
func TestLiveGetToken(t *testing.T) {
	if os.Getenv("TOCA_LASTFM_TEST") == "" {
		t.Skip("set TOCA_LASTFM_TEST=1 to check the real Last.fm API key")
	}
	dir := ConfigDir()
	key, secret := LoadCredentials(dir)
	if key == "" || secret == "" {
		t.Fatalf("no Last.fm credentials in env or %s/env", dir)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := New(key, secret, "")
	if _, err := client.GetToken(ctx); err != nil {
		t.Fatalf("GetToken: %v", err)
	}
}
