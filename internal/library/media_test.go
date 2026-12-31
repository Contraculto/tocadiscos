package library

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func syncsafeBytes(n int) []byte {
	return []byte{byte((n >> 21) & 0x7f), byte((n >> 14) & 0x7f), byte((n >> 7) & 0x7f), byte(n & 0x7f)}
}

func id3v23(frames [][2]string) []byte {
	var body bytes.Buffer
	for _, kv := range frames {
		data := append([]byte{3}, []byte(kv[1])...)
		body.WriteString(kv[0])
		sz := make([]byte, 4)
		binary.BigEndian.PutUint32(sz, uint32(len(data)))
		body.Write(sz)
		body.Write([]byte{0, 0})
		body.Write(data)
	}
	var out bytes.Buffer
	out.WriteString("ID3")
	out.Write([]byte{3, 0, 0})
	out.Write(syncsafeBytes(body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}

func minimalMP3(id3 []byte, audioBytes int) []byte {
	out := append([]byte(nil), id3...)
	frame := make([]byte, 417) // MPEG1 Layer III, 128 kbps, 44.1 kHz, stereo
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x00})
	for written := 0; written < audioBytes || written < 2*len(frame); written += len(frame) {
		out = append(out, frame...)
	}
	return out
}

func minimalID3v1(title, artist, album, year string, track byte) []byte {
	buf := make([]byte, 128)
	copy(buf[0:3], "TAG")
	copyPadded := func(dst []byte, s string) { copy(dst, []byte(s)) }
	copyPadded(buf[3:33], title)
	copyPadded(buf[33:63], artist)
	copyPadded(buf[63:93], album)
	copyPadded(buf[93:97], year)
	buf[126] = track
	buf[127] = 0
	return buf
}

func minimalFLAC(tags [][2]string, seconds float64) []byte {
	streaminfo := make([]byte, 34)
	const sampleRate = 44100
	totalSamples := uint64(seconds * sampleRate)
	streaminfo[10] = byte((sampleRate >> 12) & 0xff)
	streaminfo[11] = byte((sampleRate >> 4) & 0xff)
	streaminfo[12] = byte((sampleRate & 0xf) << 4) // mono, 16-bit
	streaminfo[13] = 0xf0 | byte((totalSamples>>32)&0x0f)
	streaminfo[14] = byte(totalSamples >> 24)
	streaminfo[15] = byte(totalSamples >> 16)
	streaminfo[16] = byte(totalSamples >> 8)
	streaminfo[17] = byte(totalSamples)

	var comment bytes.Buffer
	_ = binary.Write(&comment, binary.LittleEndian, uint32(0)) // vendor length
	_ = binary.Write(&comment, binary.LittleEndian, uint32(len(tags)))
	for _, kv := range tags {
		line := kv[0] + "=" + kv[1]
		_ = binary.Write(&comment, binary.LittleEndian, uint32(len(line)))
		comment.WriteString(line)
	}

	var out bytes.Buffer
	out.WriteString("fLaC")
	block := func(last bool, typ byte, data []byte) {
		h := byte(typ)
		if last {
			h |= 0x80
		}
		out.Write([]byte{h, byte(len(data) >> 16), byte(len(data) >> 8), byte(len(data))})
		out.Write(data)
	}
	block(false, 0, streaminfo)
	block(true, 4, comment.Bytes())
	out.Write(make([]byte, 64))
	return out.Bytes()
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
