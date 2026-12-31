package ui

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"contraculto.com/tocadiscos/internal/library"
	"contraculto.com/tocadiscos/internal/player"
)

func appFixture(t *testing.T) (*library.Store, string, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "Música")
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "cover.jpg"), []byte("not-a-real-jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(root, "library.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE albums (
			id INTEGER PRIMARY KEY AUTOINCREMENT, folder_path TEXT UNIQUE NOT NULL,
			folder_name TEXT NOT NULL, artist TEXT, year TEXT, title TEXT, format TEXT,
			file_count INTEGER, has_cover BOOLEAN, is_multidisc BOOLEAN, source TEXT, created_at TEXT);
		CREATE TABLE tracks (
			id INTEGER PRIMARY KEY AUTOINCREMENT, album_id INTEGER NOT NULL, file_path TEXT UNIQUE NOT NULL,
			file_name TEXT NOT NULL, artist TEXT, album_artist TEXT, title TEXT, album TEXT,
			disc INTEGER, disc_total INTEGER, track INTEGER, track_total INTEGER, bitrate INTEGER,
			duration REAL, file_size INTEGER, modified_at INTEGER, is_valid BOOLEAN, error TEXT);
		INSERT INTO albums (folder_path, folder_name, artist, year, title, format, file_count, has_cover)
			VALUES ('/music/alpha', 'Alpha · 1999 · Debut', 'Alpha', '1999', 'Debut', 'mp3', 2, 1);
		INSERT INTO albums (folder_path, folder_name, artist, year, title, format, file_count, has_cover)
			VALUES ('/music/zebra', 'Zebra · 2001 · Self Titled', 'Zebra', '2001', 'Self Titled', 'flac', 1, 0);
		INSERT INTO tracks (album_id, file_path, file_name, artist, title, album, disc, track, duration)
			VALUES (1, '/music/alpha/01.mp3', '01.mp3', 'Alpha', 'Opening', 'Debut', 1, 1, 150);
		INSERT INTO tracks (album_id, file_path, file_name, artist, title, album, disc, track, duration)
			VALUES (1, '/music/alpha/02.mp3', '02.mp3', 'Alpha', 'Second', 'Debut', 1, 2, 180);
		INSERT INTO tracks (album_id, file_path, file_name, artist, title, album, disc, track, duration)
			VALUES (2, '/music/zebra/01.flac', '01.flac', 'Zebra', 'Only', 'Self Titled', 1, 1, 200);
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := library.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	return store, root, dbPath
}

func TestShellNavigationBuildsEveryView(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	if a.view != "albums" {
		t.Fatalf("initial view = %q", a.view)
	}
	if a.viewMode != "grid" {
		t.Fatalf("default view mode = %q", a.viewMode)
	}
	a.setViewMode("list")
	if a.viewMode != "list" {
		t.Fatalf("view mode after toggle = %q", a.viewMode)
	}
	a.setViewMode("grid")
	if a.rootObj == nil {
		t.Fatal("root content was not built")
	}

	a.goArtists()
	if a.view != "artists" {
		t.Fatalf("view after goArtists = %q", a.view)
	}
	a.setViewMode("list")
	a.setViewMode("grid")
	a.openArtist("Alpha")
	if a.view != "artist" || a.artistName != "Alpha" {
		t.Fatalf("artist view state = %q %q", a.view, a.artistName)
	}
	a.openAlbum(1)
	if a.view != "album" || a.albumID != 1 || a.backView != "artist" {
		t.Fatalf("album view state = %q %d %q", a.view, a.albumID, a.backView)
	}
	if len(a.trackRows) != 2 {
		t.Fatalf("album track rows = %d, want 2", len(a.trackRows))
	}
	a.goBack()
	if a.view != "artist" {
		t.Fatalf("view after goBack = %q", a.view)
	}

	a.goSearch()
	if a.searchEntry == nil || a.searchResultsBox == nil {
		t.Fatal("search widgets were not built")
	}
	res, err := store.Search("alpha", 10)
	if err != nil {
		t.Fatal(err)
	}
	a.renderSearchResults("alpha", res)
	if len(a.searchResultsBox.Objects) == 0 {
		t.Fatal("search results rendered nothing")
	}

	a.goNowPlaying()
	if a.view != "nowplaying" || a.np == nil {
		t.Fatal("now playing view was not built")
	}
	if a.nowReturn != "search" {
		t.Fatalf("now-return = %q", a.nowReturn)
	}
	a.goReturnFromNow()
	if a.view != "search" {
		t.Fatalf("returned view = %q", a.view)
	}

	before := a.pal.dark
	a.toggleTheme()
	if a.pal.dark == before {
		t.Fatal("theme toggle did not change the palette")
	}
}

