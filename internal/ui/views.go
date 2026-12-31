package ui

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"contraculto.com/tocadiscos/internal/library"
	"contraculto.com/tocadiscos/internal/player"
)

func (a *App) albumsFor(s library.Sort) ([]library.Album, error) {
	if cached, ok := a.albumsCache[s]; ok {
		return cached, nil
	}
	albums, err := a.store.Albums(s)
	if err == nil {
		a.albumsCache[s] = albums
	}
	return albums, err
}

func (a *App) artistsList() ([]library.Artist, error) {
	if a.artistsLoaded {
		return a.artistsCache, nil
	}
	artists, err := a.store.Artists()
	if err == nil {
		a.artistsCache = artists
		a.artistsLoaded = true
	}
	return artists, err
}

func (a *App) buildAlbumsView() fyne.CanvasObject {
	if a.store == nil {
		return a.storeError()
	}
	albums, err := a.albumsFor(a.sort)
	if err != nil {
		return boxedMessage(a.pal, "COLLECTION ERROR", a.dbPath, err.Error())
	}
	if len(albums) == 0 {
		return a.buildEmptyLibrary()
	}
	p := a.pal
	a.currentAlbums = albums
	a.albumCountText = monoText(albumCountLabel(len(albums)), 12, p.ink)
	header := container.NewHBox(
		displayText("ALBUMS", 34, p.ink),
		gap(14, 1),
		a.albumCountText,
		layout.NewSpacer(),
		a.sortButtons(),
		gap(16, 1),
		a.viewToggle(),
	)
	var body fyne.Widget
	if a.viewMode == "grid" {
		gw := widget.NewGridWrap(
			func() int { return len(a.currentAlbums) },
			func() fyne.CanvasObject {
				return newCoverTile(p, a.covers)
			},
			func(i widget.GridWrapItemID, o fyne.CanvasObject) {
				idx := int(i)
				if idx < 0 || idx >= len(a.currentAlbums) {
					return
				}
				al := a.currentAlbums[idx]
				initials := library.Initials(al.Artist)
				if al.Artist == "Unknown Artist" || initials == "" {
					initials = library.Initials(al.Title)
				}
				o.(*coverTile).set(al.FolderPath, al.Title, monoMeta(al), initials, func() {
					a.openAlbum(al.ID)
				})
			},
		)
		gw.OnSelected = func(id widget.GridWrapItemID) {
			defer gw.UnselectAll()
			idx := int(id)
			if idx >= 0 && idx < len(a.currentAlbums) {
				a.openAlbum(a.currentAlbums[idx].ID)
			}
		}
		a.albumBody = gw
		a.albumBodyKey = "albums:" + a.viewMode
		body = gw
	} else {
		list := widget.NewList(
			func() int { return len(a.currentAlbums) },
			func() fyne.CanvasObject {
				return newAlbumRow(p, a.covers, a.store, a.openAlbumRow)
			},
			func(i widget.ListItemID, o fyne.CanvasObject) {
				idx := int(i)
				if idx < 0 || idx >= len(a.currentAlbums) {
					return
				}
				o.(*albumRow).set(a.currentAlbums[idx], idx)
			},
		)
		list.OnSelected = func(id widget.ListItemID) {
			defer list.UnselectAll()
			idx := int(id)
			if idx >= 0 && idx < len(a.currentAlbums) {
				a.openAlbum(a.currentAlbums[idx].ID)
			}
		}
		a.albumBody = list
		a.albumBodyKey = "albums:" + a.viewMode
		body = list
	}
	return container.NewBorder(pad(header, gutter, gutter, 16, 10), nil, nil, nil, body)
}

func (a *App) viewToggle() fyne.CanvasObject {
	p := a.pal
	current := a.viewMode
	mk := func(label, mode string) *ccButton {
		b := newCCButton(label, p, btnNav, false, 11, 8, 4, func() {
			a.setViewMode(mode)
		})
		b.SetActive(current == mode)
		return b
	}
	return container.New(layout.NewCustomPaddedHBoxLayout(4),
		mk("LIST", "list"),
		mk("GRID", "grid"),
	)
}

func (a *App) sortButtons() fyne.CanvasObject {
	p := a.pal
	current := a.sort
	mk := func(label string, s library.Sort) *ccButton {
		b := newCCButton(label, p, btnNav, false, 11, 8, 4, func() {
			a.sort = s
			a.rebuild()
		})
		b.SetActive(current == s)
		return b
	}
	return container.New(layout.NewCustomPaddedHBoxLayout(4),
		mk("ARTIST", library.SortArtist),
		mk("TITLE", library.SortTitle),
		mk("YEAR", library.SortYear),
	)
}

