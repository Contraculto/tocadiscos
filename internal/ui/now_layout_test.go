package ui

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"contraculto.com/tocadiscos/internal/player"
)

func TestNowPlayingHeroUsesAvailableWidth(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	store, root, dbPath := appFixture(t)
	fa := test.NewApp()
	w := test.NewWindow(container.NewStack())
	w.Resize(fyne.NewSize(1280, 800))
	a := NewApp(fa, w, store, root, dbPath, nil, Options{Scan: false, View: "nowplaying"})
	t.Cleanup(a.Shutdown)

	a.win.SetContent(a.rootObj)
	a.rootObj.Resize(fyne.NewSize(1280, 800))
	a.np.content.Resize(fyne.NewSize(1232, a.np.content.MinSize().Height))
	a.np.setHeader("Luz de Poniente", "Casa Sur", "Neon Botánica")

	if strings.Contains(a.np.title.Text, "...") {
		t.Fatalf("title truncated despite wide layout: %q (textWidth=%v)", a.np.title.Text, a.np.textWidth())
	}
	if a.np.posSlider.Size().Width < 400 {
		t.Fatalf("seek slider width = %v, want it to fill the info column", a.np.posSlider.Size().Width)
	}
}

func TestRunPlayerAsyncRunsTrackedAndSkipsAfterShutdown(t *testing.T) {
	a := &App{player: player.New(nil)}
	done := make(chan struct{})
	a.runPlayerAsync(func(*player.Player) { close(done) })
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runPlayerAsync did not run function")
	}
	a.waitQueries()

	a.Shutdown()
	called := make(chan struct{}, 1)
	a.runPlayerAsync(func(*player.Player) { called <- struct{}{} })
	select {
	case <-called:
		t.Fatal("runPlayerAsync ran after Shutdown")
	case <-time.After(50 * time.Millisecond):
	}
}
