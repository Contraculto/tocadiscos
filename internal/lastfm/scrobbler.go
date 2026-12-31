package lastfm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Sender is the subset of Client the scrobbler needs.
type Sender interface {
	UpdateNowPlaying(ctx context.Context, t Track) error
	Scrobble(ctx context.Context, t Track, timestamp int64) error
}

// PendingScrobble is one queued scrobble waiting for a retry.
type PendingScrobble struct {
	Artist    string  `json:"artist"`
	Title     string  `json:"title"`
	Album     string  `json:"album,omitempty"`
	Duration  float64 `json:"duration,omitempty"`
	Timestamp int64   `json:"timestamp"`
}

// Status is what the UI renders for the Last.fm row.
type Status struct {
	Connected bool
	Username  string
	Pending   int
	Scrobbled int
	LastError string
}

const maxPending = 500

// ShouldScrobble applies the Last.fm rule: tracks shorter than 30s never
// scrobble; otherwise scrobble at 50% or 4 minutes, whichever comes first.
func ShouldScrobble(duration, position float64) bool {
	if duration < 30 || position <= 0 {
		return false
	}
	threshold := duration * 0.5
	if threshold > 240 {
		threshold = 240
	}
	return position >= threshold
}

// Scrobbler tracks the current play, scrobbles at the threshold and retries
// failed submissions from a small JSON queue.
type Scrobbler struct {
	mu          sync.Mutex
	flushMu     sync.Mutex
	client      Sender
	username    string
	current     *Track
	startedAt   int64
	submitted   bool
	pending     []PendingScrobble
	pendingPath string
	pendingDir  string
	scrobbled   int
	lastError   string
	onStatus    func(Status)
}

// NewScrobbler loads any queued scrobbles from pendingPath.
func NewScrobbler(pendingPath string) *Scrobbler {
	s := &Scrobbler{pendingPath: pendingPath}
	if pendingPath != "" {
		s.pendingDir = filepath.Dir(pendingPath)
		if data, err := readFileLimited(pendingPath, 16<<20); err == nil {
			_ = json.Unmarshal(data, &s.pending)
		}
	}
	return s
}

// SetOnStatus installs the status callback and emits the current snapshot.
func (s *Scrobbler) SetOnStatus(cb func(Status)) {
	s.mu.Lock()
	s.onStatus = cb
	st := s.statusLocked()
	s.mu.Unlock()
	s.emit(st)
}

func (s *Scrobbler) emit(st Status) {
	s.mu.Lock()
	cb := s.onStatus
	s.mu.Unlock()
	if cb != nil {
		cb(st)
	}
}

func (s *Scrobbler) statusLocked() Status {
	return Status{
		Connected: s.client != nil,
		Username:  s.username,
		Pending:   len(s.pending),
		Scrobbled: s.scrobbled,
		LastError: s.lastError,
	}
}

// Status returns the current snapshot.
func (s *Scrobbler) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}

// SetClient connects an authorized sender and retries queued scrobbles.
func (s *Scrobbler) SetClient(username string, client Sender) {
	s.mu.Lock()
	s.client = client
	s.username = username
	if client != nil {
		s.lastError = ""
	}
	st := s.statusLocked()
	s.mu.Unlock()
	s.emit(st)
	if client != nil {
		go s.Flush()
	}
}

// TrackStarted records a new play and sends now playing.
func (s *Scrobbler) TrackStarted(t Track) {
	s.mu.Lock()
	c := s.client
	if c == nil || t.Artist == "" || t.Title == "" {
		s.current = nil
		s.mu.Unlock()
		return
	}
	copyTrack := t
	s.current = &copyTrack
	s.startedAt = time.Now().Unix()
	s.submitted = false
	s.mu.Unlock()
	go s.sendNowPlaying(c, t)
}

// Stop clears the current track without scrobbling.
func (s *Scrobbler) Stop() {
	s.mu.Lock()
	s.current = nil
	s.submitted = false
	s.mu.Unlock()
}

// Progress checks the Last.fm threshold for the current play.
func (s *Scrobbler) Progress(position float64) {
	s.mu.Lock()
	if s.client == nil || s.current == nil || s.submitted {
		s.mu.Unlock()
		return
	}
	if !ShouldScrobble(s.current.Duration, position) {
		s.mu.Unlock()
		return
	}
	s.submitted = true
	sc := PendingScrobble{
		Artist:    s.current.Artist,
		Title:     s.current.Title,
		Album:     s.current.Album,
		Duration:  s.current.Duration,
		Timestamp: s.startedAt,
	}
	s.mu.Unlock()
	go s.submit(sc)
}

func (s *Scrobbler) sendNowPlaying(c Sender, t Track) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.UpdateNowPlaying(ctx, t); err != nil {
		s.setError(err.Error())
	}
}

func (s *Scrobbler) submit(sc PendingScrobble) {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		s.enqueue(sc)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := c.Scrobble(ctx, Track{Artist: sc.Artist, Title: sc.Title, Album: sc.Album, Duration: sc.Duration}, sc.Timestamp)
	if err != nil {
		s.mu.Lock()
		s.lastError = err.Error()
		s.mu.Unlock()
		s.enqueue(sc)
		return
	}
	s.mu.Lock()
	s.scrobbled++
	s.lastError = ""
	st := s.statusLocked()
	s.mu.Unlock()
	s.emit(st)
	s.Flush()
}

func (s *Scrobbler) setError(msg string) {
	s.mu.Lock()
	s.lastError = msg
	st := s.statusLocked()
	s.mu.Unlock()
	s.emit(st)
}

func (s *Scrobbler) enqueue(sc PendingScrobble) {
	s.mu.Lock()
	if len(s.pending) >= maxPending {
		s.pending = s.pending[len(s.pending)-maxPending+1:]
	}
	s.pending = append(s.pending, sc)
	s.saveLocked()
	st := s.statusLocked()
	s.mu.Unlock()
	s.emit(st)
}

// Flush retries queued scrobbles in order.
func (s *Scrobbler) Flush() {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()
	for {
		s.mu.Lock()
		c := s.client
		if c == nil || len(s.pending) == 0 {
			s.mu.Unlock()
			return
		}
		item := s.pending[0]
		s.mu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := c.Scrobble(ctx, Track{Artist: item.Artist, Title: item.Title, Album: item.Album, Duration: item.Duration}, item.Timestamp)
		cancel()
		if err != nil {
			s.setError(err.Error())
			return
		}
		s.mu.Lock()
		if len(s.pending) > 0 {
			s.pending = s.pending[1:]
		}
		s.scrobbled++
		s.lastError = ""
		s.saveLocked()
		st := s.statusLocked()
		s.mu.Unlock()
		s.emit(st)
	}
}

func (s *Scrobbler) saveLocked() {
	if s.pendingPath == "" {
		return
	}
	if err := os.MkdirAll(s.pendingDir, 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(s.pending, "", "  ")
	if err != nil {
		return
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(s.pendingDir, "pending-*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return
	}
	if err := os.Rename(name, s.pendingPath); err != nil {
		_ = os.Remove(name)
	}
}
