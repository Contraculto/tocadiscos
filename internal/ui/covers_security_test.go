package ui

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func pngHeaderOnly(t *testing.T, w, h uint32) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.Write([]byte{137, 80, 78, 71, 13, 10, 26, 10})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], w)
	binary.BigEndian.PutUint32(ihdr[4:8], h)
	ihdr[8] = 8
	ihdr[9] = 2
	chunk := make([]byte, 4)
	binary.BigEndian.PutUint32(chunk, uint32(len(ihdr)))
	buf.Write(chunk)
	start := buf.Len()
	buf.WriteString("IHDR")
	buf.Write(ihdr)
	binary.BigEndian.PutUint32(chunk, crc32.ChecksumIEEE(buf.Bytes()[start:]))
	buf.Write(chunk)
	return buf.Bytes()
}

func TestReadImageRejectsOversizedPixelDimensionsBeforeDecode(t *testing.T) {
	dir := t.TempDir()
	bomb := filepath.Join(dir, "cover.png")
	if err := os.WriteFile(bomb, pngHeaderOnly(t, 100000, 100000), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readImage(bomb); err == nil {
		t.Fatal("expected pixel-cap rejection for 100000x100000 cover header")
	}

	small := filepath.Join(dir, "small.png")
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	img.Set(1, 1, color.RGBA{R: 220, A: 255})
	f, err := os.Create(small)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	got, err := readImage(small)
	if err != nil || got.Bounds().Dx() != 64 {
		t.Fatalf("small cover decode = %v, %v", got, err)
	}
}

func TestCoverDiskFingerprintAndForgetAndMemoryBudget(t *testing.T) {
	cache := &coverCache{dir: t.TempDir(), mem: map[string]image.Image{}}
	cover := filepath.Join(t.TempDir(), "cover.jpg")
	if err := os.WriteFile(cover, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	p1 := cache.diskPath("folder-a", cover, 96)
	if p1 == "" {
		t.Fatal("disk path empty")
	}
	if err := os.WriteFile(p1, []byte("cached"), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(cover, future, future); err != nil {
		t.Fatal(err)
	}
	p2 := cache.diskPath("folder-a", cover, 96)
	if p1 == p2 {
		t.Fatal("disk thumbnail key did not change with source mtime")
	}
	cache.forget("folder-a")
	if _, err := os.Stat(p1); !os.IsNotExist(err) {
		t.Fatalf("forget left stale disk thumbnail: %v", err)
	}

	big := image.NewRGBA(image.Rect(0, 0, 512, 512))
	for i := 0; i < 80; i++ {
		cache.remember(itoa(i), big)
	}
	if cache.bytes > maxMemCacheBytes || len(cache.mem) > maxMemCacheItems {
		t.Fatalf("memory cache exceeded budget: bytes=%d items=%d", cache.bytes, len(cache.mem))
	}
}
