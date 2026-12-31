// Package player plays MP3 and FLAC audio in-process and manages the play queue.
package player

import (
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	maxConsecutiveFailures = 3
	tickerInterval         = 100 * time.Millisecond
)

// State is the snapshot the UI renders.
type State struct {
	Track    Track
	HasTrack bool
	Loaded   bool
	Paused   bool
	Position float64
	Duration float64
	Volume   float64
	Repeat   RepeatMode
	Error    string
	// Seq increments each time a track is loaded, including re-playing the
	// same path (repeat all with a one-track queue).
	Seq int
}

// Player decodes and plays MP3 and FLAC files through an internal audio engine.
type Player struct {
	mu      sync.Mutex
	q       *Queue
	state   State
	onState func(State)

	sink       pcmSink
	src        *pcmSource
	trackGen   uint64
	consecErr  int
	progressed bool
	// transientErr marks skip/failure notices that clear once playback progresses.
	transientErr bool
	closed       bool

	sinkFactory func(src io.Reader) (pcmSink, error) // nil uses the real Oto sink; tests inject a sink
	stopCh      chan struct{}
	doneCh      chan struct{}
	stopOnce    sync.Once
}

// New returns a player that publishes state through onState.
func New(onState func(State)) *Player {
	p := &Player{
		onState: onState,
		state:   State{Volume: 80},
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	go p.runTicker()
	return p
}

func (p *Player) runTicker() {
	defer close(p.doneCh)
	t := time.NewTicker(tickerInterval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			p.tick()
		case <-p.stopCh:
			return
		}
	}
}

func (p *Player) snapshotLocked() State {
	st := p.state
	if p.q != nil {
		st.Repeat = p.q.Repeat()
	}
	return st
}

func (p *Player) publishLocked() func() {
	st := p.snapshotLocked()
	cb := p.onState
	return func() {
		if cb != nil {
			cb(st)
		}
	}
}

// SetOnState replaces the state callback.
func (p *Player) SetOnState(cb func(State)) {
	p.mu.Lock()
	p.onState = cb
	p.mu.Unlock()
}

// QueueSnapshot returns the current play order and index.
func (p *Player) QueueSnapshot() ([]Track, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.q == nil {
		return nil, -1
	}
	return p.q.Tracks(), p.q.Index()
}

// State returns the current snapshot.
func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshotLocked()
}

