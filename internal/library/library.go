// Package library scans the collection and stores its own read-only-safe
// catalog in an app SQLite database. The collection folder is never written.
package library

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
	_ "modernc.org/sqlite"
)

// Sort is the album listing order.
type Sort string

const (
	SortArtist Sort = "artist"
	SortTitle  Sort = "title"
	SortYear   Sort = "year"
)

// Album is one folder in the collection.
type Album struct {
	ID         int64
	FolderPath string
	FolderName string
	Artist     string
	Year       string
	Title      string
	Format     string
	HasCover   bool
	TrackCount int
}

// Artist is a grouping of owned albums. CoverFolder points to a
// representative album folder, preferring the latest one with cover art.
type Artist struct {
	Name        string
	AlbumCount  int
	CoverFolder string
}

// Track is one audio file inside an album folder.
type Track struct {
	ID          int64
	AlbumID     int64
	FilePath    string
	FileName    string
	Artist      string
	AlbumArtist string
	Title       string
	Album       string
	Disc        int
	Track       int
	Duration    float64
}

// SearchResult groups local matches by kind.
type SearchResult struct {
	Albums  []Album
	Artists []Artist
	Tracks  []Track
}

// Store is a handle on the app's own library database.
type Store struct {
	db         *sql.DB
	covers     sync.Map
	coverSigs  sync.Map
	mu         sync.RWMutex
	preferFLAC bool
}

const schema = `
CREATE TABLE IF NOT EXISTS albums (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	folder_path TEXT UNIQUE NOT NULL,
	folder_name TEXT NOT NULL,
	artist TEXT,
	year TEXT,
	title TEXT,
	format TEXT,
	file_count INTEGER,
	has_cover BOOLEAN,
	created_at TEXT
);
CREATE TABLE IF NOT EXISTS tracks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	album_id INTEGER NOT NULL,
	file_path TEXT UNIQUE NOT NULL,
	file_name TEXT NOT NULL,
	artist TEXT,
	album_artist TEXT,
	title TEXT,
	album TEXT,
	disc INTEGER,
	track INTEGER,
	duration REAL,
	file_size INTEGER,
	modified_at INTEGER,
	FOREIGN KEY (album_id) REFERENCES albums(id)
);
CREATE INDEX IF NOT EXISTS idx_tracks_album ON tracks(album_id);
CREATE INDEX IF NOT EXISTS idx_tracks_artist ON tracks(artist);
CREATE INDEX IF NOT EXISTS idx_tracks_title ON tracks(title);
CREATE INDEX IF NOT EXISTS idx_albums_artist ON albums(artist);
CREATE INDEX IF NOT EXISTS idx_albums_title ON albums(title);
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT);
`

var (
	fallbackDirOnce sync.Once
	fallbackDir     string
)

func defaultAppDir() (string, bool) {
	if dir := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); dir != "" {
		return filepath.Join(dir, "tocadiscos"), true
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".local", "share", "tocadiscos"), true
	}
	return "", false
}

func fallbackDataDir() string {
	fallbackDirOnce.Do(func() {
		dir, err := os.MkdirTemp("", "tocadiscos-data-*")
		if err != nil {
			dir = filepath.Join(os.TempDir(), fmt.Sprintf("tocadiscos-%d", os.Getuid()))
			_ = os.MkdirAll(dir, 0o700)
		}
		_ = os.Chmod(dir, 0o700)
		fallbackDir = dir
	})
	return fallbackDir
}

// DefaultDBPath is the app database under the XDG data directory.
func DefaultDBPath() string {
	if dir, ok := defaultAppDir(); ok {
		return filepath.Join(dir, "library.db")
	}
	return filepath.Join(fallbackDataDir(), "library.db")
}

// Open opens or creates the app's library database and ensures its schema.
func Open(path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	parent := filepath.Dir(abs)
	appOwned := false
	if appDir, ok := defaultAppDir(); ok {
		appOwned = parent == appDir
	} else {
		appOwned = parent == fallbackDataDir()
	}
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return nil, err
	}
	if appOwned {
		if err := os.Chmod(parent, 0o700); err != nil {
			return nil, err
		}
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
	q := u.Query()
	q.Set("mode", "rwc")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open library database: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create library schema in %s: %w", abs, err)
	}
	s := &Store{db: db, preferFLAC: true}
	if _, _, err := s.Counts(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("library database %s is not usable: %w", abs, err)
	}
	return s, nil
}

