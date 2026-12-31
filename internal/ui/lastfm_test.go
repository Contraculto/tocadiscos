package ui

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"contraculto.com/tocadiscos/internal/lastfm"
	"contraculto.com/tocadiscos/internal/player"
)

type uiFakeSender struct {
	mu         sync.Mutex
	nowPlaying []lastfm.Track
	scrobbles  []lastfm.Track
}

func (f *uiFakeSender) UpdateNowPlaying(_ context.Context, t lastfm.Track) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nowPlaying = append(f.nowPlaying, t)
	return nil
}

func (f *uiFakeSender) Scrobble(_ context.Context, t lastfm.Track, _ int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scrobbles = append(f.scrobbles, t)
	return nil
}

func (f *uiFakeSender) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.nowPlaying), len(f.scrobbles)
}

func TestLastfmLabels(t *testing.T) {
	l := &lastfmUI{key: "", secret: ""}
	if got := l.label(); !strings.Contains(got, "API KEY MISSING") {
		t.Fatalf("missing key label = %q", got)
	}
	l.key, l.secret = "k", "s"
	if got := l.label(); got != "LAST.FM: NOT CONNECTED" {
		t.Fatalf("disconnected label = %q", got)
	}
	l.status = lastfm.Status{Connected: true, Username: "rod", Pending: 2}
	if got := l.label(); got != "LAST.FM: AS ROD · 2 QUEUED" {
		t.Fatalf("connected label = %q", got)
	}
	l.busy = true
	if got := l.label(); !strings.Contains(got, "WAITING FOR BROWSER") {
		t.Fatalf("busy label = %q", got)
	}
}

func TestLastfmObserveScrobblesOnce(t *testing.T) {
	fake := &uiFakeSender{}
	l := &lastfmUI{
		key:      "k",
		secret:   "s",
		scrobble: lastfm.NewScrobbler(filepath.Join(t.TempDir(), "pending.json")),
	}
	l.scrobble.SetClient("rod", fake)

	first := player.State{
		HasTrack: true,
		Loaded:   true,
		Seq:      1,
		Track:    player.Track{Artist: "Alpha", Title: "Opening", Album: "Debut", Duration: 100},
	}
	l.observe(player.State{}, first)
	progress := first
	progress.Position = 50
	l.observe(first, progress)
	l.observe(progress, progress)

	deadline := time.Now().Add(2 * time.Second)
	for {
		np, sc := fake.counts()
		if np == 1 && sc == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out: nowPlaying=%d scrobbles=%d", np, sc)
		}
		time.Sleep(5 * time.Millisecond)
	}

	// A new Seq for the same path (repeat all) starts a new play.
	second := first
	second.Seq = 2
	second.Position = 0
	l.observe(first, second)
	second.Position = 50
	l.observe(second, second)
	deadline = time.Now().Add(2 * time.Second)
	for {
		np, sc := fake.counts()
		if np == 2 && sc == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out on second play: nowPlaying=%d scrobbles=%d", np, sc)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLastfmSettingsRefresh(t *testing.T) {
	l := &lastfmUI{key: "k", secret: "s", status: lastfm.Status{Connected: true, Username: "rod", Pending: 2}}
	_ = l.settings(rosaPalette())
	if l.syncBtn.disabled {
		t.Fatal("SYNC NOW should be enabled with pending scrobbles")
	}
	if l.disconnectBtn.disabled {
		t.Fatal("DISCONNECT should be enabled while connected")
	}
	l.status.Pending = 0
	l.refresh()
	if !l.syncBtn.disabled {
		t.Fatal("SYNC NOW should be disabled with an empty queue")
	}
	l.busy = true
	l.refresh()
	if l.btn.disabled || l.btn.text != "CANCEL" {
		t.Fatalf("primary button while waiting = %q disabled=%v, want enabled CANCEL", l.btn.text, l.btn.disabled)
	}
	if !l.disconnectBtn.disabled {
		t.Fatal("disconnect button should stay disabled while waiting for browser")
	}
}

func TestLastfmDisconnectClearsSession(t *testing.T) {
	dir := t.TempDir()
	if err := lastfm.SaveConfig(dir, lastfm.Config{SessionKey: "session", Username: "rod"}); err != nil {
		t.Fatal(err)
	}
	l := &lastfmUI{
		key:      "k",
		secret:   "s",
		dir:      dir,
		scrobble: lastfm.NewScrobbler(filepath.Join(dir, "pending.json")),
	}
	l.scrobble.SetClient("rod", &uiFakeSender{})
	l.disconnect()
	if l.status.Connected {
		t.Fatal("disconnect left the scrobbler connected")
	}
	if got := lastfm.LoadConfig(dir); got.SessionKey != "" || got.Username != "" {
		t.Fatalf("saved session survived disconnect: %+v", got)
	}
	if l.message != "" || l.label() != "LAST.FM: NOT CONNECTED" {
		t.Fatalf("disconnect label = %q message = %q", l.label(), l.message)
	}
}
