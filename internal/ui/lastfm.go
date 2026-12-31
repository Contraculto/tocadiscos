package ui

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"contraculto.com/tocadiscos/internal/lastfm"
	"contraculto.com/tocadiscos/internal/player"
)

type lastfmAuthClient interface {
	GetToken(ctx context.Context) (string, error)
	GetSession(ctx context.Context, token string) (lastfm.Session, error)
	AuthURL(token string) string
}

type lastfmUI struct {
	a        *App
	dir      string
	key      string
	secret   string
	scrobble *lastfm.Scrobbler
	status   lastfm.Status
	busy     bool
	message  string
	authURL  string
	authGen  int

	authTimeout  time.Duration
	pollInterval time.Duration
	openBrowser  func(string) error
	authRunner   func(int, context.Context, string, string)
	authClient   func(string, string) lastfmAuthClient

	statusText    *canvas.Text
	hintText      *canvas.Text
	container     *fyne.Container
	urlBox        *fyne.Container
	urlEntry      *widget.Entry
	btn           *ccButton
	syncBtn       *ccButton
	disconnectBtn *ccButton
	cancel        context.CancelFunc
}

func newLastfmUI(a *App) *lastfmUI {
	l := &lastfmUI{a: a, dir: lastfm.ConfigDir()}
	l.key, l.secret = lastfm.LoadCredentials(l.dir)
	l.scrobble = lastfm.NewScrobbler(lastfm.PendingPath(l.dir))
	l.scrobble.SetOnStatus(func(st lastfm.Status) {
		fyne.Do(func() {
			l.status = st
			l.refresh()
		})
	})
	l.status = l.scrobble.Status()
	cfg := lastfm.LoadConfig(l.dir)
	if l.key != "" && l.secret != "" && cfg.SessionKey != "" && cfg.Username != "" {
		client := lastfm.New(l.key, l.secret, cfg.SessionKey)
		l.scrobble.SetClient(cfg.Username, client)
		l.status = l.scrobble.Status()
	}
	return l
}

func (l *lastfmUI) resetWidgets() {
	l.statusText = nil
	l.hintText = nil
	l.container = nil
	l.urlBox = nil
	l.urlEntry = nil
	l.btn = nil
	l.syncBtn = nil
	l.disconnectBtn = nil
}

func (l *lastfmUI) textWidth() float32 {
	if l.a == nil {
		return 800
	}
	w := l.a.availableTextWidth()
	if w > 240 {
		return w
	}
	return 240
}

func (l *lastfmUI) settings(p palette) fyne.CanvasObject {
	l.statusText = monoText("", 13, p.ink)
	l.hintText = monoText("", 11, p.ink)
	l.btn = newCCButton("CONNECT", p, btnBordered, false, 11, 14, 8, func() { l.primary() })
	l.syncBtn = newCCButton("SYNC NOW", p, btnBordered, false, 11, 14, 8, l.sync)
	l.disconnectBtn = newCCButton("DISCONNECT", p, btnBordered, false, 11, 14, 8, l.disconnect)

	envLines := l.envLines()
	envPath := monoPath(fitMeasured(l.dir+"/env", l.textWidth(), 11, fyne.TextStyle{Monospace: true}), 11, p.ink)
	l.urlEntry = widget.NewEntry()
	l.urlEntry.SetText(l.authURL)
	l.urlEntry.OnChanged = func(s string) {
		if s != l.authURL {
			l.urlEntry.SetText(l.authURL)
		}
	}
	copyBtn := newCCButton("COPY URL", p, btnBordered, false, 10, 10, 6, l.copyURL)
	l.urlBox = container.New(layout.NewCustomPaddedVBoxLayout(4),
		monoText("AUTH URL", 11, p.ink),
		container.NewBorder(nil, nil, nil, container.NewHBox(gap(8, 1), copyBtn), l.urlEntry),
	)

	actions := container.NewHBox(l.btn, gap(8, 1), l.syncBtn, gap(8, 1), l.disconnectBtn)
	l.container = container.New(layout.NewCustomPaddedVBoxLayout(0),
		l.statusText, gap(1, 6), l.hintText, gap(1, 6),
		envPath, monoPath(envLines[0], 11, p.ink), monoPath(envLines[1], 11, p.ink),
		gap(1, 12), actions, gap(1, 10), l.urlBox,
	)
	l.refresh()
	return l.container
}

func (l *lastfmUI) envLines() []string {
	return []string{"LASTFM_API_KEY=...", "LASTFM_API_SECRET=..."}
}

