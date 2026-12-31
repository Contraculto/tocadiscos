package ui

import (
	"context"
	_ "embed"
	"fmt"
	"image/color"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"contraculto.com/tocadiscos/internal/library"
	"contraculto.com/tocadiscos/internal/player"
)

//go:embed icon.svg
var iconSVG []byte

// App is the Fyne application shell around the catalog and the audio player.
type App struct {
	app       fyne.App
	win       fyne.Window
	store     *library.Store
	openErr   error
	rootPaths []string
	dbPath    string
	version   string

	prefs   fyne.Preferences
	player  *player.Player
	pal     palette
	variant fyne.ThemeVariant
	covers  *coverCache

	view       string
	viewMode   string
	sort       library.Sort
	albumID    int64
	artistName string
	searchQ    string
	backView   string

	albumsCache   map[library.Sort][]library.Album
	artistsCache  []library.Artist
	artistsLoaded bool

	state player.State

	rootObj          *fyne.Container
	bar              *nowBar
	np               *nowView
	trackRows        []*trackRow
	albumCoverHolder *fyne.Container
	searchEntry      *widget.Entry
	searchResultsBox *fyne.Container
	searchStatus     *canvas.Text
	searchVersion    int
	nowReturn        string
	lf               *lastfmUI

	scanning       bool
	scanDone       int
	scanTotal      int
	scanErr        string
	scanMessage    string
	scanStatusText *canvas.Text
	scanBtn        *ccButton
	addRootBtn     *ccButton
	setupBtn       *ccButton
	shelfScanText  *canvas.Text
	shelfScanBar   *progressBar

	qMu               sync.Mutex
	liveMu            sync.Mutex
	scanMu            sync.Mutex
	scanCancel        context.CancelFunc
	scanGen           int
	scanWG            sync.WaitGroup
	queryWG           sync.WaitGroup
	shuttingDown      atomic.Bool
	shutdownOnce      sync.Once
	skippedRoots      []string
	albumsLiveGen     int
	artistsLiveGen    int
	confirmRemoveLast func(onConfirm func())
	confirmLastRoot   bool
	pendingLastRoot   string
	confirmLastYes    *ccButton
	confirmLastNo     *ccButton

	albumBody       fyne.Widget
	albumCountText  *canvas.Text
	currentAlbums   []library.Album
	artistBody      fyne.Widget
	artistCountText *canvas.Text
	currentArtists  []library.Artist

	scrollOffsets   map[string]float32
	albumBodyKey    string
	artistBodyKey   string
	searchScroll    *container.Scroll
	searchScrollKey string
	artistScroll    *container.Scroll
	artistScrollKey string
	albumScroll     *container.Scroll
	albumScrollKey  string
	navStack        []navState

	chooserOpen bool
	chooserPath string
	chooserEdit string
	chooserErr  string
}

type navState struct {
	view       string
	artistName string
	albumID    int64
}

// Options configures the initial view and one-shot screenshot mode.
type Options struct {
	View         string
	ViewMode     string
	AlbumID      int64
	Play         bool
	Artist       string
	Query        string
	Theme        string
	Scan         bool
	RootExplicit bool
	Shot         string
	ShotDelay    time.Duration
	ShotSize     string
	Version      string
}

// NewApp wires the catalog, player and Fyne window.
func NewApp(fyneApp fyne.App, win fyne.Window, store *library.Store, rootPath, dbPath string, openErr error, opts Options) *App {
	a := &App{
		app:           fyneApp,
		win:           win,
		store:         store,
		openErr:       openErr,
		dbPath:        dbPath,
		version:       opts.Version,
		prefs:         fyneApp.Preferences(),
		sort:          library.SortArtist,
		view:          "albums",
		albumsCache:   map[library.Sort][]library.Album{},
		scrollOffsets: map[string]float32{},
	}
	a.covers = newCoverCache(store)
	a.resolveRoot(rootPath, opts.RootExplicit)
	a.viewMode = a.prefs.String("view_mode")
	if a.viewMode != "list" {
		a.viewMode = "grid"
	}

	// Theme preference: unset follows the desktop, otherwise light or dark.
	switch opts.Theme {
	case "light":
		a.variant = theme.VariantLight
	case "dark":
		a.variant = theme.VariantDark
	default:
		switch a.prefs.String("theme") {
		case "light":
			a.variant = theme.VariantLight
		case "dark":
			a.variant = theme.VariantDark
		default:
			a.variant = fyneApp.Settings().ThemeVariant()
		}
	}
	a.applyTheme()

	a.player = player.New(nil)
	vol := a.prefs.Float("volume")
	if vol <= 0 {
		vol = 80
	}
	a.player.SetVolume(vol)
	a.player.SetOnState(func(st player.State) {
		fyne.Do(func() {
			a.handlePlayerState(st)
		})
	})

	fyneApp.SetIcon(fyne.NewStaticResource("tocadiscos.svg", iconSVG))
	win.Resize(fyne.NewSize(1280, 800))
	win.SetOnClosed(a.Shutdown)
	a.lf = newLastfmUI(a)
	a.installShortcuts()
	a.applyInitialView(opts)
	a.rebuild()
	if opts.Play && a.albumID > 0 && a.store != nil {
		a.playAlbum(a.albumID)
	}
	if opts.Scan {
		a.startScan()
	}
	return a
}

// Root returns the shell content for the window.
func (a *App) Root() fyne.CanvasObject {
	return a.rootObj
}

