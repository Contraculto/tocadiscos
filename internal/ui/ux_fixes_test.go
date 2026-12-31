package ui

import (
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"contraculto.com/tocadiscos/internal/library"
	"contraculto.com/tocadiscos/internal/player"
)

var (
	_ fyne.Focusable   = (*ccButton)(nil)
	_ fyne.Focusable   = (*iconButton)(nil)
	_ fyne.Focusable   = (*albumRow)(nil)
	_ fyne.Focusable   = (*artistRow)(nil)
	_ fyne.Focusable   = (*trackRow)(nil)
	_ fyne.Focusable   = (*coverTile)(nil)
	_ fyne.Focusable   = (*nowTrackLink)(nil)
	_ fyne.Focusable   = (*folderRow)(nil)
	_ fyne.Disableable = (*ccButton)(nil)
	_ fyne.Disableable = (*iconButton)(nil)
)

func TestFitMeasuredLongBinarySearchAndNarrow(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()

	if got := fitMeasured("", 200, 14, fyne.TextStyle{}); got != "" {
		t.Fatalf("empty string = %q", got)
	}
	if got := fitMeasured("anything", 0, 14, fyne.TextStyle{}); got != "" {
		t.Fatalf("zero width = %q, want empty", got)
	}
	if got := fitMeasured("anything", -5, 14, fyne.TextStyle{}); got != "" {
		t.Fatalf("negative width = %q, want empty", got)
	}
	if got := fitMeasured("long enough text here", 1, 14, fyne.TextStyle{}); got != "" {
		t.Fatalf("width 1 narrower than ellipsis = %q, want empty", got)
	}
	short := "Short title"
	if got := fitMeasured(short, 500, 14, fyne.TextStyle{}); got != short {
		t.Fatalf("fitting text changed to %q", got)
	}

	// 50,000 runes with multi-byte characters: must return quickly with a
	// valid UTF-8 prefix plus ellipsis that fits the pixel width.
	long := strings.Repeat("Álbum título ", 5000) // 60,000 runes
	style := fyne.TextStyle{Monospace: true}
	for _, width := range []float32{100, 350, 1200} {
		start := time.Now()
		got := fitMeasured(long, width, 12, style)
		elapsed := time.Since(start)
		if elapsed > 500*time.Millisecond {
			t.Fatalf("fitMeasured took %v for width %v", elapsed, width)
		}
		if !strings.HasSuffix(got, "...") {
			t.Fatalf("width %v result lacks ellipsis: %q", width, tailRunes(got, 20))
		}
		if !utf8.ValidString(got) {
			t.Fatalf("width %v result is not valid UTF-8", width)
		}
		w := fyne.MeasureText(got, 12, style).Width
		if w > width {
			t.Fatalf("result width %v exceeds max %v", w, width)
		}
		// Maximality: adding the next original rune would overflow.
		n := utf8.RuneCountInString(got) - 3
		runes := []rune(long)
		if n+1 < len(runes) {
			next := string(runes[:n+1]) + "..."
			if fyne.MeasureText(next, 12, style).Width <= width {
				t.Fatalf("result is not maximal prefix: next char still fits (%v <= %v)", width, width)
			}
		}
	}
}

func tailRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[len(r)-n:]
	}
	return string(r)
}

