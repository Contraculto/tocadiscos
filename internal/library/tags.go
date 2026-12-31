package library

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// tagInfo is the metadata the scanner stores for one audio file.
type tagInfo struct {
	Artist      string
	AlbumArtist string
	Album       string
	Title       string
	Year        string
	Track       int
	TrackTotal  int
	Disc        int
	DiscTotal   int
	Duration    float64
}

const (
	maxID3TagSize = 32 << 20 // 32 MiB hard cap on ID3 tag body reads
	maxTextRunes  = 4096
)

// readTags reads MP3 (ID3v2/ID3v1) and FLAC (Vorbis comments and STREAMINFO)
// metadata plus duration. Parse failures return partial metadata; only an
// unreadable file is an error.
func readTags(path string) (tagInfo, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return tagInfo{}, "", err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return tagInfo{}, "", err
	}
	fileSize := fi.Size()

	head := make([]byte, 10)
	n, _ := io.ReadFull(f, head)
	head = head[:n]

	if n >= 4 && string(head[:4]) == "fLaC" {
		info := readFLAC(f, 0)
		return info, "flac", nil
	}
	if n >= 10 && string(head[:3]) == "ID3" {
		size := syncsafe(head[6:10])
		audioStart := int64(10 + size)
		if head[5]&0x10 != 0 {
			audioStart += 10
		}
		info, _ := readID3(f, head)
		fillFromID3v1(f, &info)
		var magic [4]byte
		if audioStart >= 10 {
			if _, err := f.ReadAt(magic[:], audioStart); err == nil && string(magic[:]) == "fLaC" {
				flacInfo := readFLAC(f, audioStart)
				mergeMissing(&info, flacInfo)
				return info, "flac", nil
			}
		}
		info.Duration = mp3Duration(f, fileSize, audioStart)
		return info, "mp3", nil
	}

	var info tagInfo
	fillFromID3v1(f, &info)
	if strings.EqualFold(filepath.Ext(path), ".flac") {
		info = readFLAC(f, 0)
		return info, "flac", nil
	}
	info.Duration = mp3Duration(f, fileSize, 0)
	return info, "mp3", nil
}

func mergeMissing(dst *tagInfo, src tagInfo) {
	if dst.Artist == "" {
		dst.Artist = src.Artist
	}
	if dst.AlbumArtist == "" {
		dst.AlbumArtist = src.AlbumArtist
	}
	if dst.Album == "" {
		dst.Album = src.Album
	}
	if dst.Title == "" {
		dst.Title = src.Title
	}
	if dst.Year == "" {
		dst.Year = src.Year
	}
	if dst.Track == 0 {
		dst.Track = src.Track
	}
	if dst.TrackTotal == 0 {
		dst.TrackTotal = src.TrackTotal
	}
	if dst.Disc == 0 {
		dst.Disc = src.Disc
	}
	if dst.DiscTotal == 0 {
		dst.DiscTotal = src.DiscTotal
	}
	if dst.Duration == 0 {
		dst.Duration = src.Duration
	}
}

// syncsafe decodes a 4-byte synchsafe integer.
func syncsafe(b []byte) int {
	return int(b[0]&0x7f)<<21 | int(b[1]&0x7f)<<14 | int(b[2]&0x7f)<<7 | int(b[3]&0x7f)
}

// ---------- ID3v2 ----------