// Shutdown cancels any running scan, waits for it before closing the catalog,
// and stops audio playback. It is safe to call more than once.
func (a *App) Shutdown() {
	a.shutdownOnce.Do(func() {
		a.shuttingDown.Store(true)
		if a.lf != nil {
			a.lf.close()
		}
		a.scanMu.Lock()
		cancelScan := a.scanCancel
		a.scanMu.Unlock()
		if cancelScan != nil {
			cancelScan()
		}
		done := make(chan struct{})
		go func() {
			a.scanWG.Wait()
			a.waitQueries()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		if a.player != nil {
			a.player.Shutdown()
		}
		if a.store != nil {
			_ = a.store.Close()
		}
	})
}

func (a *App) applyInitialView(opts Options) {
	if opts.AlbumID > 0 {
		a.albumID = opts.AlbumID
	}
	if opts.ViewMode == "list" || opts.ViewMode == "grid" {
		a.viewMode = opts.ViewMode
	}
	switch opts.View {
	case "album":
		a.view = "album"
		a.backView = "albums"
	case "artists":
		a.view = "artists"
	case "artist":
		a.view = "artist"
		a.artistName = opts.Artist
	case "search":
		a.view = "search"
		a.searchQ = opts.Query
	case "nowplaying":
		a.view = "nowplaying"
	case "settings":
		a.view = "settings"
	case "folder":
		a.openFolderChooser()
	}
	if opts.ShotSize != "" {
		var w, h int
		if _, err := fmt.Sscanf(opts.ShotSize, "%dx%d", &w, &h); err == nil && w > 0 && h > 0 {
			a.win.Resize(fyne.NewSize(float32(w), float32(h)))
		}
	}
}

func (a *App) playAlbum(id int64) {
	if a.store == nil || a.shuttingDown.Load() {
		return
	}
	store := a.store
	if !a.beginQuery() {
		return
	}
	go func() {
		album, err := store.Album(id)
		if err != nil {
			fmt.Fprintln(os.Stderr, "playAlbum album:", err)
			a.queryWG.Done()
			return
		}
		tracks, err := store.Tracks(id)
		if err != nil || len(tracks) == 0 {
			a.queryWG.Done()
			return
		}
		fyne.Do(func() {
			defer a.queryWG.Done()
			if a.shuttingDown.Load() {
				return
			}
			a.playTracks(tracks, 0, album.Artist, false)
		})
	}()
}

func (a *App) applyTheme() {
	a.pal = paletteFor(a.variant)
	a.app.Settings().SetTheme(newCCTheme(a.variant))
}

func (a *App) resolveRoot(given string, explicit bool) {
	if explicit {
		a.rootPaths = cleanRootPaths(strings.Split(given, string(os.PathListSeparator)))
		return
	}
	if saved := a.prefs.StringList("library_roots"); len(saved) > 0 {
		a.rootPaths = cleanRootPaths(saved)
		return
	}
	if old := strings.TrimSpace(a.prefs.String("library_root")); old != "" {
		a.rootPaths = cleanRootPaths([]string{old})
		return
	}
	if isDir(given) {
		a.rootPaths = []string{given}
		return
	}
	a.rootPaths = nil
}

func cleanRootPaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	return out
}

func (a *App) saveRootPaths() {
	a.prefs.SetStringList("library_roots", a.rootPaths)
	if len(a.rootPaths) == 1 {
		a.prefs.SetString("library_root", a.rootPaths[0])
	} else {
		a.prefs.SetString("library_root", "")
	}
}

