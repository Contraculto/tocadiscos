package player

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func testFixture(name string) string {
	return filepath.Join("testdata", name)
}

func TestFLACSourceDecodesSeeksAndCloses(t *testing.T) {
	src, err := openPCMSource(testFixture("tone44.flac"))
	if err != nil {
		t.Fatal(err)
	}
	dur := src.sourceDuration()
	if math.Abs(dur-2.0) > 0.02 {
		t.Fatalf("duration = %v, want ~2s", dur)
	}
	data, err := io.ReadAll(src)
	if err != nil {
		t.Fatalf("io.ReadAll: %v", err)
	}
	gotSec := float64(len(data)) / outBytesPerSecond
	if math.Abs(gotSec-dur) > 0.03 {
		t.Fatalf("decoded PCM duration = %v, want ~%v (bytes=%d)", gotSec, dur, len(data))
	}

	// Seek to 0.5s in output PCM byte coordinates.
	wantOffset := int64(outBytesPerSecond * 0.5)
	wantOffset -= wantOffset % outBytesPerFrame
	pos, err := src.Seek(wantOffset, io.SeekStart)
	if err != nil || pos != wantOffset {
		t.Fatalf("Seek returned (%d, %v), want (%d, nil)", pos, err, wantOffset)
	}
	if got := src.positionSeconds(0); math.Abs(got-0.5) > 0.01 {
		t.Fatalf("position after Seek = %v, want ~0.5", got)
	}
	chunk := make([]byte, 3200)
	n, err := src.Read(chunk)
	if err != nil && !errors.Is(err, io.EOF) || n == 0 {
		t.Fatalf("read after Seek = %d, %v", n, err)
	}
	if got := src.positionSeconds(0); got <= 0.5 {
		t.Fatalf("position after read = %v, want >0.5", got)
	}

	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	if err := src.Close(); err != nil {
		t.Fatal("second Close failed:", err)
	}
	if n, err := src.Read(chunk); err != io.EOF || n != 0 {
		t.Fatalf("Read after Close = %d, %v, want 0, EOF", n, err)
	}
}

func TestFLACSourceResamples48kAndMonoDoublesChannels(t *testing.T) {
	src48, err := openPCMSource(testFixture("tone48.flac"))
	if err != nil {
		t.Fatal(err)
	}
	d48 := src48.sourceDuration()
	if math.Abs(d48-1.5) > 0.01 {
		t.Fatalf("48k source duration = %v, want ~1.5s", d48)
	}
	all, err := io.ReadAll(src48)
	if err != nil {
		t.Fatal(err)
	}
	_ = src48.Close()
	gotSec := float64(len(all)) / outBytesPerSecond
	if math.Abs(gotSec-d48) > 0.05 {
		t.Fatalf("resampled 48k->44.1k duration = %v, want ~%v", gotSec, d48)
	}

	mono, err := openPCMSource(testFixture("mono.flac"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = mono.Close() }()
	buf := make([]byte, 16000)
	n, err := mono.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) || n < 8000 {
		t.Fatalf("mono read = %d, %v", n, err)
	}
	nonZero := false
	for i := 0; i+8 <= n; i += 8 {
		l := math.Float32frombits(binary.LittleEndian.Uint32(buf[i:]))
		r := math.Float32frombits(binary.LittleEndian.Uint32(buf[i+4:]))
		if math.Abs(float64(l)-float64(r)) > 1e-6 {
			t.Fatalf("mono channels differ: L=%v R=%v", l, r)
		}
		if math.Abs(float64(l)) > 0.05 {
			nonZero = true
		}
	}
	if !nonZero {
		t.Fatal("decoded mono sine samples were all silence")
	}
}

func TestMP3SourceDecodesAndSeeks(t *testing.T) {
	src, err := openPCMSource(testFixture("tone.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	dur := src.sourceDuration()
	if dur < 2.8 || dur > 3.3 {
		t.Fatalf("mp3 duration = %v, want ~3s", dur)
	}
	if _, err := src.Seek(int64(outBytesPerSecond), io.SeekStart); err != nil {
		t.Fatalf("mp3 seek to 1s: %v", err)
	}
	if got := src.positionSeconds(0); math.Abs(got-1.0) > 0.02 {
		t.Fatalf("mp3 position after seek = %v, want ~1.0", got)
	}
	n, err := src.Read(make([]byte, 8000))
	if n == 0 || (err != nil && !errors.Is(err, io.EOF)) {
		t.Fatalf("mp3 read after seek = %d, %v", n, err)
	}
	if _, err := src.Seek(-50, io.SeekStart); err != nil {
		t.Fatalf("negative seek should clamp to 0: %v", err)
	}
}

func TestPCMSourceBadInputsReturnErrorsWithoutPanicking(t *testing.T) {
	if _, err := openPCMSource(filepath.Join(t.TempDir(), "missing.mp3")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file error = %v, want os.ErrNotExist", err)
	}
	txt := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(txt, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openPCMSource(txt); err == nil {
		t.Fatal("expected unsupported extension error")
	}
	short := filepath.Join(t.TempDir(), "short.mp3")
	if err := os.WriteFile(short, []byte("ID3"), 0o600); err != nil {
		t.Fatal(err)
	}
	src, err := openPCMSource(short)
	if err == nil {
		defer func() { _ = src.Close() }()
		_, _ = io.ReadAll(src)
	}

	// Truncated FLAC opens its header and fails cleanly mid-stream with Err() set.
	full, err := os.ReadFile(testFixture("tone44.flac"))
	if err != nil {
		t.Fatal(err)
	}
	truncPath := filepath.Join(t.TempDir(), "trunc.flac")
	if err := os.WriteFile(truncPath, full[:len(full)/3], 0o600); err != nil {
		t.Fatal(err)
	}
	tsrc, err := openPCMSource(truncPath)
	if err != nil {
		return // failed at header decode: also clean
	}
	defer func() { _ = tsrc.Close() }()
	_, err = io.ReadAll(tsrc)
	if err == nil {
		t.Fatal("expected decode error from truncated FLAC stream")
	}
	if tsrc.eofReached() {
		t.Fatal("eofReached must be false when terminal read failed with an error")
	}
}