func (a *App) buildArtistsView() fyne.CanvasObject {
	if a.store == nil {
		return a.storeError()
	}
	artists, err := a.artistsList()
	if err != nil {
		return boxedMessage(a.pal, "COLLECTION ERROR", a.dbPath, err.Error())
	}
	if len(artists) == 0 {
		return a.buildEmptyLibrary()
	}
	p := a.pal
	a.currentArtists = artists
	a.artistCountText = monoText(artistCountLabel(len(artists)), 12, p.ink)
	header := container.NewHBox(
		displayText("ARTISTS", 34, p.ink),
		gap(14, 1),
		a.artistCountText,
		layout.NewSpacer(),
		a.viewToggle(),
	)
	var body fyne.Widget
	if a.viewMode == "grid" {
		gw := widget.NewGridWrap(
			func() int { return len(a.currentArtists) },
			func() fyne.CanvasObject {
				return newCoverTile(p, a.covers)
			},
			func(i widget.GridWrapItemID, o fyne.CanvasObject) {
				idx := int(i)
				if idx < 0 || idx >= len(a.currentArtists) {
					return
				}
				ar := a.currentArtists[idx]
				o.(*coverTile).set(ar.CoverFolder, ar.Name, albumCountLabel(ar.AlbumCount), library.Initials(ar.Name), func() {
					a.openArtist(ar.Name)
				})
			},
		)
		gw.OnSelected = func(id widget.GridWrapItemID) {
			defer gw.UnselectAll()
			idx := int(id)
			if idx >= 0 && idx < len(a.currentArtists) {
				a.openArtist(a.currentArtists[idx].Name)
			}
		}
		a.artistBody = gw
		a.artistBodyKey = "artists:" + a.viewMode
		body = gw
	} else {
		list := widget.NewList(
			func() int { return len(a.currentArtists) },
			func() fyne.CanvasObject {
				return newArtistRow(p, a.openArtist)
			},
			func(i widget.ListItemID, o fyne.CanvasObject) {
				idx := int(i)
				if idx < 0 || idx >= len(a.currentArtists) {
					return
				}
				o.(*artistRow).set(a.currentArtists[idx], idx)
			},
		)
		list.OnSelected = func(id widget.ListItemID) {
			defer list.UnselectAll()
			idx := int(id)
			if idx >= 0 && idx < len(a.currentArtists) {
				a.openArtist(a.currentArtists[idx].Name)
			}
		}
		a.artistBody = list
		a.artistBodyKey = "artists:" + a.viewMode
		body = list
	}
	return container.NewBorder(pad(header, gutter, gutter, 16, 10), nil, nil, nil, body)
}

func (a *App) buildArtistView() fyne.CanvasObject {
	if a.store == nil {
		return a.storeError()
	}
	albums, err := a.store.AlbumsByArtist(a.artistName)
	if err != nil {
		return boxedMessage(a.pal, "ARTIST ERROR", a.artistName, err.Error())
	}
	p := a.pal
	back := a.backBar()
	head := container.New(layout.NewCustomPaddedVBoxLayout(8),
		wrapDisplay(strings.ToUpper(a.artistName), 42, p.ink, 26)...,
	)
	objs := []fyne.CanvasObject{
		pad(back, gutter, gutter, 14, 8),
		pad(rule(p.ink, 2), gutter, gutter, 0, 0),
		pad(container.NewVBox(head, gap(1, 6), monoText(albumCountLabel(len(albums)), 12, p.ink)), gutter, gutter, 18, 12),
	}
	rows := make([]fyne.CanvasObject, 0, len(albums))
	for i, al := range albums {
		row := newAlbumRow(p, a.covers, a.store, a.openAlbumRow)
		row.set(al, i)
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		objs = append(objs, pad(newWrapText("No albums indexed for this artist.", 14, p.ink), gutter, gutter, 12, 12))
	} else {
		objs = append(objs, container.New(layout.NewCustomPaddedVBoxLayout(0), rows...))
	}
	scroll := container.NewVScroll(container.New(layout.NewCustomPaddedVBoxLayout(0), objs...))
	a.artistScroll = scroll
	a.artistScrollKey = "artist:" + a.artistName
	return scroll
}