func isDir(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// libraryRootReady reports whether at least one configured root exists on disk.
func (a *App) libraryRootReady() bool {
	return len(a.validRootPaths()) > 0
}

func (a *App) validRootPaths() []string {
	return validRootPaths(a.rootPaths)
}

func validRootPaths(paths []string) []string {
	var out []string
	for _, path := range paths {
		if isDir(path) {
			out = append(out, path)
		}
	}
	return out
}

func (a *App) missingRootPaths() []string {
	var out []string
	for _, path := range a.rootPaths {
		if !isDir(path) {
			out = append(out, path)
		}
	}
	return out
}

func pathWithinRoot(child, root string) bool {
	rel, err := filepath.Rel(root, child)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// rootCovered reports whether path is equal to or nested inside an existing root.
func (a *App) rootCovered(path string) bool {
	for _, existing := range a.rootPaths {
		if pathWithinRoot(path, existing) {
			return true
		}
	}
	return false
}

func (a *App) resetLibraryState() {
	a.scanErr = ""
	a.scanMessage = ""
	a.liveMu.Lock()
	a.albumsCache = map[library.Sort][]library.Album{}
	a.artistsCache = nil
	a.artistsLoaded = false
	a.liveMu.Unlock()
	if a.covers != nil {
		a.covers.reset()
	}
}

func (a *App) chooseLibraryFolder() {
	a.openFolderChooser()
}

func (a *App) addLibraryRoot(path string) {
	if a.scanning {
		return
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = filepath.Clean(path)
	if a.rootCovered(path) {
		return
	}
	if len(a.rootPaths) > 0 && len(a.validRootPaths()) == 0 {
		// Every configured folder is missing: replace broken roots instead of
		// appending a working folder to a list that can never finish scanning.
		a.rootPaths = []string{path}
	} else {
		kept := make([]string, 0, len(a.rootPaths)+1)
		for _, existing := range a.rootPaths {
			if !pathWithinRoot(existing, path) {
				kept = append(kept, existing)
			}
		}
		kept = append(kept, path)
		a.rootPaths = kept
	}
	a.saveRootPaths()
	a.resetLibraryState()
	if a.store == nil || !a.libraryRootReady() {
		a.rebuild()
		return
	}
	a.startScan()
}

func (a *App) requestRemoveLibraryRoot(path string) {
	if a.scanning {
		return
	}
	if len(a.rootPaths) != 1 {
		a.removeLibraryRoot(path)
		return
	}
	confirm := func() {
		a.confirmLastRoot = false
		a.removeLibraryRoot(path)
	}
	if a.confirmRemoveLast != nil {
		a.confirmRemoveLast(confirm)
		return
	}
	a.confirmLastRoot = true
	a.pendingLastRoot = path
	a.rebuild()
}

func (a *App) lastRootConfirmBar() fyne.CanvasObject {
	p := a.pal
	msg := newWrapText("Remove the last library folder? Indexed albums and tracks are cleared from the local database. Audio files stay untouched.", 14, p.ink)
	a.confirmLastYes = newCCButton("REMOVE AND CLEAR", p, btnBordered, false, 11, 14, 8, func() {
		target := a.pendingLastRoot
		a.confirmLastRoot = false
		if target != "" {
			a.removeLibraryRoot(target)
		}
	})
	a.confirmLastNo = newCCButton("CANCEL", p, btnBordered, false, 11, 14, 8, func() {
		a.confirmLastRoot = false
		a.rebuild()
	})
	bg := canvas.NewRectangle(p.paper)
	bar := canvas.NewRectangle(p.accent)
	bar.SetMinSize(fyne.NewSize(3, 1))
	inner := container.NewBorder(nil, nil,
		container.NewHBox(bar, gap(10, 1)),
		container.NewHBox(gap(8, 1), a.confirmLastYes, gap(8, 1), a.confirmLastNo),
		msg,
	)
	return container.NewStack(bg, pad(inner, 12, 12, 10, 10))
}

func (a *App) removeLibraryRoot(path string) {
	if a.scanning {
		return
	}
	kept := make([]string, 0, len(a.rootPaths))
	for _, existing := range a.rootPaths {
		if existing != path {
			kept = append(kept, existing)
		}
	}
	a.rootPaths = kept
	a.saveRootPaths()
	a.resetLibraryState()
	if len(a.rootPaths) == 0 {
		if a.store != nil {
			_ = a.store.ClearLibrary()
		}
		a.rebuild()
		return
	}
	if a.store == nil || !a.libraryRootReady() {
		a.rebuild()
		return
	}
	a.startScan()
}

func (a *App) startScan() {
	if a.scanning || a.store == nil {
		return
	}
	validRoots := a.validRootPaths()
	if len(validRoots) == 0 {
		a.rebuild()
		return
	}
	rootsCopy := append([]string(nil), validRoots...)
	missing := a.missingRootPaths()
	a.skippedRoots = missing

	a.scanning = true
	a.scanDone = 0
	a.scanTotal = 0
	a.scanErr = ""
	a.scanMessage = ""
	a.scanGen++
	gen := a.scanGen
	ctx, cancel := context.WithCancel(context.Background())
	a.scanMu.Lock()
	a.scanCancel = cancel
	a.scanMu.Unlock()
	a.scanWG.Add(1)
	store := a.store
	a.rebuild()

	go func() {
		defer a.scanWG.Done()
		defer cancel()
		stats, err := store.ScanRootsContext(ctx, rootsCopy, library.ScanHooks{
			Progress: func(done, total int, _ string) {
				if done != 1 && done%25 != 0 {
					return
				}
				fyne.Do(func() {
					if a.scanGen != gen || !a.scanning || a.shuttingDown.Load() {
						return
					}
					a.scanDone = done
					a.scanTotal = total
					a.refreshScanStatus()
				})
			},
			Batch: func(batch library.ScanBatch) {
				fyne.Do(func() {
					if a.scanGen != gen || !a.scanning || a.shuttingDown.Load() {
						return
					}
					_ = a.handleScanBatch(batch)
				})
			},
		})
		fyne.Do(func() {
			if a.scanGen != gen || a.shuttingDown.Load() {
				return
			}
			ctxErr := ctx.Err()
			cancel()
			a.scanMu.Lock()
			a.scanCancel = nil
			a.scanMu.Unlock()
			a.scanning = false
			switch {
			case err != nil:
				a.scanErr = err.Error()
				a.scanMessage = ""
			case ctxErr != nil:
				a.scanErr = ""
				a.scanMessage = "SCAN CANCELLED"
			default:
				a.scanErr = ""
				msg := "SCAN COMPLETE: " + thousands(stats.Albums) + " ALBUMS · " +
					thousands(stats.Tracks) + " TRACKS · " + thousands(stats.Added) + " ADDED · " +
					thousands(stats.Changed) + " CHANGED · " + thousands(stats.Removed) + " REMOVED"
				if len(missing) > 0 {
					msg = negativeCount(len(missing), "MISSING FOLDER") + " SKIPPED: " + strings.Join(missing, ", ") + " · " + msg
				}
				if stats.Errors > 0 {
					msg = thousands(stats.Errors) + " ERRORS · " + msg
				}
				a.scanMessage = msg
			}
			a.liveMu.Lock()
			a.albumsCache = map[library.Sort][]library.Album{}
			a.artistsCache = nil
			a.artistsLoaded = false
			a.liveMu.Unlock()
			a.finishScanRefresh()
		})
	}()
}

func (a *App) finishScanRefresh() {
	switch a.view {
	case "albums":
		_ = a.refreshAlbumsLive()
	case "artists":
		_ = a.refreshArtistsLive()
	default:
		a.rebuild()
	}
}

func (a *App) handleScanBatch(batch library.ScanBatch) <-chan struct{} {
	if a.shuttingDown.Load() {
		return closedSignal()
	}
	if a.covers != nil {
		for _, dir := range batch.Folders {
			a.covers.forget(dir)
		}
	}
	if a.store == nil {
		a.refreshScanStatus()
		return closedSignal()
	}
	a.liveMu.Lock()
	a.albumsCache = map[library.Sort][]library.Album{}
	a.artistsCache = nil
	a.artistsLoaded = false
	a.liveMu.Unlock()
	switch a.view {
	case "albums":
		return a.refreshAlbumsLive()
	case "artists":
		return a.refreshArtistsLive()
	}
	a.refreshScanStatus()
	return closedSignal()
}

func closedSignal() <-chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}

func (a *App) scanStatusLine() string {
	if a.scanning {
		if a.scanTotal > 0 {
			return "ANALYZING " + thousands(a.scanDone) + " / " + thousands(a.scanTotal) + " ALBUMS"
		}
		return "ANALYZING LIBRARY"
	}
	if a.scanErr != "" {
		return "SCAN FAILED: " + a.scanErr
	}
	if a.scanMessage != "" {
		return a.scanMessage
	}
	if a.store == nil {
		if a.openErr != nil {
			return "LIBRARY UNAVAILABLE: " + a.openErr.Error()
		}
		return "LIBRARY UNAVAILABLE"
	}
	if last := a.store.Meta("last_scan"); last != "" {
		if t, err := time.Parse(time.RFC3339, last); err == nil {
			return "LAST SCAN: " + t.Local().Format("2006-01-02 15:04")
		}
		return "LAST SCAN: " + last
	}
	return "NOT SCANNED YET"
}

func (a *App) refreshScanStatus() {
	if a.scanStatusText != nil {
		a.scanStatusText.Text = fitMeasured(a.scanStatusLine(), a.availableTextWidth(), 12, fyne.TextStyle{Monospace: true})
		a.scanStatusText.Refresh()
	}
	if a.shelfScanText != nil {
		msg := "READING TAGS"
		if a.scanTotal > 0 {
			msg = thousands(a.scanDone) + " / " + thousands(a.scanTotal) + " ALBUMS"
		}
		a.shelfScanText.Text = msg
		a.shelfScanText.Refresh()
	}
	if a.shelfScanBar != nil {
		ratio := float32(0)
		if a.scanTotal > 0 {
			ratio = float32(a.scanDone) / float32(a.scanTotal)
		}
		a.shelfScanBar.SetRatio(ratio)
	}
	if a.scanBtn != nil {
		if a.scanning {
			a.scanBtn.SetText("ANALYZING")
			a.scanBtn.SetDisabled(true)
		} else {
			a.scanBtn.SetText("SCAN LIBRARY")
			a.scanBtn.SetDisabled(a.store == nil || len(a.validRootPaths()) == 0)
		}
	}
	if a.addRootBtn != nil {
		a.addRootBtn.SetDisabled(a.scanning)
	}
}

func (a *App) availableTextWidth() float32 {
	w := float32(0)
	if a.win != nil {
		if c := a.win.Content(); c != nil && c.Size().Width > 0 {
			w = c.Size().Width
		} else if cs := a.win.Canvas().Size().Width; cs > 0 {
			w = cs
		}
	}
	if w < 320 {
		w = 960
	}
	return w - gutter*2 - 24
}

func (a *App) setViewMode(mode string) {
	if mode != "list" {
		mode = "grid"
	}
	if a.viewMode == mode {
		return
	}
	a.viewMode = mode
	a.prefs.SetString("view_mode", mode)
	a.rebuild()
}

func (a *App) setTheme(name string) {
	switch name {
	case "light":
		a.variant = theme.VariantLight
		a.prefs.SetString("theme", "light")
	case "dark":
		a.variant = theme.VariantDark
		a.prefs.SetString("theme", "dark")
	default:
		return
	}
	a.applyTheme()
	a.rebuild()
}

func (a *App) toggleTheme() {
	if a.variant == theme.VariantDark {
		a.setTheme("light")
	} else {
		a.setTheme("dark")
	}
}

// Navigation

func (a *App) pushNav() {
	a.navStack = append(a.navStack, navState{
		view:       a.view,
		artistName: a.artistName,
		albumID:    a.albumID,
	})
}

func (a *App) goAlbums() {
	a.chooserOpen = false
	a.navStack = nil
	a.view = "albums"
	a.rebuild()
}

func (a *App) goArtists() {
	a.chooserOpen = false
	a.navStack = nil
	a.view = "artists"
	a.rebuild()
}

func (a *App) goSearch() {
	a.chooserOpen = false
	a.navStack = nil
	a.view = "search"
	a.rebuild()
}

func (a *App) goSettings() {
	if a.view == "settings" && !a.chooserOpen {
		return
	}
	a.pushNav()
	a.chooserOpen = false
	a.view = "settings"
	a.rebuild()
}

func (a *App) openArtist(name string) {
	a.chooserOpen = false
	if a.view != "artist" || a.artistName != name {
		a.pushNav()
	}
	a.view = "artist"
	a.artistName = name
	a.rebuild()
}

func (a *App) openAlbumRow(al library.Album) {
	a.openAlbum(al.ID)
}

func (a *App) openAlbum(id int64) {
	a.chooserOpen = false
	if a.view != "album" || a.albumID != id {
		a.pushNav()
	}
	switch a.view {
	case "artist":
		a.backView = "artist"
	case "search":
		a.backView = "search"
	default:
		a.backView = "albums"
	}
	a.view = "album"
	a.albumID = id
	a.rebuild()
}

func (a *App) goBack() {
	if n := len(a.navStack); n > 0 {
		st := a.navStack[n-1]
		a.navStack = a.navStack[:n-1]
		a.view = st.view
		a.artistName = st.artistName
		a.albumID = st.albumID
		a.rebuild()
		return
	}
	if a.view == "artist" {
		a.goArtists()
		return
	}
	a.goAlbums()
}

func (a *App) goNowPlaying() {
	if a.view != "nowplaying" {
		a.nowReturn = a.view
	}
	a.view = "nowplaying"
	a.rebuild()
}

func (a *App) goReturnFromNow() {
	if a.nowReturn == "" {
		a.view = "albums"
	} else {
		a.view = a.nowReturn
	}
	a.rebuild()
}

// Player state

func (a *App) handlePlayerState(st player.State) {
	prev := a.state
	a.state = st
	if a.lf != nil {
		a.lf.observe(prev, st)
	}

	if a.bar != nil {
		a.bar.update(st)
	}
	if a.np != nil {
		a.np.update(st)
	}
	if a.view == "album" && prev.Track.Path != st.Track.Path {
		a.updateTrackRows()
	}

	wasVisible := prev.HasTrack || prev.Error != ""
	nowVisible := st.HasTrack || st.Error != ""
	if wasVisible != nowVisible || (prev.Error != "") != (st.Error != "") {
		a.rebuild()
	}
}

func (a *App) updateTrackRows() {
	current := ""
	if a.state.HasTrack {
		current = a.state.Track.Path
	}
	for _, row := range a.trackRows {
		row.setPlaying(rowPath(row) == current)
	}
}

// rowPath keeps the track path associated with each track row via its closure
// wrapper (see trackRowsPaths).
func rowPath(row *trackRow) string {
	if row == nil {
		return ""
	}
	return row.path
}

// rebuild reconstructs the header, current view and bottom band.
func (a *App) rebuild() {
	a.captureScroll()
	a.bar = nil
	a.np = nil
	a.trackRows = nil
	a.albumCoverHolder = nil
	a.searchEntry = nil
	a.searchResultsBox = nil
	a.searchStatus = nil
	a.scanStatusText = nil
	a.scanBtn = nil
	a.addRootBtn = nil
	a.setupBtn = nil
	a.confirmLastYes = nil
	a.confirmLastNo = nil
	a.shelfScanText = nil
	a.shelfScanBar = nil
	a.albumBody = nil
	a.albumCountText = nil
	a.currentAlbums = nil
	a.artistBody = nil
	a.artistCountText = nil
	a.currentArtists = nil
	a.albumBodyKey = ""
	a.artistBodyKey = ""
	a.searchScroll = nil
	a.searchScrollKey = ""
	a.artistScroll = nil
	a.artistScrollKey = ""
	a.albumScroll = nil
	a.albumScrollKey = ""
	if a.lf != nil {
		a.lf.resetWidgets()
	}

	header := a.buildHeader()
	content := a.buildContent()

	var bottom fyne.CanvasObject
	if a.view != "nowplaying" {
		var errBand fyne.CanvasObject
		if a.state.Error != "" {
			errBand = a.buildErrorBand(a.state.Error)
		}
		switch {
		case a.state.HasTrack && errBand != nil:
			a.bar = newNowBar(a)
			a.bar.update(a.state)
			bottom = container.NewVBox(errBand, a.bar.root)
		case a.state.HasTrack:
			a.bar = newNowBar(a)
			a.bar.update(a.state)
			bottom = a.bar.root
		case errBand != nil:
			bottom = errBand
		}
	}

	root := container.NewBorder(header, bottom, nil, nil, content)
	a.rootObj = root
	a.win.SetContent(root)
	a.restoreScroll()
}

func (a *App) captureScroll() {
	if a.albumBody != nil && a.albumBodyKey != "" {
		if off, ok := widgetScrollOffset(a.albumBody); ok {
			a.scrollOffsets[a.albumBodyKey] = off
		}
	}
	if a.artistBody != nil && a.artistBodyKey != "" {
		if off, ok := widgetScrollOffset(a.artistBody); ok {
			a.scrollOffsets[a.artistBodyKey] = off
		}
	}
	if a.searchScroll != nil && a.searchScrollKey != "" {
		a.scrollOffsets[a.searchScrollKey] = a.searchScroll.Offset.Y
	}
	if a.artistScroll != nil && a.artistScrollKey != "" {
		a.scrollOffsets[a.artistScrollKey] = a.artistScroll.Offset.Y
	}
	if a.albumScroll != nil && a.albumScrollKey != "" {
		a.scrollOffsets[a.albumScrollKey] = a.albumScroll.Offset.Y
	}
}

func (a *App) restoreScroll() {
	if a.albumBody != nil && a.albumBodyKey != "" {
		if off := a.scrollOffsets[a.albumBodyKey]; off > 0 {
			setWidgetScrollOffset(a.albumBody, off)
		}
	}
	if a.artistBody != nil && a.artistBodyKey != "" {
		if off := a.scrollOffsets[a.artistBodyKey]; off > 0 {
			setWidgetScrollOffset(a.artistBody, off)
		}
	}
	if a.searchScroll != nil && a.searchScrollKey != "" {
		if off := a.scrollOffsets[a.searchScrollKey]; off > 0 {
			a.searchScroll.ScrollToOffset(fyne.NewPos(0, off))
		}
	}
	if a.artistScroll != nil && a.artistScrollKey != "" {
		if off := a.scrollOffsets[a.artistScrollKey]; off > 0 {
			a.artistScroll.ScrollToOffset(fyne.NewPos(0, off))
		}
	}
	if a.albumScroll != nil && a.albumScrollKey != "" {
		if off := a.scrollOffsets[a.albumScrollKey]; off > 0 {
			a.albumScroll.ScrollToOffset(fyne.NewPos(0, off))
		}
	}
}

func widgetScrollOffset(body fyne.Widget) (float32, bool) {
	switch w := body.(type) {
	case *widget.GridWrap:
		return w.GetScrollOffset(), true
	case *widget.List:
		return w.GetScrollOffset(), true
	}
	return 0, false
}

func setWidgetScrollOffset(body fyne.Widget, off float32) {
	switch w := body.(type) {
	case *widget.GridWrap:
		w.ScrollToOffset(off)
	case *widget.List:
		w.ScrollToOffset(off)
	}
}

func (a *App) buildHeader() fyne.CanvasObject {
	p := a.pal
	wordmark := newCCButton("TOCADISCOS", p, btnNav, true, 24, 0, 4, a.goAlbums)
	logo := container.NewHBox(wordmark, vinylMark(p))

	activeAlbums := a.view == "albums" || a.view == "album"
	activeArtists := a.view == "artists" || a.view == "artist"
	activeSearch := a.view == "search"

	navAlbums := newCCButton("ALBUMS", p, btnNav, false, 12, 8, 6, a.goAlbums)
	navAlbums.SetActive(activeAlbums)
	navArtists := newCCButton("ARTISTS", p, btnNav, false, 12, 8, 6, a.goArtists)
	navArtists.SetActive(activeArtists)
	navSearch := newCCButton("SEARCH", p, btnNav, false, 12, 8, 6, a.goSearch)
	navSearch.SetActive(activeSearch)
	nav := container.New(layout.NewCustomPaddedHBoxLayout(20), navAlbums, navArtists, navSearch)

	settingsBtn := newCCButton("SETTINGS", p, btnNav, false, 12, 8, 6, a.goSettings)
	settingsBtn.SetActive(a.view == "settings")

	top := container.NewBorder(
		nil, nil,
		container.NewHBox(gap(12, 1), logo),
		container.NewHBox(settingsBtn, gap(12, 1)),
		container.NewCenter(nav),
	)
	bar := container.NewVBox(top, rule(p.ink, 2))
	return bar
}

type recordMarkLayout struct{}

func (recordMarkLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	scale := []float32{1, 0.62, 0.20}
	for i, o := range objs {
		if i >= len(scale) {
			break
		}
		d := size.Width * scale[i]
		o.Resize(fyne.NewSize(d, d))
		o.Move(fyne.NewPos((size.Width-d)/2, (size.Height-d)/2))
	}
}

func (recordMarkLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(24, 24)
}

// vinylMark is the record disc that follows the wordmark: accent disc with an
// ink rim, one paper groove ring and a small paper center hole.
func vinylMark(p palette) fyne.CanvasObject {
	outer := canvas.NewCircle(p.accent)
	groove := canvas.NewCircle(color.Transparent)
	groove.StrokeWidth = 1
	groove.StrokeColor = withAlpha(p.paper, 0x77)
	hole := canvas.NewCircle(p.paper)
	disc := container.New(recordMarkLayout{}, outer, groove, hole)
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(24, 24)), disc)
}

