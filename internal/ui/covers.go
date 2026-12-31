package ui

import (
	"crypto/sha1"
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"contraculto.com/tocadiscos/internal/library"
)

const (
	maxCoverPixels   = 40_000_000
	maxMemCacheBytes = 64 << 20
	maxMemCacheItems = 600
)

var coverDecodeSem = make(chan struct{}, 2)

type coverCache struct {
	store *library.Store
	dir   string

	mu    sync.Mutex
	mem   map[string]image.Image
	order []string
	bytes int
}

func newCoverCache(store *library.Store) *coverCache {
	dir, err := os.UserCacheDir()
	if err == nil && dir != "" {
		dir = filepath.Join(dir, "tocadiscos", "covers")
	} else {
		root, mkErr := os.MkdirTemp("", "tocadiscos-covers-*")
		if mkErr != nil {
			dir = ""
		} else {
			_ = os.Chmod(root, 0o700)
			dir = root
		}
	}
	return &coverCache{
		store: store,
		dir:   dir,
		mem:   map[string]image.Image{},
	}
}

// image returns a square thumbnail for an album folder, or nil when there is no art.
// It is safe to call from goroutines.
func (c *coverCache) image(folder string, size int) image.Image {
	key := folder + "|" + itoa(size)
	c.mu.Lock()
	if img, ok := c.mem[key]; ok {
		c.mu.Unlock()
		return img
	}
	c.mu.Unlock()

	if c.store == nil {
		return nil
	}
	cover := c.store.CoverPath(folder)
	if cover == "" {
		c.remember(key, nil)
		return nil
	}
	disk := c.diskPath(folder, cover, size)
	if disk != "" {
		if img, err := readJPEG(disk); err == nil {
			c.remember(key, img)
			return img
		}
	}
	img, err := decodeSquareThumb(cover, size)
	if err != nil {
		c.remember(key, nil)
		return nil
	}
	if disk != "" {
		writeJPEG(disk, img)
	}
	c.remember(key, img)
	return img
}

func decodeSquareThumb(cover string, size int) (image.Image, error) {
	coverDecodeSem <- struct{}{}
	defer func() { <-coverDecodeSem }()
	src, err := readImage(cover)
	if err != nil {
		return nil, err
	}
	return squareThumb(src, size), nil
}

func (c *coverCache) reset() {
	c.mu.Lock()
	c.mem = map[string]image.Image{}
	c.order = nil
	c.bytes = 0
	c.mu.Unlock()
}

func (c *coverCache) forget(folder string) {
	prefix := folder + "|"
	c.mu.Lock()
	for k := range c.mem {
		if strings.HasPrefix(k, prefix) {
			delete(c.mem, k)
		}
	}
	c.recountLocked()
	c.mu.Unlock()
	if c.dir == "" {
		return
	}
	sum := sha1.Sum([]byte(folder))
	matches, _ := filepath.Glob(filepath.Join(c.dir, hex.EncodeToString(sum[:])+"-*.jpg"))
	for _, path := range matches {
		_ = os.Remove(path)
	}
}

func imageBytes(img image.Image) int {
	if img == nil {
		return 0
	}
	b := img.Bounds()
	return b.Dx() * b.Dy() * 4
}

func (c *coverCache) recountLocked() {
	c.bytes = 0
	kept := c.order[:0]
	seen := map[string]bool{}
	for _, k := range c.order {
		if _, ok := c.mem[k]; ok && !seen[k] {
			seen[k] = true
			kept = append(kept, k)
			c.bytes += imageBytes(c.mem[k])
		}
	}
	c.order = kept
	for k, img := range c.mem {
		if !seen[k] {
			c.order = append(c.order, k)
			c.bytes += imageBytes(img)
		}
	}
}

func (c *coverCache) remember(key string, img image.Image) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.mem[key]; !exists {
		c.order = append(c.order, key)
	}
	c.mem[key] = img
	c.bytes += imageBytes(img)
	for len(c.mem) > maxMemCacheItems || c.bytes > maxMemCacheBytes {
		if len(c.order) == 0 {
			break
		}
		oldest := c.order[0]
		c.order = c.order[1:]
		oldImg, ok := c.mem[oldest]
		if ok {
			c.bytes -= imageBytes(oldImg)
			delete(c.mem, oldest)
		}
	}
}

func (c *coverCache) diskPath(folder, cover string, size int) string {
	if c.dir == "" || cover == "" {
		return ""
	}
	sum := sha1.Sum([]byte(folder))
	var stamp string
	if fi, err := os.Stat(cover); err == nil {
		stamp = cover + "|" + itoa(int(fi.Size())) + "|" + itoa(int(fi.ModTime().UnixNano()))
	} else {
		stamp = cover
	}
	fs := sha1.Sum([]byte(stamp))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:])+"-"+hex.EncodeToString(fs[:4])+"-"+itoa(size)+".jpg")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func readImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err == nil && fi.Size() > 512<<20 {
		return nil, &os.PathError{Op: "decode", Path: path, Err: os.ErrInvalid}
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxCoverPixels/cfg.Height {
		return nil, &os.PathError{Op: "decode", Path: path, Err: os.ErrInvalid}
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	return img, err
}

func readJPEG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return jpeg.Decode(f)
}

func writeJPEG(path string, img image.Image) {
	if filepath.Dir(path) == "." || path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "thumb-*")
	if err != nil {
		return
	}
	name := tmp.Name()
	if err := jpeg.Encode(tmp, img, &jpeg.Options{Quality: 84}); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
	}
}

func squareThumb(src image.Image, size int) image.Image {
	b := src.Bounds()
	side := b.Dx()
	if b.Dy() < side {
		side = b.Dy()
	}
	if side <= 0 {
		return image.NewRGBA(image.Rect(0, 0, size, size))
	}
	x0 := b.Min.X + (b.Dx()-side)/2
	y0 := b.Min.Y + (b.Dy()-side)/2
	crop := image.Rect(x0, y0, x0+side, y0+side)
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
	return dst
}

// monogramBox renders the square fallback tile with initials.
func monogramBox(initials string, side float32, pal palette) fyne.CanvasObject {
	bg := canvas.NewRectangle(pal.paper)
	bg.StrokeWidth = 2
	bg.StrokeColor = pal.ink
	bg.CornerRadius = 0
	txt := displayText(initials, side*0.36, pal.accent)
	inner := container.NewStack(bg, container.NewCenter(txt))
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(side, side)), inner)
}

// imageBox renders a square cover with a 2px ink frame.
func imageBox(img image.Image, side float32, pal palette) fyne.CanvasObject {
	if img == nil {
		return monogramBox("?", side, pal)
	}
	im := canvas.NewImageFromImage(img)
	im.FillMode = canvas.ImageFillContain
	im.ScaleMode = canvas.ImageScaleSmooth
	im.CornerRadius = 0
	border := canvas.NewRectangle(color.Transparent)
	border.StrokeWidth = 2
	border.StrokeColor = pal.ink
	border.CornerRadius = 0
	inner := container.NewStack(im, border)
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(side, side)), inner)
}

func setBoxContent(holder *fyne.Container, obj fyne.CanvasObject) {
	holder.Objects = []fyne.CanvasObject{obj}
	holder.Refresh()
}
