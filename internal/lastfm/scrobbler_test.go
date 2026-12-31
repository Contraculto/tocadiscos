package lastfm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestShouldScrobble(t *testing.T) {
	cases := []struct {
		duration, position float64
		want               bool
	}{
		{20, 19.9, false},   // shorter than 30s never scrobbles
		{30, 14.9, false},   // threshold 15s
		{30, 15, true},      // 50%
		{100, 49.9, false},  // 50%
		{100, 50, true},     // 50%
		{600, 239.9, false}, // capped at 4 minutes
		{600, 240, true},    // capped at 4 minutes
		{0, 10, false},
		{100, -1, false},
	}
	for _, tc := range cases {
		if got := ShouldScrobble(tc.duration, tc.position); got != tc.want {
			t.Errorf("ShouldScrobble(%v, %v) = %v, want %v", tc.duration, tc.position, got, tc.want)
		}
	}
}

type fakeSender struct {
	mu         sync.Mutex
	nowPlaying []Track
	scrobbles  []fakeScrobble
	err        error
}

type fakeScrobble struct {
	track     Track
	timestamp int64
}

func (f *fakeSender) UpdateNowPlaying(_ context.Context, t Track) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.nowPlaying = append(f.nowPlaying, t)
	return nil
}

func (f *fakeSender) Scrobble(_ context.Context, t Track, timestamp int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.scrobbles = append(f.scrobbles, fakeScrobble{track: t, timestamp: timestamp})
	return nil
}

func (f *fakeSender) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.nowPlaying), len(f.scrobbles)
}

func (f *fakeSender) lastScrobble() fakeScrobble {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.scrobbles) == 0 {
		return fakeScrobble{}
	}
	return f.scrobbles[len(f.scrobbles)-1]
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestScrobblerNowPlayingAndSingleScrobble(t *testing.T) {
	fake := &fakeSender{}
	s := NewScrobbler(filepath.Join(t.TempDir(), "pending.json"))
	s.SetClient("rod", fake)

	s.TrackStarted(Track{Artist: "Alpha", Title: "Opening", Album: "Debut", Duration: 200})
	waitFor(t, "now playing", func() bool {
		n, _ := fake.counts()
		return n == 1
	})

	s.Progress(99)
	time.Sleep(30 * time.Millisecond)
	if _, n := fake.counts(); n != 0 {
		t.Fatalf("scrobbled early: %d", n)
	}
	s.Progress(100)
	waitFor(t, "scrobble", func() bool {
		_, n := fake.counts()
		return n == 1
	})
	s.Progress(150)
	time.Sleep(30 * time.Millisecond)
	if _, n := fake.counts(); n != 1 {
		t.Fatalf("scrobbled twice: %d", n)
	}
	sc := fake.lastScrobble()
	if sc.track.Title != "Opening" || sc.track.Artist != "Alpha" || sc.track.Album != "Debut" || sc.timestamp <= 0 {
		t.Fatalf("scrobble payload = %+v", sc)
	}
	st := s.Status()
	if !st.Connected || st.Username != "rod" || st.Scrobbled != 1 || st.Pending != 0 {
		t.Fatalf("status = %+v", st)
	}
}

func TestScrobblerSkipsShortTracks(t *testing.T) {
	fake := &fakeSender{}
	s := NewScrobbler(filepath.Join(t.TempDir(), "pending.json"))
	s.SetClient("rod", fake)
	s.TrackStarted(Track{Artist: "A", Title: "Short", Duration: 20})
	s.Progress(19.9)
	time.Sleep(40 * time.Millisecond)
	if _, n := fake.counts(); n != 0 {
		t.Fatalf("short track scrobbled: %d", n)
	}
}

func TestScrobblerQueuesAndRetriesAcrossRestart(t *testing.T) {
	pendingPath := filepath.Join(t.TempDir(), "pending.json")
	fake := &fakeSender{err: errors.New("offline")}
	s := NewScrobbler(pendingPath)
	s.SetClient("rod", fake)
	s.TrackStarted(Track{Artist: "Alpha", Title: "Opening", Album: "Debut", Duration: 100})
	s.Progress(60)
	waitFor(t, "queued scrobble", func() bool {
		return s.Status().Pending == 1
	})
	if _, err := os.Stat(pendingPath); err != nil {
		t.Fatalf("pending file: %v", err)
	}
	if st := s.Status(); st.LastError == "" {
		t.Fatal("expected a last error when offline")
	}

	// A fresh scrobbler loads the queue from disk and flushes it on connect.
	good := &fakeSender{}
	s2 := NewScrobbler(pendingPath)
	if st := s2.Status(); st.Pending != 1 || st.Connected {
		t.Fatalf("reloaded status = %+v", st)
	}
	s2.SetClient("rod", good)
	waitFor(t, "flush pending", func() bool {
		st := s2.Status()
		_, n := good.counts()
		return n == 1 && st.Pending == 0 && st.Scrobbled == 1
	})
	sc := good.lastScrobble()
	if sc.track.Artist != "Alpha" || sc.track.Title != "Opening" || sc.timestamp <= 0 {
		t.Fatalf("flushed scrobble = %+v", sc)
	}
	data, err := os.ReadFile(pendingPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "[]\n" {
		t.Fatalf("pending file after flush = %q", string(data))
	}
}

func TestScrobblerPauseAndResumeDoesNotDoubleScrobble(t *testing.T) {
	fake := &fakeSender{}
	s := NewScrobbler("")
	s.SetClient("rod", fake)
	s.TrackStarted(Track{Artist: "A", Title: "T", Duration: 100})
	s.Progress(50)
	waitFor(t, "scrobble", func() bool {
		_, n := fake.counts()
		return n == 1
	})
	s.Stop()
	s.TrackStarted(Track{Artist: "A", Title: "T", Duration: 100})
	s.Progress(50)
	waitFor(t, "second scrobble", func() bool {
		_, n := fake.counts()
		return n == 2
	})
}