func (a *App) buildContent() fyne.CanvasObject {
	if a.chooserOpen {
		return a.buildFolderChooserView()
	}
	switch a.view {
	case "artists":
		return a.buildArtistsView()
	case "artist":
		return a.buildArtistView()
	case "album":
		return a.buildAlbumView()
	case "search":
		return a.buildSearchView()
	case "settings":
		return a.buildSettingsView()
	case "nowplaying":
		return a.buildNowPlayingView()
	default:
		return a.buildAlbumsView()
	}
}

func (a *App) backBar() fyne.CanvasObject {
	p := a.pal
	arrow := newIconButton(iconBack, p, btnBordered, 36, a.goBack)
	label := newCCButton("BACK", p, btnNav, false, 12, 4, 6, a.goBack)
	return container.NewHBox(arrow, gap(8, 1), label)
}

func (a *App) buildErrorBand(message string) fyne.CanvasObject {
	p := a.pal
	bg := canvas.NewRectangle(p.ink)
	bar := canvas.NewRectangle(p.accent)
	bar.SetMinSize(fyne.NewSize(2, 1))
	text := newWrapText(message, 14, p.paper)
	dismiss := newCCButton("DISMISS", p, btnBand, false, 11, 12, 8, a.dismissError)
	content := container.NewBorder(nil, nil,
		container.NewHBox(bar, gap(12, 1)),
		container.NewHBox(gap(12, 1), dismiss),
		text,
	)
	band := container.NewStack(bg, pad(content, gutter, gutter, 12, 12))
	return band
}

