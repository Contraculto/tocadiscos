package ui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"contraculto.com/tocadiscos/internal/lastfm"
)

type fakeAuthClient struct {
	token    string
	tokenErr error
	authURL  string
	getSess  func(call int, ctx context.Context, token string) (lastfm.Session, error)
	calls    int
}

func (f *fakeAuthClient) GetToken(_ context.Context) (string, error) {
	return f.token, f.tokenErr
}

func (f *fakeAuthClient) AuthURL(_ string) string {
	if f.authURL != "" {
		return f.authURL
	}
	return "https://www.last.fm/api/auth/?token=" + f.token
}

func (f *fakeAuthClient) GetSession(ctx context.Context, token string) (lastfm.Session, error) {
	f.calls++
	return f.getSess(f.calls, ctx, token)
}

func TestLastfmPrimaryCancelResetsPromptly(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()

	ctxDone := make(chan struct{}, 4)
	runnerDone := make(chan struct{}, 4)
	l := &lastfmUI{key: "k", secret: "s", dir: t.TempDir()}
	l.authRunner = func(gen int, ctx context.Context, _, _ string) {
		<-ctx.Done()
		// Late finish from canceled runner must not overwrite newer state
		// (cancelConnect already bumped authGen). Passing gen triggers guard.
		l.finish(gen, "STALE_OVERWRITE")
		runnerDone <- struct{}{}
	}
	l.settings(rosaPalette())
	if l.btn.text != "CONNECT" || l.btn.disabled {
		t.Fatalf("initial primary button = %q disabled=%v", l.btn.text, l.btn.disabled)
	}

	l.btn.Tapped(nil)
	if !l.busy || l.btn.text != "CANCEL" || l.btn.disabled {
		t.Fatalf("after connect: busy=%v btn=%q disabled=%v", l.busy, l.btn.text, l.btn.disabled)
	}
	if l.label() != "LAST.FM: WAITING FOR BROWSER" {
		t.Fatalf("busy label = %q", l.label())
	}

	// Clicking CANCEL invokes l.cancel and resets state immediately.
	l.btn.Tapped(nil)
	if l.busy || l.btn.text != "CONNECT" || l.btn.disabled {
		t.Fatalf("after cancel: busy=%v btn=%q disabled=%v", l.busy, l.btn.text, l.btn.disabled)
	}
	if l.message != "AUTHORIZATION CANCELLED" {
		t.Fatalf("cancel message = %q", l.message)
	}
	for i := 0; i < 1; i++ {
		select {
		case <-runnerDone:
		case <-time.After(2 * time.Second):
			t.Fatal("runner did not exit after cancel")
		}
	}
	_ = ctxDone
	if strings.Contains(l.message, "STALE_OVERWRITE") {
		t.Fatalf("stale finish overwrote cancel message: %q", l.message)
	}
	// A subsequent connect is allowed right away (not stuck in busy).
	l.connect()
	if !l.busy {
		t.Fatal("reconnect after cancel did not start")
	}
	l.cancelConnect()
	if l.busy {
		t.Fatal("second cancel left busy true")
	}
	select {
	case <-runnerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("second runner did not exit after cancel")
	}
}

