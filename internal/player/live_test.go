package player

import (
	"os"
	"testing"
	"time"
)

// TestLiveAudioOutput plays real audio through Oto (PulseAudio/PipeWire or ALSA).
// Opt-in with TOCA_AUDIO_TEST=1 on a machine with an audio server running.
func TestLiveAudioOutputPlaysAndSeeks(t *testing.T) {
	if os.Getenv("TOCA_AUDIO_TEST") == "" {
		t.Skip("set TOCA_AUDIO_TEST=1 to test real Oto audio output on this machine")
	}
	p := New(nil)
	defer p.Shutdown()
	p.SetVolume(8)
	p.PlayQueue([]Track{{Path: testFixture("tone44.flac"), Title: "Live Tone", Duration: 2}}, 0)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := p.State()
		if st.Error != "" {
			t.Fatalf("live playback error: %s", st.Error)
		}
		if st.Loaded && st.Position > 0.25 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	st := p.State()
	if !st.Loaded || st.Position <= 0.2 {
		t.Fatalf("audio output did not advance playback position: %+v", st)
	}

	p.TogglePause()
	if !p.State().Paused {
		t.Fatal("live TogglePause did not pause")
	}
	p1 := p.State().Position
	time.Sleep(250 * time.Millisecond)
	p2 := p.State().Position
	if diff := p2 - p1; diff > 0.2 {
		t.Fatalf("position advanced %vs while paused", diff)
	}

	p.Seek(1.5)
	if pos := p.State().Position; pos < 1.4 || pos > 1.8 {
		t.Fatalf("live Seek(1.5) position = %v", pos)
	}
	p.TogglePause()
	if p.State().Paused {
		t.Fatal("live resume failed")
	}
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if !p.State().Loaded {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	// Natural end of the 2s track stopped playback at Position 0.
	if p.State().Loaded && p.State().Position < 1.8 {
		t.Fatalf("track did not finish naturally: %+v", p.State())
	}
}