// Global keyboard shortcuts. Text entries keep all typing keys; non-modifier
// keys only reach the canvas handler when no widget holds focus, and the entry
// guard in handleWindowKey also protects tests and software canvases.
func (a *App) installShortcuts() {
	c := a.win.Canvas()
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyF, Modifier: fyne.KeyModifierControl}, func(fyne.Shortcut) {
		if a.isTextEntryFocused() {
			return
		}
		a.openSearchAndFocus()
	})
	c.SetOnTypedKey(func(ev *fyne.KeyEvent) { a.handleWindowKey(ev) })
}

func (a *App) isTextEntryFocused() bool {
	if a.win == nil {
		return false
	}
	f := a.win.Canvas().Focused()
	if f == nil {
		return false
	}
	if _, ok := f.(*widget.Entry); ok {
		return true
	}
	_, ok := f.(interface {
		fyne.Disableable
		SelectedText() string
	})
	return ok
}

func (a *App) openSearchAndFocus() {
	if a.store == nil {
		return
	}
	if a.view != "search" || a.chooserOpen {
		a.goSearch()
	}
	if a.searchEntry != nil {
		a.win.Canvas().Focus(a.searchEntry)
	}
}

func (a *App) dismissError() {
	a.player.ClearError()
	if a.state.Error != "" {
		st := a.state
		st.Error = ""
		a.handlePlayerState(st)
	}
}

