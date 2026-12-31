package player

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
)

const (
	resampleQuality = 4
	pullFrameChunk  = 2048
	maxPullsPerRead = 64
)

// pcmSource decodes one MP3 or FLAC file and serves interleaved stereo float32
// little endian PCM at outSampleRate. Read and Seek are safe from the Oto audio
// goroutine and player control goroutines via mu.
type pcmSource struct {
	mu          sync.Mutex
	stream      beep.StreamSeekCloser
	resample    *beep.Resampler
	srcRate     beep.SampleRate
	duration    float64
	buf         bytes.Buffer
	framesBuf   [][2]float64
	delivered   int64 // output PCM bytes returned to the reader since track/seek start
	pullDone    bool
	termErr     error
	eofReachedB bool
	closed      bool
	closeOnce   sync.Once
}

func openPCMSource(path string) (*pcmSource, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".mp3" && ext != ".flac" {
		return nil, fmt.Errorf("unsupported audio format %q (supported: MP3 and FLAC)", ext)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var (
		s      beep.StreamSeekCloser
		format beep.Format
	)
	switch ext {
	case ".mp3":
		s, format, err = mp3.Decode(f)
	case ".flac":
		s, format, err = flac.Decode(f)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if format.SampleRate <= 0 || format.NumChannels <= 0 || format.NumChannels > 2 {
		_ = s.Close()
		return nil, fmt.Errorf("unsupported audio channel/rate format: %d channels at %d Hz", format.NumChannels, format.SampleRate)
	}
	dur := 0.0
	if s.Len() > 0 {
		dur = float64(s.Len()) / float64(format.SampleRate)
	}
	return &pcmSource{
		stream:    s,
		resample:  beep.Resample(resampleQuality, format.SampleRate, beep.SampleRate(outSampleRate), s),
		srcRate:   format.SampleRate,
		duration:  dur,
		framesBuf: make([][2]float64, pullFrameChunk),
	}, nil
}

func (s *pcmSource) sourceDuration() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.duration
}

func (s *pcmSource) pullOnce() {
	n, ok := s.resample.Stream(s.framesBuf)
	if n > 0 {
		chunk := make([]byte, n*outBytesPerFrame)
		for i := 0; i < n; i++ {
			binary.LittleEndian.PutUint32(chunk[i*8:], math.Float32bits(float32(s.framesBuf[i][0])))
			binary.LittleEndian.PutUint32(chunk[i*8+4:], math.Float32bits(float32(s.framesBuf[i][1])))
		}
		s.buf.Write(chunk)
	}
	if !ok {
		s.pullDone = true
		if e, hasErr := s.stream.(interface{ Err() error }); hasErr {
			s.termErr = e.Err()
		}
	}
}

func (s *pcmSource) Read(dst []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || len(dst) == 0 {
		return 0, io.EOF
	}
	pulls := 0
	for s.buf.Len() < len(dst) && !s.pullDone && pulls < maxPullsPerRead {
		pulls++
		s.pullOnce()
	}
	if s.pullDone && s.termErr != nil {
		return 0, s.termErr
	}
	if s.buf.Len() == 0 {
		if s.pullDone {
			s.eofReachedB = true
			return 0, io.EOF
		}
		return 0, nil
	}
	n, _ := s.buf.Read(dst)
	s.delivered += int64(n)
	if s.pullDone && s.termErr == nil && s.buf.Len() == 0 {
		s.eofReachedB = true
		return n, io.EOF
	}
	return n, nil
}

// Seek repositions in output PCM byte coordinates (io.SeekStart), flushing
// decoder resampler state so oto's Seek never serves pre-seek samples.
func (s *pcmSource) Seek(offset int64, whence int) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, errors.New("audio stream closed")
	}
	if whence != io.SeekStart {
		return 0, fmt.Errorf("unsupported seek whence %d", whence)
	}
	aligned := offset - (offset % outBytesPerFrame)
	if aligned < 0 {
		aligned = 0
	}
	targetSec := float64(aligned) / outBytesPerSecond
	maxSrcPos := s.stream.Len()
	srcPos := int(targetSec * float64(s.srcRate))
	if srcPos < 0 {
		srcPos = 0
	}
	if srcPos >= maxSrcPos {
		srcPos = maxSrcPos - 1
		if srcPos < 0 {
			srcPos = 0
		}
	}
	seekErr := s.stream.Seek(srcPos)
	s.resample = beep.Resample(resampleQuality, s.srcRate, beep.SampleRate(outSampleRate), s.stream)
	s.buf.Reset()
	s.pullDone = false
	s.termErr = nil
	s.eofReachedB = false
	s.delivered = aligned
	if seekErr != nil {
		return 0, seekErr
	}
	return aligned, nil
}

func (s *pcmSource) positionSeconds(bufferedBytes int) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.delivered - int64(bufferedBytes)
	if b < 0 {
		b = 0
	}
	pos := float64(b) / outBytesPerSecond
	if s.duration > 0 && pos > s.duration {
		return s.duration
	}
	return pos
}

func (s *pcmSource) eofReached() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.eofReachedB || (s.pullDone && s.termErr == nil && s.buf.Len() == 0)
}

func (s *pcmSource) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		_ = s.stream.Close()
	})
	return nil
}