func readID3(f *os.File, head []byte) (tagInfo, error) {
	var info tagInfo
	if len(head) < 10 {
		return info, nil
	}
	version := head[3]
	flags := head[5]
	size := syncsafe(head[6:10])
	var footerLen int64
	if flags&0x10 != 0 {
		footerLen = 10
	}
	var fileSize int64
	if fi, err := f.Stat(); err == nil {
		fileSize = fi.Size()
	}
	avail := fileSize - 10 - footerLen
	if avail < 0 {
		avail = 0
	}
	readSize := int64(size)
	if readSize > avail {
		readSize = avail
	}
	if readSize > maxID3TagSize {
		readSize = maxID3TagSize
	}

	if _, err := f.Seek(10, io.SeekStart); err != nil {
		return info, err
	}
	body := make([]byte, int(readSize))
	n, err := io.ReadFull(f, body)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return info, err
	}
	body = body[:n]

	if flags&0x80 != 0 {
		body = deUnsync(body)
	}
	if flags&0x40 != 0 && version >= 3 {
		if len(body) < 4 {
			return info, nil
		}
		skip := 0
		if version >= 4 {
			skip = syncsafe(body[:4])
		} else {
			skip = int(binary.BigEndian.Uint32(body[:4])) + 4
		}
		if skip < 4 || skip > len(body) {
			return info, nil
		}
		body = body[skip:]
	}

	if version == 2 {
		readID3v22(body, &info)
		return info, nil
	}
	frames := body
	for len(frames) >= 10 {
		id := string(frames[:4])
		if id[0] == 0 {
			break
		}
		var fsz int
		if version >= 4 {
			fsz = syncsafe(frames[4:8])
		} else {
			fsz = int(binary.BigEndian.Uint32(frames[4:8]))
		}
		if fsz <= 0 || 10+fsz > len(frames) {
			break
		}
		data := frames[10 : 10+fsz]
		frameUnsync := flags&0x80 == 0 && ((version >= 4 && frames[9]&0x02 != 0) || (version == 3 && frames[9]&0x80 != 0))
		if frameUnsync {
			data = deUnsync(data)
		}
		frames = frames[10+fsz:]
		switch id {
		case "TPE1":
			info.Artist = decodeText(data)
		case "TPE2":
			info.AlbumArtist = decodeText(data)
		case "TALB":
			info.Album = decodeText(data)
		case "TIT2":
			info.Title = decodeText(data)
		case "TDRC", "TYER":
			info.Year = first4(decodeText(data))
		case "TRCK":
			info.Track, info.TrackTotal = pair(decodeText(data))
		case "TPOS":
			info.Disc, info.DiscTotal = pair(decodeText(data))
		}
	}
	return info, nil
}

func deUnsync(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		out = append(out, b[i])
		if b[i] == 0xff && i+1 < len(b) && b[i+1] == 0x00 {
			i++
		}
	}
	return out
}

func readID3v22(body []byte, info *tagInfo) {
	frames := body
	for len(frames) >= 6 {
		id := string(frames[:3])
		if id[0] == 0 {
			break
		}
		fsz := int(frames[3])<<16 | int(frames[4])<<8 | int(frames[5])
		if fsz <= 0 || 6+fsz > len(frames) {
			break
		}
		data := frames[6 : 6+fsz]
		frames = frames[6+fsz:]
		switch id {
		case "TP1":
			info.Artist = decodeText(data)
		case "TP2":
			info.AlbumArtist = decodeText(data)
		case "TAL":
			info.Album = decodeText(data)
		case "TT2":
			info.Title = decodeText(data)
		case "TYE":
			info.Year = first4(decodeText(data))
		case "TRK":
			info.Track, info.TrackTotal = pair(decodeText(data))
		case "TPA":
			info.Disc, info.DiscTotal = pair(decodeText(data))
		}
	}
}

func fillFromID3v1(f *os.File, info *tagInfo) {
	fi, err := f.Stat()
	if err != nil || fi.Size() < 128 {
		return
	}
	buf := make([]byte, 128)
	if _, err := f.ReadAt(buf, fi.Size()-128); err != nil {
		return
	}
	if string(buf[:3]) != "TAG" {
		return
	}
	field := func(b []byte) string {
		if i := bytes.IndexByte(b, 0); i >= 0 {
			b = b[:i]
		}
		return truncateRunes(strings.TrimSpace(latin1(b)), maxTextRunes)
	}
	if info.Title == "" {
		info.Title = field(buf[3:33])
	}
	if info.Artist == "" {
		info.Artist = field(buf[33:63])
	}
	if info.Album == "" {
		info.Album = field(buf[63:93])
	}
	if info.Year == "" {
		info.Year = first4(field(buf[93:97]))
	}
	if info.Track == 0 && buf[125] == 0 && buf[126] != 0 {
		info.Track = int(buf[126])
	}
}

