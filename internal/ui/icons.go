package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

type transportIcon int

const (
	iconPlay transportIcon = iota
	iconPause
	iconPrev
	iconNext
	iconBack
)

// iconButton is a square transport button with a canvas-drawn glyph. The
// glyph uses the same colors as the button label and switches with the theme.
type iconButton struct {
	widget.BaseWidget
	pal      palette
	kind     buttonKind
	icon     transportIcon
	side     float32
	onTap    func()
	hovered  bool
	active   bool
	focused  bool
	disabled bool
	r        *iconButtonRenderer
}

func newIconButton(icon transportIcon, pal palette, kind buttonKind, side float32, onTap func()) *iconButton {
	b := &iconButton{
		pal:   pal,
		kind:  kind,
		icon:  icon,
		side:  side,
		onTap: onTap,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *iconButton) SetIcon(icon transportIcon) {
	if b.icon == icon {
		return
	}
	b.icon = icon
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *iconButton) SetActive(active bool) {
	if b.active == active {
		return
	}
	b.active = active
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *iconButton) SetDisabled(disabled bool) {
	if b.disabled == disabled {
		return
	}
	b.disabled = disabled
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *iconButton) Disable() {
	b.SetDisabled(true)
}

func (b *iconButton) Enable() {
	b.SetDisabled(false)
}

func (b *iconButton) Disabled() bool {
	return b.disabled
}

func (b *iconButton) FocusGained() {
	b.focused = true
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *iconButton) FocusLost() {
	b.focused = false
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *iconButton) TypedRune(_ rune) {}

func (b *iconButton) TypedKey(ev *fyne.KeyEvent) {
	if b.disabled || !focusKeyTriggered(ev) {
		return
	}
	b.Tapped(nil)
}

func (b *iconButton) CreateRenderer() fyne.WidgetRenderer {
	r := &iconButtonRenderer{
		w:         b,
		bg:        canvas.NewRectangle(color.Transparent),
		poly1:     canvas.NewArbitraryPolygon(nil, color.Transparent),
		poly2:     canvas.NewArbitraryPolygon(nil, color.Transparent),
		rect1:     canvas.NewRectangle(color.Transparent),
		rect2:     canvas.NewRectangle(color.Transparent),
		focusRect: newFocusOutline(b.pal),
	}
	r.poly1.NormalizedPoints = true
	r.poly2.NormalizedPoints = true
	b.r = r
	r.Refresh()
	return r
}

func (b *iconButton) Tapped(_ *fyne.PointEvent) {
	if b.disabled {
		return
	}
	if b.onTap != nil {
		b.onTap()
	}
}

func (b *iconButton) MouseIn(_ *desktop.MouseEvent) {
	b.hovered = true
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *iconButton) MouseMoved(_ *desktop.MouseEvent) {}

func (b *iconButton) MouseOut() {
	b.hovered = false
	if b.r != nil {
		b.r.Refresh()
	}
}

func (b *iconButton) Cursor() desktop.Cursor {
	if b.disabled {
		return desktop.DefaultCursor
	}
	return desktop.PointerCursor
}

type iconButtonRenderer struct {
	w         *iconButton
	bg        *canvas.Rectangle
	poly1     *canvas.ArbitraryPolygon
	poly2     *canvas.ArbitraryPolygon
	rect1     *canvas.Rectangle
	rect2     *canvas.Rectangle
	focusRect *canvas.Rectangle
}

func (r *iconButtonRenderer) Destroy() {}

func (r *iconButtonRenderer) Layout(size fyne.Size) {
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)
	layoutFocusOutline(r.focusRect, size)
	side := size.Width
	if size.Height < side {
		side = size.Height
	}
	box := side * 0.48
	ox := (size.Width - box) / 2
	oy := (size.Height - box) / 2

	for _, p := range []*canvas.ArbitraryPolygon{r.poly1, r.poly2} {
		p.Move(fyne.NewPos(ox, oy))
		p.Resize(fyne.NewSize(box, box))
	}

	placeRect := func(rc *canvas.Rectangle, x, y, w, h float32) {
		rc.Move(fyne.NewPos(ox+box*x, oy+box*y))
		rc.Resize(fyne.NewSize(box*w, box*h))
	}
	switch r.w.icon {
	case iconPause:
		placeRect(r.rect1, 0.24, 0.15, 0.18, 0.70)
		placeRect(r.rect2, 0.58, 0.15, 0.18, 0.70)
	case iconPrev:
		placeRect(r.rect1, 0.20, 0.16, 0.16, 0.68)
	case iconNext:
		placeRect(r.rect1, 0.66, 0.16, 0.16, 0.68)
	case iconBack:
		placeRect(r.rect1, 0.42, 0.42, 0.40, 0.16)
	}
}

