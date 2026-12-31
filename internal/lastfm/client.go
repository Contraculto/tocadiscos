// Package lastfm implements the Last.fm 2.0 API calls tocadiscos needs:
// web auth, now-playing updates and scrobbles.
package lastfm

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const defaultBaseURL = "https://ws.audioscrobbler.com/2.0/"

// Track is the metadata Last.fm needs for a scrobble.
type Track struct {
	Artist   string
	Title    string
	Album    string
	Duration float64 // seconds
}

// Session is an authorized Last.fm user session.
type Session struct {
	Username   string
	SessionKey string
}

// Error is a Last.fm API error payload.
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("last.fm error %d: %s", e.Code, e.Message)
}

// Client talks to the Last.fm 2.0 API.
type Client struct {
	http       *http.Client
	baseURL    string
	apiKey     string
	apiSecret  string
	sessionKey string
}

// New returns a client for the production API.
func New(apiKey, apiSecret, sessionKey string) *Client {
	return NewWith(apiKey, apiSecret, sessionKey, &http.Client{Timeout: 10 * time.Second}, defaultBaseURL)
}

// NewWith allows tests to point the client at a local server.
func NewWith(apiKey, apiSecret, sessionKey string, httpClient *http.Client, baseURL string) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &Client{
		http:       httpClient,
		baseURL:    baseURL,
		apiKey:     apiKey,
		apiSecret:  apiSecret,
		sessionKey: sessionKey,
	}
}

// Sign builds the Last.fm api_sig: sorted key+value pairs, secret appended, MD5 hex.
func Sign(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "format" || k == "callback" || k == "api_sig" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(params[k])
	}
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// AuthURL returns the page the user opens to authorize a token.
func (c *Client) AuthURL(token string) string {
	return "https://www.last.fm/api/auth/?api_key=" + url.QueryEscape(c.apiKey) + "&token=" + url.QueryEscape(token)
}

// GetToken requests a request token for web auth.
func (c *Client) GetToken(ctx context.Context) (string, error) {
	body, err := c.call(ctx, "auth.getToken", nil, true, false)
	if err != nil {
		return "", err
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("parse auth.getToken: %w", err)
	}
	if out.Token == "" {
		return "", fmt.Errorf("auth.getToken returned an empty token")
	}
	return out.Token, nil
}

// GetSession exchanges an authorized token for a session key.
func (c *Client) GetSession(ctx context.Context, token string) (Session, error) {
	body, err := c.call(ctx, "auth.getSession", map[string]string{"token": token}, true, false)
	if err != nil {
		return Session{}, err
	}
	var out struct {
		Session struct {
			Name string `json:"name"`
			Key  string `json:"key"`
		} `json:"session"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return Session{}, fmt.Errorf("parse auth.getSession: %w", err)
	}
	if out.Session.Key == "" {
		return Session{}, fmt.Errorf("auth.getSession returned an empty session key")
	}
	return Session{Username: out.Session.Name, SessionKey: out.Session.Key}, nil
}

// UpdateNowPlaying sets the user's now-playing track.
func (c *Client) UpdateNowPlaying(ctx context.Context, t Track) error {
	params, err := trackParams(t)
	if err != nil {
		return err
	}
	_, err = c.call(ctx, "track.updateNowPlaying", params, true, true)
	return err
}

// Scrobble submits one scrobble with the unix timestamp when the track started.
func (c *Client) Scrobble(ctx context.Context, t Track, timestamp int64) error {
	params, err := trackParams(t)
	if err != nil {
		return err
	}
	params["timestamp"] = strconv.FormatInt(timestamp, 10)
	_, err = c.call(ctx, "track.scrobble", params, true, true)
	return err
}

func trackParams(t Track) (map[string]string, error) {
	artist := strings.TrimSpace(t.Artist)
	title := strings.TrimSpace(t.Title)
	if artist == "" || title == "" {
		return nil, fmt.Errorf("last.fm track needs an artist and a title")
	}
	params := map[string]string{"artist": artist, "track": title}
	if album := strings.TrimSpace(t.Album); album != "" {
		params["album"] = album
	}
	if t.Duration > 0 {
		params["duration"] = strconv.Itoa(int(t.Duration + 0.5))
	}
	return params, nil
}

func (c *Client) call(ctx context.Context, method string, params map[string]string, signed, needsSession bool) ([]byte, error) {
	p := map[string]string{}
	for k, v := range params {
		p[k] = v
	}
	p["method"] = method
	p["api_key"] = c.apiKey
	p["format"] = "json"
	if needsSession {
		if c.sessionKey == "" {
			return nil, fmt.Errorf("last.fm session not connected")
		}
		p["sk"] = c.sessionKey
	}
	if signed {
		p["api_sig"] = Sign(p, c.apiSecret)
	}
	form := url.Values{}
	for k, v := range p {
		form.Set(k, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("last.fm HTTP %d", resp.StatusCode)
	}
	var apiErr struct {
		Error   int    `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Error != 0 {
		return nil, &Error{Code: apiErr.Error, Message: apiErr.Message}
	}
	return body, nil
}