// Close releases the database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

const albumColumns = `id, folder_path, folder_name,
	COALESCE(NULLIF(TRIM(artist), ''), 'Unknown Artist'),
	COALESCE(TRIM(year), ''),
	COALESCE(NULLIF(TRIM(title), ''), folder_name),
	COALESCE(format, ''),
	COALESCE(has_cover, 0),
	COALESCE(file_count, 0)`

func scanAlbum(rows interface{ Scan(...any) error }) (Album, error) {
	var a Album
	var hasCover int
	err := rows.Scan(&a.ID, &a.FolderPath, &a.FolderName, &a.Artist, &a.Year, &a.Title, &a.Format, &hasCover, &a.TrackCount)
	a.HasCover = hasCover != 0
	return a, err
}

func (s *Store) queryAlbums(query string, args ...any) ([]Album, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Album{}
	for rows.Next() {
		a, err := scanAlbum(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Albums returns the whole shelf in the requested order.
func (s *Store) Albums(sort Sort) ([]Album, error) {
	order := "lower(COALESCE(NULLIF(TRIM(artist), ''), 'Unknown Artist')), year, lower(title)"
	switch sort {
	case SortTitle:
		order = "lower(COALESCE(NULLIF(TRIM(title), ''), folder_name)), lower(artist)"
	case SortYear:
		order = "CASE WHEN year IS NULL OR TRIM(year) = '' THEN 1 ELSE 0 END, year DESC, lower(artist), lower(title)"
	}
	albums, err := s.queryAlbums("SELECT " + albumColumns + " FROM albums ORDER BY " + order)
	if err != nil {
		return nil, err
	}
	if s.preferFLACEnabled() {
		return DedupePreferFLAC(albums), nil
	}
	return albums, nil
}

// SetPreferFLAC toggles hiding duplicate artist+title album cards, keeping the
// FLAC folder (or the best MP3 when no FLAC exists). It defaults to on.
func (s *Store) SetPreferFLAC(on bool) {
	s.mu.Lock()
	s.preferFLAC = on
	s.mu.Unlock()
}

func (s *Store) preferFLACEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.preferFLAC
}

// DedupePreferFLAC collapses albums sharing normalized artist and title into
// one card, preferring FLAC, then cover art, then higher track count, then a
// dated folder. Input order of the surviving cards is preserved.
func DedupePreferFLAC(albums []Album) []Album {
	best := map[string]int{}
	keyOf := make([]string, len(albums))
	for i, a := range albums {
		k := dedupeKey(a.Artist) + "\x00" + dedupeKey(a.Title)
		keyOf[i] = k
		j, ok := best[k]
		if !ok || betterAlbumCard(a, albums[j]) {
			best[k] = i
		}
	}
	out := make([]Album, 0, len(best))
	for i, a := range albums {
		if best[keyOf[i]] == i {
			out = append(out, a)
		}
	}
	return out
}

func betterAlbumCard(a, b Album) bool {
	aFlac := strings.EqualFold(a.Format, "flac")
	bFlac := strings.EqualFold(b.Format, "flac")
	if aFlac != bFlac {
		return aFlac
	}
	if a.HasCover != b.HasCover {
		return a.HasCover
	}
	if a.TrackCount != b.TrackCount {
		return a.TrackCount > b.TrackCount
	}
	aYear := strings.TrimSpace(a.Year) != ""
	bYear := strings.TrimSpace(b.Year) != ""
	if aYear != bYear {
		return aYear
	}
	return a.ID < b.ID
}

var diacriticFolder = runes.Remove(runes.In(unicode.Mn))

func dedupeKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if stripped, _, err := transform.String(norm.NFKD, s); err == nil {
		if clean, _, err := transform.String(diacriticFolder, stripped); err == nil {
			s = clean
		}
	}
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			return r
		default:
			return ' '
		}
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// Album loads one album by id.
func (s *Store) Album(id int64) (Album, error) {
	rows, err := s.db.Query("SELECT "+albumColumns+" FROM albums WHERE id = ?", id)
	if err != nil {
		return Album{}, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return Album{}, fmt.Errorf("album %d not found", id)
	}
	a, err := scanAlbum(rows)
	if err != nil {
		return Album{}, err
	}
	return a, rows.Err()
}

// Artists returns every artist with at least one album, alphabetical. Artist
// casing variants share one entry and album counts match the deduped artist page.
func (s *Store) Artists() ([]Artist, error) {
	albums, err := s.queryAlbums("SELECT " + albumColumns + " FROM albums ORDER BY lower(artist), lower(title), id")
	if err != nil {
		return nil, err
	}
	prefer := s.preferFLACEnabled()
	type artistGroup struct {
		names map[string]int
		all   []Album
	}
	groups := map[string]*artistGroup{}
	order := []string{}
	for _, a := range albums {
		key := strings.ToLower(a.Artist)
		g, ok := groups[key]
		if !ok {
			g = &artistGroup{names: map[string]int{}}
			groups[key] = g
			order = append(order, key)
		}
		g.names[a.Artist]++
		g.all = append(g.all, a)
	}
	out := make([]Artist, 0, len(groups))
	for _, key := range order {
		g := groups[key]
		surv := g.all
		if prefer {
			surv = DedupePreferFLAC(g.all)
		}
		name, bestN := "", 0
		for candidate, n := range g.names {
			if n > bestN || (n == bestN && candidate < name) {
				name, bestN = candidate, n
			}
		}
		var coverAlbum Album
		for i, a := range surv {
			if i == 0 || betterArtistCover(a, coverAlbum) {
				coverAlbum = a
			}
		}
		out = append(out, Artist{Name: name, AlbumCount: len(surv), CoverFolder: coverAlbum.FolderPath})
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func betterArtistCover(candidate, cur Album) bool {
	if candidate.HasCover != cur.HasCover {
		return candidate.HasCover
	}
	cy, yy := strings.TrimSpace(candidate.Year), strings.TrimSpace(cur.Year)
	if (cy != "") != (yy != "") {
		return cy != ""
	}
	if cy != yy {
		return cy > yy
	}
	ct, yt := strings.ToLower(candidate.Title), strings.ToLower(cur.Title)
	if ct != yt {
		return ct > yt
	}
	return candidate.FolderPath < cur.FolderPath
}

// AlbumsByArtist returns the owned albums for one artist, by year then title.
// Artist names match case-insensitively, matching Artists() grouping.
func (s *Store) AlbumsByArtist(name string) ([]Album, error) {
	all, err := s.queryAlbums(`
		SELECT ` + albumColumns + `
		FROM albums
		ORDER BY CASE WHEN year IS NULL OR TRIM(year) = '' THEN 1 ELSE 0 END, year, lower(title)`)
	if err != nil {
		return nil, err
	}
	key := strings.ToLower(strings.TrimSpace(name))
	albums := make([]Album, 0, len(all))
	for _, a := range all {
		if strings.ToLower(a.Artist) == key {
			albums = append(albums, a)
		}
	}
	if s.preferFLACEnabled() {
		return DedupePreferFLAC(albums), nil
	}
	return albums, nil
}

// Tracks returns the album tracklist in disc and track order.
func (s *Store) Tracks(albumID int64) ([]Track, error) {
	rows, err := s.db.Query(`
		SELECT id, album_id, file_path, file_name,
			COALESCE(artist, ''), COALESCE(album_artist, ''),
			COALESCE(title, ''), COALESCE(album, ''),
			COALESCE(disc, 0), COALESCE(track, 0), COALESCE(duration, 0)
		FROM tracks
		WHERE album_id = ?
		ORDER BY
			CASE WHEN disc IS NULL OR disc = 0 THEN 1 ELSE 0 END, disc,
			CASE WHEN track IS NULL OR track = 0 THEN 1 ELSE 0 END, track,
			lower(file_name)`, albumID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Track{}
	for rows.Next() {
		var t Track
		if err := rows.Scan(&t.ID, &t.AlbumID, &t.FilePath, &t.FileName,
			&t.Artist, &t.AlbumArtist, &t.Title, &t.Album,
			&t.Disc, &t.Track, &t.Duration); err != nil {
			return nil, err
		}
		if strings.TrimSpace(t.Title) == "" {
			t.Title = strings.TrimSuffix(t.FileName, filepath.Ext(t.FileName))
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Counts returns the number of shelf albums (honoring prefer-FLAC dedupe) and tracks.
func (s *Store) Counts() (albums, tracks int, err error) {
	list, err := s.Albums(SortArtist)
	if err != nil {
		return 0, 0, err
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM tracks").Scan(&tracks); err != nil {
		return 0, 0, err
	}
	return len(list), tracks, nil
}

// Search matches albums, artists and tracks by title, artist, album or folder name.
func (s *Store) Search(query string, limit int) (SearchResult, error) {
	res := SearchResult{Albums: []Album{}, Artists: []Artist{}, Tracks: []Track{}}
	query = strings.TrimSpace(query)
	if query == "" {
		return res, nil
	}
	if limit <= 0 {
		limit = 50
	}
	pattern := "%" + escapeLike(strings.ToLower(query)) + "%"

	var err error
	res.Albums, err = s.queryAlbums(`
		SELECT `+albumColumns+`
		FROM albums
		WHERE lower(COALESCE(title, '')) LIKE ? ESCAPE '\'
		   OR lower(COALESCE(artist, '')) LIKE ? ESCAPE '\'
		   OR lower(folder_name) LIKE ? ESCAPE '\'
		ORDER BY lower(artist), lower(title)`, pattern, pattern, pattern)
	if err != nil {
		return res, err
	}
	if s.preferFLACEnabled() {
		res.Albums = DedupePreferFLAC(res.Albums)
	}
	if len(res.Albums) > limit {
		res.Albums = res.Albums[:limit]
	}

	rows, err := s.db.Query(`
		SELECT MIN(COALESCE(NULLIF(TRIM(artist), ''), 'Unknown Artist')) AS name, COUNT(*) AS n
		FROM albums
		WHERE lower(COALESCE(NULLIF(TRIM(artist), ''), 'Unknown Artist')) LIKE ? ESCAPE '\'
		GROUP BY lower(COALESCE(NULLIF(TRIM(artist), ''), 'Unknown Artist'))
		ORDER BY lower(name)
		LIMIT ?`, pattern, limit)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var a Artist
		if err := rows.Scan(&a.Name, &a.AlbumCount); err != nil {
			_ = rows.Close()
			return res, err
		}
		res.Artists = append(res.Artists, a)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return res, err
	}
	_ = rows.Close()

	rows, err = s.db.Query(`
		SELECT id, album_id, file_path, file_name,
			COALESCE(artist, ''), COALESCE(album_artist, ''),
			COALESCE(title, ''), COALESCE(album, ''),
			COALESCE(disc, 0), COALESCE(track, 0), COALESCE(duration, 0)
		FROM tracks
		WHERE lower(COALESCE(title, '')) LIKE ? ESCAPE '\'
		   OR lower(COALESCE(artist, '')) LIKE ? ESCAPE '\'
		   OR lower(COALESCE(album, '')) LIKE ? ESCAPE '\'
		ORDER BY lower(album), disc, track, lower(file_name)
		LIMIT ?`, pattern, pattern, pattern, limit)
	if err != nil {
		return res, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var t Track
		if err := rows.Scan(&t.ID, &t.AlbumID, &t.FilePath, &t.FileName,
			&t.Artist, &t.AlbumArtist, &t.Title, &t.Album,
			&t.Disc, &t.Track, &t.Duration); err != nil {
			return res, err
		}
		if strings.TrimSpace(t.Title) == "" {
			t.Title = strings.TrimSuffix(t.FileName, filepath.Ext(t.FileName))
		}
		res.Tracks = append(res.Tracks, t)
	}
	return res, rows.Err()
}

func escapeLike(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '%', '_':
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Initials returns up to two uppercase letters for a monogram tile.
func Initials(name string) string {
	fields := strings.Fields(name)
	runes := []rune{}
	add := func(r rune) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			runes = append(runes, unicode.ToUpper(r))
		}
	}
	if len(fields) == 0 {
		return "?"
	}
	if len(fields) == 1 {
		letters := []rune(fields[0])
		for i := 0; i < len(letters) && len(runes) < 2; i++ {
			add(letters[i])
		}
	} else {
		for _, f := range fields {
			for _, r := range f {
				if unicode.IsLetter(r) || unicode.IsDigit(r) {
					add(r)
					break
				}
			}
			if len(runes) == 2 {
				break
			}
		}
	}
	if len(runes) == 0 {
		return "?"
	}
	return string(runes)
}
