package player

// Track is one playable file with the metadata the player exposes to the UI.
type Track struct {
	Path     string
	Title    string
	Artist   string
	Album    string
	Duration float64
}

// RepeatMode controls what happens after the last track.
type RepeatMode int

const (
	RepeatOff RepeatMode = iota
	RepeatAll
)

// Queue is the in-memory play order. It performs no I/O.
type Queue struct {
	tracks []Track
	index  int
	repeat RepeatMode
}

// NewQueue builds a queue and clamps the start index.
func NewQueue(tracks []Track, start int) *Queue {
	q := &Queue{tracks: append([]Track(nil), tracks...)}
	if len(q.tracks) == 0 {
		q.index = -1
		return q
	}
	if start < 0 {
		start = 0
	}
	if start >= len(q.tracks) {
		start = len(q.tracks) - 1
	}
	q.index = start
	return q
}

// Len returns the number of tracks.
func (q *Queue) Len() int { return len(q.tracks) }

// Index returns the current position, or -1 when empty.
func (q *Queue) Index() int { return q.index }

// Tracks returns a copy of the order.
func (q *Queue) Tracks() []Track { return append([]Track(nil), q.tracks...) }

// Current returns the current track.
func (q *Queue) Current() (Track, bool) {
	if q == nil || q.index < 0 || q.index >= len(q.tracks) {
		return Track{}, false
	}
	return q.tracks[q.index], true
}

// Jump moves to index i.
func (q *Queue) Jump(i int) (Track, bool) {
	if q == nil || i < 0 || i >= len(q.tracks) {
		return Track{}, false
	}
	q.index = i
	return q.tracks[q.index], true
}

// Next moves forward for a manual next action.
func (q *Queue) Next() (Track, bool) {
	if q == nil || len(q.tracks) == 0 {
		return Track{}, false
	}
	next := q.index + 1
	if next >= len(q.tracks) {
		if q.repeat != RepeatAll {
			return Track{}, false
		}
		next = 0
	}
	q.index = next
	return q.tracks[q.index], true
}

// Prev moves backward for a manual previous action.
func (q *Queue) Prev() (Track, bool) {
	if q == nil || q.index <= 0 || q.index >= len(q.tracks) {
		return Track{}, false
	}
	q.index--
	return q.tracks[q.index], true
}

// OnEOF advances after a track reaches its natural end.
func (q *Queue) OnEOF() (Track, bool) {
	if q == nil || len(q.tracks) == 0 {
		return Track{}, false
	}
	next := q.index + 1
	if next >= len(q.tracks) {
		if q.repeat != RepeatAll {
			return Track{}, false
		}
		next = 0
	}
	q.index = next
	return q.tracks[q.index], true
}

// Repeat returns the current repeat mode.
func (q *Queue) Repeat() RepeatMode {
	if q == nil {
		return RepeatOff
	}
	return q.repeat
}

// SetRepeat changes the repeat mode.
func (q *Queue) SetRepeat(mode RepeatMode) {
	if q != nil {
		q.repeat = mode
	}
}
