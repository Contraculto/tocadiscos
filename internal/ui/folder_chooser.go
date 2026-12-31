package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

type chooserDir struct {
	name string
	path string
}

func (a *App) openFolderChooser() {
	start := ""
	for i := len(a.rootPaths) - 1; i >= 0; i-- {
		root := a.rootPaths[i]
		if isDir(root) {
			start = root
			break
		}
		if dir := filepath.Dir(root); isDir(dir) {
			start = dir
			break
		}
	}
	if start == "" {
		if home, err := os.UserHomeDir(); err == nil && isDir(home) {
			start = home
		}
	}
	if start == "" {
		start = string(filepath.Separator)
	}
	if abs, err := filepath.Abs(start); err == nil {
		start = abs
	}
	a.chooserOpen = true
	a.chooserPath = start
	a.chooserEdit = start
	a.chooserErr = ""
	a.rebuild()
}

func (a *App) cancelFolderChooser() {
	a.chooserOpen = false
	a.chooserErr = ""
	a.rebuild()
}

func (a *App) goChooserPath(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		a.chooserEdit = raw
		a.chooserErr = "ENTER A FOLDER PATH"
		a.rebuild()
		return
	}
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			if raw == "~" {
				raw = home
			} else {
				raw = filepath.Join(home, raw[2:])
			}
		}
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		a.chooserEdit = raw
		a.chooserErr = err.Error()
		a.rebuild()
		return
	}
	fi, err := os.Stat(abs)
	if err != nil {
		a.chooserEdit = raw
		a.chooserErr = err.Error()
		a.rebuild()
		return
	}
	if !fi.IsDir() {
		a.chooserEdit = raw
		a.chooserErr = "NOT A FOLDER: " + abs
		a.rebuild()
		return
	}
	a.chooserPath = abs
	a.chooserEdit = abs
	a.chooserErr = ""
	a.rebuild()
}

func (a *App) goChooserParent() {
	parent := filepath.Dir(a.chooserPath)
	if parent == a.chooserPath {
		return
	}
	a.goChooserPath(parent)
}

func (a *App) goChooserHome() {
	home, err := os.UserHomeDir()
	if err != nil {
		a.chooserErr = err.Error()
		a.chooserEdit = a.chooserPath
		a.rebuild()
		return
	}
	a.goChooserPath(home)
}

func (a *App) selectChooserFolder() {
	path := a.chooserPath
	if !isDir(path) {
		a.chooserErr = "FOLDER NOT FOUND: " + path
		a.rebuild()
		return
	}
	for _, existing := range a.rootPaths {
		if existing == path {
			a.chooserErr = "FOLDER ALREADY IN LIBRARY"
			a.rebuild()
			return
		}
	}
	if a.rootCovered(path) {
		a.chooserErr = "FOLDER ALREADY COVERED BY LIBRARY ROOT"
		a.rebuild()
		return
	}
	a.chooserOpen = false
	a.chooserErr = ""
	a.addLibraryRoot(path)
}

func readChooserDirs(path string) ([]chooserDir, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]chooserDir, 0, len(entries))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		full := filepath.Join(path, e.Name())
		if !e.IsDir() {
			if e.Type()&os.ModeSymlink == 0 {
				continue
			}
			if fi, err := os.Stat(full); err != nil || !fi.IsDir() {
				continue
			}
		}
		out = append(out, chooserDir{name: e.Name(), path: full})
	}
	sort.Slice(out, func(i, j int) bool {
		a := strings.ToLower(out[i].name)
		b := strings.ToLower(out[j].name)
		if a == b {
			return out[i].name < out[j].name
		}
		return a < b
	})
	return out, nil
}

func (a *App) buildFolderChooserView() fyne.CanvasObject {
	p := a.pal
	dirs, readErr := readChooserDirs(a.chooserPath)
	errText := a.chooserErr
	if errText == "" && readErr != nil {
		errText = readErr.Error()
	}

	entry := widget.NewEntry()
	entry.SetText(a.chooserEdit)
	entry.OnSubmitted = func(text string) { a.goChooserPath(text) }
	goBtn := newCCButton("GO", p, btnBordered, false, 11, 14, 8, func() {
		a.goChooserPath(entry.Text)
	})
	pathRow := container.NewBorder(nil, nil, nil, container.NewHBox(gap(8, 1), goBtn), entry)

	upBtn := newCCButton("UP", p, btnBordered, false, 11, 14, 8, a.goChooserParent)
	homeBtn := newCCButton("HOME", p, btnBordered, false, 11, 14, 8, a.goChooserHome)
	countLabel := monoText(folderCountLabel(len(dirs)), 11, p.ink)
	navRow := container.NewHBox(upBtn, gap(8, 1), homeBtn, gap(12, 1), countLabel)

	topObjs := []fyne.CanvasObject{
		displayText("CHOOSE FOLDER", 34, p.ink),
		gap(1, 10),
		rule(p.ink, 2),
		gap(1, 14),
		monoText("PATH", 11, p.ink),
		pathRow,
		gap(1, 10),
		navRow,
	}
	if errText != "" {
		bar := canvas.NewRectangle(p.accent)
		bar.SetMinSize(fyne.NewSize(3, 1))
		errLabel := newWrapMonoPath("ERROR: "+errText, 12, p.ink)
		errRow := container.NewBorder(nil, nil, bar, nil, pad(errLabel, 10, 0, 0, 0))
		topObjs = append(topObjs, gap(1, 10), errRow)
	}
	topObjs = append(topObjs, gap(1, 14), rule(p.line, 1))
	top := pad(container.NewVBox(topObjs...), gutter, gutter, 16, 0)

	var list fyne.CanvasObject
	if len(dirs) == 0 {
		list = container.NewVScroll(pad(newWrapText("No subfolders here. Select this folder or go up.", 14, p.ink), gutter, gutter, 20, 20))
	} else {
		folderList := widget.NewList(
			func() int { return len(dirs) },
			func() fyne.CanvasObject {
				return newFolderRow(p)
			},
			func(i widget.ListItemID, o fyne.CanvasObject) {
				idx := int(i)
				if idx < 0 || idx >= len(dirs) {
					return
				}
				o.(*folderRow).set(dirs[idx].name, dirs[idx].path, a.goChooserPath)
			},
		)
		folderList.OnSelected = func(id widget.ListItemID) {
			defer folderList.UnselectAll()
			idx := int(id)
			if idx >= 0 && idx < len(dirs) {
				a.goChooserPath(dirs[idx].path)
			}
		}
		list = folderList
	}

	selectBtn := newCCButton("SELECT THIS FOLDER", p, btnBordered, true, 16, 18, 10, a.selectChooserFolder)
	cancelBtn := newCCButton("CANCEL", p, btnBordered, false, 11, 14, 8, a.cancelFolderChooser)
	bottom := container.NewVBox(
		rule(p.line, 1),
		pad(container.NewHBox(selectBtn, gap(10, 1), cancelBtn), gutter, gutter, 14, 14),
	)
	return container.NewBorder(top, bottom, nil, nil, list)
}