func (r *iconButtonRenderer) MinSize() fyne.Size {
	return fyne.NewSize(r.w.side, r.w.side)
}

func (r *iconButtonRenderer) Refresh() {
	b := r.w
	p := b.pal
	transparent := color.NRGBA{}
	r.bg.StrokeWidth = 0
	r.bg.StrokeColor = transparent
	r.bg.FillColor = transparent
	fg := p.ink

	switch b.kind {
	case btnBordered:
		r.bg.StrokeWidth = 2
		r.bg.StrokeColor = p.ink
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
	case btnBand:
		fg = p.paper
		if b.hovered || b.active {
			r.bg.FillColor = p.accent
			fg = p.onAccent
		}
	case btnNav:
		fg = p.ink
		if b.hovered || b.active {
			fg = p.accent
		}
	}
	if b.disabled {
		if b.kind == btnBand {
			fg = mutedBandFg(p, 0xd8)
		} else {
			fg = mutedInkOn(p, 0xa8)
		}
		r.bg.FillColor = transparent
		if b.kind == btnBand {
			r.bg.StrokeWidth = 0
		} else {
			r.bg.StrokeWidth = 2
			r.bg.StrokeColor = withAlpha(p.ink, 0x55)
		}
	}
	r.focusRect.StrokeColor = p.accent
	r.focusRect.Hidden = !b.focused || b.disabled
	r.focusRect.Refresh()
	r.bg.CornerRadius = 0
	r.bg.Refresh()

	r.poly1.Hide()
	r.poly2.Hide()
	r.rect1.Hide()
	r.rect2.Hide()
	r.poly1.FillColor = fg
	r.poly2.FillColor = fg
	r.rect1.FillColor = fg
	r.rect2.FillColor = fg

	switch b.icon {
	case iconPlay:
		r.poly1.Points = []fyne.Position{
			{X: 0.24, Y: 0.15},
			{X: 0.82, Y: 0.50},
			{X: 0.24, Y: 0.85},
		}
		r.poly1.Show()
	case iconPause:
		r.rect1.Show()
		r.rect2.Show()
	case iconPrev:
		r.poly1.Points = []fyne.Position{
			{X: 0.82, Y: 0.15},
			{X: 0.82, Y: 0.85},
			{X: 0.40, Y: 0.50},
		}
		r.poly1.Show()
		r.rect1.Show()
	case iconNext:
		r.poly1.Points = []fyne.Position{
			{X: 0.20, Y: 0.15},
			{X: 0.60, Y: 0.50},
			{X: 0.20, Y: 0.85},
		}
		r.poly1.Show()
		r.rect1.Show()
	case iconBack:
		r.poly1.Points = []fyne.Position{
			{X: 0.18, Y: 0.50},
			{X: 0.50, Y: 0.18},
			{X: 0.50, Y: 0.82},
		}
		r.poly1.Show()
		r.rect1.Show()
	}
	r.poly1.Refresh()
	r.poly2.Refresh()
	r.rect1.Refresh()
	r.rect2.Refresh()
	if r.w.Size().Width > 0 {
		r.Layout(r.w.Size())
	}
}

func (r *iconButtonRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.poly1, r.poly2, r.rect1, r.rect2, r.focusRect}
}
