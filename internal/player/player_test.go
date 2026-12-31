package player

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSink implements pcmSink in memory and pulls PCM from the real decoder only
// when the test calls drain. It mirrors Oto's pause, seek and EOF semantics.
type fakeSink struct {
	mu      sync.Mutex
	src     io.Reader
	playing bool
	stopped bool
	volume  float64
	readErr error
	driverE error
	seeks   int
}

func newFakeSink(src io.Reader) *fakeSink {
	return &fakeSink{src: src, volume: 0.8}
}

func (f *fakeSink) Play() {
	f.mu.Lock()
	f.playing = true
	f.stopped = false
	f.mu.Unlock()
}

func (f *fakeSink) Pause() {
	f.mu.Lock()
	f.playing = false
	f.mu.Unlock()
}

func (f *fakeSink) PauseAndStopReading() {
	f.mu.Lock()
	f.playing = false
	f.stopped = true
	f.mu.Unlock()
}

func (f *fakeSink) Seek(offset int64, whence int) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.src.(io.Seeker)
	if !ok {
		return 0, errors.New("source not seekable")
	}
	pos, err := s.Seek(offset, whence)
	if err != nil {
		return pos, err
	}
	f.seeks++
	return pos, nil
}

func (f *fakeSink) SetVolume(v float64) {
	f.mu.Lock()
	f.volume = v
	f.mu.Unlock()
}

func (f *fakeSink) IsPlaying() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.playing
}

func (f *fakeSink) BufferedSize() int { return 0 }

func (f *fakeSink) Err() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.readErr
}

func (f *fakeSink) DriverErr() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.driverE
}

func (f *fakeSink) drain(maxBytes int) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.playing || f.stopped || f.readErr != nil {
		return 0
	}
	total := 0
	buf := make([]byte, 8192)
	for total < maxBytes {
		want := len(buf)
		if rem := maxBytes - total; rem < want {
			want = rem
		}
		n, err := f.src.Read(buf[:want])
		total += n
		if err != nil {
			if !errors.Is(err, io.EOF) {
				f.readErr = err
			}
			f.playing = false
			break
		}
		if n == 0 {
			break
		}
	}
	return total
}

type testPlayerRig struct {
	p     *Player
	mu    sync.Mutex
	sinks []*fakeSink
	sinkE error
}

func newTestRig(t *testing.T) *testPlayerRig {
	t.Helper()
	r := &testPlayerRig{}
	// Build without background ticker so tests step tick() deterministically.
	p := &Player{
		state:  State{Volume: 80},
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
		sinkFactory: func(src io.Reader) (pcmSink, error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.sinkE != nil {
				return nil, r.sinkE
			}
			s := newFakeSink(src)
			r.sinks = append(r.sinks, s)
			return s, nil
		},
	}
	close(p.doneCh)
	p.sink = nil
	r.p = p
	t.Cleanup(p.Shutdown)
	return r
}

func (r *testPlayerRig) lastSink(t *testing.T) *fakeSink {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.sinks) == 0 {
		t.Fatal("no sink created")
	}
	return r.sinks[len(r.sinks)-1]
}

func (r *testPlayerRig) sinkCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.sinks)
}

func threeTracks() []Track {
	return []Track{
		{Path: testFixture("tone44.flac"), Title: "One", Artist: "A", Album: "B", Duration: 2},
		{Path: testFixture("tone.mp3"), Title: "Two", Artist: "A", Album: "B", Duration: 3},
		{Path: testFixture("tone48.flac"), Title: "Three", Artist: "C", Album: "D", Duration: 1.5},
	}
}