func TestLastfmRunAuthURLBrowserErrorAndTimeout(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	dir := t.TempDir()

	t.Run("browser open failure still shows URL and reports reason", func(t *testing.T) {
		l := &lastfmUI{key: "k", secret: "supersecret", dir: dir}
		l.scrobble = lastfm.NewScrobbler(filepath.Join(dir, "pending-a.json"))
		fake := &fakeAuthClient{token: "tok1", authURL: "https://www.last.fm/api/auth/?token=tok1"}
		l.authClient = func(_, _ string) lastfmAuthClient { return fake }
		l.openBrowser = func(u string) error {
			if u != fake.authURL {
				t.Errorf("openBrowser url = %q", u)
			}
			return errors.New("exec: xdg-open executable file not found in $PATH")
		}
		l.pollInterval = 2 * time.Millisecond
		l.authTimeout = 40 * time.Millisecond

		var sawURLEntry bool
		var browserMsg string
		fake.getSess = func(call int, _ context.Context, _ string) (lastfm.Session, error) {
			if call == 1 {
				sawURLEntry = l.urlEntry != nil && l.urlEntry.Text == fake.authURL && l.urlBox != nil && !l.urlBox.Hidden
				browserMsg = l.message
			}
			return lastfm.Session{}, errors.New("last.fm error 14: token not authorized yet")
		}
		l.busy = true
		l.authGen = 1
		l.settings(rosaPalette())
		l.authGen = 1
		l.busy = true
		l.runAuth(1, context.Background(), "k", "supersecret")

		if !sawURLEntry {
			t.Fatal("auth URL entry not visible while waiting for browser")
		}
		if !strings.Contains(browserMsg, "OPEN BROWSER FAILED") || !strings.Contains(browserMsg, "xdg-open") {
			t.Fatalf("browser failure silently discarded: message=%q", browserMsg)
		}
		// On timeout the URL entry remains populated so user can still open manually.
		if l.message != "AUTHORIZATION TIMED OUT" {
			t.Fatalf("timeout message = %q, want AUTHORIZATION TIMED OUT", l.message)
		}
		if l.urlEntry.Text != fake.authURL {
			t.Fatalf("URL entry cleared on timeout: %q", l.urlEntry.Text)
		}
	})

	t.Run("token context deadline distinguishes timeout and masks secret", func(t *testing.T) {
		l := &lastfmUI{key: "k", secret: "supersecret", dir: dir}
		fake := &fakeAuthClient{tokenErr: context.DeadlineExceeded}
		l.authClient = func(_, _ string) lastfmAuthClient { return fake }
		l.busy = true
		l.authGen = 3
		l.runAuth(3, context.Background(), "k", "supersecret")
		if l.message != "AUTHORIZATION TIMED OUT" {
			t.Fatalf("deadline message = %q", l.message)
		}

		l.busy = true
		l.authGen = 4
		fake.tokenErr = errors.New("bad request for secret supersecret")
		l.runAuth(4, context.Background(), "k", "supersecret")
		if !strings.HasPrefix(l.message, "CONNECT FAILED:") {
			t.Fatalf("token error message = %q", l.message)
		}
		if strings.Contains(l.message, "supersecret") {
			t.Fatalf("secret leaked in error message: %q", l.message)
		}
	})

	t.Run("successful auth stores session and shows connected label", func(t *testing.T) {
		l := &lastfmUI{key: "k", secret: "s", dir: t.TempDir()}
		l.scrobble = lastfm.NewScrobbler(filepath.Join(l.dir, "pending-b.json"))
		fake := &fakeAuthClient{
			token: "tok-ok",
			getSess: func(_ int, _ context.Context, _ string) (lastfm.Session, error) {
				return lastfm.Session{Username: "rod", SessionKey: "sess-key"}, nil
			},
		}
		l.authClient = func(_, _ string) lastfmAuthClient { return fake }
		opened := ""
		l.openBrowser = func(u string) error { opened = u; return nil }
		l.pollInterval = time.Millisecond
		l.busy = true
		l.authGen = 5
		l.settings(rosaPalette())
		l.busy = true
		l.authGen = 5
		l.runAuth(5, context.Background(), "k", "s")
		if l.busy || !l.status.Connected || l.status.Username != "rod" {
			t.Fatalf("auth success state: busy=%v status=%+v", l.busy, l.status)
		}
		if !strings.Contains(l.label(), "LAST.FM: AS ROD") {
			t.Fatalf("connected label = %q", l.label())
		}
		if opened == "" {
			t.Fatal("browser was not opened with auth URL")
		}
		got := lastfm.LoadConfig(l.dir)
		if got.SessionKey != "sess-key" || got.Username != "rod" {
			t.Fatalf("saved config = %+v", got)
		}
	})
}

func TestDefaultOpenBrowserLookPathErrorAndEnvLines(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no xdg-open on PATH
	if err := defaultOpenBrowser("https://example.invalid"); err == nil {
		t.Fatal("defaultOpenBrowser must return LookPath error when xdg-open is absent")
	}

	l := &lastfmUI{}
	lines := l.envLines()
	if lines[0] != "LASTFM_API_KEY=..." || lines[1] != "LASTFM_API_SECRET=..." {
		t.Fatalf("empty envLines = %v", lines)
	}
	l.key, l.secret = "abc", "def"
	lines = l.envLines()
	if lines[0] != "LASTFM_API_KEY=..." || lines[1] != "LASTFM_API_SECRET=..." {
		t.Fatalf("envLines must not print secret values: %v", lines)
	}
}
