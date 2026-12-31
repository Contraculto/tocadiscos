package ui

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"contraculto.com/tocadiscos/internal/library"
)

const gutter float32 = 24

func newFocusOutline(p palette) *canvas.Rectangle {
	r := canvas.NewRectangle(color.Transparent)
	r.StrokeColor = p.accent
	r.StrokeWidth = 2
	r.CornerRadius = 0
	r.Hidden = true
	return r
}

func layoutFocusOutline(r *canvas.Rectangle, size fyne.Size) {
	r.Move(fyne.NewPos(1, 1))
	w, h := size.Width-2, size.Height-2
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	r.Resize(fyne.NewSize(w, h))
}

func focusKeyTriggered(ev *fyne.KeyEvent) bool {
	if ev == nil {
		return false
	}
	switch ev.Name {
	case fyne.KeyReturn, fyne.KeyEnter, fyne.KeySpace:
		return true
	}
	return false
}

func mutedInkOn(p palette, alpha uint8) color.Color {
	return withAlpha(p.ink, alpha)
}

func mutedBandFg(p palette, alpha uint8) color.Color {
	return withAlpha(p.paper, alpha)
}

type buttonKind int

const (
	btnBordered buttonKind = iota
	btnInk
	btnNav
	btnBand
)

type ccButton struct {
	widget.BaseWidget
	text     string
	display  bool
	fontSize float32
	padX     float32
	padY     float32
	kind     buttonKind
	pal      palette
	onTap    func()
	hovered  bool
	active   bool
	focused  bool
	disabled bool
	r        *buttonRenderer
}

func newCCButton(text string, pal palette, kind buttonKind, display bool, fontSize, padX, padY float32, onTap func()) *ccButton {
	b := &ccButton{
		text:     strings.ToUpper(text),
		display:  display,
		fontSize: fontSize,
		padX:     padX,
		padY:     padY,
		kind:     kind,
		pal:      pal,
		onTap:    onTap,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *ccButton) SetText(text string) {
	b.text = strings.ToUpper(text)
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *ccButton) SetActive(active bool) {
	b.active = active
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *ccButton) SetDisabled(disabled bool) {
	b.disabled = disabled
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *ccButton) Disable() {
	b.SetDisabled(true)
}

func (b *ccButton) Enable() {
	b.SetDisabled(false)
}

func (b *ccButton) Disabled() bool {
	return b.disabled
}

func (b *ccButton) FocusGained() {
	b.focused = true
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *ccButton) FocusLost() {
	b.focused = false
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *ccButton) TypedRune(_ rune) {}

func (b *ccButton) TypedKey(ev *fyne.KeyEvent) {
	if b.disabled || !focusKeyTriggered(ev) {
		return
	}
	b.Tapped(nil)
}

func (b *ccButton) CreateRenderer() fyne.WidgetRenderer {
	r := &buttonRenderer{
		w:         b,
		bg:        canvas.NewRectangle(color.Transparent),
		underline: canvas.NewRectangle(color.Transparent),
		focus:     newFocusOutline(b.pal),
		label:     canvas.NewText("", nil),
	}
	b.r = r
	r.Refresh()
	return r
}

func (b *ccButton) Tapped(_ *fyne.PointEvent) {
	if b.disabled {
		return
	}
	if b.onTap != nil {
		b.onTap()
	}
}

func (b *ccButton) MouseIn(_ *desktop.MouseEvent) {
	b.hovered = true
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *ccButton) MouseMoved(_ *desktop.MouseEvent) {}

func (b *ccButton) MouseOut() {
	b.hovered = false
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *ccButton) Cursor() desktop.Cursor {
	if b.disabled {
		return desktop.DefaultCursor
	}
	return desktop.PointerCursor
}

type buttonRenderer struct {
	w         *ccButton
	bg        *canvas.Rectangle
	underline *canvas.Rectangle
	focus     *canvas.Rectangle
	label     *canvas.Text
}

func (r *buttonRenderer) Destroy() {}

func (r *buttonRenderer) Layout(size fyne.Size) {
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)
	layoutFocusOutline(r.focus, size)
	ls := r.label.MinSize()
	r.label.Resize(ls)
	y := (size.Height - ls.Height) / 2
	r.label.Move(fyne.NewPos((size.Width-ls.Width)/2, y))
	if r.w.kind == btnNav {
		r.underline.Resize(fyne.NewSize(ls.Width, 2))
		r.underline.Move(fyne.NewPos((size.Width-ls.Width)/2, size.Height-2))
	}
}

func (r *buttonRenderer) MinSize() fyne.Size {
	ls := r.label.MinSize()
	h := ls.Height + r.w.padY*2
	if r.w.kind == btnNav {
		h += 2
	}
	return fyne.NewSize(ls.Width+r.w.padX*2, h)
}