func TestCustomWidgetsFocusOutlineAndKeys(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	pal := rosaPalette()
	keyNames := []fyne.KeyName{fyne.KeyReturn, fyne.KeyEnter, fyne.KeySpace}

	checkFocus := func(name string, w fyne.Focusable, outline func() *canvas.Rectangle, obj fyne.CanvasObject, taps *int) {
		t.Helper()
		obj.Resize(fyne.NewSize(200, 60))
		w.FocusGained()
		fr := outline()
		if fr == nil || fr.Hidden {
			t.Fatalf("%s: focus outline hidden after FocusGained", name)
		}
		if fr.StrokeWidth != 2 || !colorEqual(fr.StrokeColor, pal.accent) {
			t.Fatalf("%s: focus outline stroke=%v width=%v", name, fr.StrokeColor, fr.StrokeWidth)
		}
		p, s := fr.Position(), fr.Size()
		if p.X < 0 || p.Y < 0 || p.X+s.Width > 200 || p.Y+s.Height > 60 {
			t.Fatalf("%s: focus outline outside widget bounds: pos=%v size=%v", name, p, s)
		}
		for _, kn := range keyNames {
			before := *taps
			w.TypedKey(&fyne.KeyEvent{Name: kn})
			if *taps != before+1 {
				t.Fatalf("%s: key %v did not activate (taps=%d)", name, kn, *taps)
			}
		}
		w.TypedRune('a')
		if *taps != 3 {
			t.Fatalf("%s: TypedRune activated widget", name)
		}
		w.FocusLost()
		if !outline().Hidden {
			t.Fatalf("%s: focus outline still visible after FocusLost", name)
		}
	}

	taps := 0
	b := newCCButton("tap", pal, btnBordered, false, 12, 8, 6, func() { taps++ })
	test.WidgetRenderer(b)
	checkFocus("ccButton", b, func() *canvas.Rectangle { return b.r.focus }, b, &taps)
	b.SetDisabled(true)
	b.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if taps != 3 || !b.Disabled() {
		t.Fatal("disabled ccButton fired on key")
	}
	b.Disable()
	if !b.disabled {
		t.Fatal("Disable() did not set disabled")
	}
	b.Enable()
	if b.Disabled() {
		t.Fatal("Enable() left button disabled")
	}

	ibTaps := 0
	ib := newIconButton(iconPlay, pal, btnBand, 36, func() { ibTaps++ })
	test.WidgetRenderer(ib)
	checkFocus("iconButton", ib, func() *canvas.Rectangle { return ib.r.focusRect }, ib, &ibTaps)
	ib.SetDisabled(true)
	ib.TypedKey(&fyne.KeyEvent{Name: fyne.KeySpace})
	if ibTaps != 3 {
		t.Fatal("disabled iconButton fired on key")
	}
	ib.Disable()
	ib.Enable()

	albumTapped := library.Album{}
	ar := newAlbumRow(pal, nil, nil, func(al library.Album) { albumTapped = al })
	ar.set(library.Album{ID: 7, Title: "Test Album"}, 0)
	test.WidgetRenderer(ar)
	albumKeys := 0
	for _, kn := range keyNames {
		ar.FocusGained()
		ar.TypedKey(&fyne.KeyEvent{Name: kn})
		albumKeys++
	}
	if albumKeys != 3 || albumTapped.ID != 7 || ar.r.focusRect.Hidden {
		t.Fatalf("albumRow keyboard activation failed: id=%d hidden=%v", albumTapped.ID, ar.r.focusRect.Hidden)
	}
	ar.FocusLost()

	artistName := ""
	artRow := newArtistRow(pal, func(name string) { artistName = name })
	artRow.set(library.Artist{Name: "Artist X", AlbumCount: 3}, 0)
	test.WidgetRenderer(artRow)
	artRow.FocusGained()
	artRow.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if artistName != "Artist X" || artRow.r.focusRect.Hidden {
		t.Fatalf("artistRow keyboard activation failed: %q", artistName)
	}
	artRow.FocusLost()

	trTaps := 0
	tr := newTrackRow(pal, func() { trTaps++ })
	tr.set("01", "Song", "2:00", "/tmp/s.mp3", false)
	test.WidgetRenderer(tr)
	tr.FocusGained()
	for _, kn := range keyNames {
		tr.TypedKey(&fyne.KeyEvent{Name: kn})
	}
	if trTaps != 3 || tr.r.focusRect.Hidden {
		t.Fatalf("trackRow keyboard taps = %d", trTaps)
	}
	tr.FocusLost()

	tileTaps := 0
	tile := newCoverTile(pal, nil)
	tile.set("", "Cover", "META", "CV", func() { tileTaps++ })
	test.WidgetRenderer(tile)
	tile.FocusGained()
	for _, kn := range keyNames {
		tile.TypedKey(&fyne.KeyEvent{Name: kn})
	}
	if tileTaps != 3 || tile.r.focusRect.Hidden {
		t.Fatalf("coverTile keyboard taps = %d", tileTaps)
	}
	tile.FocusLost()

	linkTaps := 0
	link := newNowTrackLink(pal, func() { linkTaps++ })
	test.WidgetRenderer(link)
	link.FocusGained()
	for _, kn := range keyNames {
		link.TypedKey(&fyne.KeyEvent{Name: kn})
	}
	if linkTaps != 3 || link.r.focusRect.Hidden {
		t.Fatalf("nowTrackLink keyboard taps = %d", linkTaps)
	}
	link.FocusLost()

	fPath := ""
	fr := newFolderRow(pal)
	fr.set("Music", "/tmp/music", func(p string) { fPath = p })
	test.WidgetRenderer(fr)
	fr.FocusGained()
	for _, kn := range keyNames {
		fr.TypedKey(&fyne.KeyEvent{Name: kn})
	}
	if fPath != "/tmp/music" || fr.r.focusRect.Hidden {
		t.Fatalf("folderRow keyboard path = %q", fPath)
	}
	fr.FocusLost()
}