func decodeText(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	enc := b[0]
	body := b[1:]
	switch enc {
	case 0: // ISO-8859-1: first value before NUL terminator
		if i := bytes.IndexByte(body, 0); i >= 0 {
			body = body[:i]
		}
		if len(body) > maxTextRunes {
			body = body[:maxTextRunes]
		}
		return strings.TrimSpace(latin1(body))
	case 1, 2: // UTF-16 with BOM (2 = UTF-16BE, no BOM)
		data := body
		bigEndian := enc == 2
		if len(data) >= 2 {
			if data[0] == 0xFF && data[1] == 0xFE {
				bigEndian = false
				data = data[2:]
			} else if data[0] == 0xFE && data[1] == 0xFF {
				bigEndian = true
				data = data[2:]
			}
		}
		maxUnits := maxTextRunes * 2
		units := make([]uint16, 0, len(data)/2)
		for i := 0; i+1 < len(data) && len(units) < maxUnits; i += 2 {
			var u uint16
			if bigEndian {
				u = binary.BigEndian.Uint16(data[i : i+2])
			} else {
				u = binary.LittleEndian.Uint16(data[i : i+2])
			}
			if u == 0 {
				break
			}
			units = append(units, u)
		}
		return truncateRunes(strings.TrimSpace(string(utf16.Decode(units))), maxTextRunes)
	default: // 3 = UTF-8
		if i := bytes.IndexByte(body, 0); i >= 0 {
			body = body[:i]
		}
		return truncateRunes(strings.TrimSpace(string(body)), maxTextRunes)
	}
}

func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}

func first4(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > 4 {
		return string(r[:4])
	}
	return string(r)
}

func pair(s string) (int, int) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0
	}
	var a, b int
	if i := strings.IndexByte(s, '/'); i >= 0 {
		a = atoi(s[:i])
		b = atoi(s[i+1:])
	} else {
		a = atoi(s)
	}
	return a, b
}

func atoi(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	n := 0
	for i, c := range s {
		if c < '0' || c > '9' {
			if i == 0 {
				return 0
			}
			break
		}
		if n < 1<<30 {
			n = n*10 + int(c-'0')
		}
	}
	return n
}

// ---------- FLAC ----------

// readFLAC reads metadata blocks starting after the 4-byte magic at offset.
func readFLAC(f *os.File, offset int64) tagInfo {
	var info tagInfo
	if _, err := f.Seek(offset+4, io.SeekStart); err != nil {
		return info
	}
	for {
		hdr := make([]byte, 4)
		if _, err := io.ReadFull(f, hdr); err != nil {
			return info
		}
		last := hdr[0]&0x80 != 0
		blockType := hdr[0] & 0x7f
		length := int(hdr[1])<<16 | int(hdr[2])<<8 | int(hdr[3])
		switch blockType {
		case 0: // STREAMINFO
			if length != 34 {
				if _, err := f.Seek(int64(length), io.SeekCurrent); err != nil {
					return info
				}
				break
			}
			buf := make([]byte, 34)
			if _, err := io.ReadFull(f, buf); err != nil {
				return info
			}
			info.Duration = flacDuration(buf)
		case 4: // VORBIS_COMMENT
			if length > 16<<20 {
				if _, err := f.Seek(int64(length), io.SeekCurrent); err != nil {
					return info
				}
				break
			}
			buf := make([]byte, length)
			if _, err := io.ReadFull(f, buf); err != nil {
				return info
			}
			parseVorbis(buf, &info)
		default:
			if _, err := f.Seek(int64(length), io.SeekCurrent); err != nil {
				return info
			}
		}
		if last {
			return info
		}
	}
}