func (l *lastfmUI) copyURL() {
	if l.authURL == "" || l.a == nil || l.a.app == nil {
		return
	}
	l.a.app.Clipboard().SetContent(l.authURL)
}

func (l *lastfmUI) hint() string {
	if l.key == "" || l.secret == "" {
		return "ADD API KEYS TO THIS FILE, ONE KEY=VALUE PER LINE:"
	}
	if l.status.Connected && l.status.LastError != "" {
		return "LAST ERROR: " + l.status.LastError
	}
	return l.message
}

func (l *lastfmUI) label() string {
	if l.busy {
		return "LAST.FM: WAITING FOR BROWSER"
	}
	if l.key == "" || l.secret == "" {
		return "LAST.FM: API KEY MISSING"
	}
	if l.status.Connected {
		s := "LAST.FM: AS " + strings.ToUpper(l.status.Username)
		if l.status.Pending > 0 {
			s += " · " + itoa(l.status.Pending) + " QUEUED"
		}
		if l.message != "" {
			s += " · " + strings.ToUpper(l.message)
		} else if l.status.LastError != "" && l.status.Pending == 0 {
			s += " · ERROR"
		}
		return s
	}
	s := "LAST.FM: NOT CONNECTED"
	if l.message != "" {
		s += " · " + strings.ToUpper(l.message)
	}
	return s
}

func (l *lastfmUI) refresh() {
	if l.statusText == nil {
		return
	}
	w := l.textWidth()
	l.statusText.Text = fitMeasured(strings.ToUpper(l.label()), w, 13, fyne.TextStyle{Monospace: true})
	l.statusText.Refresh()
	if l.hintText != nil {
		l.hintText.Text = fitMeasured(strings.ToUpper(l.hint()), w, 11, fyne.TextStyle{Monospace: true})
		l.hintText.Refresh()
	}
	if l.btn == nil {
		return
	}
	label := "CONNECT"
	disabled := false
	switch {
	case l.busy:
		label = "CANCEL"
		disabled = false
	case l.key == "" || l.secret == "":
		label = "NO KEY"
		disabled = true
	case l.status.Connected:
		label = "RECONNECT"
	}
	l.btn.SetText(label)
	l.btn.SetDisabled(disabled)
	if l.syncBtn != nil {
		l.syncBtn.SetDisabled(l.busy || !l.status.Connected || l.status.Pending == 0)
	}
	if l.disconnectBtn != nil {
		l.disconnectBtn.SetDisabled(l.busy || !l.status.Connected)
	}
	if l.urlBox != nil {
		hidden := l.authURL == ""
		if l.urlBox.Hidden != hidden {
			l.urlBox.Hidden = hidden
			if l.container != nil {
				l.container.Refresh()
			}
		}
	}
	if l.urlEntry != nil && l.urlEntry.Text != l.authURL {
		l.urlEntry.SetText(l.authURL)
	}
}

func (l *lastfmUI) primary() {
	if l.busy {
		l.cancelConnect()
		return
	}
	l.connect()
}