func TestPlayerTransportVolumeSeekQueue(t *testing.T) {
	r := newTestRig(t)
	p := r.p
	p.PlayQueue(threeTracks(), 0)
	st := p.State()
	if !st.Loaded || st.Paused || !st.HasTrack || st.Seq != 1 || st.Track.Title != "One" {
		t.Fatalf("initial state = %+v", st)
	}

	s := r.lastSink(t)
	s.drain(int(0.4 * outBytesPerSecond))
	p.tick()
	st = p.State()
	if st.Position < 0.3 || st.Position > 0.6 {
		t.Fatalf("position after drain = %v, want ~0.4", st.Position)
	}

	p.TogglePause()
	if !p.State().Paused || s.IsPlaying() {
		t.Fatal("TogglePause did not pause")
	}
	p.TogglePause()
	if p.State().Paused || !s.IsPlaying() {
		t.Fatal("second TogglePause did not resume")
	}

	p.SetVolume(42)
	if p.State().Volume != 42 || s.volume != 0.42 {
		t.Fatalf("volume state=%v sink=%v", p.State().Volume, s.volume)
	}
	p.SetVolume(500)
	if p.State().Volume != 100 {
		t.Fatalf("volume did not clamp high: %v", p.State().Volume)
	}
	p.SetVolume(-5)
	if p.State().Volume != 0 {
		t.Fatalf("volume did not clamp low: %v", p.State().Volume)
	}

	p.Seek(1.0)
	if pos := p.State().Position; pos < 0.99 || pos > 1.01 {
		t.Fatalf("Seek position = %v, want ~1.0", pos)
	}
	p.Seek(99)
	if p.State().Position > st.Duration+0.1 {
		t.Fatalf("Seek past duration did not clamp: %v", p.State().Position)
	}

	p.Seek(4.5)
	p.Prev() // >3s seeks to 0 on same track
	st = p.State()
	if st.Position != 0 || st.Track.Title != "One" {
		t.Fatalf("Prev mid-track state = %+v, want restart One at 0", st)
	}
	p.Prev() // now at start -> reloads index 0 from 0
	if p.State().Track.Title != "One" || !p.State().Loaded {
		t.Fatal("Prev at track start failed to reload")
	}
	p.Next()
	if p.State().Track.Title != "Two" {
		t.Fatalf("Next track = %q, want Two", p.State().Track.Title)
	}
	p.Jump(2)
	if p.State().Track.Title != "Three" {
		t.Fatalf("Jump track = %q, want Three", p.State().Track.Title)
	}
	p.Next() // end with RepeatOff: stays
	if p.State().Track.Title != "Three" {
		t.Fatal("Next at end of non-repeat queue should stay on last track")
	}
	p.Jump(99)
	if p.State().Track.Title != "Three" {
		t.Fatal("invalid Jump changed track")
	}
	p.ToggleRepeat()
	if p.State().Repeat != RepeatAll {
		t.Fatal("ToggleRepeat did not set RepeatAll")
	}
	p.ToggleRepeat()
	if p.State().Repeat != RepeatOff {
		t.Fatal("second ToggleRepeat did not set RepeatOff")
	}

	p.Stop()
	if p.State().HasTrack || p.State().Loaded {
		t.Fatal("Stop did not clear playback state")
	}
	if _, idx := p.QueueSnapshot(); idx != -1 {
		t.Fatalf("Stop left queue index %d", idx)
	}
}

func TestNaturalEOFAdvancesRepeatsAndReplays(t *testing.T) {
	r := newTestRig(t)
	p := r.p
	tracks := []Track{
		{Path: testFixture("tone44.flac"), Title: "First", Duration: 2},
		{Path: testFixture("mono.flac"), Title: "Second", Duration: 1.5},
	}
	p.PlayQueue(tracks, 0)
	s1 := r.lastSink(t)
	s1.drain(1 << 28) // 256 MiB cap: more than whole track
	p.tick()
	st := p.State()
	if st.Track.Title != "Second" || !st.Loaded || st.Seq != 2 {
		t.Fatalf("EOF did not advance to Second: %+v", st)
	}

	s2 := r.lastSink(t)
	s2.drain(1 << 28)
	p.tick()
	st = p.State()
	if st.Loaded || st.Paused || st.Position != 0 || !st.HasTrack {
		t.Fatalf("end-of-queue state = %+v, want stopped with HasTrack and Position 0", st)
	}

	// Play after queue end replays current queue item.
	p.TogglePause()
	st = p.State()
	if !st.Loaded || st.Seq <= 2 {
		t.Fatalf("Play after EOF did not reload track: %+v", st)
	}

	// RepeatAll wraps the last track back to index 0.
	p.ToggleRepeat()
	p.Jump(1)
	sLast := r.lastSink(t)
	sLast.drain(1 << 28)
	p.tick()
	_, idx := p.QueueSnapshot()
	if idx != 0 || !p.State().Loaded {
		t.Fatalf("RepeatAll at queue end did not wrap to 0: idx=%d st=%+v", idx, p.State())
	}
}

func TestSkippedMissingAndAllMissingBehavior(t *testing.T) {
	r := newTestRig(t)
	p := r.p
	missing := filepath.Join(t.TempDir(), "gone.flac")
	p.PlayQueue([]Track{
		{Path: missing, Title: "Missing"},
		{Path: testFixture("tone44.flac"), Title: "Valid"},
	}, 0)
	st := p.State()
	if !st.Loaded || st.Track.Title != "Valid" {
		t.Fatalf("valid track after missing was not loaded: %+v", st)
	}
	if !strings.Contains(st.Error, "Skipped missing file") || !strings.Contains(st.Error, missing) {
		t.Fatalf("skip notice missing path: %q", st.Error)
	}
	// Notice clears once playback has progressed enough to be readable.
	s := r.lastSink(t)
	s.drain(int(23 * outBytesPerSecond / 10))
	p.tick()
	if got := p.State().Error; got != "" {
		t.Fatalf("transient skip notice did not clear after playback progress: %q", got)
	}

	p.PlayQueue([]Track{{Path: missing, Title: "Gone"}}, 0)
	st = p.State()
	if st.HasTrack || st.Loaded || !strings.Contains(st.Error, missing) {
		t.Fatalf("single missing queue state = %+v, want clear HasTrack with path error", st)
	}
	p.ClearError()
	if p.State().Error != "" {
		t.Fatal("ClearError did not clear error")
	}
}