func folderCountLabel(n int) string {
	if n == 1 {
		return "1 FOLDER"
	}
	return itoa(n) + " FOLDERS"
}

// folderRow is one clickable subfolder row in the folder chooser.
type folderRow struct {
	widget.BaseWidget
	pal   palette
	name  string
	path  string
	onTap func(string)
	hover bool
	focus bool
	r     *folderRowRenderer
}

func newFolderRow(pal palette) *folderRow {
	f := &folderRow{pal: pal}
	f.ExtendBaseWidget(f)
	return f
}

func (f *folderRow) set(name, path string, onTap func(string)) {
	if f.path != path {
		f.hover = false
	}
	f.name = name
	f.path = path
	f.onTap = onTap
	if f.r != nil {
		f.r.name.Text = name
		f.r.name.Refresh()
		f.r.Refresh()
	}
}

func (f *folderRow) CreateRenderer() fyne.WidgetRenderer {
	r := &folderRowRenderer{
		w:         f,
		bg:        canvas.NewRectangle(color.NRGBA{}),
		name:      bodyText(f.name, 15, f.pal.ink),
		action:    monoText("OPEN", 11, f.pal.ink),
		focusRect: newFocusOutline(f.pal),
	}
	f.r = r
	r.Refresh()
	return r
}

func (f *folderRow) MinSize() fyne.Size { return fyne.NewSize(360, 44) }

func (f *folderRow) Tapped(_ *fyne.PointEvent) {
	if f.onTap != nil && f.path != "" {
		f.onTap(f.path)
	}
}

func (f *folderRow) FocusGained() {
	f.focus = true
	if f.r != nil {
		f.r.Refresh()
	}
}

func (f *folderRow) FocusLost() {
	f.focus = false
	if f.r != nil {
		f.r.Refresh()
	}
}

func (f *folderRow) TypedRune(_ rune) {}

func (f *folderRow) TypedKey(ev *fyne.KeyEvent) {
	if focusKeyTriggered(ev) {
		f.Tapped(nil)
	}
}

func (f *folderRow) MouseIn(_ *desktop.MouseEvent) {
	f.hover = true
	if f.r != nil {
		f.r.Refresh()
	}
}

func (f *folderRow) MouseMoved(_ *desktop.MouseEvent) {}

func (f *folderRow) MouseOut() {
	f.hover = false
	if f.r != nil {
		f.r.Refresh()
	}
}

func (f *folderRow) Cursor() desktop.Cursor { return desktop.PointerCursor }

type folderRowRenderer struct {
	w         *folderRow
	bg        *canvas.Rectangle
	name      *canvas.Text
	action    *canvas.Text
	focusRect *canvas.Rectangle
}

func (r *folderRowRenderer) Destroy() {}

func (r *folderRowRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	layoutFocusOutline(r.focusRect, size)
	h := size.Height
	as := r.action.MinSize()
	r.action.Resize(as)
	r.action.Move(fyne.NewPos(size.Width-gutter-as.Width, (h-as.Height)/2))
	avail := size.Width - gutter*2 - as.Width - 16
	if avail < 60 {
		avail = 60
	}
	nameWanted := fitMeasured(r.w.name, avail, 15, fyne.TextStyle{})
	if r.name.Text != nameWanted {
		r.name.Text = nameWanted
		r.name.Refresh()
	}
	r.name.Resize(r.name.MinSize())
	r.name.Move(fyne.NewPos(gutter, (h-r.name.MinSize().Height)/2))
}

func (r *folderRowRenderer) MinSize() fyne.Size { return fyne.NewSize(360, 44) }

func (r *folderRowRenderer) Refresh() {
	f := r.w
	fg := f.pal.ink
	var bg = f.pal.paper
	if f.hover {
		bg = f.pal.accent
		fg = f.pal.onAccent
	}
	r.bg.FillColor = bg
	r.bg.CornerRadius = 0
	r.bg.Refresh()
	r.name.Color = fg
	r.name.Refresh()
	r.action.Color = fg
	r.action.Refresh()
	r.focusRect.StrokeColor = f.pal.accent
	r.focusRect.Hidden = !f.focus
	r.focusRect.Refresh()
	if f.Size().Width > 0 {
		r.Layout(f.Size())
	}
}

func (r *folderRowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.name, r.action, r.focusRect}
}