func TestSettingsViewAndNowBarLink(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	a.goSettings()
	if a.view != "settings" {
		t.Fatalf("view after goSettings = %q", a.view)
	}
	if a.lf.statusText == nil || a.lf.hintText == nil || a.lf.btn == nil ||
		a.lf.syncBtn == nil || a.lf.disconnectBtn == nil {
		t.Fatal("settings page did not build Last.fm controls")
	}
	if !a.lf.btn.disabled || !a.lf.syncBtn.disabled || !a.lf.disconnectBtn.disabled {
		t.Fatal("Last.fm controls should be disabled with no API key")
	}
	if got := a.lf.hintText.Text; got == "" {
		t.Fatal("missing API key hint is empty")
	}
	a.setTheme("dark")
	if !a.pal.dark || a.view != "settings" {
		t.Fatalf("dark theme selection = dark %v view %q", a.pal.dark, a.view)
	}
	a.setTheme("light")
	if a.pal.dark {
		t.Fatal("light theme selection left dark palette")
	}

	a.goAlbums()
	a.state = player.State{
		HasTrack: true,
		Loaded:   true,
		Paused:   true,
		Track:    player.Track{Path: "/music/alpha/01.mp3", Title: "Opening", Artist: "Alpha", Album: "Debut", Duration: 150},
	}
	a.rebuild()
	if a.bar == nil || a.bar.link == nil {
		t.Fatal("now bar was not built with a track")
	}
	if a.bar.playBtn.icon != iconPlay {
		t.Fatal("paused bar play button should show play icon")
	}
	a.bar.link.Tapped(nil)
	if a.view != "nowplaying" || a.np == nil {
		t.Fatalf("now bar link opened %q", a.view)
	}
	if a.np.playBtn.icon != iconPlay {
		t.Fatal("paused now playing button should show play icon")
	}
	a.state.Paused = false
	a.np.update(a.state)
	if a.np.playBtn.icon != iconPause {
		t.Fatal("playing now playing button should show pause icon")
	}
	a.goReturnFromNow()
	if a.bar == nil || a.bar.playBtn.icon != iconPause {
		t.Fatal("playing bar button should show pause icon")
	}
}

func TestMissingCollectionErrorView(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	_ = store.Close()
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, nil, root, dbPath, os.ErrNotExist, Options{})
	t.Cleanup(a.Shutdown)
	if a.rootObj == nil {
		t.Fatal("missing collection did not build a shell")
	}
	a.goArtists()
	a.goSearch()
	if a.view != "search" {
		t.Fatalf("view = %q", a.view)
	}
	a.goSettings()
	if a.view != "settings" || a.scanBtn == nil || !a.scanBtn.disabled {
		t.Fatalf("missing library settings state: view=%q btn=%v", a.view, a.scanBtn)
	}
}

func TestSettingsLibrarySection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	a.goSettings()
	if a.scanStatusText == nil || a.scanBtn == nil {
		t.Fatal("library section did not build scan widgets")
	}
	if a.scanBtn.disabled {
		t.Fatal("SCAN LIBRARY should be enabled with a store")
	}
	if got := a.scanStatusLine(); got != "NOT SCANNED YET" {
		t.Fatalf("fresh scan status = %q", got)
	}
	a.scanning = true
	a.scanDone = 2
	a.scanTotal = 5
	if got := a.scanStatusLine(); got != "ANALYZING 2 / 5 ALBUMS" {
		t.Fatalf("scanning status = %q", got)
	}
	a.refreshScanStatus()
	if !a.scanBtn.disabled || a.scanBtn.text != "ANALYZING" {
		t.Fatalf("scan button while scanning = %q disabled=%v", a.scanBtn.text, a.scanBtn.disabled)
	}
	a.scanning = false
	a.scanErr = "boom"
	if got := a.scanStatusLine(); got != "SCAN FAILED: boom" {
		t.Fatalf("failed scan status = %q", got)
	}
	a.scanErr = ""
	a.scanMessage = ""
	a.rootPaths = nil
	a.startScan()
	if a.scanning {
		t.Fatal("startScan should not run without a library folder")
	}
}