// handleWindowKey applies global Space/Escape/slash/arrows shortcuts.
func (a *App) handleWindowKey(ev *fyne.KeyEvent) bool {
	if ev == nil || a.shuttingDown.Load() {
		return false
	}
	if a.isTextEntryFocused() {
		return false
	}
	if a.win != nil {
		switch a.win.Canvas().Focused().(type) {
		case *widget.List, *widget.GridWrap, *widget.Slider:
			if ev.Name != fyne.KeyEscape {
				return false
			}
		}
	}
	switch ev.Name {
	case fyne.KeyEscape:
		switch {
		case a.chooserOpen:
			a.cancelFolderChooser()
			return true
		case a.view == "nowplaying":
			a.goReturnFromNow()
			return true
		case len(a.navStack) > 0:
			a.goBack()
			return true
		case a.view != "albums":
			a.goBack()
			return true
		}
		return false
	case fyne.KeySpace:
		if a.chooserOpen {
			return false
		}
		a.runPlayerAsync(func(pl *player.Player) { pl.TogglePause() })
		return true
	case fyne.KeySlash:
		if a.chooserOpen {
			return false
		}
		a.openSearchAndFocus()
		return true
	case fyne.KeyLeft:
		if a.state.Loaded {
			a.seekRelative(-5)
			return true
		}
	case fyne.KeyRight:
		if a.state.Loaded {
			a.seekRelative(5)
			return true
		}
	}
	return false
}

