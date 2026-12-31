package ui

import (
	"testing"

	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"contraculto.com/tocadiscos/internal/library"
)

func TestFitAnton(t *testing.T) {
	if got := fitAnton("SHORT", 500, 26); got != "SHORT" {
		t.Fatalf("short title changed: %q", got)
	}
	long := "THIS IS A VERY LONG ALBUM TITLE THAT WILL NOT FIT IN THE ROW"
	got := fitAnton(long, 200, 26)
	if len([]rune(got)) >= len([]rune(long)) {
		t.Fatalf("long title not truncated: %q", got)
	}
	if got[len(got)-3:] != "..." {
		t.Fatalf("truncated title lacks ellipsis: %q", got)
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[float64]string{
		0:    "0:00",
		9:    "0:09",
		61:   "1:01",
		245:  "4:05",
		3599: "59:59",
		-5:   "0:00",
	}
	for in, want := range cases {
		if got := formatDuration(in); got != want {
			t.Errorf("formatDuration(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestThousandsAndCounts(t *testing.T) {
	cases := map[int]string{
		0:     "0",
		999:   "999",
		1000:  "1,000",
		2164:  "2,164",
		26805: "26,805",
	}
	for in, want := range cases {
		if got := thousands(in); got != want {
			t.Errorf("thousands(%d) = %q, want %q", in, got, want)
		}
	}
	if got := albumCountLabel(1); got != "1 ALBUM" {
		t.Errorf("albumCountLabel(1) = %q", got)
	}
	if got := albumCountLabel(2164); got != "2,164 ALBUMS" {
		t.Errorf("albumCountLabel(2164) = %q", got)
	}
	if got := trackCountLabel(1); got != "1 TRACK" {
		t.Errorf("trackCountLabel(1) = %q", got)
	}
}

func TestWrapDisplay(t *testing.T) {
	lines := wrapDisplay("A VERY LONG ALBUM TITLE FOR THE SHELF", 40, nil, 12)
	if len(lines) < 2 {
		t.Fatalf("expected wrapped lines, got %d", len(lines))
	}
	joined := ""
	for _, l := range lines {
		joined += l.(*canvas.Text).Text
	}
	if joined == "" {
		t.Fatal("wrapped output is empty")
	}
}

func TestPalettes(t *testing.T) {
	rosa := rosaPalette()
	if rosa.dark {
		t.Fatal("rosa must be light")
	}
	mid := midnightPalette()
	if !mid.dark {
		t.Fatal("midnight must be dark")
	}
	if got := paletteFor(theme.VariantLight); got.dark {
		t.Fatal("light variant mapped to dark palette")
	}
	if got := paletteFor(theme.VariantDark); !got.dark {
		t.Fatal("dark variant mapped to light palette")
	}
}

func TestMonoMeta(t *testing.T) {
	al := library.Album{Artist: "Lana Del Rey", Year: "2014"}
	if got := monoMeta(al); got != "LANA DEL REY · 2014" {
		t.Fatalf("monoMeta = %q", got)
	}
	al.Year = ""
	if got := monoMeta(al); got != "LANA DEL REY" {
		t.Fatalf("monoMeta without year = %q", got)
	}
}

func TestIconButtonStates(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	taps := 0
	b := newIconButton(iconPlay, rosaPalette(), btnBand, 36, func() { taps++ })
	r := test.WidgetRenderer(b)
	if got := r.MinSize(); got.Width != 36 || got.Height != 36 {
		t.Fatalf("icon button min size = %v", got)
	}
	b.MouseIn(nil)
	b.MouseMoved(nil)
	b.MouseOut()
	if b.Cursor() == nil {
		t.Fatal("icon button cursor is nil")
	}
	b.SetIcon(iconPause)
	b.SetIcon(iconPause)
	b.SetActive(true)
	b.SetActive(true)
	b.SetDisabled(true)
	if b.Cursor() == nil {
		t.Fatal("disabled icon button cursor is nil")
	}
	b.Tapped(nil)
	if taps != 0 {
		t.Fatal("disabled icon button fired")
	}
	b.SetDisabled(false)
	b.SetDisabled(false)
	test.Tap(b)
	if taps != 1 {
		t.Fatalf("icon button taps = %d, want 1", taps)
	}
	for _, ic := range []transportIcon{iconPrev, iconNext, iconPlay, iconBack} {
		b.SetIcon(ic)
		r.Refresh()
	}
}

func TestFolderRow(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	tapped := ""
	row := newFolderRow(rosaPalette())
	row.set("Music", "/tmp/music", func(p string) { tapped = p })
	r := test.WidgetRenderer(row)
	if got := r.MinSize(); got.Height != 44 {
		t.Fatalf("folder row min height = %v", got.Height)
	}
	row.MouseIn(nil)
	row.MouseMoved(nil)
	row.MouseOut()
	row.Tapped(nil)
	if tapped != "/tmp/music" {
		t.Fatalf("folder row tapped %q", tapped)
	}
	row.set("Rock", "/tmp/music/Rock", func(p string) { tapped = p })
	if row.name != "Rock" || row.path != "/tmp/music/Rock" {
		t.Fatalf("folder row set = %q %q", row.name, row.path)
	}
}