func (r *buttonRenderer) Refresh() {
	b := r.w
	r.label.Text = b.text
	r.label.TextSize = b.fontSize
	if b.display {
		r.label.FontSource = antonRes
		r.label.TextStyle = fyne.TextStyle{}
		setMonoBold(r.label, false)
	} else {
		r.label.FontSource = nil
		r.label.TextStyle = fyne.TextStyle{Monospace: true}
		setMonoBold(r.label, false)
	}
	p := b.pal
	transparent := color.NRGBA{}
	r.bg.StrokeWidth = 0
	r.bg.StrokeColor = transparent
	r.bg.FillColor = transparent
	r.underline.Hidden = true
	fg := p.ink

	switch b.kind {
	case btnBordered:
		r.bg.StrokeWidth = 2
		r.bg.StrokeColor = p.ink
		r.bg.FillColor = transparent
		fg = p.ink
		if b.hovered || b.active {
			r.bg.FillColor = p.accent
			r.bg.StrokeColor = p.accent
			fg = p.onAccent
		}
	case btnInk:
		r.bg.FillColor = p.ink
		fg = p.paper
		if b.hovered || b.active {
			r.bg.FillColor = p.accent
			fg = p.onAccent
		}
	case btnNav:
		fg = p.ink
		if b.active || b.hovered {
			r.underline.Hidden = false
			r.underline.FillColor = p.accent
		}
	case btnBand:
		fg = p.paper
		if b.hovered || b.active {
			r.bg.FillColor = p.accent
			fg = p.onAccent
		}
	}
	if b.disabled {
		if b.kind == btnBand {
			fg = mutedBandFg(p, 0xd8)
		} else {
			fg = mutedInkOn(p, 0xa8)
		}
		r.bg.FillColor = transparent
		r.bg.StrokeWidth = 2
		r.bg.StrokeColor = withAlpha(p.ink, 0x55)
		if b.kind == btnBand {
			r.bg.StrokeWidth = 0
		}
		r.underline.Hidden = true
	}
	r.focus.StrokeColor = p.accent
	r.focus.Hidden = !b.focused || b.disabled
	r.label.Color = fg
	r.label.Refresh()
	r.bg.Refresh()
	r.underline.Refresh()
	r.focus.Refresh()
	if r.w.Size().Width > 0 {
		r.Layout(r.w.Size())
	}
}

func (r *buttonRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.underline, r.label, r.focus}
}

// progressBar is a 2px accent line over a dim track.
type progressBar struct {
	widget.BaseWidget
	ratio  float32
	pal    palette
	onBand bool
	r      *progressBarRenderer
}

func newProgressBar(pal palette, onBand bool) *progressBar {
	p := &progressBar{pal: pal, onBand: onBand}
	p.ExtendBaseWidget(p)
	return p
}

func (p *progressBar) SetRatio(ratio float32) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	if ratio == p.ratio {
		return
	}
	p.ratio = ratio
	if p.r != nil {
		p.r.Refresh()
	}
}

func (p *progressBar) CreateRenderer() fyne.WidgetRenderer {
	r := &progressBarRenderer{w: p, track: canvas.NewRectangle(color.Transparent), fill: canvas.NewRectangle(color.Transparent)}
	p.r = r
	r.Refresh()
	return r
}

type progressBarRenderer struct {
	w     *progressBar
	track *canvas.Rectangle
	fill  *canvas.Rectangle
}

func (r *progressBarRenderer) Destroy() {}

func (r *progressBarRenderer) Layout(size fyne.Size) {
	r.track.Move(fyne.NewPos(0, 0))
	r.track.Resize(size)
	r.fill.Move(fyne.NewPos(0, 0))
	r.fill.Resize(fyne.NewSize(size.Width*r.w.ratio, size.Height))
}

func (r *progressBarRenderer) MinSize() fyne.Size {
	return fyne.NewSize(40, 2)
}

func (r *progressBarRenderer) Refresh() {
	p := r.w.pal
	track := p.line
	if r.w.onBand {
		track = withAlpha(p.paper, 0x44)
	}
	r.track.FillColor = track
	r.fill.FillColor = p.accent
	r.track.CornerRadius = 0
	r.fill.CornerRadius = 0
	r.track.Refresh()
	r.fill.Refresh()
	if r.w.Size().Width > 0 {
		r.Layout(r.w.Size())
	}
}

func (r *progressBarRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.track, r.fill}
}

// albumRow is the big record row used on shelf, artist and search lists.
type albumRow struct {
	widget.BaseWidget
	pal    palette
	album  library.Album
	idx    int
	covers *coverCache
	store  *library.Store
	onTap  func(library.Album)
	hover  bool
	focus  bool
	ver    int
	r      *albumRowRenderer
}

func newAlbumRow(pal palette, covers *coverCache, store *library.Store, onTap func(library.Album)) *albumRow {
	a := &albumRow{pal: pal, covers: covers, store: store, onTap: onTap}
	a.ExtendBaseWidget(a)
	return a
}

