package ui

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"
)

const defaultWrapWidth float32 = 640

func measureFont(text string, size float32, style fyne.TextStyle, fontSource fyne.Resource) fyne.Size {
	if fyne.CurrentApp() != nil {
		if fontSource != nil {
			s, _ := fyne.CurrentApp().Driver().RenderedTextSize(text, size, style, fontSource)
			return s
		}
		return fyne.MeasureText(text, size, style)
	}
	return fyne.NewSize(float32(len([]rune(text)))*size*0.62, size*1.3)
}

// fitDisplay fits Anton display text to maxWidth pixels using binary search.
func fitDisplay(s string, maxWidth, size float32) string {
	if s == "" {
		return ""
	}
	if maxWidth <= 0 {
		return ""
	}
	style := fyne.TextStyle{}
	measure := func(str string) float32 {
		return measureFont(str, size, style, antonRes).Width
	}
	if measure(s) <= maxWidth {
		return s
	}
	const ell = "..."
	if measure(ell) > maxWidth {
		return ""
	}
	runes := []rune(s)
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

// wrapLines wraps text into pixel-width lines measured with the real font.
func wrapLines(text string, maxWidth, size float32, style fyne.TextStyle, fontSource fyne.Resource) []string {
	if maxWidth <= 0 {
		maxWidth = defaultWrapWidth
	}
	measure := func(s string) float32 {
		return measureFont(s, size, style, fontSource).Width
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := ""
		for _, word := range words {
			for measure(word) > maxWidth {
				if cur != "" {
					out = append(out, cur)
					cur = ""
				}
				runes := []rune(word)
				lo, hi, best := 1, len(runes), 1
				for lo <= hi {
					mid := (lo + hi) / 2
					if measure(string(runes[:mid])) <= maxWidth {
						best = mid
						lo = mid + 1
					} else {
						hi = mid - 1
					}
				}
				out = append(out, string(runes[:best]))
				word = string(runes[best:])
			}
			if cur == "" {
				if measure(word) <= maxWidth {
					cur = word
				}
				continue
			}
			if measure(cur+" "+word) <= maxWidth {
				cur += " " + word
			} else {
				out = append(out, cur)
				cur = word
			}
		}
		if cur != "" {
			out = append(out, cur)
		}
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

// wrapText is a multi-line canvas text widget that re-wraps on resize using
// measured glyph widths and never imposes a wide MinSize on its container.
type wrapText struct {
	widget.BaseWidget
	raw        string
	size       float32
	col        color.Color
	style      fyne.TextStyle
	fontSource fyne.Resource
	upper      bool
	lines      []string
	r          *wrapTextRenderer
}

func newWrapText(text string, size float32, col color.Color) *wrapText {
	return newWrapStyled(text, size, col, fyne.TextStyle{}, false)
}

func newWrapMonoPath(text string, size float32, col color.Color) *wrapText {
	return newWrapStyled(text, size, col, fyne.TextStyle{Monospace: true}, false)
}

func newWrapStyled(text string, size float32, col color.Color, style fyne.TextStyle, upper bool) *wrapText {
	t := &wrapText{raw: text, size: size, col: col, style: style, upper: upper}
	t.ExtendBaseWidget(t)
	return t
}

func (t *wrapText) str() string {
	if t.upper {
		return strings.ToUpper(t.raw)
	}
	return t.raw
}

func (t *wrapText) SetText(text string) {
	if t.raw == text {
		return
	}
	t.raw = text
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *wrapText) SetColor(col color.Color) {
	t.col = col
	if t.r != nil {
		t.r.Refresh()
	}
}

func (t *wrapText) rewrap(width float32) []string {
	t.lines = wrapLines(t.str(), width, t.size, t.style, t.fontSource)
	return t.lines
}

func (t *wrapText) wrapWidth() float32 {
	w := t.Size().Width
	if w <= 0 {
		return defaultWrapWidth
	}
	return w
}

func (t *wrapText) lineHeight() float32 {
	sz := measureFont("Ag", t.size, t.style, t.fontSource).Height
	if sz < t.size*1.2 {
		sz = t.size * 1.35
	}
	return sz
}

func (t *wrapText) CreateRenderer() fyne.WidgetRenderer {
	r := &wrapTextRenderer{w: t}
	t.r = r
	t.rewrap(t.wrapWidth())
	r.syncLines()
	return r
}

type wrapTextRenderer struct {
	w     *wrapText
	texts []*canvas.Text
}

func (r *wrapTextRenderer) syncLines() {
	for len(r.texts) < len(r.w.lines) {
		r.texts = append(r.texts, canvas.NewText("", r.w.col))
	}
	r.texts = r.texts[:len(r.w.lines)]
	for i, line := range r.w.lines {
		t := r.texts[i]
		t.Text = line
		t.TextSize = r.w.size
		t.TextStyle = r.w.style
		t.FontSource = r.w.fontSource
		t.Color = r.w.col
		t.Refresh()
	}
}

func (r *wrapTextRenderer) Destroy() {}

func (r *wrapTextRenderer) Layout(size fyne.Size) {
	width := size.Width
	if width <= 0 {
		width = defaultWrapWidth
	}
	r.w.rewrap(width)
	r.syncLines()
	lh := r.w.lineHeight()
	y := float32(0)
	for _, t := range r.texts {
		t.Move(fyne.NewPos(0, y))
		t.Resize(fyne.NewSize(size.Width, lh))
		y += lh
	}
}

func (r *wrapTextRenderer) MinSize() fyne.Size {
	lines := wrapLines(r.w.str(), r.w.wrapWidth(), r.w.size, r.w.style, r.w.fontSource)
	return fyne.NewSize(40, float32(len(lines))*r.w.lineHeight())
}

func (r *wrapTextRenderer) Refresh() {
	r.w.rewrap(r.w.wrapWidth())
	r.syncLines()
	if sz := r.w.Size(); sz.Width > 0 {
		r.Layout(sz)
	}
}

func (r *wrapTextRenderer) Objects() []fyne.CanvasObject {
	out := make([]fyne.CanvasObject, len(r.texts))
	for i, t := range r.texts {
		out[i] = t
	}
	return out
}

// funcLayout runs a callback during layout before delegating to base. When
// minWidth > 0, MinSize caps reported width so text objects do not inflate a
// parent scroll view's MinSize in a feedback loop.
type funcLayout struct {
	base     fyne.Layout
	fn       func(size fyne.Size)
	minWidth float32
}

func (l *funcLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	if l.fn != nil {
		l.fn(size)
	}
	l.base.Layout(objs, size)
}

func (l *funcLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	m := l.base.MinSize(objs)
	if l.minWidth > 0 && m.Width > l.minWidth {
		m.Width = l.minWidth
	}
	return m
}