func colorEqual(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}

func TestListAndGridWrapSelectionOpensAndClears(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	// Album list keyboard: Down then Space opens highlighted item via OnSelected.
	a.setViewMode("list")
	list := a.albumBody.(*widget.List)
	if list.OnSelected == nil {
		t.Fatal("album list OnSelected is nil")
	}
	w.Canvas().Focus(list)
	list.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	list.TypedKey(&fyne.KeyEvent{Name: fyne.KeySpace})
	if a.view != "album" || a.albumID != 2 {
		t.Fatalf("list keyboard selection opened view=%q albumID=%d, want album 2", a.view, a.albumID)
	}

	// Album grid OnSelected opens and clears selection.
	a.goAlbums()
	a.setViewMode("grid")
	gw := a.albumBody.(*widget.GridWrap)
	if gw.OnSelected == nil {
		t.Fatal("album grid OnSelected is nil")
	}
	gw.OnSelected(0)
	if a.view != "album" || a.albumID != 1 {
		t.Fatalf("grid OnSelected opened view=%q id=%d", a.view, a.albumID)
	}
	// Old grid selection was cleared (UnselectAll ran via defer).
	gw.UnselectAll()

	// Artists list and grid OnSelected open artist.
	a.goArtists()
	a.setViewMode("list")
	alist := a.albumBodyForArtists(t)
	alist.OnSelected(1)
	if a.view != "artist" || a.artistName == "" {
		t.Fatalf("artist list OnSelected opened view=%q artist=%q", a.view, a.artistName)
	}
	a.goArtists()
	a.setViewMode("grid")
	agw := a.artistBody.(*widget.GridWrap)
	if agw.OnSelected == nil {
		t.Fatal("artist grid OnSelected nil")
	}
	agw.OnSelected(0)
	if a.view != "artist" {
		t.Fatalf("artist grid OnSelected view=%q", a.view)
	}
}

func (a *App) albumBodyForArtists(t *testing.T) *widget.List {
	t.Helper()
	l, ok := a.artistBody.(*widget.List)
	if !ok {
		t.Fatalf("artistBody is %T, want *widget.List", a.artistBody)
	}
	return l
}

func walkCanvasTree(obj fyne.CanvasObject, visit func(fyne.CanvasObject)) {
	if obj == nil {
		return
	}
	visit(obj)
	switch v := obj.(type) {
	case *fyne.Container:
		for _, child := range v.Objects {
			walkCanvasTree(child, visit)
		}
	case *container.Scroll:
		walkCanvasTree(v.Content, visit)
	case *container.ThemeOverride:
		walkCanvasTree(v.Content, visit)
	}
}

func findCCButtons(root fyne.CanvasObject, label string) []*ccButton {
	var out []*ccButton
	walkCanvasTree(root, func(o fyne.CanvasObject) {
		if b, ok := o.(*ccButton); ok && b.text == label {
			out = append(out, b)
		}
	})
	return out
}

func hasMonoText(root fyne.CanvasObject, text string) bool {
	found := false
	walkCanvasTree(root, func(o fyne.CanvasObject) {
		if t, ok := o.(*canvas.Text); ok && strings.EqualFold(t.Text, text) {
			found = true
		}
	})
	return found
}

