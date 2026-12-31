package ui

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"contraculto.com/tocadiscos/internal/library"
	"contraculto.com/tocadiscos/internal/player"
)

func TestWrapLinesMeasuredAndWrapTextResize(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()

	paragraph := "The quick brown fox jumps over the lazy dog and keeps running through the woods toward the riverbank."
	for _, maxW := range []float32{180, 360, 600} {
		lines := wrapLines(paragraph, maxW, 15, fyne.TextStyle{}, nil)
		if len(lines) < 2 {
			t.Fatalf("expected multiple lines at width %v, got %v", maxW, lines)
		}
		for _, line := range lines {
			w := fyne.MeasureText(line, 15, fyne.TextStyle{}).Width
			if w > maxW+1 {
				t.Fatalf("line width %v exceeds maxWidth %v: %q", w, maxW, line)
			}
		}
		joined := strings.Join(lines, " ")
		if strings.Join(strings.Fields(joined), " ") != strings.Join(strings.Fields(paragraph), " ") {
			t.Fatalf("wrapLines lost or reordered words: %q", joined)
		}
	}

	// Very long unbroken token must be split by measured width, never overflow.
	longWord := strings.Repeat("abcdefghij", 20)
	lines := wrapLines(longWord, 120, 14, fyne.TextStyle{}, nil)
	if len(lines) < 5 {
		t.Fatalf("expected long word split into multiple lines, got %d", len(lines))
	}
	for _, line := range lines {
		if fyne.MeasureText(line, 14, fyne.TextStyle{}).Width > 120 {
			t.Fatalf("long-word fragment wider than 120px: %q", line)
		}
	}
	if strings.Join(lines, "") != longWord {
		t.Fatal("long word characters lost while splitting")
	}

	wt := newWrapText(paragraph, 14, rosaPalette().ink)
	r := test.WidgetRenderer(wt)
	wt.Resize(fyne.NewSize(260, 100))
	r.Layout(fyne.NewSize(260, 100))
	narrowCount := len(wt.lines)
	narrowMinH := r.MinSize().Height
	wt.Resize(fyne.NewSize(560, 100))
	r.Layout(fyne.NewSize(560, 100))
	wideCount := len(wt.lines)
	if narrowCount <= wideCount {
		t.Fatalf("expected more wrapped lines at 260px (%d) than 560px (%d)", narrowCount, wideCount)
	}
	if r.MinSize().Height >= narrowMinH {
		t.Fatalf("MinSize height should shrink on wider width: narrow=%v wide=%v", narrowMinH, r.MinSize().Height)
	}
	if wt.MinSize().Width > 60 {
		t.Fatalf("wrapText MinSize width too wide (%v) for narrow containers", wt.MinSize().Width)
	}
	wt.SetText("Updated body paragraph")
	if len(wt.lines) == 0 || wt.raw != "Updated body paragraph" {
		t.Fatal("wrapText SetText did not refresh lines")
	}
}

func TestNarrowAndWideNowPlayingTitleFit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	longTitle := strings.Repeat("An Extraordinarily Long Progressive Rock Suite Title ", 4)
	a.state = player.State{
		HasTrack: true, Loaded: true, Paused: false,
		Track:    player.Track{Path: "/music/alpha/01.mp3", Title: longTitle, Artist: "A Very Long Progressive Rock Ensemble Name", Album: "Extended Suites", Duration: 300},
		Duration: 300,
	}

	w.Resize(fyne.NewSize(800, 600))
	a.view = "nowplaying"
	a.rebuild()
	n := a.np
	if n == nil {
		t.Fatal("nowView nil")
	}
	avail800 := n.textWidth()
	n.refitTitles()
	if got := measureFont(n.title.Text, 40, fyne.TextStyle{}, antonRes).Width; got > avail800+1 {
		t.Fatalf("title width %.1f exceeds 800px available %.1f", got, avail800)
	}
	titleAt800 := n.title.Text

	w.Resize(fyne.NewSize(1280, 800))
	n.scroller.Resize(fyne.NewSize(1232, 700))
	n.refitTitles()
	titleAt1280 := n.title.Text
	if len([]rune(titleAt1280)) <= len([]rune(titleAt800)) {
		t.Fatalf("title did not expand on wider window: 800=%d chars 1280=%d chars", len(titleAt800), len(titleAt1280))
	}
	if n.title.Text != strings.ToUpper(longTitle) && !strings.HasSuffix(n.title.Text, "...") {
		t.Fatalf("unexpected title fit output: %q", n.title.Text)
	}
	if m := a.rootObj.MinSize(); m.Width > 800 {
		t.Fatalf("now playing root MinSize width %.1f exceeds 800px window", m.Width)
	}
}