func (a *App) seekRelative(delta float64) {
	if !a.state.Loaded {
		return
	}
	target := seekTarget(a.state.Position, a.state.Duration, delta)
	a.runPlayerAsync(func(pl *player.Player) { pl.Seek(target) })
}

func seekTarget(pos, dur, delta float64) float64 {
	p := pos + delta
	if p < 0 {
		p = 0
	}
	if dur > 0 && p > dur {
		p = dur
	}
	return p
}

// Now bar

type nowBar struct {
	a          *App
	root       fyne.CanvasObject
	link       *nowTrackLink
	playBtn    *iconButton
	progress   *progressBar
	lastPath   string
	coverToken int
}

func newNowBar(a *App) *nowBar {
	p := a.pal
	bar := &nowBar{a: a}
	bg := canvas.NewRectangle(p.ink)
	bar.link = newNowTrackLink(p, a.goNowPlaying)

	prevBtn := newIconButton(iconPrev, p, btnBand, 36, func() { a.runPlayerAsync(func(pl *player.Player) { pl.Prev() }) })
	bar.playBtn = newIconButton(iconPlay, p, btnBand, 36, func() { a.runPlayerAsync(func(pl *player.Player) { pl.TogglePause() }) })
	nextBtn := newIconButton(iconNext, p, btnBand, 36, func() { a.runPlayerAsync(func(pl *player.Player) { pl.Next() }) })
	nowBtn := newCCButton("NOW PLAYING", p, btnBand, false, 11, 10, 6, a.goNowPlaying)

	content := container.NewHBox(
		gap(16, 1),
		bar.link,
		layout.NewSpacer(),
		prevBtn,
		bar.playBtn,
		nextBtn,
		gap(12, 1),
		nowBtn,
		gap(16, 1),
	)
	contentWrap := pad(content, 0, 0, 8, 8)
	bar.progress = newProgressBar(p, true)
	inner := container.NewBorder(nil, bar.progress, nil, nil, contentWrap)
	band := container.NewStack(bg, inner)
	bar.root = band
	return bar
}

func (b *nowBar) update(st player.State) {
	if !st.HasTrack {
		if b.link != nil {
			b.link.SetTrack("ERROR", st.Error)
		}
		return
	}
	if st.Track.Path != b.lastPath {
		b.lastPath = st.Track.Path
		b.link.SetTrack(st.Track.Title, st.Track.Artist)
		b.coverToken++
		token := b.coverToken
		initials := library.Initials(st.Track.Artist)
		if st.Track.Artist == "" {
			initials = library.Initials(st.Track.Title)
		}
		setBoxContent(b.link.holder, monogramBox(initials, 48, b.a.pal))
		folder := dirOf(st.Track.Path)
		go func() {
			if b.a.covers == nil {
				return
			}
			img := b.a.covers.image(folder, 48)
			if img == nil {
				return
			}
			fyne.Do(func() {
				if b.coverToken != token {
					return
				}
				setBoxContent(b.link.holder, imageBox(img, 48, b.a.pal))
			})
		}()
	}
	if st.Loaded && !st.Paused {
		b.playBtn.SetIcon(iconPause)
	} else {
		b.playBtn.SetIcon(iconPlay)
	}
	if st.Duration > 0 {
		b.progress.SetRatio(float32(st.Position / st.Duration))
	} else {
		b.progress.SetRatio(0)
	}
}

