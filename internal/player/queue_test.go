package player

import "testing"

func tracks(n int) []Track {
	out := make([]Track, n)
	for i := range out {
		out[i] = Track{Path: "track" + string(rune('a'+i)), Title: string(rune('A' + i))}
	}
	return out
}

func TestQueueStartClamp(t *testing.T) {
	q := NewQueue(tracks(3), 9)
	if cur, ok := q.Current(); !ok || cur.Title != "C" {
		t.Fatalf("clamped current = %+v, %v", cur, ok)
	}
	q = NewQueue(tracks(3), -2)
	if cur, ok := q.Current(); !ok || cur.Title != "A" {
		t.Fatalf("negative start = %+v, %v", cur, ok)
	}
	empty := NewQueue(nil, 0)
	if _, ok := empty.Current(); ok {
		t.Fatal("empty queue returned a current track")
	}
	if empty.Index() != -1 {
		t.Fatalf("empty index = %d", empty.Index())
	}
}

func TestQueueNextPrevBounds(t *testing.T) {
	q := NewQueue(tracks(3), 0)
	if cur, ok := q.Prev(); ok {
		t.Fatalf("prev at start should fail, got %+v", cur)
	}
	if cur, ok := q.Next(); !ok || cur.Title != "B" {
		t.Fatalf("next = %+v, %v", cur, ok)
	}
	if cur, ok := q.Next(); !ok || cur.Title != "C" {
		t.Fatalf("next = %+v, %v", cur, ok)
	}
	if _, ok := q.Next(); ok {
		t.Fatal("next past end with repeat off should fail")
	}
	if cur, ok := q.Prev(); !ok || cur.Title != "B" {
		t.Fatalf("prev = %+v, %v", cur, ok)
	}
}

func TestQueueEOFAndRepeat(t *testing.T) {
	q := NewQueue(tracks(2), 0)
	if cur, ok := q.OnEOF(); !ok || cur.Title != "B" {
		t.Fatalf("eof advance = %+v, %v", cur, ok)
	}
	if _, ok := q.OnEOF(); ok {
		t.Fatal("eof past end with repeat off should stop")
	}
	q.SetRepeat(RepeatAll)
	if cur, ok := q.OnEOF(); !ok || cur.Title != "A" {
		t.Fatalf("repeat wrap = %+v, %v", cur, ok)
	}
	q.Jump(1)
	if cur, ok := q.Next(); !ok || cur.Title != "A" {
		t.Fatalf("manual next with repeat all = %+v, %v", cur, ok)
	}
}

func TestQueueJump(t *testing.T) {
	q := NewQueue(tracks(3), 0)
	if _, ok := q.Jump(5); ok {
		t.Fatal("jump out of range should fail")
	}
	if cur, ok := q.Jump(2); !ok || cur.Title != "C" {
		t.Fatalf("jump = %+v, %v", cur, ok)
	}
	if q.Index() != 2 {
		t.Fatalf("index = %d", q.Index())
	}
}