func (a *App) buildAlbumView() fyne.CanvasObject {
	if a.store == nil {
		return a.storeError()
	}
	album, err := a.store.Album(a.albumID)
	if err != nil {
		return boxedMessage(a.pal, "ALBUM NOT FOUND", a.dbPath, err.Error())
	}
	tracks, err := a.store.Tracks(a.albumID)
	if err != nil {
		return boxedMessage(a.pal, "TRACKLIST ERROR", album.FolderPath, err.Error())
	}
	p := a.pal
	back := a.backBar()

	const side = float32(300)
	holder := container.NewStack()
	a.albumCoverHolder = holder
	initials := library.Initials(album.Artist)
	if album.Artist == "Unknown Artist" {
		initials = library.Initials(album.Title)
	}
	setBoxContent(holder, monogramBox(initials, side, p))
	if album.HasCover {
		go func() {
			if a.covers == nil {
				return
			}
			img := a.covers.image(album.FolderPath, 420)
			if img == nil {
				return
			}
			fyne.Do(func() {
				if a.albumCoverHolder != holder {
					return
				}
				setBoxContent(holder, imageBox(img, side, p))
			})
		}()
	}

	artistBtn := newCCButton(album.Artist, p, btnNav, false, 13, 0, 2, func() {
		a.openArtist(album.Artist)
	})
	metaParts := []string{}
	if strings.TrimSpace(album.Year) != "" {
		metaParts = append(metaParts, album.Year)
	}
	if strings.TrimSpace(album.Format) != "" {
		metaParts = append(metaParts, strings.ToUpper(album.Format))
	}
	metaParts = append(metaParts, trackCountLabel(len(tracks)))
	meta := monoText(strings.Join(metaParts, " · "), 12, p.ink)

	playBtn := newCCButton("PLAY", p, btnBordered, true, 18, 20, 12, func() {
		a.playTracks(tracks, 0, album.Artist, false)
	})
	shuffleBtn := newCCButton("SHUFFLE", p, btnBordered, true, 18, 20, 12, func() {
		a.playTracks(tracks, 0, album.Artist, true)
	})
	if len(tracks) == 0 {
		playBtn.SetDisabled(true)
		shuffleBtn.SetDisabled(true)
	}
	titleObjs := wrapDisplay(strings.ToUpper(album.Title), 40, p.ink, 24)
	info := container.New(layout.NewCustomPaddedVBoxLayout(10),
		append(titleObjs,
			container.NewHBox(artistBtn),
			meta,
			gap(1, 8),
			container.NewHBox(playBtn, gap(12, 1), shuffleBtn),
		)...,
	)
	hero := container.NewHBox(holder, gap(28, 1), info)

	objs := []fyne.CanvasObject{
		pad(back, gutter, gutter, 14, 8),
		pad(rule(p.ink, 2), gutter, gutter, 0, 0),
		pad(hero, gutter, gutter, 18, 18),
	}

	a.trackRows = nil
	objs = append(objs, pad(container.NewHBox(
		monoText("TRACKLIST", 12, p.ink),
		layout.NewSpacer(),
		monoText(trackCountLabel(len(tracks)), 12, p.ink),
	), gutter, gutter, 8, 8))
	objs = append(objs, pad(rule(p.line, 1), gutter, gutter, 0, 0))

	for i, tr := range tracks {
		num := pad2(i + 1)
		if tr.Track > 0 {
			num = pad2(tr.Track)
			if tr.Disc > 1 {
				num = itoa(tr.Disc) + "-" + pad2(tr.Track)
			}
		}
		idx := i
		row := newTrackRow(p, func() {
			a.playTracks(tracks, idx, album.Artist, false)
		})
		playing := a.state.HasTrack && a.state.Track.Path == tr.FilePath
		row.set(num, tr.Title, formatDuration(tr.Duration), tr.FilePath, playing)
		row.setCue(true)
		a.trackRows = append(a.trackRows, row)
		objs = append(objs, row)
	}
	if len(tracks) == 0 {
		objs = append(objs, pad(newWrapText("No indexed tracks in this folder.", 14, p.ink), gutter, gutter, 14, 14))
	}
	scroll := container.NewVScroll(container.New(layout.NewCustomPaddedVBoxLayout(0), objs...))
	a.albumScroll = scroll
	a.albumScrollKey = "album:" + itoa(int(a.albumID))
	return scroll
}

func (a *App) buildSearchView() fyne.CanvasObject {
	if a.store == nil {
		return a.storeError()
	}
	p := a.pal
	entry := widget.NewEntry()
	entry.SetPlaceHolder("Album, artist or track")
	entry.SetText(a.searchQ)
	entry.OnSubmitted = func(q string) {
		a.runSearch(q)
	}
	a.searchEntry = entry
	searchBtn := newCCButton("SEARCH", p, btnBordered, false, 12, 14, 8, func() {
		a.runSearch(entry.Text)
	})
	field := container.NewBorder(nil, nil, nil, container.NewHBox(gap(10, 1), searchBtn), entry)
	searchForm := container.New(layout.NewCustomPaddedVBoxLayout(6), monoText("QUERY", 12, p.ink), field)
	a.searchStatus = monoText("", 12, p.ink)
	a.searchResultsBox = container.New(layout.NewCustomPaddedVBoxLayout(0))

	content := container.New(layout.NewCustomPaddedVBoxLayout(0),
		pad(displayText("SEARCH", 34, p.ink), gutter, gutter, 16, 10),
		pad(searchForm, gutter, gutter, 0, 12),
		pad(a.searchStatus, gutter, gutter, 0, 10),
		pad(rule(p.line, 1), gutter, gutter, 0, 0),
		a.searchResultsBox,
	)
	if strings.TrimSpace(a.searchQ) == "" {
		a.searchStatus.Text = "Search albums, artists and tracks in the collection."
	} else {
		a.runSearch(a.searchQ)
	}
	scroll := container.NewVScroll(content)
	a.searchScroll = scroll
	a.searchScrollKey = "search:" + a.searchQ
	return scroll
}

func (a *App) runSearch(q string) {
	q = strings.TrimSpace(q)
	a.searchQ = q
	a.liveMu.Lock()
	a.searchVersion++
	ver := a.searchVersion
	a.liveMu.Unlock()
	if q == "" {
		if a.searchResultsBox != nil {
			a.searchResultsBox.Objects = nil
			a.searchResultsBox.Refresh()
		}
		if a.searchStatus != nil {
			a.searchStatus.Text = "Search albums, artists and tracks in the collection."
			a.searchStatus.Refresh()
		}
		return
	}
	if a.searchStatus != nil {
		a.searchStatus.Text = "SEARCHING..."
		a.searchStatus.Refresh()
	}
	if a.store == nil || !a.beginQuery() {
		return
	}
	store := a.store
	go func() {
		res, err := store.Search(q, 51)
		fyne.Do(func() {
			defer a.queryWG.Done()
			a.liveMu.Lock()
			stale := a.view != "search" || a.searchVersion != ver
			a.liveMu.Unlock()
			if a.shuttingDown.Load() || stale {
				return
			}
			if err != nil {
				if a.searchStatus != nil {
					a.searchStatus.Text = "SEARCH FAILED: " + err.Error()
					a.searchStatus.Refresh()
				}
				return
			}
			a.renderSearchResults(q, res)
		})
	}()
}

