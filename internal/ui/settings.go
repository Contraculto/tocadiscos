package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
)

func (a *App) buildSettingsView() fyne.CanvasObject {
	p := a.pal
	themeCard := func(label, caption string, dark bool) fyne.CanvasObject {
		btn := newCCButton(label, p, btnBordered, true, 18, 22, 12, func() {
			if dark {
				a.setTheme("dark")
			} else {
				a.setTheme("light")
			}
		})
		btn.SetActive(p.dark == dark)
		return container.NewVBox(btn, gap(1, 6), monoText(caption, 11, p.ink))
	}

	keyboardLines := []string{
		"SPACE play/pause",
		"CTRL+F search",
		"LEFT/RIGHT seek 5s",
		"ESC back/close",
		"TAB focus / ENTER activate",
	}
	kbObjs := []fyne.CanvasObject{monoText(keyboardLines[0], 12, p.ink)}
	for _, line := range keyboardLines[1:] {
		kbObjs = append(kbObjs, monoText(line, 12, p.ink))
	}
	keyboardHelp := container.New(layout.NewCustomPaddedVBoxLayout(6), kbObjs...)

	content := container.New(layout.NewCustomPaddedVBoxLayout(0),
		pad(a.backBar(), gutter, gutter, 14, 4),
		pad(displayText("SETTINGS", 34, p.ink), gutter, gutter, 10, 10),
		pad(rule(p.ink, 2), gutter, gutter, 0, 0),

		pad(monoText("THEMES", 12, p.ink), gutter, gutter, 24, 8),
		pad(rule(p.line, 1), gutter, gutter, 0, 0),
		pad(container.NewHBox(
			themeCard("ROSA", "LIGHT", false),
			gap(12, 1),
			themeCard("MIDNIGHT", "DARK", true),
		), gutter, gutter, 18, 0),

		pad(monoText("LIBRARY", 12, p.ink), gutter, gutter, 28, 8),
		pad(rule(p.line, 1), gutter, gutter, 0, 0),
		pad(a.librarySettings(p), gutter, gutter, 18, 0),

		pad(monoText("LAST.FM", 12, p.ink), gutter, gutter, 28, 8),
		pad(rule(p.line, 1), gutter, gutter, 0, 0),
		pad(a.lastfmSettings(), gutter, gutter, 18, 0),

		pad(monoText("KEYBOARD", 12, p.ink), gutter, gutter, 28, 8),
		pad(rule(p.line, 1), gutter, gutter, 0, 0),
		pad(keyboardHelp, gutter, gutter, 16, 16),
		pad(rule(p.line, 1), gutter, gutter, 0, 0),
		pad(monoText("TOCADISCOS "+a.versionString(), 11, p.ink), gutter, gutter, 12, 24),
	)
	return container.NewVScroll(content)
}

func (a *App) lastfmSettings() fyne.CanvasObject {
	if a.lf == nil {
		return monoText("LAST.FM UNAVAILABLE", 12, a.pal.ink)
	}
	return a.lf.settings(a.pal)
}

func (a *App) librarySettings(p palette) fyne.CanvasObject {
	countsLabel := "0 ALBUMS · 0 TRACKS"
	if a.store != nil {
		if albums, tracks, err := a.store.Counts(); err == nil {
			countsLabel = thousands(albums) + " ALBUMS · " + thousands(tracks) + " TRACKS"
		}
	}
	folderObjs := []fyne.CanvasObject{}
	if len(a.rootPaths) == 0 {
		folderObjs = append(folderObjs, monoPath("NO MUSIC FOLDER SELECTED", 12, p.ink))
	}
	availPath := a.availableTextWidth() - 200
	if availPath < 200 {
		availPath = 200
	}
	for _, root := range a.rootPaths {
		rootCopy := root
		path := fitMeasured(rootCopy, availPath, 12, fyne.TextStyle{Monospace: true})
		removeBtn := newCCButton("REMOVE", p, btnBordered, false, 10, 10, 6, func() {
			a.requestRemoveLibraryRoot(rootCopy)
		})
		removeBtn.SetDisabled(a.scanning)
		rightObjs := []fyne.CanvasObject{}
		if !isDir(rootCopy) {
			rightObjs = append(rightObjs, monoText("NOT FOUND", 11, p.ink), gap(10, 1))
		}
		rightObjs = append(rightObjs, removeBtn)
		folderObjs = append(folderObjs,
			container.NewBorder(nil, nil, nil, container.NewHBox(rightObjs...), monoPath(path, 12, p.ink)),
			gap(1, 6),
		)
	}
	dbPath := fitMeasured(a.dbPath, a.availableTextWidth(), 11, fyne.TextStyle{Monospace: true})
	a.scanStatusText = monoPath("", 12, p.ink)
	a.scanBtn = newCCButton("SCAN LIBRARY", p, btnBordered, false, 11, 14, 8, a.startScan)
	a.addRootBtn = newCCButton("ADD FOLDER", p, btnBordered, false, 11, 14, 8, a.chooseLibraryFolder)
	a.refreshScanStatus()
	objs := []fyne.CanvasObject{}
	if a.confirmLastRoot && len(a.rootPaths) == 1 {
		objs = append(objs, a.lastRootConfirmBar(), gap(1, 12))
	}
	objs = append(objs, folderObjs...)
	objs = append(objs,
		monoPath("DATABASE: "+dbPath, 11, p.ink),
		gap(1, 10),
		monoText(countsLabel, 12, p.ink),
		gap(1, 8),
		a.scanStatusText,
		gap(1, 12),
		container.NewHBox(a.scanBtn, gap(8, 1), a.addRootBtn),
	)
	return container.NewVBox(objs...)
}

func (a *App) versionString() string {
	if a.version == "" {
		return "dev"
	}
	return a.version
}
