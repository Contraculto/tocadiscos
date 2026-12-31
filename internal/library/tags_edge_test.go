package library

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestReadTagsShortID3HeadersDoNotPanic(t *testing.T) {
	for n := 3; n <= 9; n++ {
		data := make([]byte, n)
		copy(data, "ID3")
		for i := 3; i < n; i++ {
			data[i] = byte(0x40 + i)
		}
		path := filepath.Join(t.TempDir(), "short.mp3")
		writeTestFile(t, path, data)
		info, format, err := readTags(path)
		if err != nil {
			t.Fatalf("size %d: unexpected error: %v", n, err)
		}
		if format != "mp3" {
			t.Fatalf("size %d: format = %q, want mp3", n, format)
		}
		if info.Title != "" {
			t.Fatalf("size %d: unexpected title %q", n, info.Title)
		}
	}
}

func TestReadTagsTruncatedAndHugeID3HeaderBounded(t *testing.T) {
	// Header claims ~256 MiB body, file only holds one complete frame.
	frame := id3v23([][2]string{{"TIT2", "Partial Title"}, {"TPE1", "Partial Artist"}})
	body := frame[10:]
	bigClaim := syncsafeBytes(0x7ffffff)
	out := append([]byte{'I', 'D', '3', 3, 0, 0}, bigClaim...)
	out = append(out, body...)
	out = append(out, make([]byte, 200)...)
	path := filepath.Join(t.TempDir(), "truncated.mp3")
	writeTestFile(t, path, out)

	info, format, err := readTags(path)
	if err != nil {
		t.Fatal(err)
	}
	if format != "mp3" || info.Title != "Partial Title" || info.Artist != "Partial Artist" {
		t.Fatalf("partial tags lost: %+v format=%q", info, format)
	}

	// Sparse 64 MiB file with a header claiming the maximum 256 MiB tag size:
	// allocation is capped at maxID3TagSize.
	sparsePath := filepath.Join(t.TempDir(), "sparse.mp3")
	f, err := os.Create(sparsePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(out[:10]); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(64 << 20); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	sf, err := os.Open(sparsePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sf.Close() }()
	var head [10]byte
	copy(head[:], out[:10])
	if _, err := readID3(sf, head[:]); err != nil {
		t.Fatalf("readID3 on large sparse tag: %v", err)
	}
}

func TestDecodeTextNulCapsAndUTF16(t *testing.T) {
	latin := append([]byte{0}, []byte("Artist A\x00Artist B")...)
	if got := decodeText(latin); got != "Artist A" {
		t.Fatalf("latin1 multi-value got %q, want Artist A", got)
	}
	utf8Txt := append([]byte{3}, []byte("Canción\x00Otra")...)
	if got := decodeText(utf8Txt); got != "Canción" {
		t.Fatalf("utf8 NUL got %q", got)
	}

	u := utf16.Encode([]rune(" Héllo 世界 "))
	u = append(u, 0, 0)
	le := []byte{1, 0xff, 0xfe}
	for _, v := range u {
		le = append(le, byte(v), byte(v>>8))
	}
	if got := decodeText(le); got != "Héllo 世界" {
		t.Fatalf("utf16le trailing NUL/space got %q", got)
	}

	be := []byte{2}
	for _, v := range utf16.Encode([]rune("Second Value")) {
		be = append(be, byte(v>>8), byte(v))
	}
	be = append(be, 0, 0, 0, 0)
	if got := decodeText(be); got != "Second Value" {
		t.Fatalf("utf16be trailing NUL got %q", got)
	}

	longRunes := stringsRepeatRune('é', maxTextRunes+500)
	if got := decodeText(append([]byte{3}, []byte(longRunes)...)); utf8.RuneCountInString(got) != maxTextRunes {
		t.Fatalf("utf8 cap runes = %d, want %d", utf8.RuneCountInString(got), maxTextRunes)
	}
	if got := decodeText(append([]byte{0}, bytes.Repeat([]byte{0xe9}, maxTextRunes+10)...)); utf8.RuneCountInString(got) != maxTextRunes {
		t.Fatalf("latin1 cap runes = %d", utf8.RuneCountInString(got))
	}

	if got := first4("日本語試験abc"); got != "日本語試" {
		t.Fatalf("first4 multibyte = %q", got)
	}
	if got := first4("ééééé"); got != "éééé" {
		t.Fatalf("first4 accents = %q", got)
	}

	// Vorbis value cap
	vorbisFLAC := minimalFLAC([][2]string{{"TITLE", stringsRepeatRune('x', 5000)}}, 10)
	vp := filepath.Join(t.TempDir(), "cap.flac")
	writeTestFile(t, vp, vorbisFLAC)
	vinfo, _, err := readTags(vp)
	if err != nil || utf8.RuneCountInString(vinfo.Title) != maxTextRunes {
		t.Fatalf("vorbis title runes = %d err=%v", utf8.RuneCountInString(vinfo.Title), err)
	}
}

func stringsRepeatRune(r rune, n int) string {
	return strings.Repeat(string(r), n)
}

func TestReadID3ExtendedHeaderAndUnsync(t *testing.T) {
	dir := t.TempDir()

	// v2.3 extended header (size excludes the 4 size bytes)
	tit2 := id3v23([][2]string{{"TIT2", "After Ext"}, {"TPE1", "Artist After"}})
	frames := tit2[10:]
	v23Ext := []byte{0, 0, 0, 6, 0, 0, 0, 0, 0, 0}
	body23 := append(append([]byte{}, v23Ext...), frames...)
	f23 := &bytes.Buffer{}
	f23.Write([]byte{'I', 'D', '3', 3, 0, 0x40})
	f23.Write(syncsafeBytes(len(body23)))
	f23.Write(body23)
	p23 := filepath.Join(dir, "ext23.mp3")
	writeTestFile(t, p23, f23.Bytes())
	info, _, err := readTags(p23)
	if err != nil || info.Title != "After Ext" || info.Artist != "Artist After" {
		t.Fatalf("v2.3 extended header tags = %+v err=%v", info, err)
	}

	// v2.4 extended header (synchsafe size includes the 4 size bytes)
	frame24 := func(id, val string) []byte {
		data := append([]byte{3}, []byte(val)...)
		out := []byte{id[0], id[1], id[2], id[3]}
		out = append(out, syncsafeBytes(len(data))...)
		out = append(out, 0, 0)
		return append(out, data...)
	}
	ext24 := append(syncsafeBytes(12), make([]byte, 8)...)
	body24 := append(append([]byte{}, ext24...), frame24("TIT2", "V24 Title")...)
	body24 = append(body24, frame24("TALB", "V24 Album")...)
	f24 := &bytes.Buffer{}
	f24.Write([]byte{'I', 'D', '3', 4, 0, 0x40})
	f24.Write(syncsafeBytes(len(body24)))
	f24.Write(body24)
	p24 := filepath.Join(dir, "ext24.mp3")
	writeTestFile(t, p24, f24.Bytes())
	info, _, err = readTags(p24)
	if err != nil || info.Title != "V24 Title" || info.Album != "V24 Album" {
		t.Fatalf("v2.4 extended header tags = %+v err=%v", info, err)
	}

	// Corrupt extended header size never panics or loops.
	badExt := append([]byte{'I', 'D', '3', 3, 0, 0x40}, syncsafeBytes(8)...)
	badExt = append(badExt, 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0)
	bp := filepath.Join(dir, "badext.mp3")
	writeTestFile(t, bp, badExt)
	if _, _, err := readTags(bp); err != nil {
		t.Fatalf("bad extended header should not fail file read: %v", err)
	}

	// Unsynchronisation: UTF-16LE BOM 0xFF 0xFE was written as 0xFF 0x00 0xFE.
	rawText := []byte{1, 0xff, 0xfe, 0x48, 0, 0x69, 0, 0x00, 0x00}
	unsyncText := deTestUnsyncForWrite(rawText)
	frame := []byte{'T', 'I', 'T', '2'}
	fsz := make([]byte, 4)
	binary.BigEndian.PutUint32(fsz, uint32(len(rawText)))
	frame = append(frame, fsz...)
	frame = append(frame, 0, 0)
	frame = append(frame, unsyncText...)
	// Append a second frame after the unsynced payload to verify frame walk stays aligned.
	nextFrame := id3v23([][2]string{{"TPE1", "Clean Artist"}})
	frame = append(frame, nextFrame[10:]...)
	unsyncHead := append([]byte{'I', 'D', '3', 3, 0, 0x80}, syncsafeBytes(len(frame))...)
	up := filepath.Join(dir, "unsync.mp3")
	writeTestFile(t, up, append(unsyncHead, frame...))
	info, _, err = readTags(up)
	if err != nil || info.Title != "Hi" || info.Artist != "Clean Artist" {
		t.Fatalf("unsync tags = %+v (title want Hi, artist want Clean Artist) err=%v", info, err)
	}
}

func deTestUnsyncForWrite(b []byte) []byte {
	var out []byte
	for _, c := range b {
		out = append(out, c)
		if c == 0xff {
			out = append(out, 0)
		}
	}
	return out
}

func TestReadFLACLastNonStandardStreamInfoStops(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("fLaC")
	// STREAMINFO with last bit set but length 16 instead of 34
	buf.Write([]byte{0x80, 0, 0, 16})
	buf.Write(make([]byte, 16))
	// A fake Vorbis comment block after it that must never be read.
	comment := minimalFLAC([][2]string{{"TITLE", "Should Not Parse"}}, 5)
	vcBlock := comment[4+4+34:] // skip magic + streaminfo header + streaminfo
	buf.Write(vcBlock)

	p := filepath.Join(t.TempDir(), "weird.flac")
	writeTestFile(t, p, buf.Bytes())
	info, format, err := readTags(p)
	if err != nil || format != "flac" {
		t.Fatalf("format=%q err=%v", format, err)
	}
	if info.Title == "Should Not Parse" {
		t.Fatalf("parsed metadata past last metadata block: %+v", info)
	}
}

func TestMP3CBRSecondFrameVerification(t *testing.T) {
	dir := t.TempDir()
	// Single sync-looking header followed by non-audio bytes: CBR duration must be 0.
	fake := append([]byte{0xff, 0xfb, 0x90, 0x00}, make([]byte, 30000)...)
	p := filepath.Join(dir, "fake.mp3")
	writeTestFile(t, p, fake)
	info, _, err := readTags(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Duration != 0 {
		t.Fatalf("fake single sync header produced duration %v, want 0", info.Duration)
	}

	// Real repeated headers yield CBR estimate.
	real := filepath.Join(dir, "real.mp3")
	writeTestFile(t, real, minimalMP3(nil, 16000))
	info, _, err = readTags(real)
	if err != nil || math.Abs(info.Duration-1.0) > 0.05 {
		t.Fatalf("real CBR duration = %v err=%v", info.Duration, err)
	}

	// Xing VBR header on first frame still works without a second frame.
	xing := make([]byte, 200)
	copy(xing, []byte{0xff, 0xfb, 0x90, 0x00})
	copy(xing[4+32:], "Xing")
	binary.BigEndian.PutUint32(xing[4+32+4:], 1)
	binary.BigEndian.PutUint32(xing[4+32+8:], 100)
	xp := filepath.Join(dir, "xing.mp3")
	writeTestFile(t, xp, xing)
	info, _, err = readTags(xp)
	if err != nil || math.Abs(info.Duration-(100*1152.0/44100.0)) > 0.01 {
		t.Fatalf("xing duration = %v err=%v", info.Duration, err)
	}
}