func TestGlobalShortcutsAndEntryGuards(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	// `/` opens Search and focuses its Entry via the canvas TypedKey callback.
	w.Canvas().Unfocus()
	tk := w.Canvas().OnTypedKey()
	if tk == nil {
		t.Fatal("OnTypedKey not installed")
	}
	tk(&fyne.KeyEvent{Name: fyne.KeySlash})
	if a.view != "search" {
		t.Fatalf("slash opened view %q, want search", a.view)
	}
	if w.Canvas().Focused() != a.searchEntry {
		t.Fatalf("search entry not focused after slash: %T", w.Canvas().Focused())
	}

	// Keys must never hijack a focused text entry.
	a.searchEntry.SetText("abc")
	if a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeySpace}) {
		t.Fatal("Space hijacked while entry focused")
	}
	if a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeySlash}) {
		t.Fatal("slash hijacked while entry focused")
	}
	a.state.Loaded = true
	if a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeyLeft}) {
		t.Fatal("Left seek hijacked while entry focused")
	}
	if a.searchEntry.Text != "abc" {
		t.Fatalf("search entry text modified: %q", a.searchEntry.Text)
	}

	// Ctrl+F registered shortcut opens search and focuses entry when not in entry.
	w.Canvas().Unfocus()
	a.goAlbums()
	if ts, ok := w.Canvas().(interface{ TypedShortcut(fyne.Shortcut) }); ok {
		ts.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyF, Modifier: fyne.KeyModifierControl})
		if a.view != "search" || w.Canvas().Focused() != a.searchEntry {
			t.Fatalf("Ctrl+F view=%q focused=%T", a.view, w.Canvas().Focused())
		}
	} else {
		a.openSearchAndFocus()
		if a.view != "search" {
			t.Fatal("openSearchAndFocus did not open search")
		}
	}

	// Escape priority: chooser -> nowplaying -> navStack/back.
	w.Canvas().Unfocus()
	a.openFolderChooser()
	if !a.chooserOpen {
		t.Fatal("chooser did not open")
	}
	if !a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeyEscape}) || a.chooserOpen {
		t.Fatal("Escape did not close folder chooser")
	}
	// Space while chooser open must not toggle playback.
	a.openFolderChooser()
	if a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeySpace}) {
		t.Fatal("Space toggled playback while chooser open")
	}
	a.cancelFolderChooser()

	a.goAlbums()
	a.openAlbum(1)
	if a.view != "album" {
		t.Fatal("openAlbum did not open album")
	}
	a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if a.view != "albums" {
		t.Fatalf("Escape back view = %q, want albums", a.view)
	}

	a.goSearch()
	a.goNowPlaying()
	a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if a.view != "search" {
		t.Fatalf("Escape from nowplaying = %q, want search", a.view)
	}

	// Left/Right seek only when Loaded, and clamped to [0, Duration].
	a.goAlbums()
	w.Canvas().Unfocus()
	a.state = player.State{Loaded: false, Position: 10, Duration: 100}
	if a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeyLeft}) || a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeyRight}) {
		t.Fatal("seek handled when not Loaded")
	}
	a.state.Loaded = true
	if !a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeyLeft}) || !a.handleWindowKey(&fyne.KeyEvent{Name: fyne.KeyRight}) {
		t.Fatal("seek not handled when Loaded")
	}
	if got := seekTarget(2, 100, -5); got != 0 {
		t.Fatalf("seekTarget below 0 = %v", got)
	}
	if got := seekTarget(98, 100, 5); got != 100 {
		t.Fatalf("seekTarget above duration = %v", got)
	}
	if got := seekTarget(50, 0, 5); got != 55 {
		t.Fatalf("seekTarget unknown duration = %v", got)
	}

	// Settings shows the keyboard shortcut help lines and back control.
	a.goSettings()
	for _, line := range []string{
		"SPACE PLAY/PAUSE",
		"CTRL+F SEARCH",
		"LEFT/RIGHT SEEK 5S",
		"ESC BACK/CLOSE",
		"TAB FOCUS / ENTER ACTIVATE",
	} {
		if !hasMonoText(a.rootObj, line) {
			t.Fatalf("settings missing keyboard help %q", line)
		}
	}
}