// ClearError clears the current error message and publishes state if changed.
func (p *Player) ClearError() {
	p.mu.Lock()
	if p.state.Error == "" {
		p.mu.Unlock()
		return
	}
	p.state.Error = ""
	p.transientErr = false
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

// SetVolume stores volume in the 0..100 range and applies it to the sink.
func (p *Player) SetVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	p.mu.Lock()
	p.state.Volume = v
	if p.sink != nil {
		p.sink.SetVolume(v / 100)
	}
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

// PlayQueue replaces the queue and starts playback at start.
func (p *Player) PlayQueue(tracks []Track, start int) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	if len(tracks) == 0 {
		p.state.Error = "No tracks in queue"
		done := p.publishLocked()
		p.mu.Unlock()
		done()
		return
	}
	var repeat RepeatMode
	if p.q != nil {
		repeat = p.q.Repeat()
	} else {
		repeat = p.state.Repeat
	}
	p.q = NewQueue(tracks, start)
	p.q.SetRepeat(repeat)
	p.state.Repeat = repeat
	p.consecErr = 0
	p.state.Error = ""
	p.transientErr = false
	p.loadCurrentLocked()
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

// TogglePause flips pause, or reloads and replays the current track when stopped.
func (p *Player) TogglePause() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	if !p.state.Loaded || p.sink == nil {
		if p.q == nil || p.q.Len() == 0 {
			if !p.state.HasTrack {
				p.mu.Unlock()
				return
			}
			p.q = NewQueue([]Track{p.state.Track}, 0)
		}
		p.consecErr = 0
		p.loadCurrentLocked()
		done := p.publishLocked()
		p.mu.Unlock()
		done()
		return
	}
	if p.state.Paused {
		p.sink.Play()
		p.state.Paused = false
	} else {
		p.sink.Pause()
		p.state.Paused = true
	}
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

// Next advances to the next queue entry when one exists.
func (p *Player) Next() {
	p.mu.Lock()
	if p.closed || p.q == nil || p.q.Len() == 0 {
		p.mu.Unlock()
		return
	}
	if _, ok := p.q.Next(); !ok {
		p.mu.Unlock()
		return
	}
	p.consecErr = 0
	p.loadCurrentLocked()
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

// Prev seeks to the start mid-track, moves back, or restarts the first track.
func (p *Player) Prev() {
	p.mu.Lock()
	if p.closed || p.q == nil || p.q.Len() == 0 {
		p.mu.Unlock()
		return
	}
	p.consecErr = 0
	if p.state.Loaded && p.sink != nil && p.state.Position > 3 {
		p.seekLocked(0)
		done := p.publishLocked()
		p.mu.Unlock()
		done()
		return
	}
	if p.q.Index() > 0 {
		_, _ = p.q.Prev()
	}
	p.loadCurrentLocked()
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

// Jump plays the queue entry at index.
func (p *Player) Jump(index int) {
	p.mu.Lock()
	if p.closed || p.q == nil {
		p.mu.Unlock()
		return
	}
	if _, ok := p.q.Jump(index); !ok {
		p.mu.Unlock()
		return
	}
	p.consecErr = 0
	p.loadCurrentLocked()
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

// Seek jumps to an absolute position in seconds within the current track.
func (p *Player) Seek(seconds float64) {
	p.mu.Lock()
	if p.closed || !p.state.Loaded || p.sink == nil {
		p.mu.Unlock()
		return
	}
	p.seekLocked(seconds)
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

func (p *Player) seekLocked(seconds float64) {
	if seconds < 0 {
		seconds = 0
	}
	maxDur := p.state.Duration
	if p.src != nil {
		if d := p.src.sourceDuration(); d > 0 && (maxDur <= 0 || d < maxDur) {
			maxDur = d
		}
	}
	if maxDur > 0 && seconds > maxDur {
		seconds = maxDur
	}
	frames := int64(math.Round(seconds * float64(outSampleRate)))
	byteOffset := frames * outBytesPerFrame
	if _, err := p.sink.Seek(byteOffset, io.SeekStart); err != nil {
		p.state.Error = "Seek failed: " + shortDriverError(err)
		p.transientErr = false
		return
	}
	p.state.Position = float64(byteOffset) / outBytesPerSecond
}

// ToggleRepeat switches between repeat off and repeat all.
func (p *Player) ToggleRepeat() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	mode := RepeatAll
	if p.state.Repeat == RepeatAll || (p.q != nil && p.q.Repeat() == RepeatAll) {
		mode = RepeatOff
	}
	p.state.Repeat = mode
	if p.q != nil {
		p.q.SetRepeat(mode)
	}
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

// Stop stops playback, releases the open file and clears the queue.
func (p *Player) Stop() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closeSinkLocked()
	p.q = nil
	p.state.Track = Track{}
	p.state.HasTrack = false
	p.state.Loaded = false
	p.state.Paused = false
	p.state.Position = 0
	p.state.Duration = 0
	p.state.Error = ""
	p.transientErr = false
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

// Shutdown stops playback, closes open audio files and stops the ticker.
// It is idempotent and safe to call concurrently.
func (p *Player) Shutdown() {
	p.stopOnce.Do(func() {
		close(p.stopCh)
		<-p.doneCh
		p.mu.Lock()
		p.closed = true
		p.closeSinkLocked()
		p.state.Loaded = false
		p.state.Paused = false
		p.mu.Unlock()
	})
}

// closeSinkLocked stops Oto from reading before closing the decoder/file.
// Never holds src.mu during PauseAndStopReading (src.Read uses only src.mu).
func (p *Player) closeSinkLocked() {
	sink, src := p.sink, p.src
	p.sink = nil
	p.src = nil
	if sink != nil {
		sink.PauseAndStopReading()
	}
	if src != nil {
		_ = src.Close()
	}
}

// loadCurrentLocked opens the current queue item (skipping up to len(queue)
// unreadable entries) and starts its audio sink. It does not publish.
func (p *Player) loadCurrentLocked() {
	p.closeSinkLocked()
	p.transientErr = false
	if p.q == nil || p.q.Len() == 0 {
		p.state.Loaded = false
		p.state.HasTrack = false
		p.state.Paused = false
		return
	}
	n := p.q.Len()
	lastSkipMsg := ""
	for attempts := 0; attempts < n; attempts++ {
		track, ok := p.q.Current()
		if !ok {
			break
		}
		ps, err := openPCMSource(track.Path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				lastSkipMsg = "Skipped missing file: " + track.Path
			} else {
				lastSkipMsg = "Cannot play " + trackDisplay(track) + ": " + shortDriverError(err)
			}
			_, _ = p.q.OnEOF()
			continue
		}
		dur := track.Duration
		if dur <= 0 {
			dur = ps.sourceDuration()
		}
		track.Duration = dur
		sink, err := p.makeSink(ps)
		if err != nil {
			_ = ps.Close()
			p.state.Track = track
			p.state.HasTrack = true
			p.state.Loaded = false
			p.state.Paused = false
			p.state.Position = 0
			p.state.Duration = dur
			p.state.Error = audioOutputError(err)
			return
		}
		p.src = ps
		p.sink = sink
		p.trackGen++
		p.state.Track = track
		p.state.HasTrack = true
		p.state.Loaded = true
		p.state.Paused = false
		p.state.Position = 0
		p.state.Duration = dur
		p.state.Seq++
		p.progressed = false
		if lastSkipMsg != "" {
			p.state.Error = lastSkipMsg
			p.transientErr = true
		} else {
			p.state.Error = ""
		}
		sink.SetVolume(p.state.Volume / 100)
		sink.Play()
		return
	}

	p.state.HasTrack = false
	p.state.Track = Track{}
	p.state.Loaded = false
	p.state.Paused = false
	p.state.Position = 0
	p.state.Duration = 0
	if lastSkipMsg != "" {
		p.state.Error = lastSkipMsg
	} else {
		p.state.Error = "No playable tracks in queue"
	}
	p.transientErr = false
}

func (p *Player) tick() {
	p.mu.Lock()
	if p.closed || !p.state.Loaded || p.sink == nil || p.src == nil {
		p.mu.Unlock()
		return
	}
	if err := p.sink.DriverErr(); err != nil {
		p.closeSinkLocked()
		p.state.Loaded = false
		p.state.Paused = false
		p.state.Error = "Audio output error: " + shortDriverError(err)
		p.transientErr = false
		done := p.publishLocked()
		p.mu.Unlock()
		done()
		return
	}
	if err := p.sink.Err(); err != nil {
		p.handleStreamErrorLocked(shortDriverError(err))
		done := p.publishLocked()
		p.mu.Unlock()
		done()
		return
	}
	if !p.state.Paused && !p.sink.IsPlaying() && p.src.eofReached() {
		p.consecErr = 0
		p.state.Error = ""
		p.transientErr = false
		if p.q != nil {
			if _, ok := p.q.OnEOF(); ok {
				p.loadCurrentLocked()
				done := p.publishLocked()
				p.mu.Unlock()
				done()
				return
			}
		}
		p.closeSinkLocked()
		p.state.Loaded = false
		p.state.Paused = false
		p.state.Position = 0
		done := p.publishLocked()
		p.mu.Unlock()
		done()
		return
	}

	pos := p.src.positionSeconds(p.sink.BufferedSize())
	p.state.Position = pos
	if !p.progressed {
		noticeClear := pos >= 2 || (p.state.Duration > 0 && pos >= p.state.Duration*0.5)
		if noticeClear {
			p.progressed = true
			if p.transientErr {
				p.state.Error = ""
				p.transientErr = false
			}
		}
	}
	done := p.publishLocked()
	p.mu.Unlock()
	done()
}

func (p *Player) handleStreamErrorLocked(detail string) {
	failMsg := "Cannot play " + trackDisplay(p.state.Track) + ": " + detail
	p.consecErr++
	p.closeSinkLocked()
	if p.consecErr >= maxConsecutiveFailures || p.q == nil {
		p.state.Loaded = false
		p.state.Paused = false
		p.state.Position = 0
		p.state.Error = failMsg
		p.transientErr = false
		return
	}
	if _, ok := p.q.OnEOF(); !ok {
		p.state.Loaded = false
		p.state.Paused = false
		p.state.Position = 0
		p.state.Error = failMsg
		p.transientErr = false
		return
	}
	p.loadCurrentLocked()
	if !p.state.Loaded {
		p.state.Error = failMsg
		return
	}
	p.state.Error = failMsg
	p.transientErr = true
}

func trackDisplay(t Track) string {
	if t.Title != "" {
		return t.Title
	}
	if t.Path != "" {
		return filepath.Base(t.Path)
	}
	return "track"
}