func TestCorruptFLACUnderRepeatAllStopsWithinBudget(t *testing.T) {
	full, err := os.ReadFile(testFixture("tone44.flac"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var paths []string
	for i := 0; i < 2; i++ {
		pth := filepath.Join(dir, string(rune('a'+i))+".flac")
		if err := os.WriteFile(pth, full[:len(full)/3], 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, pth)
	}

	r := newTestRig(t)
	p := r.p
	p.ToggleRepeat()
	p.PlayQueue([]Track{
		{Path: paths[0], Title: "Bad A"},
		{Path: paths[1], Title: "Bad B"},
	}, 0)

	// Step sink reads until playback stops (or fail if it never terminates).
	steps := 0
	for steps < 30 && p.State().Loaded {
		if s, ok := func() (pcmSink, bool) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if len(r.sinks) == 0 {
				return nil, false
			}
			return r.sinks[len(r.sinks)-1], true
		}(); ok {
			if fs, ok := s.(*fakeSink); ok {
				fs.drain(int(0.1 * outBytesPerSecond))
			}
		}
		p.tick()
		steps++
	}
	if p.State().Loaded {
		t.Fatalf("corrupt RepeatAll queue did not stop after 30 steps (sinks created=%d)", r.sinkCount())
	}
	if p.State().Error == "" {
		t.Fatal("stopped after decode errors without an Error message")
	}
	if r.sinkCount() > maxConsecutiveFailures+len(paths)+2 {
		t.Fatalf("too many sink loads (%d): looks like retry loop", r.sinkCount())
	}
	// Extra ticks must not keep advancing a stopped player.
	seqBefore := p.State().Seq
	p.tick()
	if p.State().Seq != seqBefore {
		t.Fatal("stopped player advanced on later tick")
	}
}

func TestAudioOutputFailureKeepsQueueAndCanRetry(t *testing.T) {
	r := newTestRig(t)
	r.sinkE = errors.New("pipewire daemon not running")
	p := r.p
	p.PlayQueue(threeTracks(), 0)
	st := p.State()
	if st.Loaded || !strings.Contains(st.Error, "Audio output unavailable") || !strings.Contains(st.Error, "pipewire daemon not running") {
		t.Fatalf("audio output error state = %+v", st)
	}
	if _, idx := p.QueueSnapshot(); idx != 0 {
		t.Fatalf("audio sink failure skipped queue index to %d", idx)
	}
	if r.sinkCount() != 0 {
		t.Fatalf("failed factory recorded %d sinks", r.sinkCount())
	}

	r.mu.Lock()
	r.sinkE = nil
	r.mu.Unlock()
	p.TogglePause()
	if !p.State().Loaded || p.State().Error != "" {
		t.Fatalf("Play retry after fixing audio output failed: %+v", p.State())
	}
}

func TestCallbacksOutsideLockAndConcurrentShutdown(t *testing.T) {
	var p *Player
	var cbCount int32
	var cbMu sync.Mutex
	p = New(func(State) {
		cbMu.Lock()
		cbCount++
		cbMu.Unlock()
		// Reading State inside callback must never deadlock on player mutex.
		_ = p.State()
	})
	t.Cleanup(p.Shutdown)
	p.sinkFactory = func(src io.Reader) (pcmSink, error) { return newFakeSink(src), nil }
	p.PlayQueue(threeTracks(), 0)
	if st := p.State(); !st.Loaded {
		t.Fatal("New-based player did not play with fake sink factory")
	}
	// Let the real background ticker run at least once.
	time.Sleep(160 * time.Millisecond)
	p.TogglePause()
	p.TogglePause()

	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); p.Shutdown() }()
		go func() { defer wg.Done(); p.Shutdown() }()
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent Shutdown calls hung")
	}
	if p.State().Loaded {
		t.Fatal("Shutdown left state.Loaded true")
	}
	p.PlayQueue(threeTracks(), 0)
	if p.State().Loaded {
		t.Fatal("PlayQueue after Shutdown started playback")
	}
	cbMu.Lock()
	defer cbMu.Unlock()
	if cbCount == 0 {
		t.Fatal("state callback was never invoked")
	}
}

func TestPlayerStateScrobbleHooksFields(t *testing.T) {
	r := newTestRig(t)
	p := r.p
	// Track with Duration=0 picks up decoded stream duration so Last.fm gets a real duration.
	p.PlayQueue([]Track{{Path: testFixture("tone44.flac"), Title: "Tone", Artist: "X"}}, 0)
	st := p.State()
	if st.Track.Duration < 1.95 || st.Track.Duration > 2.05 {
		t.Fatalf("computed Track.Duration = %v, want ~2s for scrobbling", st.Track.Duration)
	}
	if st.Seq != 1 || !st.Loaded || !st.HasTrack {
		t.Fatalf("scrobble trigger fields wrong: %+v", st)
	}
}