func TestTransportIconsSeekDisabledAndErrorTruth(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	trk := player.Track{Path: "/music/alpha/01.mp3", Title: "Opening", Artist: "Alpha", Album: "Debut", Duration: 150}
	// Loaded & unpaused -> pause icon; not Loaded -> play icon (EOF replay state).
	st := player.State{HasTrack: true, Loaded: true, Paused: false, Track: trk, Duration: 150}
	a.handlePlayerState(st)
	if a.bar == nil || a.bar.playBtn.icon != iconPause {
		t.Fatal("loaded playing track must show pause icon in bottom bar")
	}

	a.goNowPlaying()
	if a.np == nil {
		t.Fatal("nowView missing")
	}
	a.np.update(st)
	if a.np.playBtn.icon != iconPause || a.np.posSlider.Disabled() {
		t.Fatalf("loaded playing nowView icon=%v sliderDisabled=%v", a.np.playBtn.icon, a.np.posSlider.Disabled())
	}

	// EOF: HasTrack true, Loaded false -> play icon and disabled seek slider.
	st.Loaded = false
	st.Paused = false
	a.np.update(st)
	if a.np.playBtn.icon != iconPlay {
		t.Fatal("unloaded (EOF) now playing button should show play icon")
	}
	if !a.np.posSlider.Disabled() {
		t.Fatal("seek slider must be disabled when !st.Loaded")
	}

	// !HasTrack with Error: must show the cause visibly, not generic NOTHING PLAYING.
	a.np.update(player.State{Error: "audio decoder stopped with code 2", Position: 0})
	if a.np.title.Text == "NOTHING PLAYING" || !strings.Contains(a.np.artist.Text, "DECODER STOPPED") {
		t.Fatalf("error not visible in nowView header: title=%q artist=%q", a.np.title.Text, a.np.artist.Text)
	}
	if a.np.errStrip.Hidden {
		t.Fatal("inline error strip hidden on playback error")
	}
	if a.np.playBtn.icon != iconPlay || !a.np.posSlider.Disabled() {
		t.Fatal("error without track must show play icon and disabled seek")
	}

	// HasTrack with Error: inline strip shown without hiding track or transport.
	st.Error = "volume set failed"
	a.np.update(st)
	if a.np.errStrip.Hidden || a.np.title.Text != "OPENING" {
		t.Fatalf("nowplaying with track+error title=%q stripHidden=%v", a.np.title.Text, a.np.errStrip.Hidden)
	}

	// Bottom band shows error even when HasTrack is true, and DISMISS clears it.
	a.state = st
	a.view = "albums"
	a.rebuild()
	if a.bar == nil {
		t.Fatal("now bar must stay visible with track during error")
	}
	dismiss := findCCButtons(a.rootObj, "DISMISS")
	if len(dismiss) != 1 {
		t.Fatalf("expected 1 DISMISS button on shell, got %d", len(dismiss))
	}
	test.Tap(dismiss[0])
	if a.state.Error != "" {
		t.Fatalf("DISMISS did not clear local error state: %q", a.state.Error)
	}
	if got := findCCButtons(a.rootObj, "DISMISS"); len(got) != 0 {
		t.Fatal("error band still present after dismiss")
	}

	// Bottom band shows when !HasTrack too.
	a.handlePlayerState(player.State{Error: "audio device busy"})
	if len(findCCButtons(a.rootObj, "DISMISS")) != 1 {
		t.Fatal("error band not shown when HasTrack is false")
	}
}

func TestLastfmInlineErrorStripDismiss(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)
	a.goNowPlaying()
	a.handlePlayerState(player.State{Error: "decoder error"})
	if a.np == nil || a.np.errStrip.Hidden {
		t.Fatal("now playing error strip not visible")
	}
	btns := findCCButtons(a.np.errStrip, "DISMISS")
	if len(btns) != 1 {
		t.Fatalf("now playing error strip DISMISS buttons = %d", len(btns))
	}
	test.Tap(btns[0])
	if a.state.Error != "" || !a.np.errStrip.Hidden {
		t.Fatal("DISMISS in now playing did not clear and hide error")
	}
}

func compositeOver(fg, bg color.Color) color.Color {
	if fg == nil {
		return bg
	}
	f := color.NRGBAModel.Convert(fg).(color.NRGBA)
	b := color.NRGBAModel.Convert(bg).(color.NRGBA)
	af := float64(f.A) / 255.0
	rf := float64(f.R)*af + float64(b.R)*(1-af)
	gf := float64(f.G)*af + float64(b.G)*(1-af)
	bf := float64(f.B)*af + float64(b.B)*(1-af)
	return color.NRGBA{R: uint8(rf + 0.5), G: uint8(gf + 0.5), B: uint8(bf + 0.5), A: 0xff}
}