func (a *albumRow) CreateRenderer() fyne.WidgetRenderer {
	r := &albumRowRenderer{
		w:           a,
		bg:          canvas.NewRectangle(color.Transparent),
		idxText:     monoText(pad2(a.idx+1), 12, a.pal.ink),
		coverHolder: container.NewStack(),
		title:       displayText(strings.ToUpper(a.album.Title), 26, a.pal.ink),
		meta:        monoText(monoMeta(a.album), 12, a.pal.ink),
		focusRect:   newFocusOutline(a.pal),
	}
	a.r = r
	r.Refresh()
	a.startCover()
	return r
}

func (a *albumRow) MinSize() fyne.Size {
	return fyne.NewSize(360, 112)
}

func (a *albumRow) set(album library.Album, idx int) {
	if a.album.FolderPath != album.FolderPath {
		a.hover = false
	}
	a.album = album
	a.idx = idx
	a.ver++
	if a.r != nil {
		a.r.sync()
		a.startCover()
	}
}

func (a *albumRow) startCover() {
	if a.r == nil || a.album.ID == 0 {
		return
	}
	initials := library.Initials(a.album.Artist)
	if a.album.Artist == "Unknown Artist" || initials == "" {
		initials = library.Initials(a.album.Title)
	}
	setBoxContent(a.r.coverHolder, monogramBox(initials, 88, a.pal))

	ver := a.ver
	folder := a.album.FolderPath
	holder := a.r.coverHolder
	go func() {
		if a.covers == nil {
			return
		}
		img := a.covers.image(folder, 96)
		if img == nil {
			return
		}
		fyne.Do(func() {
			if a.ver != ver || a.r == nil || a.r.coverHolder != holder {
				return
			}
			setBoxContent(a.r.coverHolder, imageBox(img, 88, a.pal))
		})
	}()
}

func (a *albumRow) Tapped(_ *fyne.PointEvent) {
	if a.onTap != nil {
		a.onTap(a.album)
	}
}

func (a *albumRow) FocusGained() {
	a.focus = true
	if a.r != nil {
		a.r.Refresh()
	}
}

func (a *albumRow) FocusLost() {
	a.focus = false
	if a.r != nil {
		a.r.Refresh()
	}
}

func (a *albumRow) TypedRune(_ rune) {}

func (a *albumRow) TypedKey(ev *fyne.KeyEvent) {
	if focusKeyTriggered(ev) {
		a.Tapped(nil)
	}
}

func (a *albumRow) MouseIn(_ *desktop.MouseEvent) {
	a.hover = true
	if a.r != nil {
		a.r.Refresh()
	}
}

func (a *albumRow) MouseMoved(_ *desktop.MouseEvent) {}

func (a *albumRow) MouseOut() {
	a.hover = false
	if a.r != nil {
		a.r.Refresh()
	}
}

func (a *albumRow) Cursor() desktop.Cursor { return desktop.PointerCursor }

type albumRowRenderer struct {
	w           *albumRow
	bg          *canvas.Rectangle
	idxText     *canvas.Text
	coverHolder *fyne.Container
	title       *canvas.Text
	meta        *canvas.Text
	focusRect   *canvas.Rectangle
}

func (r *albumRowRenderer) Destroy() {}

func (r *albumRowRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	layoutFocusOutline(r.focusRect, size)
	h := size.Height
	const side = float32(88)
	const idxW = float32(40)

	idxSize := r.idxText.MinSize()
	r.idxText.Resize(idxSize)
	r.idxText.Move(fyne.NewPos(gutter, (h-idxSize.Height)/2))

	r.coverHolder.Resize(fyne.NewSize(side, side))
	r.coverHolder.Move(fyne.NewPos(gutter+idxW, (h-side)/2))

	tx := gutter + idxW + side + 20
	avail := size.Width - tx - gutter
	if avail < 80 {
		avail = 80
	}
	wanted := fitAnton(strings.ToUpper(r.w.album.Title), avail, 26)
	if r.title.Text != wanted {
		r.title.Text = wanted
		r.title.Refresh()
	}
	metaWanted := fitMeasured(monoMeta(r.w.album), avail, 12, fyne.TextStyle{Monospace: true})
	if r.meta.Text != metaWanted {
		r.meta.Text = metaWanted
		r.meta.Refresh()
	}
	titleSize := r.title.MinSize()
	metaSize := r.meta.MinSize()
	groupH := titleSize.Height + 6 + metaSize.Height
	ty := (h - groupH) / 2
	r.title.Resize(titleSize)
	r.title.Move(fyne.NewPos(tx, ty))
	r.meta.Resize(metaSize)
	r.meta.Move(fyne.NewPos(tx, ty+titleSize.Height+6))
}

func (r *albumRowRenderer) MinSize() fyne.Size {
	return fyne.NewSize(360, 112)
}

func (r *albumRowRenderer) sync() {
	a := r.w
	r.idxText.Text = pad2(a.idx + 1)
	r.title.Text = strings.ToUpper(a.album.Title)
	r.meta.Text = monoMeta(a.album)
	r.idxText.Refresh()
	r.title.Refresh()
	r.meta.Refresh()
	r.Refresh()
}