func TestSearchTruncationSubtitlesAndScrollTop(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	dir := t.TempDir()
	store, err := library.Open(dir + "/library.db")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	db, err := sql.Open("sqlite", dir+"/library.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO albums (id, folder_path, folder_name, artist, year, title, format, file_count, has_cover)
		VALUES (1, '/music/a', 'Artist', 'Artist', '2001', 'Alpha Record', 'mp3', 60, 0)`); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 60; i++ {
		if _, err := db.Exec(`INSERT INTO tracks (album_id, file_path, file_name, artist, title, album, disc, track, duration)
			VALUES (1, ?, '01.mp3', 'Search Artist', 'Search Song', 'Alpha Record', 1, ?, 120)`, fmt.Sprintf("/music/a/%d.mp3", i), i); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, dir, dir+"/library.db", nil, Options{})
	t.Cleanup(a.Shutdown)

	a.goSearch()
	// Search form has persistent QUERY label above entry.
	if !hasMonoText(a.rootObj, "QUERY") {
		t.Fatal("search view missing QUERY label above entry")
	}

	// Run real query through Search(q, 51): 60 tracks -> first 50 rendered, "50+ TRACKS".
	res, err := store.Search("search song", 51)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tracks) != 51 {
		t.Fatalf("Search(q, 51) returned %d tracks, want 51", len(res.Tracks))
	}
	a.searchScroll.Offset = fyne.NewPos(0, 200)
	a.renderSearchResults("search song", res)
	if !strings.Contains(a.searchStatus.Text, "50+ TRACKS") {
		t.Fatalf("truncated search status = %q, want 50+ TRACKS", a.searchStatus.Text)
	}
	if a.searchScroll.Offset.Y != 0 {
		t.Fatalf("search scroll offset after new results = %v, want 0", a.searchScroll.Offset.Y)
	}
	trackCount := 0
	var firstRow *trackRow
	walkCanvasTree(a.searchResultsBox, func(o fyne.CanvasObject) {
		if tr, ok := o.(*trackRow); ok {
			trackCount++
			if firstRow == nil {
				firstRow = tr
			}
		}
	})
	if trackCount != 50 {
		t.Fatalf("rendered %d track rows, want 50", trackCount)
	}
	if firstRow.num != "01" || !strings.Contains(strings.ToUpper(firstRow.subtitle), "SEARCH ARTIST") || !strings.Contains(strings.ToUpper(firstRow.subtitle), "ALPHA RECORD") {
		t.Fatalf("search track row num=%q subtitle=%q", firstRow.num, firstRow.subtitle)
	}
	test.WidgetRenderer(firstRow)
	firstRow.Resize(fyne.NewSize(700, 66))
	firstRow.r.Layout(fyne.NewSize(700, 66))
	if w := fyne.MeasureText(firstRow.r.subtitle.Text, 11, fyne.TextStyle{Monospace: true}).Width; w > 640 {
		t.Fatalf("trackRow subtitle not fitted to width: %.1f", w)
	}

	// Album/artist truncation labels are honest too.
	albums := make([]library.Album, 51)
	for i := range albums {
		albums[i] = library.Album{ID: int64(i + 1), Title: "A"}
	}
	artists := make([]library.Artist, 51)
	a.renderSearchResults("x", library.SearchResult{Albums: albums, Artists: artists, Tracks: make([]library.Track, 51)})
	s := a.searchStatus.Text
	for _, want := range []string{"50+ ALBUMS", "50+ ARTISTS", "50+ TRACKS"} {
		if !strings.Contains(s, want) {
			t.Fatalf("status %q missing %q", s, want)
		}
	}
}

func TestQueueSubtitleCueScrollAndSettingsBack(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	// Track rows with and without subtitle keep compact vs two-line heights.
	tr := newTrackRow(a.pal, nil)
	tr.set("01", "Title", "1:00", "/p", false)
	if tr.MinSize().Height != 52 {
		t.Fatalf("default trackRow height = %v, want 52", tr.MinSize().Height)
	}
	tr.setSubtitle("Artist · Album")
	if tr.MinSize().Height <= 52 {
		t.Fatalf("trackRow with subtitle height = %v, want >52", tr.MinSize().Height)
	}

	a.goNowPlaying()
	tracks := make([]player.Track, 40)
	for i := range tracks {
		tracks[i] = player.Track{Path: fmt.Sprintf("/music/t%02d.mp3", i), Title: fmt.Sprintf("Track %d", i+1), Artist: "Queue Artist", Duration: 120}
	}
	a.np.rebuildQueue(tracks, 30)
	if len(a.np.queueRows) != 40 {
		t.Fatalf("queue rows = %d, want 40", len(a.np.queueRows))
	}
	if a.np.queueRows[5].subtitle != "Queue Artist" || !a.np.queueRows[5].cue {
		t.Fatal("queue rows should show track artist and play cue")
	}
	if a.np.scroller.Offset.Y <= 0 {
		t.Fatalf("expected queue scrolled toward current index 30 on open, offset=%v", a.np.scroller.Offset.Y)
	}
	// Later user manual scroll is not overwritten by subsequent updates.
	a.np.scroller.Offset.Y = 77
	a.np.rebuildQueue(tracks, 30)
	if a.np.scroller.Offset.Y != 77 {
		t.Fatalf("queue re-scrolled unexpectedly to %v", a.np.scroller.Offset.Y)
	}

	// Sliders wrapped in ThemeOverride so their track is visible.
	overrides := 0
	walkCanvasTree(a.rootObj, func(o fyne.CanvasObject) {
		if _, ok := o.(*container.ThemeOverride); ok {
			overrides++
		}
	})
	if overrides < 2 {
		t.Fatalf("expected theme overrides on now playing sliders, found %d", overrides)
	}

	// goSettings preserves origin and back returns to it.
	a.openAlbum(1)
	a.goSettings()
	if a.view != "settings" || len(a.navStack) == 0 {
		t.Fatalf("goSettings view=%q navStack=%v", a.view, a.navStack)
	}
	depth := len(a.navStack)
	a.goSettings() // repeated call must not stack another settings entry
	if got := len(a.navStack); got != depth {
		t.Fatalf("navStack depth after repeat goSettings = %d, want %d", got, depth)
	}
	a.goBack()
	if a.view != "album" || a.albumID != 1 {
		t.Fatalf("back from settings = %q id=%d, want album 1", a.view, a.albumID)
	}
}

func TestFolderViewOptionAndErrorBarColorAndBtnBand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{View: "folder"})
	t.Cleanup(a.Shutdown)
	if !a.chooserOpen {
		t.Fatal("-view folder did not open folder chooser")
	}
	if !hasMonoText(a.rootObj, "CHOOSE FOLDER") {
		t.Fatal("folder chooser heading missing")
	}
	a.chooserErr = "NOT A FOLDER: /tmp/file.txt"
	a.rebuild()
	foundErr := false
	walkCanvasTree(a.rootObj, func(o fyne.CanvasObject) {
		if wt, ok := o.(*wrapText); ok && strings.HasPrefix(wt.raw, "ERROR:") {
			foundErr = true
			if !colorEqual(wt.col, a.pal.ink) {
				t.Fatalf("chooser error color = %v, want p.ink", wt.col)
			}
		}
	})
	if !foundErr {
		t.Fatal("folder chooser error wrapText not found")
	}
}

func TestLiveRefreshCoalescingAndAsyncPlayAlbum(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	// Multiple rapid live refreshes coalesce by generation and only apply latest.
	d1 := a.refreshAlbumsLive()
	d2 := a.refreshAlbumsLive()
	<-d1
	<-d2
	if len(a.currentAlbums) != 2 || len(a.albumsCache[a.sort]) != 2 {
		t.Fatalf("coalesced refresh albums=%d cache=%d", len(a.currentAlbums), len(a.albumsCache[a.sort]))
	}

	da1 := a.refreshArtistsLive()
	da2 := a.refreshArtistsLive()
	<-da1
	<-da2
	if len(a.currentArtists) != 2 || !a.artistsLoaded {
		t.Fatalf("coalesced artists refresh artists=%d loaded=%v", len(a.currentArtists), a.artistsLoaded)
	}

	// Missing album id in async playAlbum returns cleanly without touching player queue.
	a.playAlbum(999999)
	a.waitQueries()
	if a.state.HasTrack {
		t.Fatal("playAlbum for missing album started playback")
	}
	// playSearchTrack for missing album also returns cleanly without panic.
	a.playSearchTrack(library.Track{ID: 999999, AlbumID: 999999})
	a.waitQueries()
}
