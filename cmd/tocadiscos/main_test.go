package main

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
)

func TestDefaultMusicRoot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := defaultMusicRoot(); got != "" {
		t.Fatalf("defaultMusicRoot with no folders = %q, want empty", got)
	}
	musica := filepath.Join(home, "Música")
	if err := os.Mkdir(musica, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := defaultMusicRoot(); got != musica {
		t.Fatalf("defaultMusicRoot with Música = %q, want %q", got, musica)
	}
	music := filepath.Join(home, "Music")
	if err := os.Mkdir(music, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := defaultMusicRoot(); got != music {
		t.Fatalf("defaultMusicRoot prefers Music = %q, want %q", got, music)
	}
}

func TestCaptureWritesNonBlankImage(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	w := test.NewWindow(container.NewStack())
	defer w.Close()
	w.Resize(fyne.NewSize(640, 480))
	bg := canvas.NewRectangle(color.RGBA{R: 227, G: 18, B: 95, A: 255})
	w.SetContent(bg)

	out := filepath.Join(t.TempDir(), "shot.png")
	if err := capture(w, out); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() != 640 || b.Dy() != 480 {
		t.Fatalf("capture size = %v, want 640x480", b.Size())
	}
	r, g, bl, _ := img.At(b.Min.X+10, b.Min.Y+10).RGBA()
	if r>>8 != 227 || g>>8 != 18 || bl>>8 != 95 {
		t.Fatalf("captured pixel = (%d,%d,%d), want pink accent", r>>8, g>>8, bl>>8)
	}
}