func (r *albumRowRenderer) Refresh() {
	a := r.w
	p := a.pal
	fg := p.ink
	var bg color.Color = color.Transparent
	if a.hover {
		bg = p.accent
		fg = p.onAccent
	}
	r.bg.FillColor = bg
	r.bg.CornerRadius = 0
	r.bg.Refresh()
	r.idxText.Color = fg
	r.idxText.Refresh()
	r.title.Color = fg
	r.title.Refresh()
	r.meta.Color = fg
	r.meta.Refresh()
	r.focusRect.StrokeColor = p.accent
	r.focusRect.Hidden = !a.focus
	r.focusRect.Refresh()
	if a.Size().Width > 0 {
		r.Layout(a.Size())
	}
}

func (r *albumRowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.idxText, r.coverHolder, r.title, r.meta, r.focusRect}
}

// artistRow is the big alphabetical artist row.
type artistRow struct {
	widget.BaseWidget
	pal    palette
	artist library.Artist
	idx    int
	onTap  func(string)
	hover  bool
	focus  bool
	r      *artistRowRenderer
}

func newArtistRow(pal palette, onTap func(string)) *artistRow {
	a := &artistRow{pal: pal, onTap: onTap}
	a.ExtendBaseWidget(a)
	return a
}

func (a *artistRow) CreateRenderer() fyne.WidgetRenderer {
	r := &artistRowRenderer{
		w:         a,
		bg:        canvas.NewRectangle(color.Transparent),
		idx:       monoText(pad2(a.idx+1), 12, a.pal.ink),
		name:      displayText(strings.ToUpper(a.artist.Name), 26, a.pal.ink),
		count:     monoText(albumCountLabel(a.artist.AlbumCount), 12, a.pal.ink),
		focusRect: newFocusOutline(a.pal),
	}
	a.r = r
	r.Refresh()
	return r
}

func (a *artistRow) MinSize() fyne.Size {
	return fyne.NewSize(360, 72)
}

func (a *artistRow) set(artist library.Artist, idx int) {
	if a.artist.Name != artist.Name {
		a.hover = false
	}
	a.artist = artist
	a.idx = idx
	if a.r == nil {
		return
	}
	a.r.idx.Text = pad2(idx + 1)
	a.r.name.Text = strings.ToUpper(artist.Name)
	a.r.count.Text = albumCountLabel(artist.AlbumCount)
	a.r.idx.Refresh()
	a.r.name.Refresh()
	a.r.count.Refresh()
	a.Refresh()
}

func (a *artistRow) Tapped(_ *fyne.PointEvent) {
	if a.onTap != nil {
		a.onTap(a.artist.Name)
	}
}

func (a *artistRow) FocusGained() {
	a.focus = true
	if a.r != nil {
		a.r.Refresh()
	}
}

func (a *artistRow) FocusLost() {
	a.focus = false
	if a.r != nil {
		a.r.Refresh()
	}
}

func (a *artistRow) TypedRune(_ rune) {}

func (a *artistRow) TypedKey(ev *fyne.KeyEvent) {
	if focusKeyTriggered(ev) {
		a.Tapped(nil)
	}
}

func (a *artistRow) MouseIn(_ *desktop.MouseEvent) {
	a.hover = true
	if a.r != nil {
		a.r.Refresh()
	}
}

func (a *artistRow) MouseMoved(_ *desktop.MouseEvent) {}

func (a *artistRow) MouseOut() {
	a.hover = false
	if a.r != nil {
		a.r.Refresh()
	}
}

func (a *artistRow) Cursor() desktop.Cursor { return desktop.PointerCursor }

type artistRowRenderer struct {
	w         *artistRow
	bg        *canvas.Rectangle
	idx       *canvas.Text
	name      *canvas.Text
	count     *canvas.Text
	focusRect *canvas.Rectangle
}

func (r *artistRowRenderer) Destroy() {}

func (r *artistRowRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	layoutFocusOutline(r.focusRect, size)
	h := size.Height
	const idxW = float32(40)
	idxSize := r.idx.MinSize()
	r.idx.Resize(idxSize)
	r.idx.Move(fyne.NewPos(gutter, (h-idxSize.Height)/2))

	nameSize := r.name.MinSize()
	r.name.Move(fyne.NewPos(gutter+idxW, (h-nameSize.Height)/2))
	r.name.Resize(nameSize)

	countSize := r.count.MinSize()
	r.count.Resize(countSize)
	cx := size.Width - gutter - countSize.Width
	if cx < gutter+idxW+nameSize.Width+12 {
		cx = gutter + idxW + nameSize.Width + 12
	}
	r.count.Move(fyne.NewPos(cx, (h-countSize.Height)/2))

	avail := cx - (gutter + idxW) - 16
	if avail < 80 {
		avail = 80
	}
	wanted := fitAnton(strings.ToUpper(r.w.artist.Name), avail, 26)
	if r.name.Text != wanted {
		r.name.Text = wanted
		r.name.Refresh()
	}
}

func (r *artistRowRenderer) MinSize() fyne.Size {
	return fyne.NewSize(360, 72)
}