const searchCap = 50

func cappedGroupLabel(n int, singular string) string {
	if n > searchCap {
		return itoa(searchCap) + "+ " + singular + "S"
	}
	return negativeCount(n, singular)
}

func firstCapped[T any](in []T) []T {
	if len(in) > searchCap {
		return in[:searchCap]
	}
	return in
}

func (a *App) renderSearchResults(q string, res library.SearchResult) {
	if a.searchResultsBox == nil || a.searchStatus == nil {
		return
	}
	p := a.pal
	a.searchStatus.Text = strings.ToUpper(cappedGroupLabel(len(res.Albums), "ALBUM") + " · " +
		cappedGroupLabel(len(res.Artists), "ARTIST") + " · " + cappedGroupLabel(len(res.Tracks), "TRACK") + ` FOR "` + q + `"`)
	a.searchStatus.Refresh()

	albums := firstCapped(res.Albums)
	artists := firstCapped(res.Artists)
	tracks := firstCapped(res.Tracks)
	objs := []fyne.CanvasObject{}
	section := func(label string) {
		objs = append(objs,
			pad(container.NewVBox(gap(1, 16), monoText(label, 12, p.ink)), gutter, gutter, 0, 0),
			pad(rule(p.line, 1), gutter, gutter, 6, 0),
		)
	}
	if len(albums) > 0 {
		section("ALBUMS")
		for i, al := range albums {
			row := newAlbumRow(p, a.covers, a.store, a.openAlbumRow)
			row.set(al, i)
			objs = append(objs, row)
		}
	}
	if len(artists) > 0 {
		section("ARTISTS")
		for i, ar := range artists {
			row := newArtistRow(p, a.openArtist)
			row.set(ar, i)
			objs = append(objs, row)
		}
	}
	if len(tracks) > 0 {
		section("TRACKS")
		for _, tr := range tracks {
			track := tr
			row := newTrackRow(p, func() { a.playSearchTrack(track) })
			num := ""
			if track.Track > 0 {
				num = pad2(track.Track)
				if track.Disc > 1 {
					num = itoa(track.Disc) + "-" + pad2(track.Track)
				}
			}
			row.set(num, track.Title, formatDuration(track.Duration), track.FilePath, false)
			sub := track.Artist
			if strings.TrimSpace(track.Album) != "" {
				if sub != "" {
					sub += " · "
				}
				sub += track.Album
			}
			row.setSubtitle(sub)
			row.setCue(true)
			objs = append(objs, row)
		}
	}
	if len(objs) == 0 {
		objs = append(objs, pad(newWrapText("No matches in the collection.", 14, p.ink), gutter, gutter, 18, 18))
	}
	a.searchResultsBox.Objects = objs
	a.searchResultsBox.Refresh()
	if a.searchScroll != nil {
		a.searchScroll.ScrollToTop()
	}
}

// Now playing view

func (a *App) buildNowPlayingView() fyne.CanvasObject {
	nv := &nowView{a: a, pal: a.pal, lastIndex: -2}
	nv.build()
	a.np = nv
	nv.update(a.state)
	return nv.root
}

type nowView struct {
	a   *App
	pal palette

	root        fyne.CanvasObject
	scroller    *container.Scroll
	content     *fyne.Container
	coverHolder *fyne.Container
	title       *canvas.Text
	artist      *canvas.Text
	meta        *canvas.Text
	timeLabel   *canvas.Text
	posSlider   *widget.Slider
	volSlider   *widget.Slider
	playBtn     *iconButton
	repeatBtn   *ccButton
	errStrip    *fyne.Container
	errText     *wrapText
	queueBox    *fyne.Container
	queueRows   []*trackRow
	updating    bool
	rawTitle    string
	rawArtist   string
	rawMeta     string
	lastPath    string
	lastIndex   int
	queueScroll bool
	coverToken  int
}