func flacDuration(streamInfo []byte) float64 {
	if len(streamInfo) < 18 {
		return 0
	}
	sampleRate := uint32(streamInfo[10])<<12 | uint32(streamInfo[11])<<4 | uint32(streamInfo[12])>>4
	totalSamples := uint64(streamInfo[13]&0x0f)<<32 |
		uint64(streamInfo[14])<<24 |
		uint64(streamInfo[15])<<16 |
		uint64(streamInfo[16])<<8 |
		uint64(streamInfo[17])
	if sampleRate == 0 {
		return 0
	}
	return float64(totalSamples) / float64(sampleRate)
}

func parseVorbis(b []byte, info *tagInfo) {
	trackTotal, discTotal := 0, 0
	if len(b) < 4 {
		return
	}
	vlen := int(binary.LittleEndian.Uint32(b))
	if vlen < 0 || vlen > len(b)-8 {
		return
	}
	p := 4 + vlen
	count := int(binary.LittleEndian.Uint32(b[p:]))
	p += 4
	for i := 0; i < count && p+4 <= len(b); i++ {
		l := int(binary.LittleEndian.Uint32(b[p:]))
		p += 4
		if l < 0 || l > len(b)-p {
			return
		}
		kv := string(b[p : p+l])
		p += l
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		v = truncateRunes(v, maxTextRunes)
		switch strings.ToLower(k) {
		case "artist":
			if info.Artist == "" {
				info.Artist = v
			}
		case "albumartist", "album artist":
			info.AlbumArtist = v
		case "album":
			info.Album = v
		case "title":
			info.Title = v
		case "date", "year":
			if info.Year == "" {
				info.Year = first4(v)
			}
		case "tracknumber":
			info.Track, info.TrackTotal = pair(v)
		case "tracktotal", "totaltracks":
			trackTotal = atoi(v)
		case "discnumber":
			info.Disc, info.DiscTotal = pair(v)
		case "disctotal", "totaldiscs":
			discTotal = atoi(v)
		}
	}
	if trackTotal > 0 {
		info.TrackTotal = trackTotal
	}
	if discTotal > 0 {
		info.DiscTotal = discTotal
	}
}

// ---------- MP3 duration ----------

var (
	mpeg1Layer3 = []int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
	mpeg2Layer3 = []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
	mpeg1Layer1 = []int{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448}
	mpeg2Layer1 = []int{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256}
	mpeg1Layer2 = []int{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384}
	mpeg2Layer2 = []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
)

type mpegHeader struct {
	version   int // 1, 2 or 25
	layer     int // 1, 2 or 3
	bitrate   int // kbps
	rate      int // Hz
	channels  int // 1 mono, 2 stereo
	samples   int // samples per frame
	frameSize int // bytes per frame including header
}