func (r *artistRowRenderer) Refresh() {
	a := r.w
	p := a.pal
	fg := p.ink
	var bg color.Color = color.Transparent
	if a.hover {
		bg = p.accent
		fg = p.onAccent
	}
	r.bg.FillColor = bg
	r.bg.CornerRadius = 0
	r.bg.Refresh()
	r.idx.Color = fg
	r.name.Color = fg
	r.count.Color = fg
	r.idx.Refresh()
	r.name.Refresh()
	r.count.Refresh()
	r.focusRect.StrokeColor = p.accent
	r.focusRect.Hidden = !a.focus
	r.focusRect.Refresh()
	if a.Size().Width > 0 {
		r.Layout(a.Size())
	}
}

func (r *artistRowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.idx, r.name, r.count, r.focusRect}
}

// trackRow is one tracklist or queue line. Subtitle is optional: empty keeps
// the compact single-line album tracklist height.
type trackRow struct {
	widget.BaseWidget
	pal      palette
	num      string
	title    string
	subtitle string
	dur      string
	path     string
	cue      bool
	playing  bool
	hover    bool
	focus    bool
	onTap    func()
	r        *trackRowRenderer
}

func newTrackRow(pal palette, onTap func()) *trackRow {
	t := &trackRow{pal: pal, onTap: onTap}
	t.ExtendBaseWidget(t)
	return t
}

func (t *trackRow) set(num, title, dur, path string, playing bool) {
	if t.path != path {
		t.hover = false
	}
	t.num = num
	t.title = title
	t.dur = dur
	t.path = path
	t.playing = playing
	if t.r != nil {
		t.r.num.Text = strings.ToUpper(num)
		t.r.title.Text = title
		t.r.dur.Text = strings.ToUpper(dur)
		t.r.num.Refresh()
		t.r.title.Refresh()
		t.r.dur.Refresh()
		t.r.Refresh()
	}
}

func (t *trackRow) setSubtitle(sub string) {
	t.subtitle = sub
	if t.r != nil {
		t.r.subtitle.Text = strings.ToUpper(sub)
		t.r.subtitle.Refresh()
		t.r.Refresh()
	}
}

func (t *trackRow) setCue(cue bool) {
	t.cue = cue
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *trackRow) setPlaying(playing bool) {
	if t.playing == playing {
		return
	}
	t.playing = playing
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *trackRow) CreateRenderer() fyne.WidgetRenderer {
	sub := monoText(t.subtitle, 11, t.pal.ink)
	cuePoly := canvas.NewArbitraryPolygon([]fyne.Position{
		{X: 0.24, Y: 0.15},
		{X: 0.82, Y: 0.50},
		{X: 0.24, Y: 0.85},
	}, t.pal.accent)
	cuePoly.NormalizedPoints = true
	r := &trackRowRenderer{
		w:         t,
		bg:        canvas.NewRectangle(color.Transparent),
		num:       monoText(t.num, 12, t.pal.ink),
		title:     bodyText(t.title, 15, t.pal.ink),
		subtitle:  sub,
		dur:       monoText(t.dur, 12, t.pal.ink),
		cuePoly:   cuePoly,
		focusRect: newFocusOutline(t.pal),
	}
	t.r = r
	r.Refresh()
	return r
}

func (t *trackRow) rowHeight() float32 {
	if t.subtitle != "" {
		return 66
	}
	return 52
}

func (t *trackRow) MinSize() fyne.Size {
	return fyne.NewSize(360, t.rowHeight())
}

func (t *trackRow) Tapped(_ *fyne.PointEvent) {
	if t.onTap != nil {
		t.onTap()
	}
}

func (t *trackRow) FocusGained() {
	t.focus = true
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *trackRow) FocusLost() {
	t.focus = false
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *trackRow) TypedRune(_ rune) {}

func (t *trackRow) TypedKey(ev *fyne.KeyEvent) {
	if focusKeyTriggered(ev) {
		t.Tapped(nil)
	}
}

func (t *trackRow) MouseIn(_ *desktop.MouseEvent) {
	t.hover = true
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *trackRow) MouseMoved(_ *desktop.MouseEvent) {}

func (t *trackRow) MouseOut() {
	t.hover = false
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *trackRow) Cursor() desktop.Cursor { return desktop.PointerCursor }

type trackRowRenderer struct {
	w         *trackRow
	bg        *canvas.Rectangle
	num       *canvas.Text
	title     *canvas.Text
	subtitle  *canvas.Text
	dur       *canvas.Text
	cuePoly   *canvas.ArbitraryPolygon
	focusRect *canvas.Rectangle
}

func (r *trackRowRenderer) Destroy() {}