func (n *nowView) build() {
	a := n.a
	p := n.pal
	back := newIconButton(iconBack, p, btnBordered, 36, a.goReturnFromNow)
	backLabel := newCCButton("BACK", p, btnNav, false, 12, 4, 6, a.goReturnFromNow)

	const side = float32(320)
	n.coverHolder = container.NewStack()
	cover := container.New(layout.NewGridWrapLayout(fyne.NewSize(side, side)), n.coverHolder)
	shadow := canvas.NewRectangle(p.accent)
	shadow.SetMinSize(fyne.NewSize(side, side))
	shadow.CornerRadius = 0
	framed := container.New(shadowLayout{}, shadow, cover)

	n.title = displayText("NOTHING PLAYING", 40, p.ink)
	n.artist = monoText("", 13, p.ink)
	n.meta = monoText("", 12, p.ink)
	n.timeLabel = monoText("0:00 / 0:00", 12, p.ink)

	sliderTheme := newSliderTheme(p)
	n.posSlider = widget.NewSlider(0, 100)
	n.posSlider.Step = 1
	n.posSlider.OnChanged = func(v float64) {
		if n.updating {
			return
		}
		n.timeLabel.Text = formatDuration(v) + " / " + formatDuration(n.posSlider.Max)
		n.timeLabel.Refresh()
	}
	n.posSlider.OnChangeEnded = func(v float64) {
		if n.updating || n.posSlider.Disabled() {
			return
		}
		n.a.runPlayerAsync(func(pl *player.Player) { pl.Seek(v) })
	}
	posField := container.NewThemeOverride(n.posSlider, sliderTheme)

	n.volSlider = widget.NewSlider(0, 100)
	n.volSlider.Step = 1
	n.volSlider.OnChanged = func(v float64) {
		if n.updating {
			return
		}
		a.player.SetVolume(v)
		a.prefs.SetFloat("volume", v)
	}
	volField := container.NewThemeOverride(n.volSlider, sliderTheme)
	volSized := container.New(layout.NewGridWrapLayout(fyne.NewSize(220, 24)), volField)
	volRow := container.NewHBox(monoText("VOLUME", 12, p.ink), gap(12, 1), volSized)

	prevBtn := newIconButton(iconPrev, p, btnBordered, 40, func() { a.runPlayerAsync(func(pl *player.Player) { pl.Prev() }) })
	n.playBtn = newIconButton(iconPlay, p, btnBordered, 48, func() { a.runPlayerAsync(func(pl *player.Player) { pl.TogglePause() }) })
	nextBtn := newIconButton(iconNext, p, btnBordered, 40, func() { a.runPlayerAsync(func(pl *player.Player) { pl.Next() }) })
	n.repeatBtn = newCCButton("REPEAT OFF", p, btnBordered, false, 11, 12, 8, func() { a.runPlayerAsync(func(pl *player.Player) { pl.ToggleRepeat() }) })
	transport := container.NewHBox(prevBtn, gap(10, 1), n.playBtn, gap(10, 1), nextBtn, gap(20, 1), n.repeatBtn)

	infoLayout := &funcLayout{
		base:     layout.NewCustomPaddedVBoxLayout(10),
		minWidth: 220,
		fn:       func(size fyne.Size) { n.refitTitlesTo(size.Width) },
	}
	info := container.New(infoLayout,
		n.title,
		n.artist,
		n.meta,
		gap(1, 8),
		n.timeLabel,
		posField,
		volRow,
		gap(1, 8),
		transport,
	)

	hero := container.NewBorder(nil, nil, container.NewHBox(framed, gap(26, 1)), nil, info)
	rule2 := rule(p.ink, 2)
	rule1 := rule(p.line, 1)
	queueHead := container.NewHBox(
		monoText("QUEUE", 12, p.ink),
		layout.NewSpacer(),
	)
	n.queueBox = container.New(layout.NewCustomPaddedVBoxLayout(0))

	errBg := canvas.NewRectangle(p.ink)
	errBar := canvas.NewRectangle(p.accent)
	errBar.SetMinSize(fyne.NewSize(2, 1))
	n.errText = newWrapText("", 14, p.paper)
	dismissBtn := newCCButton("DISMISS", p, btnBand, false, 11, 12, 8, a.dismissError)
	errInner := container.NewBorder(nil, nil,
		container.NewHBox(errBar, gap(12, 1)),
		container.NewHBox(gap(12, 1), dismissBtn),
		n.errText,
	)
	errBand := container.NewStack(errBg, pad(errInner, gutter-4, 12, 12, 12))
	n.errStrip = container.NewVBox(pad(errBand, gutter, gutter, 12, 0))
	n.errStrip.Hidden = true

	n.content = container.New(layout.NewCustomPaddedVBoxLayout(0),
		pad(container.NewHBox(back, gap(8, 1), backLabel), gutter, gutter, 14, 8),
		pad(rule2, gutter, gutter, 0, 0),
		n.errStrip,
		pad(hero, gutter, gutter, 24, 24),
		pad(rule1, gutter, gutter, 0, 0),
		pad(queueHead, gutter, gutter, 12, 8),
		n.queueBox,
	)
	n.scroller = container.NewVScroll(n.content)
	n.root = n.scroller
}

func (n *nowView) textWidth() float32 {
	w := n.scroller.Size().Width
	if w <= 0 && n.a.win != nil {
		if c := n.a.win.Content(); c != nil && c.Size().Width > 0 {
			w = c.Size().Width
		} else {
			w = n.a.win.Canvas().Size().Width
		}
	}
	if w <= 0 {
		w = 960
	}
	avail := w - gutter*2 - 326 - 34 - 12
	if avail < 180 {
		avail = 180
	}
	return avail
}

func (n *nowView) setHeader(title, artist, meta string) {
	n.rawTitle = title
	n.rawArtist = artist
	n.rawMeta = meta
	n.refitTitles()
}

func (n *nowView) refitTitles() {
	n.refitTitlesTo(n.textWidth())
}

