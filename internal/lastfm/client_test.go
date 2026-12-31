package lastfm

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestSignSortsAndExcludesFormat(t *testing.T) {
	a := map[string]string{
		"method":   "track.scrobble",
		"api_key":  "key",
		"format":   "json",
		"callback": "cb",
		"artist":   "A",
	}
	b := map[string]string{
		"artist":  "A",
		"api_key": "key",
		"method":  "track.scrobble",
		"format":  "html",
	}
	want := md5hex("api_keykey" + "artistA" + "methodtrack.scrobble" + "secret")
	if got := Sign(a, "secret"); got != want {
		t.Fatalf("Sign(a) = %s, want %s", got, want)
	}
	if got := Sign(b, "secret"); got != want {
		t.Fatalf("Sign(b) = %s, want %s", got, want)
	}
}

func TestClientAPICalls(t *testing.T) {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
			http.Error(w, "bad", 400)
			return
		}
		params := map[string]string{}
		for k := range r.PostForm {
			params[k] = r.PostForm.Get(k)
		}
		method := params["method"]
		seen = append(seen, method)
		if params["api_key"] != "key" {
			t.Errorf("%s api_key = %q", method, params["api_key"])
		}
		sig := params["api_sig"]
		delete(params, "api_sig")
		if want := Sign(params, "secret"); sig != want {
			t.Errorf("%s api_sig = %q, want %q", method, sig, want)
		}
		switch method {
		case "auth.getToken":
			_, _ = fmt.Fprint(w, `{"token":"tok123"}`)
		case "auth.getSession":
			if params["token"] != "tok123" {
				t.Errorf("session token = %q", params["token"])
			}
			_, _ = fmt.Fprint(w, `{"session":{"name":"rod","key":"sess456","subscriber":1}}`)
		case "track.updateNowPlaying":
			if params["sk"] != "sess456" || params["artist"] != "Alpha" || params["track"] != "Opening" ||
				params["album"] != "Debut" || params["duration"] != "150" {
				t.Errorf("now playing params = %v", params)
			}
			_, _ = fmt.Fprint(w, `{}`)
		case "track.scrobble":
			if params["sk"] != "sess456" || params["timestamp"] != "1700000000" ||
				params["artist"] != "Alpha" || params["track"] != "Opening" || params["duration"] != "150" {
				t.Errorf("scrobble params = %v", params)
			}
			_, _ = fmt.Fprint(w, `{"scrobbles":{"@attr":{"accepted":1,"ignored":0}}}`)
		default:
			t.Errorf("unexpected method %q", method)
			http.Error(w, "unexpected", 400)
		}
	}))
	defer server.Close()

	ctx := context.Background()
	anon := NewWith("key", "secret", "", server.Client(), server.URL)
	token, err := anon.GetToken(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if token != "tok123" {
		t.Fatalf("token = %q", token)
	}
	authURL := anon.AuthURL(token)
	if !strings.Contains(authURL, "api_key=key") || !strings.Contains(authURL, "token=tok123") {
		t.Fatalf("auth url = %q", authURL)
	}
	sess, err := anon.GetSession(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if sess.Username != "rod" || sess.SessionKey != "sess456" {
		t.Fatalf("session = %+v", sess)
	}

	c := NewWith("key", "secret", sess.SessionKey, server.Client(), server.URL)
	tr := Track{Artist: "Alpha", Title: "Opening", Album: "Debut", Duration: 150}
	if err := c.UpdateNowPlaying(ctx, tr); err != nil {
		t.Fatal(err)
	}
	if err := c.Scrobble(ctx, tr, 1700000000); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 4 {
		t.Fatalf("seen methods = %v", seen)
	}
}

func TestClientAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"error":6,"message":"Invalid parameters"}`)
	}))
	defer server.Close()
	c := NewWith("key", "secret", "", server.Client(), server.URL)
	_, err := c.GetToken(context.Background())
	if err == nil || !strings.Contains(err.Error(), "last.fm error 6: Invalid parameters") {
		t.Fatalf("error = %v", err)
	}
}

func TestClientRequiresSessionForScrobble(t *testing.T) {
	c := NewWith("key", "secret", "", nil, "http://127.0.0.1:1/")
	err := c.UpdateNowPlaying(context.Background(), Track{Artist: "A", Title: "B"})
	if err == nil || !strings.Contains(err.Error(), "session not connected") {
		t.Fatalf("error = %v", err)
	}
}

func TestTrackParamsRequireArtistAndTitle(t *testing.T) {
	if _, err := trackParams(Track{Artist: "", Title: "B"}); err == nil {
		t.Fatal("missing artist should error")
	}
	if _, err := trackParams(Track{Artist: "A", Title: " "}); err == nil {
		t.Fatal("missing title should error")
	}
	p, err := trackParams(Track{Artist: "A", Title: "B"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p["album"]; ok {
		t.Fatal("empty album should be omitted")
	}
	if _, ok := p["duration"]; ok {
		t.Fatal("zero duration should be omitted")
	}
}

func TestClientTimeoutConfigured(t *testing.T) {
	c := New("k", "s", "")
	if c.http.Timeout != 10*time.Second {
		t.Fatalf("timeout = %v", c.http.Timeout)
	}
	if _, err := url.Parse(c.AuthURL("x")); err != nil {
		t.Fatal(err)
	}
}