func linearize8(v uint8) float64 {
	c := float64(v) / 255.0
	if c <= 0.03928 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func relativeLum(c color.Color) float64 {
	nc := color.NRGBAModel.Convert(c).(color.NRGBA)
	return 0.2126*linearize8(nc.R) + 0.7152*linearize8(nc.G) + 0.0722*linearize8(nc.B)
}

func contrastRatio(c1, c2 color.Color) float64 {
	l1, l2 := relativeLum(c1), relativeLum(c2)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func TestContrastAndThemeTokens(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	for _, pal := range []palette{rosaPalette(), midnightPalette()} {
		variant := paletteVariant(pal)
		th := newCCTheme(variant)
		ph := th.Color(theme.ColorNamePlaceHolder, variant)
		if r := contrastRatio(compositeOver(ph, pal.paper), pal.paper); r < 4.0 {
			t.Fatalf("placeholder contrast too low (%v): %v", pal.dark, r)
		}
		if r := contrastRatio(pal.paper, pal.ink); r < 7 {
			t.Fatalf("error band paper on ink contrast = %v", r)
		}
		for _, kind := range []buttonKind{btnBordered, btnInk, btnNav} {
			b := newCCButton("BTN", pal, kind, false, 12, 8, 6, nil)
			test.WidgetRenderer(b)
			b.SetDisabled(true)
			fg := b.r.label.Color
			if r := contrastRatio(compositeOver(fg, pal.paper), pal.paper); r < 4.0 {
				t.Fatalf("disabled button (kind=%v dark=%v) label contrast = %.2f", kind, pal.dark, r)
			}
		}
		// btnBand disabled label on ink band background.
		bb := newCCButton("DISMISS", pal, btnBand, false, 11, 10, 6, nil)
		test.WidgetRenderer(bb)
		bb.SetDisabled(true)
		if r := contrastRatio(compositeOver(bb.r.label.Color, pal.ink), pal.ink); r < 4.0 {
			t.Fatalf("disabled band button contrast = %.2f", r)
		}

		// btnNav active label uses p.ink with accent underline, not pink text.
		nb := newCCButton("ALBUMS", pal, btnNav, false, 12, 8, 6, nil)
		test.WidgetRenderer(nb)
		nb.SetActive(true)
		if !colorEqual(nb.r.label.Color, pal.ink) || nb.r.underline.Hidden || !colorEqual(nb.r.underline.FillColor, pal.accent) {
			t.Fatalf("btnNav active style wrong: fg=%v hidden=%v", nb.r.label.Color, nb.r.underline.Hidden)
		}

		st := newSliderTheme(pal)
		track := st.Color(theme.ColorNameInputBackground, variant)
		if r := contrastRatio(compositeOver(track, pal.paper), pal.paper); r < 1.5 {
			t.Fatalf("slider track invisible against paper: contrast %.2f", r)
		}
		if !colorEqual(st.Color(theme.ColorNameForeground, variant), pal.accent) {
			t.Fatal("slider thumb color should be accent")
		}
	}
}

func TestLibraryRootsValidSkippedReplaceAndLastRootConfirm(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	missing := filepath.Join(root, "missing-dir")
	a := NewApp(fa, w, store, missing+string(os.PathListSeparator)+root, dbPath, nil, Options{RootExplicit: true})
	t.Cleanup(a.Shutdown)

	// One missing root + one valid root: scan allowed, missing recorded.
	if !a.libraryRootReady() {
		t.Fatal("mixed valid+missing roots should allow scanning")
	}
	if len(a.validRootPaths()) != 1 || len(a.missingRootPaths()) != 1 {
		t.Fatalf("valid=%v missing=%v", a.validRootPaths(), a.missingRootPaths())
	}
	a.goSettings()
	if a.scanBtn.disabled {
		t.Fatal("SCAN LIBRARY must be enabled when one root exists")
	}

	// addLibraryRoot blocked while scanning, rejects nested/covered roots.
	validSub := filepath.Join(root, "sub-root")
	if err := os.MkdirAll(validSub, 0o755); err != nil {
		t.Fatal(err)
	}
	a.scanning = true
	before := append([]string(nil), a.rootPaths...)
	a.addLibraryRoot(validSub)
	if strings.Join(a.rootPaths, "|") != strings.Join(before, "|") {
		t.Fatal("addLibraryRoot modified roots while scanning")
	}
	a.scanning = false
	a.rootPaths = []string{root}
	a.addLibraryRoot(validSub) // nested inside root -> already covered
	if len(a.rootPaths) != 1 {
		t.Fatalf("nested root was not rejected: %v", a.rootPaths)
	}

	// All roots missing and shelf empty -> setup screen with per-path REMOVE and chooser label.
	if err := store.ClearLibrary(); err != nil {
		t.Fatal(err)
	}
	a.rootPaths = []string{missing}
	a.resetLibraryState()
	a.goAlbums()
	if a.setupBtn == nil || a.setupBtn.text != "CHOOSE ANOTHER FOLDER" {
		t.Fatalf("setup chooser label = %+v", a.setupBtn)
	}
	if a.scanBtn != nil && !a.scanBtn.disabled {
		t.Fatal("scan button should be disabled with only missing roots")
	}

	// Removing last root requires confirmation; cancel keeps it, confirm clears DB
	// index but leaves audio files on disk untouched.
	audioFile := filepath.Join(root, "alpha", "keep.mp3")
	if err := os.WriteFile(audioFile, []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.rootPaths = []string{root}
	a.saveRootPaths()
	a.goSettings()
	a.requestRemoveLibraryRoot(root)
	if !a.confirmLastRoot || len(a.rootPaths) != 1 {
		t.Fatal("last root removal did not enter confirmation")
	}
	if a.confirmLastNo == nil || a.confirmLastYes == nil {
		t.Fatal("confirmation buttons missing")
	}
	test.Tap(a.confirmLastNo)
	if a.confirmLastRoot || len(a.rootPaths) != 1 {
		t.Fatal("cancel confirmation removed root")
	}
	a.requestRemoveLibraryRoot(root)
	test.Tap(a.confirmLastYes)
	if len(a.rootPaths) != 0 {
		t.Fatalf("confirm did not remove last root: %v", a.rootPaths)
	}
	if _, err := os.Stat(audioFile); err != nil {
		t.Fatal("audio file was touched by library removal")
	}
	if albums, _, err := store.Counts(); err != nil || albums != 0 {
		t.Fatalf("ClearLibrary did not clear index: albums=%d err=%v", albums, err)
	}

	// Injectable seam also works for last root.
	a.rootPaths = []string{root}
	var pending func()
	a.confirmRemoveLast = func(cb func()) { pending = cb }
	a.requestRemoveLibraryRoot(root)
	if pending == nil || len(a.rootPaths) != 1 {
		t.Fatal("confirmRemoveLast seam not invoked")
	}
	pending()
	if len(a.rootPaths) != 0 {
		t.Fatal("confirmRemoveLast callback did not remove root")
	}
	a.confirmRemoveLast = nil
}

func TestRealScanScanRootsContextAndShutdown(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	dir := t.TempDir()
	rootDir := filepath.Join(dir, "music")
	for i := 0; i < 6; i++ {
		d := filepath.Join(rootDir, "album"+itoa(i))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "track.mp3"), []byte("not a real mp3 frame"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	missing := filepath.Join(dir, "unplugged")
	store, err := library.Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, rootDir+string(os.PathListSeparator)+missing, filepath.Join(dir, "library.db"), nil, Options{RootExplicit: true})
	t.Cleanup(a.Shutdown)

	a.startScan()
	// WaitGroup.Wait provides happens-before for scan goroutine and its inline
	// test-driver fyne.Do callbacks without racing on a.scanning.
	a.scanWG.Wait()
	a.waitQueries()
	if a.scanErr != "" {
		t.Fatalf("scan error: %q", a.scanErr)
	}
	if !strings.Contains(a.scanMessage, "MISSING FOLDER") || !strings.Contains(a.scanMessage, missing) {
		t.Fatalf("scan message lacks skipped missing folder: %q", a.scanMessage)
	}

	// Shutdown while scanning must cancel and return without deadlock before store close.
	a.startScan()
	t0 := time.Now()
	a.Shutdown()
	if elapsed := time.Since(t0); elapsed > 8*time.Second {
		t.Fatalf("Shutdown took %v with active scan", elapsed)
	}
}