func (n *nowView) refitTitlesTo(avail float32) {
	if avail < 160 {
		avail = 160
	}
	t := fitDisplay(strings.ToUpper(n.rawTitle), avail, 40)
	if n.title.Text != t {
		n.title.Text = t
		n.title.Refresh()
	}
	ar := fitMeasured(strings.ToUpper(n.rawArtist), avail, 13, fyne.TextStyle{Monospace: true})
	if n.artist.Text != ar {
		n.artist.Text = ar
		n.artist.Refresh()
	}
	mt := fitMeasured(strings.ToUpper(n.rawMeta), avail, 12, fyne.TextStyle{Monospace: true})
	if n.meta.Text != mt {
		n.meta.Text = mt
		n.meta.Refresh()
	}
}

func (n *nowView) update(st player.State) {
	if n == nil {
		return
	}
	errShown := n.errStrip.Hidden
	if st.Error != "" {
		n.errText.SetText(st.Error)
		n.errStrip.Hidden = false
	} else {
		n.errStrip.Hidden = true
	}
	if errShown != n.errStrip.Hidden {
		n.content.Refresh()
	}

	if st.Loaded && !st.Paused {
		n.playBtn.SetIcon(iconPause)
	} else {
		n.playBtn.SetIcon(iconPlay)
	}
	if st.Loaded && n.posSlider.Disabled() {
		n.posSlider.Enable()
	} else if !st.Loaded && !n.posSlider.Disabled() {
		n.posSlider.Disable()
	}
	if st.Repeat == player.RepeatAll {
		n.repeatBtn.SetText("REPEAT ALL")
		n.repeatBtn.SetActive(true)
	} else {
		n.repeatBtn.SetText("REPEAT OFF")
		n.repeatBtn.SetActive(false)
	}

	if !st.HasTrack {
		n.updating = true
		n.posSlider.Max = 100
		n.posSlider.Value = 0
		n.posSlider.Refresh()
		n.volSlider.Value = st.Volume
		n.volSlider.Refresh()
		n.updating = false
		n.timeLabel.Text = "0:00 / 0:00"
		n.timeLabel.Refresh()
		if st.Error != "" {
			n.setHeader("PLAYBACK ERROR", st.Error, "")
		} else {
			n.setHeader("NOTHING PLAYING", "", "")
		}
		n.queueBox.Objects = nil
		n.queueBox.Refresh()
		n.queueRows = nil
		n.lastPath = ""
		n.lastIndex = -2
		return
	}
	trackChanged := st.Track.Path != n.lastPath
	if trackChanged {
		n.lastPath = st.Track.Path
		metaText := strings.ToUpper(st.Track.Album)
		if metaText == "" {
			metaText = formatDuration(st.Track.Duration)
		}
		n.setHeader(st.Track.Title, st.Track.Artist, metaText)

		n.coverToken++
		token := n.coverToken
		initials := library.Initials(st.Track.Artist)
		if st.Track.Artist == "" {
			initials = library.Initials(st.Track.Title)
		}
		setBoxContent(n.coverHolder, monogramBox(initials, 320, n.pal))
		folder := dirOf(st.Track.Path)
		go func() {
			if n.a.covers == nil {
				return
			}
			img := n.a.covers.image(folder, 420)
			if img == nil {
				return
			}
			fyne.Do(func() {
				if n.coverToken != token {
					return
				}
				setBoxContent(n.coverHolder, imageBox(img, 320, n.pal))
			})
		}()
	}

	n.updating = true
	maxDur := st.Duration
	if maxDur < 1 {
		maxDur = 1
	}
	n.posSlider.Max = maxDur
	if st.Position < 0 {
		n.posSlider.Value = 0
	} else if st.Position > maxDur {
		n.posSlider.Value = maxDur
	} else {
		n.posSlider.Value = st.Position
	}
	n.posSlider.Refresh()
	n.volSlider.Value = st.Volume
	n.volSlider.Refresh()
	n.updating = false

	n.timeLabel.Text = formatDuration(st.Position) + " / " + formatDuration(st.Duration)
	n.timeLabel.Refresh()

	tracks, idx := n.a.player.QueueSnapshot()
	if trackChanged || idx != n.lastIndex || len(tracks) != len(n.queueRows) {
		n.lastIndex = idx
		n.rebuildQueue(tracks, idx)
	}
}

func (n *nowView) rebuildQueue(tracks []player.Track, idx int) {
	p := n.pal
	n.queueRows = make([]*trackRow, 0, len(tracks))
	objs := make([]fyne.CanvasObject, 0, len(tracks))
	for i, tr := range tracks {
		index := i
		row := newTrackRow(p, func() { n.a.runPlayerAsync(func(pl *player.Player) { pl.Jump(index) }) })
		row.set(pad2(i+1), tr.Title, formatDuration(tr.Duration), tr.Path, i == idx)
		row.setSubtitle(tr.Artist)
		row.setCue(true)
		n.queueRows = append(n.queueRows, row)
		objs = append(objs, row)
	}
	n.queueBox.Objects = objs
	n.queueBox.Refresh()
	if !n.queueScroll && idx > 0 && idx < len(n.queueRows) {
		n.queueScroll = true
		off := n.queueOffsetForIndex(idx)
		fyne.Do(func() {
			n.scroller.ScrollToOffset(fyne.NewPos(0, off))
			n.scroller.Refresh()
		})
	}
}