func (r *trackRowRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	layoutFocusOutline(r.focusRect, size)
	h := size.Height
	const numW = float32(44)
	hasSub := r.w.subtitle != ""
	cueShown := r.w.cue || r.w.hover

	numSize := r.num.MinSize()
	r.num.Resize(numSize)
	r.num.Move(fyne.NewPos(gutter, (h-numSize.Height)/2))

	durSize := r.dur.MinSize()
	r.dur.Resize(durSize)
	dx := size.Width - gutter - durSize.Width
	r.dur.Move(fyne.NewPos(dx, (h-durSize.Height)/2))

	tx := gutter + numW
	if r.w.num == "" {
		tx = gutter + 12
	}
	avail := dx - tx - 16
	if cueShown {
		avail -= 26
		cueSide := float32(13)
		r.cuePoly.Move(fyne.NewPos(dx-24, (h-cueSide)/2))
		r.cuePoly.Resize(fyne.NewSize(cueSide, cueSide))
	}
	if avail < 80 {
		avail = 80
	}
	wanted := fitMeasured(r.w.title, avail, 15, fyne.TextStyle{})
	if r.title.Text != wanted {
		r.title.Text = wanted
		r.title.Refresh()
	}
	titleSize := r.title.MinSize()
	r.title.Resize(titleSize)
	if hasSub {
		subWanted := fitMeasured(strings.ToUpper(r.w.subtitle), avail, 11, fyne.TextStyle{Monospace: true})
		if r.subtitle.Text != subWanted {
			r.subtitle.Text = subWanted
			r.subtitle.Refresh()
		}
		subSize := r.subtitle.MinSize()
		r.subtitle.Resize(subSize)
		groupH := titleSize.Height + 4 + subSize.Height
		ty := (h - groupH) / 2
		r.title.Move(fyne.NewPos(tx, ty))
		r.subtitle.Move(fyne.NewPos(tx, ty+titleSize.Height+4))
	} else {
		r.title.Move(fyne.NewPos(tx, (h-titleSize.Height)/2))
	}
}

func (r *trackRowRenderer) MinSize() fyne.Size {
	return fyne.NewSize(360, r.w.rowHeight())
}

func (r *trackRowRenderer) Refresh() {
	t := r.w
	p := t.pal
	var bg color.Color = color.Transparent
	fg := p.ink
	titleFg := p.ink
	subFg := withAlpha(p.ink, 0xd0)
	if t.playing {
		bg = p.ink
		fg = p.paper
		titleFg = p.paper
		subFg = p.paper
	}
	if t.hover {
		bg = p.accent
		fg = p.onAccent
		titleFg = p.onAccent
		subFg = p.onAccent
	}
	r.bg.FillColor = bg
	r.bg.CornerRadius = 0
	r.bg.Refresh()
	r.num.Color = fg
	r.dur.Color = fg
	r.title.Color = titleFg
	r.num.Refresh()
	r.dur.Refresh()
	r.title.Refresh()
	r.subtitle.Color = subFg
	r.subtitle.Hidden = t.subtitle == ""
	r.subtitle.Text = strings.ToUpper(t.subtitle)
	r.subtitle.Refresh()
	r.cuePoly.FillColor = fg
	r.cuePoly.Hidden = !t.cue && !t.hover
	r.cuePoly.Refresh()
	r.focusRect.StrokeColor = p.accent
	r.focusRect.Hidden = !t.focus
	r.focusRect.Refresh()
	if t.Size().Width > 0 {
		r.Layout(t.Size())
	}
}

func (r *trackRowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.num, r.title, r.subtitle, r.dur, r.cuePoly, r.focusRect}
}

// text helpers

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

func monoMeta(a library.Album) string {
	parts := []string{strings.ToUpper(a.Artist)}
	if strings.TrimSpace(a.Year) != "" {
		parts = append(parts, a.Year)
	}
	return strings.Join(parts, " · ")
}

