package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/driver/software"

	"contraculto.com/tocadiscos/internal/library"
	"contraculto.com/tocadiscos/internal/ui"
)

var version = "dev"

func main() {
	rootEnv := os.Getenv("TOCADISCOS_ROOT")
	rootDefault := rootEnv
	if rootDefault == "" {
		rootDefault = defaultMusicRoot()
	}
	rootFlag := flag.String("root", rootDefault, "music collection folder(s), colon separated")
	dbFlag := flag.String("db", "", "library database path (default <data dir>/tocadiscos/library.db)")
	opts := ui.Options{Version: version}
	flag.BoolVar(&opts.Scan, "scan", true, "scan the collection on startup")
	flag.StringVar(&opts.View, "view", "", "start view: albums, artists, album, artist, search, settings, nowplaying, folder")
	flag.StringVar(&opts.ViewMode, "mode", "", "force albums/artists mode for this run: list or grid")
	flag.Int64Var(&opts.AlbumID, "album", 0, "album id for -view album")
	flag.BoolVar(&opts.Play, "play", false, "start playing the -view album on open")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.StringVar(&opts.Artist, "artist", "", "artist name for -view artist")
	flag.StringVar(&opts.Query, "query", "", "prefill search query")
	flag.StringVar(&opts.Theme, "theme", "", "force theme: light or dark")
	flag.StringVar(&opts.Shot, "shot", "", "capture the window to this PNG, then exit")
	flag.DurationVar(&opts.ShotDelay, "shot-delay", 2*time.Second, "wait before -shot")
	flag.StringVar(&opts.ShotSize, "shot-size", "", "window size for screenshots, e.g. 1280x800")
	flag.Parse()
	if *showVersion {
		fmt.Printf("tocadiscos %s\n", version)
		return
	}
	explicitRoot := rootEnv != ""
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "root" {
			explicitRoot = true
		}
	})
	opts.RootExplicit = explicitRoot

	rootPath := *rootFlag
	dbPath := *dbFlag
	if dbPath == "" {
		dbPath = library.DefaultDBPath()
	}

	store, openErr := library.Open(dbPath)
	if openErr != nil {
		fmt.Fprintln(os.Stderr, openErr)
	}

	a := app.NewWithID("com.contraculto.tocadiscos")
	w := a.NewWindow("tocadiscos")
	u := ui.NewApp(a, w, store, rootPath, dbPath, openErr, opts)
	w.SetContent(u.Root())

	if opts.Shot != "" {
		var shotFailed atomic.Bool
		w.Show()
		delay := opts.ShotDelay
		if delay <= 0 {
			delay = 2 * time.Second
		}
		go func() {
			time.Sleep(delay)
			fyne.Do(func() { w.Content().Refresh() })
			time.Sleep(600 * time.Millisecond)
			var img image.Image
			fyne.Do(func() { img = w.Canvas().Capture() })
			if sampledColors(img) < 20 {
				var sc software.WindowlessCanvas
				bound := make(chan struct{})
				fyne.Do(func() { sc = bindShotCanvas(w); close(bound) })
				<-bound
				time.Sleep(1500 * time.Millisecond)
				fyne.Do(func() { img = sc.Capture() })
			}
			fyne.Do(func() {
				if err := writeImagePNG(img, opts.Shot); err != nil {
					fmt.Fprintln(os.Stderr, "tocadiscos: screenshot:", err)
					shotFailed.Store(true)
				}
				u.Shutdown()
				a.Quit()
			})
		}()
		a.Run()
		if shotFailed.Load() {
			os.Exit(1)
		}
		return
	}
	w.ShowAndRun()
}

func bindShotCanvas(w fyne.Window) software.WindowlessCanvas {
	sz := w.Canvas().Size()
	if sz.Width <= 0 || sz.Height <= 0 {
		sz = fyne.NewSize(1280, 800)
	}
	c := software.NewCanvas()
	c.SetPadded(false)
	c.SetContent(w.Content())
	c.Resize(sz)
	software.RenderCanvas(c, fyne.CurrentApp().Settings().Theme())
	return c
}

func capture(w fyne.Window, path string) error {
	img := w.Canvas().Capture()
	if sampledColors(img) < 20 {
		img = bindShotCanvas(w).Capture()
	}
	return writeImagePNG(img, path)
}

func sampledColors(img image.Image) int {
	if img == nil {
		return 0
	}
	b := img.Bounds()
	colors := map[[3]uint32]struct{}{}
	for y := b.Min.Y; y < b.Max.Y; y += 3 {
		for x := b.Min.X; x < b.Max.X; x += 3 {
			r, g, bl, _ := img.At(x, y).RGBA()
			colors[[3]uint32{r >> 8, g >> 8, bl >> 8}] = struct{}{}
		}
	}
	return len(colors)
}

func writeImagePNG(img image.Image, path string) error {
	if img == nil {
		return fmt.Errorf("empty canvas capture")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return png.Encode(f, img)
}

func defaultMusicRoot() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	for _, name := range []string{"Music", "Música"} {
		dir := filepath.Join(home, name)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}