// queueOffsetForIndex computes a scroll offset that centers queue row idx in
// the viewport, using laid-out positions when available and MinSizes otherwise.
func (n *nowView) queueOffsetForIndex(idx int) float32 {
	queueTop := float32(0)
	for _, obj := range n.content.Objects {
		if !obj.Visible() {
			continue
		}
		if obj == n.queueBox {
			break
		}
		queueTop += obj.MinSize().Height
	}
	rowTop := float32(0)
	for i := 0; i < idx && i < len(n.queueRows); i++ {
		rowTop += n.queueRows[i].MinSize().Height
	}
	vh := n.scroller.Size().Height
	if vh <= 0 {
		vh = 480
	}
	rowH := n.queueRows[idx].MinSize().Height
	off := queueTop + rowTop - (vh-rowH)/2
	if off < 0 {
		off = 0
	}
	return off
}

// shadowLayout places the cover at 0,0 and its accent shadow offset by 6px.
type shadowLayout struct{}

func (shadowLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	if len(objs) < 2 {
		return
	}
	w := size.Width - 6
	h := size.Height - 6
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	// objs[0] is the shadow, objs[1] the cover.
	objs[0].Move(fyne.NewPos(6, 6))
	objs[0].Resize(fyne.NewSize(w, h))
	objs[1].Move(fyne.NewPos(0, 0))
	objs[1].Resize(fyne.NewSize(w, h))
}

func (shadowLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	if len(objs) == 0 {
		return fyne.NewSize(326, 326)
	}
	m := objs[len(objs)-1].MinSize()
	return fyne.NewSize(m.Width+6, m.Height+6)
}

// helpers

func albumCountLabel(n int) string {
	if n == 1 {
		return "1 ALBUM"
	}
	return thousands(n) + " ALBUMS"
}

func artistCountLabel(n int) string {
	if n == 1 {
		return "1 ARTIST"
	}
	return thousands(n) + " ARTISTS"
}

func trackCountLabel(n int) string {
	if n == 1 {
		return "1 TRACK"
	}
	return itoa(n) + " TRACKS"
}

func negativeCount(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return itoa(n) + " " + noun + "S"
}

func wrapDisplay(text string, size float32, col color.Color, maxChars int) []fyne.CanvasObject {
	words := strings.Fields(text)
	if len(words) == 0 {
		return []fyne.CanvasObject{displayText("", size, col)}
	}
	lines := []string{}
	cur := ""
	addLine := func(s string) {
		lines = append(lines, s)
	}
	for _, w := range words {
		for len([]rune(w)) > maxChars {
			if cur != "" {
				addLine(cur)
				cur = ""
			}
			r := []rune(w)
			addLine(string(r[:maxChars]))
			w = string(r[maxChars:])
		}
		if cur == "" {
			cur = w
		} else if len([]rune(cur))+1+len([]rune(w)) <= maxChars {
			cur += " " + w
		} else {
			addLine(cur)
			cur = w
		}
	}
	if cur != "" {
		addLine(cur)
	}
	out := make([]fyne.CanvasObject, 0, len(lines))
	for _, line := range lines {
		out = append(out, displayText(line, size, col))
	}
	return out
}

// refreshAlbumsLive fetches albums off the UI thread and coalesces batches
// with a generation counter so stale batches never overwrite newer results.
// The returned channel closes after widget/cache updates have been applied.
func (a *App) refreshAlbumsLive() <-chan struct{} {
	done := make(chan struct{})
	if a.store == nil || !a.beginQuery() {
		close(done)
		return done
	}
	a.liveMu.Lock()
	a.albumsLiveGen++
	gen := a.albumsLiveGen
	sort := a.sort
	a.liveMu.Unlock()
	store := a.store
	go func() {
		albums, err := store.Albums(sort)
		fyne.Do(func() {
			defer a.queryWG.Done()
			defer close(done)
			a.liveMu.Lock()
			stale := a.shuttingDown.Load() || a.albumsLiveGen != gen || a.store != store
			if !stale && err == nil {
				a.currentAlbums = albums
				if a.albumsCache == nil {
					a.albumsCache = map[library.Sort][]library.Album{}
				}
				a.albumsCache[sort] = albums
			}
			a.liveMu.Unlock()
			if stale || err != nil {
				return
			}
			if a.view == "albums" {
				if a.albumBody == nil {
					if len(albums) > 0 {
						a.rebuild()
					} else {
						a.refreshScanStatus()
					}
					return
				}
				if len(albums) == 0 {
					a.rebuild()
					return
				}
			}
			if a.albumCountText != nil {
				a.albumCountText.Text = albumCountLabel(len(albums))
				a.albumCountText.Refresh()
			}
			if a.albumBody != nil {
				a.albumBody.Refresh()
			}
			a.refreshScanStatus()
		})
	}()
	return done
}