func parseMPEGHeader(b []byte) (mpegHeader, bool) {
	if len(b) < 4 {
		return mpegHeader{}, false
	}
	h := binary.BigEndian.Uint32(b[:4])
	if h&0xffe00000 != 0xffe00000 {
		return mpegHeader{}, false
	}
	var out mpegHeader
	switch (h >> 19) & 3 {
	case 3:
		out.version = 1
	case 2:
		out.version = 2
	case 0:
		out.version = 25
	default:
		return out, false
	}
	switch (h >> 17) & 3 {
	case 3:
		out.layer = 1
	case 2:
		out.layer = 2
	case 1:
		out.layer = 3
	default:
		return out, false
	}
	var table []int
	brIdx := int((h >> 12) & 15)
	if brIdx == 0 || brIdx >= 15 {
		return mpegHeader{}, false
	}
	switch {
	case out.version == 1 && out.layer == 3:
		table = mpeg1Layer3
	case out.version != 1 && out.layer == 3:
		table = mpeg2Layer3
	case out.version == 1 && out.layer == 1:
		table = mpeg1Layer1
	case out.version != 1 && out.layer == 1:
		table = mpeg2Layer1
	case out.version == 1 && out.layer == 2:
		table = mpeg1Layer2
	default:
		table = mpeg2Layer2
	}
	out.bitrate = table[brIdx]
	srIdx := int((h >> 10) & 3)
	if srIdx == 3 {
		return mpegHeader{}, false
	}
	rates := map[int][3]int{
		1:  {44100, 48000, 32000},
		2:  {22050, 24000, 16000},
		25: {11025, 12000, 8000},
	}[out.version]
	out.rate = rates[srIdx]
	if int((h>>6)&3) == 3 {
		out.channels = 1
	} else {
		out.channels = 2
	}
	pad := (int(h) >> 9) & 1
	switch out.layer {
	case 1:
		out.samples = 384
		out.frameSize = (12*out.bitrate*1000/out.rate + pad) * 4
	case 2:
		out.samples = 1152
		out.frameSize = 144*out.bitrate*1000/out.rate + pad
	case 3:
		coef := 72
		if out.version == 1 {
			out.samples = 1152
			coef = 144
		} else {
			out.samples = 576
		}
		out.frameSize = coef*out.bitrate*1000/out.rate + pad
	}
	return out, out.bitrate > 0 && out.rate > 0 && out.frameSize >= 4
}

func mp3Duration(f *os.File, fileSize, audioStart int64) float64 {
	end := fileSize
	if end >= 128 {
		var tag [3]byte
		if _, err := f.ReadAt(tag[:], end-128); err == nil && string(tag[:]) == "TAG" {
			end -= 128
		}
	}
	if audioStart < 0 {
		audioStart = 0
	}
	if audioStart >= end {
		return 0
	}
	// Scan the first 64 KiB for a valid frame header.
	window := int64(64 << 10)
	if max := end - audioStart; max < window {
		window = max
	}
	buf := make([]byte, window)
	n, _ := f.ReadAt(buf, audioStart)
	buf = buf[:n]
	frameOff := -1
	var hdr mpegHeader
	for i := 0; i+4 <= len(buf); i++ {
		if buf[i] == 0xff {
			if h, ok := parseMPEGHeader(buf[i:]); ok {
				frameOff = i
				hdr = h
				break
			}
		}
	}
	if frameOff < 0 {
		return 0
	}
	// Xing/Info VBR header carries the frame count.
	side := 0
	if hdr.layer == 3 {
		if hdr.version == 1 {
			if hdr.channels == 1 {
				side = 17
			} else {
				side = 32
			}
		} else if hdr.channels == 1 {
			side = 9
		} else {
			side = 17
		}
	}
	xingAt := frameOff + 4 + side
	if xingAt+12 <= len(buf) && (string(buf[xingAt:xingAt+4]) == "Xing" || string(buf[xingAt:xingAt+4]) == "Info") {
		flags := binary.BigEndian.Uint32(buf[xingAt+4 : xingAt+8])
		if flags&1 != 0 {
			frames := binary.BigEndian.Uint32(buf[xingAt+8 : xingAt+12])
			if frames > 0 && hdr.rate > 0 {
				return float64(frames) * float64(hdr.samples) / float64(hdr.rate)
			}
		}
	}
	if hdr.bitrate <= 0 || hdr.frameSize <= 0 {
		return 0
	}
	nextPos := audioStart + int64(frameOff) + int64(hdr.frameSize)
	if nextPos+4 > end {
		return 0
	}
	var next [4]byte
	if _, err := f.ReadAt(next[:], nextPos); err != nil {
		return 0
	}
	h2, ok := parseMPEGHeader(next[:])
	if !ok || h2.version != hdr.version || h2.layer != hdr.layer ||
		h2.rate != hdr.rate || h2.bitrate != hdr.bitrate {
		return 0
	}
	audioBytes := end - (audioStart + int64(frameOff))
	if audioBytes <= 0 {
		return 0
	}
	return float64(audioBytes) * 8 / float64(hdr.bitrate*1000)
}
