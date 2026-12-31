package player

import (
	"fmt"
	"io"
	"strings"
	"sync"

	otolib "github.com/ebitengine/oto/v3"
)

const (
	outSampleRate     = 44100
	outBytesPerFrame  = 8 // stereo float32 little endian
	outBytesPerSecond = float64(outSampleRate * outBytesPerFrame)
)

// pcmSink is the playback target for decoded PCM bytes. *oto.Player methods
// match these operations; DriverErr also reports fatal audio driver errors.
type pcmSink interface {
	Play()
	Pause()
	PauseAndStopReading()
	Seek(offset int64, whence int) (int64, error)
	SetVolume(volume float64)
	IsPlaying() bool
	BufferedSize() int
	Err() error
	DriverErr() error
}

// Oto allows only one Context per process and has no Context.Close, so the
// process shares one context and stops individual players via PauseAndStopReading.
var sharedAudioContext struct {
	mu  sync.Mutex
	ctx *otolib.Context
	err error
}

func getOtoContext() (*otolib.Context, error) {
	sharedAudioContext.mu.Lock()
	defer sharedAudioContext.mu.Unlock()
	if sharedAudioContext.ctx != nil {
		return sharedAudioContext.ctx, nil
	}
	if sharedAudioContext.err != nil {
		return nil, sharedAudioContext.err
	}
	ctx, ready, err := otolib.NewContext(&otolib.NewContextOptions{
		SampleRate:      outSampleRate,
		ChannelCount:    2,
		Format:          otolib.FormatFloat32LE,
		ApplicationName: "Tocadiscos",
	})
	if err != nil {
		sharedAudioContext.err = err
		return nil, err
	}
	<-ready
	if err := ctx.Err(); err != nil {
		sharedAudioContext.err = err
		return nil, err
	}
	sharedAudioContext.ctx = ctx
	return ctx, nil
}

type otoSink struct {
	player *otolib.Player
	ctx    *otolib.Context
}

func (s *otoSink) Play()                              { s.player.Play() }
func (s *otoSink) Pause()                             { s.player.Pause() }
func (s *otoSink) PauseAndStopReading()               { s.player.PauseAndStopReading() }
func (s *otoSink) Seek(o int64, w int) (int64, error) { return s.player.Seek(o, w) }
func (s *otoSink) SetVolume(v float64)                { s.player.SetVolume(v) }
func (s *otoSink) IsPlaying() bool                    { return s.player.IsPlaying() }
func (s *otoSink) BufferedSize() int                  { return s.player.BufferedSize() }
func (s *otoSink) Err() error                         { return s.player.Err() }
func (s *otoSink) DriverErr() error                   { return s.ctx.Err() }

func newOtoSink(src io.Reader) (pcmSink, error) {
	ctx, err := getOtoContext()
	if err != nil {
		return nil, err
	}
	return &otoSink{player: ctx.NewPlayer(src), ctx: ctx}, nil
}

func shortDriverError(err error) string {
	if err == nil {
		return ""
	}
	s := strings.Join(strings.Fields(err.Error()), " ")
	r := []rune(s)
	if len(r) > 240 {
		return string(r[:240]) + "..."
	}
	return s
}

func (p *Player) makeSink(src io.Reader) (pcmSink, error) {
	if p.sinkFactory != nil {
		return p.sinkFactory(src)
	}
	return newOtoSink(src)
}

func audioOutputError(err error) string {
	return fmt.Sprintf("Audio output unavailable: %s", shortDriverError(err))
}