func TestFirstRunSetupAndAnalyzing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	dir := t.TempDir()
	store, err := library.Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	missing := filepath.Join(dir, "missing")
	a := NewApp(fa, w, store, missing, filepath.Join(dir, "library.db"), nil, Options{})
	t.Cleanup(a.Shutdown)

	if a.libraryRootReady() {
		t.Fatal("missing root should not be ready")
	}
	a.goAlbums()
	if a.setupBtn == nil {
		t.Fatal("empty shelf with no folder should show setup")
	}
	if a.shelfScanText != nil {
		t.Fatal("setup view should not build analyzing widgets")
	}

	folder := filepath.Join(dir, "music")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	a.rootPaths = []string{folder}
	a.scanning = true
	a.scanDone = 1
	a.scanTotal = 4
	a.rebuild()
	if a.shelfScanText == nil || a.shelfScanBar == nil {
		t.Fatal("empty shelf while scanning should show analyzing view")
	}
	if got := a.shelfScanText.Text; got != "1 / 4 ALBUMS" {
		t.Fatalf("shelf analyzing text = %q", got)
	}
	if a.setupBtn != nil {
		t.Fatal("analyzing view should not show setup button")
	}

	a.scanning = false
	a.rootPaths = nil
	bad := filepath.Join(dir, "not-there")
	a.addLibraryRoot(bad)
	if got := a.prefs.StringList("library_roots"); len(got) != 1 || got[0] != bad {
		t.Fatalf("saved roots = %v, want [%q]", got, bad)
	}
	if a.libraryRootReady() {
		t.Fatal("missing chosen root should not be ready")
	}
	if a.setupBtn == nil {
		t.Fatal("missing chosen root should return to setup view")
	}
	second := filepath.Join(dir, "also-missing")
	// All configured roots are missing, so choosing another replaces broken roots.
	a.addLibraryRoot(second)
	if got := a.prefs.StringList("library_roots"); len(got) != 1 || got[0] != second {
		t.Fatalf("replacement root = %v, want [%q]", got, second)
	}
	a.goSettings()
	if a.addRootBtn == nil {
		t.Fatal("settings library section should build the add-folder button")
	}
	a.addLibraryRoot(second)
	if got := a.prefs.StringList("library_roots"); len(got) != 1 {
		t.Fatalf("duplicate root was saved: %v", got)
	}
	a.removeLibraryRoot(second)
	if got := a.prefs.StringList("library_roots"); len(got) != 0 {
		t.Fatalf("roots after removing all = %v", got)
	}
}

func TestCleanRootPaths(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	got := cleanRootPaths([]string{" " + a + " ", "", b, a})
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("cleanRootPaths = %v", got)
	}
}

func TestShelfHidesScanWhenLibraryHasItems(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	a.scanning = true
	a.rebuild()
	if a.shelfScanText != nil || a.shelfScanBar != nil || a.setupBtn != nil {
		t.Fatal("shelf with albums should hide setup and analyzing state")
	}
	a.goSettings()
	if a.scanStatusText == nil || a.scanStatusText.Text != "ANALYZING LIBRARY" {
		t.Fatalf("settings scan status = %v", a.scanStatusText)
	}
}

func TestShelfFillsLiveDuringScan(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	dir := t.TempDir()
	root := filepath.Join(dir, "music")
	if err := os.MkdirAll(filepath.Join(root, "new-album"), 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "library.db")
	store, err := library.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	a.scanning = true
	a.scanTotal = 5
	a.scanDone = 1
	a.rebuild()
	if a.shelfScanText == nil || a.albumBody != nil {
		t.Fatal("empty shelf while scanning should start in analyzing view")
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO albums (folder_path, folder_name, artist, year, title, format, file_count, has_cover)
		VALUES (?, 'New Album', 'Artist', '2001', 'New Album', 'flac', 1, 0)`, filepath.Join(root, "new-album")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO tracks (album_id, file_path, file_name, artist, title, album, disc, track, duration)
		VALUES (1, ?, '01.flac', 'Artist', 'Track', 'New Album', 1, 1, 60)`, filepath.Join(root, "new-album", "01.flac")); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	a.albumsCache = map[library.Sort][]library.Album{}
	<-a.handleScanBatch(library.ScanBatch{Folders: []string{filepath.Join(root, "new-album")}})
	if a.albumBody == nil || len(a.currentAlbums) != 1 {
		t.Fatalf("first batch should fill the shelf: body=%v albums=%d", a.albumBody, len(a.currentAlbums))
	}
	if a.albumCountText == nil || a.albumCountText.Text != "1 ALBUM" {
		t.Fatalf("album count after first batch = %v", a.albumCountText)
	}
}