func fitAnton(s string, maxWidth, fontSize float32) string {
	if maxWidth <= 0 {
		return s
	}
	maxRunes := int(maxWidth / (fontSize * 0.56))
	if maxRunes < 1 {
		maxRunes = 1
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func fitMeasured(s string, maxWidth, size float32, style fyne.TextStyle) string {
	if s == "" || maxWidth <= 0 {
		return ""
	}
	if fyne.CurrentApp() == nil {
		if float32(len([]rune(s)))*size*0.62 <= maxWidth {
			return s
		}
	}
	measure := func(str string) float32 {
		if fyne.CurrentApp() == nil {
			return float32(len([]rune(str))) * size * 0.62
		}
		return fyne.MeasureText(str, size, style).Width
	}
	if measure(s) <= maxWidth {
		return s
	}
	const ell = "..."
	if measure(ell) > maxWidth {
		return ""
	}
	runes := []rune(s)
	// Prefix width is non-decreasing, so binary search finds the longest
	// fitting prefix in O(log n) MeasureText calls even for 50k+ rune strings.
	lo, hi := 0, len(runes)-1
	best := 0
	for lo <= hi {
		mid := (lo + hi) / 2
		if measure(string(runes[:mid])+ell) <= maxWidth {
			best = mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if best == 0 {
		return ell
	}
	return string(runes[:best]) + ell
}

func withAlpha(c color.Color, a uint8) color.Color {
	r, g, b, _ := c.RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: a}
}

func formatDuration(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	total := int(seconds + 0.5)
	m := total / 60
	s := total % 60
	if s < 10 {
		return itoa(m) + ":0" + itoa(s)
	}
	return itoa(m) + ":" + itoa(s)
}

// nowTrackLink is the clickable cover and title group in the now-playing
// bar. Tapping it opens the expanded now-playing view.
type nowTrackLink struct {
	widget.BaseWidget
	pal    palette
	holder *fyne.Container
	title  string
	artist string
	onTap  func()
	hover  bool
	focus  bool
	r      *nowTrackLinkRenderer
}

func newNowTrackLink(pal palette, onTap func()) *nowTrackLink {
	l := &nowTrackLink{pal: pal, holder: container.NewStack(), onTap: onTap}
	l.ExtendBaseWidget(l)
	return l
}

func (l *nowTrackLink) SetTrack(title, artist string) {
	l.title = strings.ToUpper(title)
	l.artist = strings.ToUpper(artist)
	if l.r != nil {
		l.r.Refresh()
	}
}

func (l *nowTrackLink) CreateRenderer() fyne.WidgetRenderer {
	r := &nowTrackLinkRenderer{
		w:         l,
		title:     displayText("", 18, l.pal.paper),
		artist:    monoText("", 11, l.pal.paper),
		focusRect: newFocusOutline(l.pal),
	}
	l.r = r
	r.Refresh()
	return r
}

func (l *nowTrackLink) Tapped(_ *fyne.PointEvent) {
	if l.onTap != nil {
		l.onTap()
	}
}

func (l *nowTrackLink) FocusGained() {
	l.focus = true
	if l.r != nil {
		l.r.Refresh()
	}
}

func (l *nowTrackLink) FocusLost() {
	l.focus = false
	if l.r != nil {
		l.r.Refresh()
	}
}

func (l *nowTrackLink) TypedRune(_ rune) {}

func (l *nowTrackLink) TypedKey(ev *fyne.KeyEvent) {
	if focusKeyTriggered(ev) {
		l.Tapped(nil)
	}
}

func (l *nowTrackLink) MouseIn(_ *desktop.MouseEvent) {
	l.hover = true
	if l.r != nil {
		l.r.Refresh()
	}
}

func (l *nowTrackLink) MouseMoved(_ *desktop.MouseEvent) {}

func (l *nowTrackLink) MouseOut() {
	l.hover = false
	if l.r != nil {
		l.r.Refresh()
	}
}

func (l *nowTrackLink) Cursor() desktop.Cursor { return desktop.PointerCursor }

type nowTrackLinkRenderer struct {
	w         *nowTrackLink
	title     *canvas.Text
	artist    *canvas.Text
	focusRect *canvas.Rectangle
}

func (r *nowTrackLinkRenderer) Destroy() {}

func (r *nowTrackLinkRenderer) Layout(size fyne.Size) {
	layoutFocusOutline(r.focusRect, size)
	const side = float32(48)
	r.w.holder.Resize(fyne.NewSize(side, side))
	r.w.holder.Move(fyne.NewPos(0, 0))
	tx := side + 16
	avail := size.Width - tx
	if avail < 80 {
		avail = 80
	}
	wantedTitle := fitAnton(r.w.title, avail, 18)
	if r.title.Text != wantedTitle {
		r.title.Text = wantedTitle
		r.title.Refresh()
	}
	wantedArtist := fitMeasured(r.w.artist, avail, 11, fyne.TextStyle{Monospace: true})
	if r.artist.Text != wantedArtist {
		r.artist.Text = wantedArtist
		r.artist.Refresh()
	}
	ts := r.title.MinSize()
	as := r.artist.MinSize()
	groupH := ts.Height + 4 + as.Height
	y := (size.Height - groupH) / 2
	r.title.Resize(ts)
	r.title.Move(fyne.NewPos(tx, y))
	r.artist.Resize(as)
	r.artist.Move(fyne.NewPos(tx, y+ts.Height+4))
}

func (r *nowTrackLinkRenderer) MinSize() fyne.Size {
	return fyne.NewSize(360, 48)
}

func (r *nowTrackLinkRenderer) Refresh() {
	l := r.w
	fg := l.pal.paper
	if l.hover {
		fg = l.pal.accent
	}
	r.title.Color = fg
	r.artist.Color = fg
	r.title.Text = l.title
	r.artist.Text = l.artist
	r.title.Refresh()
	r.artist.Refresh()
	r.focusRect.StrokeColor = l.pal.accent
	r.focusRect.Hidden = !l.focus
	r.focusRect.Refresh()
	if l.Size().Width > 0 {
		r.Layout(l.Size())
	}
}

func (r *nowTrackLinkRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.w.holder, r.title, r.artist, r.focusRect}
}

// coverTile is one square tile in the album or artist grid.
type coverTile struct {
	widget.BaseWidget
	pal      palette
	covers   *coverCache
	folder   string
	title    string
	meta     string
	initials string
	onTap    func()
	hover    bool
	focus    bool
	ver      int
	r        *coverTileRenderer
}

const (
	tileWidth  float32 = 216
	tileHeight float32 = 272
	tileSide   float32 = 200
)

func newCoverTile(pal palette, covers *coverCache) *coverTile {
	t := &coverTile{pal: pal, covers: covers}
	t.ExtendBaseWidget(t)
	return t
}

func (t *coverTile) CreateRenderer() fyne.WidgetRenderer {
	r := &coverTileRenderer{
		w:           t,
		bg:          canvas.NewRectangle(color.Transparent),
		coverHolder: container.NewStack(),
		title:       displayText(t.title, 20, t.pal.ink),
		meta:        monoText(t.meta, 11, t.pal.ink),
		focusRect:   newFocusOutline(t.pal),
	}
	t.r = r
	r.sync()
	t.startCover()
	return r
}

func (t *coverTile) MinSize() fyne.Size {
	return fyne.NewSize(tileWidth, tileHeight)
}

func (t *coverTile) set(folder, title, meta, initials string, onTap func()) {
	if t.folder != folder {
		t.hover = false
	}
	t.folder = folder
	t.title = title
	t.meta = meta
	t.initials = initials
	t.onTap = onTap
	t.ver++
	if t.r != nil {
		t.r.sync()
		t.startCover()
	}
}

func (t *coverTile) startCover() {
	if t.r == nil {
		return
	}
	initials := t.initials
	if initials == "" {
		initials = library.Initials(t.title)
	}
	setBoxContent(t.r.coverHolder, monogramBox(initials, tileSide, t.pal))
	if t.folder == "" || t.covers == nil {
		return
	}
	ver := t.ver
	folder := t.folder
	covers := t.covers
	holder := t.r.coverHolder
	go func() {
		img := covers.image(folder, 240)
		if img == nil {
			return
		}
		fyne.Do(func() {
			if t.ver != ver || t.r == nil || t.r.coverHolder != holder {
				return
			}
			setBoxContent(t.r.coverHolder, imageBox(img, tileSide, t.pal))
		})
	}()
}

func (t *coverTile) Tapped(_ *fyne.PointEvent) {
	if t.onTap != nil {
		t.onTap()
	}
}

func (t *coverTile) FocusGained() {
	t.focus = true
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *coverTile) FocusLost() {
	t.focus = false
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *coverTile) TypedRune(_ rune) {}

func (t *coverTile) TypedKey(ev *fyne.KeyEvent) {
	if focusKeyTriggered(ev) {
		t.Tapped(nil)
	}
}

func (t *coverTile) MouseIn(_ *desktop.MouseEvent) {
	t.hover = true
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *coverTile) MouseMoved(_ *desktop.MouseEvent) {}

func (t *coverTile) MouseOut() {
	t.hover = false
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *coverTile) Cursor() desktop.Cursor { return desktop.PointerCursor }

type coverTileRenderer struct {
	w           *coverTile
	bg          *canvas.Rectangle
	coverHolder *fyne.Container
	title       *canvas.Text
	meta        *canvas.Text
	focusRect   *canvas.Rectangle
}

func (r *coverTileRenderer) Destroy() {}

func (r *coverTileRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	layoutFocusOutline(r.focusRect, size)
	r.coverHolder.Resize(fyne.NewSize(tileSide, tileSide))
	r.coverHolder.Move(fyne.NewPos(8, 8))

	wanted := fitAnton(strings.ToUpper(r.w.title), tileSide, 20)
	if r.title.Text != wanted {
		r.title.Text = wanted
		r.title.Refresh()
	}
	titleSize := r.title.MinSize()
	r.title.Resize(titleSize)
	r.title.Move(fyne.NewPos(8, 214))

	metaWanted := fitMeasured(strings.ToUpper(r.w.meta), tileSide, 11, fyne.TextStyle{Monospace: true})
	if r.meta.Text != metaWanted {
		r.meta.Text = metaWanted
		r.meta.Refresh()
	}
	metaSize := r.meta.MinSize()
	r.meta.Resize(metaSize)
	r.meta.Move(fyne.NewPos(8, 246))
}

func (r *coverTileRenderer) MinSize() fyne.Size {
	return fyne.NewSize(tileWidth, tileHeight)
}

func (r *coverTileRenderer) sync() {
	t := r.w
	r.title.Text = strings.ToUpper(t.title)
	r.meta.Text = strings.ToUpper(t.meta)
	r.title.Refresh()
	r.meta.Refresh()
	r.Refresh()
}

func (r *coverTileRenderer) Refresh() {
	t := r.w
	p := t.pal
	var bg color.Color = color.Transparent
	fg := p.ink
	if t.hover {
		bg = p.accent
		fg = p.onAccent
	}
	r.bg.FillColor = bg
	r.bg.CornerRadius = 0
	r.bg.Refresh()
	r.title.Color = fg
	r.meta.Color = fg
	r.title.Refresh()
	r.meta.Refresh()
	r.focusRect.StrokeColor = p.accent
	r.focusRect.Hidden = !t.focus
	r.focusRect.Refresh()
	if t.Size().Width > 0 {
		r.Layout(t.Size())
	}
}

func (r *coverTileRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.coverHolder, r.title, r.meta, r.focusRect}
}