func (l *lastfmUI) connect() {
	if l.busy {
		l.cancelConnect()
		return
	}
	if l.key == "" || l.secret == "" {
		l.message = "ADD LASTFM_API_KEY AND LASTFM_API_SECRET TO " + l.dir + "/env"
		l.refresh()
		return
	}
	l.busy = true
	l.message = ""
	l.authURL = ""
	l.authGen++
	gen := l.authGen
	if l.cancel != nil {
		l.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	l.refresh()
	key, secret := l.key, l.secret
	runner := l.authRunner
	if runner == nil {
		runner = l.runAuth
	}
	go func() {
		defer cancel()
		runner(gen, ctx, key, secret)
	}()
}

func (l *lastfmUI) cancelConnect() {
	l.authGen++
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
	l.busy = false
	l.authURL = ""
	l.message = "AUTHORIZATION CANCELLED"
	l.refresh()
}

func (l *lastfmUI) sync() {
	if l.scrobble == nil || l.status.Pending == 0 {
		return
	}
	go func() {
		l.scrobble.Flush()
		st := l.scrobble.Status()
		fyne.Do(func() {
			l.status = st
			l.refresh()
		})
	}()
}

func (l *lastfmUI) disconnect() {
	if l.scrobble == nil {
		return
	}
	l.scrobble.Stop()
	saveErr := lastfm.SaveConfig(l.dir, lastfm.Config{})
	l.scrobble.SetClient("", nil)
	l.status = l.scrobble.Status()
	l.authURL = ""
	if saveErr != nil {
		l.message = "DISCONNECT NOT SAVED"
	} else {
		l.message = ""
	}
	l.refresh()
}

func defaultOpenBrowser(url string) error {
	path, err := exec.LookPath("xdg-open")
	if err != nil {
		return err
	}
	cmd := exec.Command(path, url)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func (l *lastfmUI) cleanErr(err error) string {
	s := ""
	if err != nil {
		s = err.Error()
	}
	if l.secret != "" && s != "" {
		s = strings.ReplaceAll(s, l.secret, "***")
	}
	r := []rune(s)
	if len(r) > 90 {
		s = string(r[:87]) + "..."
	}
	return s
}

func (l *lastfmUI) getAuthClient(key, secret string) lastfmAuthClient {
	if l.authClient != nil {
		return l.authClient(key, secret)
	}
	return lastfm.New(key, secret, "")
}

func (l *lastfmUI) runAuth(gen int, ctx context.Context, key, secret string) {
	client := l.getAuthClient(key, secret)
	tokenCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	token, err := client.GetToken(tokenCtx)
	cancel()
	if err != nil {
		switch {
		case ctx.Err() != nil:
			l.finish(gen, "AUTHORIZATION CANCELLED")
		case errors.Is(err, context.DeadlineExceeded) || errors.Is(tokenCtx.Err(), context.DeadlineExceeded):
			l.finish(gen, "AUTHORIZATION TIMED OUT")
		default:
			l.finish(gen, "CONNECT FAILED: "+l.cleanErr(err))
		}
		return
	}
	url := client.AuthURL(token)
	fyne.Do(func() {
		if gen != l.authGen || !l.busy {
			return
		}
		l.authURL = url
		l.refresh()
	})

	opener := l.openBrowser
	if opener == nil {
		opener = defaultOpenBrowser
	}
	if openErr := opener(url); openErr != nil {
		msg := "OPEN BROWSER FAILED (" + l.cleanErr(openErr) + ") · OPEN URL MANUALLY"
		fyne.Do(func() {
			if gen != l.authGen || !l.busy {
				return
			}
			l.message = msg
			l.refresh()
		})
	}

	timeout := l.authTimeout
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	pollEvery := l.pollInterval
	if pollEvery <= 0 {
		pollEvery = 3 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		sessCtx, sessCancel := context.WithTimeout(ctx, 10*time.Second)
		sess, err := client.GetSession(sessCtx, token)
		sessCancel()
		if err == nil {
			saveErr := lastfm.SaveConfig(l.dir, lastfm.Config{SessionKey: sess.SessionKey, Username: sess.Username})
			authed := lastfm.New(key, secret, sess.SessionKey)
			if l.scrobble != nil {
				l.scrobble.SetClient(sess.Username, authed)
			}
			if saveErr != nil {
				l.finishConnected(gen, "SESSION NOT SAVED")
			} else {
				l.finishConnected(gen, "")
			}
			return
		}
		timer := time.NewTimer(pollEvery)
		select {
		case <-ctx.Done():
			timer.Stop()
			l.finish(gen, "AUTHORIZATION CANCELLED")
			return
		case <-timer.C:
		}
	}
	if ctx.Err() != nil {
		l.finish(gen, "AUTHORIZATION CANCELLED")
		return
	}
	l.finish(gen, "AUTHORIZATION TIMED OUT")
}

func (l *lastfmUI) finish(gen int, msg string) {
	fyne.Do(func() {
		if gen != l.authGen {
			return
		}
		l.busy = false
		l.cancel = nil
		l.message = msg
		l.refresh()
	})
}

func (l *lastfmUI) finishConnected(gen int, msg string) {
	fyne.Do(func() {
		if gen != l.authGen {
			return
		}
		l.busy = false
		l.cancel = nil
		l.authURL = ""
		l.message = msg
		if l.scrobble != nil {
			l.status = l.scrobble.Status()
		}
		l.refresh()
	})
}

func (l *lastfmUI) close() {
	l.authGen++
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
}

func (l *lastfmUI) observe(prev, st player.State) {
	if l.scrobble == nil {
		return
	}
	if !st.HasTrack {
		l.scrobble.Stop()
		return
	}
	if !st.Loaded {
		return
	}
	if st.Seq != prev.Seq {
		l.scrobble.TrackStarted(lastfm.Track{
			Artist:   st.Track.Artist,
			Title:    st.Track.Title,
			Album:    st.Track.Album,
			Duration: st.Track.Duration,
		})
	}
	l.scrobble.Progress(st.Position)
}