func TestBackRestoresListScroll(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	dir := t.TempDir()
	root := filepath.Join(dir, "Música")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "library.db")
	store, err := library.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60; i++ {
		artist := "Artist " + itoa(i+1)
		album := "Album " + itoa(i+1)
		res, err := db.Exec(`INSERT INTO albums (folder_path, folder_name, artist, year, title, format, file_count, has_cover)
			VALUES (?, ?, ?, '2001', ?, 'flac', 1, 0)`, filepath.Join(root, "a"+itoa(i)), album, artist, album)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		if _, err := db.Exec(`INSERT INTO tracks (album_id, file_path, file_name, artist, title, album, disc, track, duration)
			VALUES (?, ?, '01.flac', ?, 'Track', ?, 1, 1, 60)`, id, filepath.Join(root, "a"+itoa(i), "01.flac"), artist, album); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, store, root, dbPath, nil, Options{})
	t.Cleanup(a.Shutdown)

	// Albums grid -> album -> back keeps scroll.
	gw := a.albumBody.(*widget.GridWrap)
	gw.ScrollToOffset(300)
	if gw.GetScrollOffset() == 0 {
		t.Fatal("could not scroll albums grid")
	}
	a.openAlbum(1)
	if a.view != "album" || a.albumScroll == nil {
		t.Fatalf("album view state = %q scroll=%v", a.view, a.albumScroll)
	}
	a.goBack()
	if a.view != "albums" {
		t.Fatalf("view after album back = %q", a.view)
	}
	gw = a.albumBody.(*widget.GridWrap)
	if got := gw.GetScrollOffset(); got != 300 {
		t.Fatalf("albums scroll after back = %v, want 300", got)
	}

	// Artists grid -> artist -> back keeps scroll.
	a.goArtists()
	agw := a.artistBody.(*widget.GridWrap)
	agw.ScrollToOffset(280)
	if agw.GetScrollOffset() == 0 {
		t.Fatal("could not scroll artists grid")
	}
	a.openArtist("Artist 5")
	if a.view != "artist" || a.artistScroll == nil {
		t.Fatalf("artist view state = %q scroll=%v", a.view, a.artistScroll)
	}
	a.goBack()
	if a.view != "artists" {
		t.Fatalf("view after artist back = %q", a.view)
	}
	agw = a.artistBody.(*widget.GridWrap)
	if got := agw.GetScrollOffset(); got != 280 {
		t.Fatalf("artists scroll after back = %v, want 280", got)
	}
}

func TestFolderChooserNavigation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	dir := t.TempDir()
	sub := filepath.Join(dir, "Music")
	nested := filepath.Join(sub, "Rock")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	a := NewApp(fa, w, nil, filepath.Join(dir, "missing"), filepath.Join(dir, "library.db"), os.ErrNotExist, Options{})
	t.Cleanup(a.Shutdown)

	a.chooseLibraryFolder()
	if !a.chooserOpen || a.chooserPath == "" {
		t.Fatalf("chooser did not open: open=%v path=%q", a.chooserOpen, a.chooserPath)
	}
	a.goChooserPath(sub)
	if a.chooserPath != sub || a.chooserErr != "" {
		t.Fatalf("chooser path = %q err=%q", a.chooserPath, a.chooserErr)
	}
	if a.chooserEdit != sub {
		t.Fatalf("chooser edit = %q", a.chooserEdit)
	}
	a.goChooserPath(filepath.Join(sub, "nope"))
	if a.chooserErr == "" || a.chooserEdit != filepath.Join(sub, "nope") {
		t.Fatalf("missing path err=%q edit=%q", a.chooserErr, a.chooserEdit)
	}
	a.goChooserPath(" ")
	if a.chooserErr != "ENTER A FOLDER PATH" {
		t.Fatalf("blank path err=%q", a.chooserErr)
	}
	a.goChooserParent()
	if a.chooserPath != dir {
		t.Fatalf("parent path = %q, want %q", a.chooserPath, dir)
	}
	a.cancelFolderChooser()
	if a.chooserOpen {
		t.Fatal("cancel left chooser open")
	}

	a.chooseLibraryFolder()
	a.goChooserPath(sub)
	a.selectChooserFolder()
	if a.chooserOpen {
		t.Fatal("select left chooser open")
	}
	if got := a.prefs.StringList("library_roots"); len(got) != 1 || got[0] != sub {
		t.Fatalf("roots after select = %v", got)
	}
	a.chooseLibraryFolder()
	a.goChooserPath(sub)
	a.selectChooserFolder()
	if !a.chooserOpen || a.chooserErr != "FOLDER ALREADY IN LIBRARY" {
		t.Fatalf("duplicate select open=%v err=%q", a.chooserOpen, a.chooserErr)
	}
}