func (a *App) refreshArtistsLive() <-chan struct{} {
	done := make(chan struct{})
	if a.store == nil || !a.beginQuery() {
		close(done)
		return done
	}
	a.liveMu.Lock()
	a.artistsLiveGen++
	gen := a.artistsLiveGen
	a.liveMu.Unlock()
	store := a.store
	go func() {
		artists, err := store.Artists()
		fyne.Do(func() {
			defer a.queryWG.Done()
			defer close(done)
			a.liveMu.Lock()
			stale := a.shuttingDown.Load() || a.artistsLiveGen != gen || a.store != store
			if !stale && err == nil {
				a.currentArtists = artists
				a.artistsCache = artists
				a.artistsLoaded = true
			}
			a.liveMu.Unlock()
			if stale || err != nil {
				return
			}
			if a.view == "artists" {
				if a.artistBody == nil {
					if len(artists) > 0 {
						a.rebuild()
					} else {
						a.refreshScanStatus()
					}
					return
				}
				if len(artists) == 0 {
					a.rebuild()
					return
				}
			}
			if a.artistCountText != nil {
				a.artistCountText.Text = artistCountLabel(len(artists))
				a.artistCountText.Refresh()
			}
			if a.artistBody != nil {
				a.artistBody.Refresh()
			}
			a.refreshScanStatus()
		})
	}()
	return done
}

func (a *App) buildEmptyLibrary() fyne.CanvasObject {
	if !a.libraryRootReady() {
		return a.buildLibrarySetupView()
	}
	if a.scanning {
		return a.buildAnalyzingView()
	}
	return a.buildEmptyLibraryView()
}

func (a *App) rootPathLines() []fyne.CanvasObject {
	p := a.pal
	objs := make([]fyne.CanvasObject, 0, len(a.rootPaths))
	for _, root := range a.rootPaths {
		objs = append(objs, newWrapMonoPath(root, 12, p.ink))
	}
	return objs
}

func (a *App) buildLibrarySetupView() fyne.CanvasObject {
	p := a.pal
	label := "CHOOSE MUSIC FOLDER"
	if len(a.rootPaths) > 0 {
		label = "CHOOSE ANOTHER FOLDER"
	}
	a.setupBtn = newCCButton(label, p, btnBordered, true, 18, 22, 12, a.chooseLibraryFolder)
	objs := []fyne.CanvasObject{
		displayText("SET UP YOUR LIBRARY", 40, p.ink),
		gap(1, 10),
		rule(p.ink, 2),
		gap(1, 16),
		newWrapText("Choose the folder that holds your music. You can add more folders later in Settings. tocadiscos scans MP3 and FLAC files there into its own database and never writes to them.", 15, p.ink),
	}
	for _, root := range a.rootPaths {
		if isDir(root) {
			continue
		}
		rootCopy := root
		removeBtn := newCCButton("REMOVE", p, btnBordered, false, 11, 12, 8, func() {
			a.requestRemoveLibraryRoot(rootCopy)
		})
		removeBtn.SetDisabled(a.scanning)
		pathLabel := newWrapMonoPath("FOLDER NOT FOUND: "+rootCopy, 12, p.ink)
		row := container.NewBorder(nil, nil, nil, container.NewHBox(gap(10, 1), removeBtn), pathLabel)
		objs = append(objs, gap(1, 12), row)
	}
	if a.confirmLastRoot && len(a.rootPaths) == 1 {
		objs = append(objs, gap(1, 14), a.lastRootConfirmBar())
	}
	objs = append(objs, gap(1, 18), container.NewHBox(a.setupBtn))
	return container.NewVScroll(pad(container.New(layout.NewCustomPaddedVBoxLayout(0), objs...), gutter, gutter, 40, 40))
}

func (a *App) buildAnalyzingView() fyne.CanvasObject {
	p := a.pal
	a.shelfScanText = monoPath("", 12, p.ink)
	a.shelfScanBar = newProgressBar(p, false)
	bar := container.New(layout.NewGridWrapLayout(fyne.NewSize(460, 4)), a.shelfScanBar)
	objs := []fyne.CanvasObject{
		displayText("ANALYZING LIBRARY", 40, p.ink),
		rule(p.ink, 2),
	}
	objs = append(objs, a.rootPathLines()...)
	objs = append(objs, a.shelfScanText, bar)
	content := container.New(layout.NewCustomPaddedVBoxLayout(10), objs...)
	a.refreshScanStatus()
	return container.NewVScroll(pad(content, gutter, gutter, 40, 40))
}

func (a *App) buildEmptyLibraryView() fyne.CanvasObject {
	p := a.pal
	title := "NO TRACKS FOUND"
	detail := "No MP3 or FLAC files were indexed in these folders."
	if a.scanErr != "" {
		title = "SCAN FAILED"
		detail = a.scanErr
	}
	scanBtn := newCCButton("SCAN AGAIN", p, btnBordered, true, 18, 22, 12, a.startScan)
	scanBtn.SetDisabled(a.store == nil || len(a.validRootPaths()) == 0)
	addBtn := newCCButton("ADD FOLDER", p, btnBordered, false, 11, 14, 8, a.chooseLibraryFolder)
	objs := []fyne.CanvasObject{
		displayText(title, 40, p.ink),
		rule(p.ink, 2),
	}
	objs = append(objs, a.rootPathLines()...)
	objs = append(objs, newWrapText(detail, 15, p.ink))
	if a.scanMessage != "" && a.scanErr == "" {
		objs = append(objs, newWrapMonoPath(a.scanMessage, 12, p.ink))
	}
	objs = append(objs, container.NewHBox(scanBtn, gap(10, 1), addBtn))
	content := container.New(layout.NewCustomPaddedVBoxLayout(10), objs...)
	return container.NewVScroll(pad(content, gutter, gutter, 40, 40))
}