// shared view helpers

func insetLayoutPad(obj fyne.CanvasObject, l, r, top, bottom float32) *fyne.Container {
	return container.New(insetLayout{l: l, r: r, t: top, b: bottom}, obj)
}

type insetLayout struct {
	l, r, t, b float32
}

func (i insetLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	if len(objs) == 0 {
		return
	}
	o := objs[0]
	w := size.Width - i.l - i.r
	if w < 0 {
		w = 0
	}
	h := size.Height - i.t - i.b
	if h < 0 {
		h = 0
	}
	o.Move(fyne.NewPos(i.l, i.t))
	o.Resize(fyne.NewSize(w, h))
}

func (i insetLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	if len(objs) == 0 {
		return fyne.NewSize(0, 0)
	}
	m := objs[0].MinSize()
	return fyne.NewSize(m.Width+i.l+i.r, m.Height+i.t+i.b)
}

func pad(obj fyne.CanvasObject, l, r, top, bottom float32) *fyne.Container {
	return insetLayoutPad(obj, l, r, top, bottom)
}

func gap(w, h float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(w, h))
	return r
}

func rule(col color.Color, h float32) fyne.CanvasObject {
	r := canvas.NewRectangle(col)
	r.SetMinSize(fyne.NewSize(1, h))
	r.CornerRadius = 0
	return r
}

func dirOf(path string) string {
	return filepath.Dir(path)
}

func thousands(n int) string {
	s := itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
		if len(s) > lead {
			b.WriteString(",")
		}
	}
	for i := lead; i < len(s); i += 3 {
		b.WriteString(s[i : i+3])
		if i+3 < len(s) {
			b.WriteString(",")
		}
	}
	return b.String()
}

func (a *App) storeError() fyne.CanvasObject {
	msg := "Collection not found"
	if a.openErr != nil {
		msg = a.openErr.Error()
	}
	path := strings.Join(a.rootPaths, " · ")
	return boxedMessage(a.pal, "COLLECTION NOT FOUND", path, msg)
}

func boxedMessage(p palette, title, path, detail string) fyne.CanvasObject {
	titleText := displayText(title, 34, p.ink)
	pathText := newWrapMonoPath(path, 12, p.ink)
	detailText := newWrapText(detail, 14, p.ink)
	box := container.New(layout.NewCustomPaddedVBoxLayout(12), titleText, rule(p.ink, 2), pathText, detailText)
	return container.NewVScroll(pad(box, 40, 40, 40, 40))
}

func (a *App) playTracks(tracks []library.Track, start int, fallbackArtist string, shuffle bool) {
	if len(tracks) == 0 {
		return
	}
	pts := make([]player.Track, 0, len(tracks))
	for _, t := range tracks {
		artist := t.Artist
		if strings.TrimSpace(artist) == "" {
			artist = t.AlbumArtist
		}
		if strings.TrimSpace(artist) == "" {
			artist = fallbackArtist
		}
		pts = append(pts, player.Track{
			Path:     t.FilePath,
			Title:    t.Title,
			Artist:   artist,
			Album:    t.Album,
			Duration: t.Duration,
		})
	}
	if shuffle {
		rand.Shuffle(len(pts), func(i, j int) { pts[i], pts[j] = pts[j], pts[i] })
		start = 0
	}
	a.runPlayerAsync(func(pl *player.Player) { pl.PlayQueue(pts, start) })
}

func (a *App) playSearchTrack(t library.Track) {
	if a.store == nil || a.shuttingDown.Load() {
		return
	}
	store := a.store
	if !a.beginQuery() {
		return
	}
	go func() {
		tracks, err := store.Tracks(t.AlbumID)
		album, _ := store.Album(t.AlbumID)
		if err != nil || len(tracks) == 0 {
			a.queryWG.Done()
			return
		}
		idx := 0
		for i := range tracks {
			if tracks[i].ID == t.ID {
				idx = i
				break
			}
		}
		fyne.Do(func() {
			defer a.queryWG.Done()
			if a.shuttingDown.Load() {
				return
			}
			a.playTracks(tracks, idx, album.Artist, false)
		})
	}()
}

func (a *App) runPlayerAsync(fn func(*player.Player)) {
	if a.player == nil || a.shuttingDown.Load() || fn == nil {
		return
	}
	if !a.beginQuery() {
		return
	}
	pl := a.player
	go func() {
		defer a.queryWG.Done()
		if a.shuttingDown.Load() {
			return
		}
		fn(pl)
	}()
}

func (a *App) beginQuery() bool {
	a.qMu.Lock()
	defer a.qMu.Unlock()
	if a.shuttingDown.Load() {
		return false
	}
	a.queryWG.Add(1)
	return true
}

func (a *App) waitQueries() {
	a.qMu.Lock()
	defer a.qMu.Unlock()
	a.queryWG.Wait()
}
