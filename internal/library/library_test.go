package library

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func fixture(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "Música")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(root, "library.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	schema := `
	CREATE TABLE albums (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		folder_path TEXT UNIQUE NOT NULL,
		folder_name TEXT NOT NULL,
		artist TEXT,
		year TEXT,
		title TEXT,
		format TEXT,
		file_count INTEGER,
		has_cover BOOLEAN,
		is_multidisc BOOLEAN,
		source TEXT,
		created_at TEXT
	);
	CREATE TABLE tracks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		album_id INTEGER NOT NULL,
		file_path TEXT UNIQUE NOT NULL,
		file_name TEXT NOT NULL,
		artist TEXT,
		album_artist TEXT,
		title TEXT,
		album TEXT,
		disc INTEGER,
		disc_total INTEGER,
		track INTEGER,
		track_total INTEGER,
		bitrate INTEGER,
		duration REAL,
		file_size INTEGER,
		modified_at INTEGER,
		is_valid BOOLEAN,
		error TEXT
	);`
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}

	albums := []struct {
		folder, name, artist, year, title, format string
		cover                                     int
		count                                     int
	}{
		{"zebra", "Zebra · 2001 · Self Titled", "Zebra", "2001", "Self Titled", "flac", 1, 2},
		{"alpha", "Alpha · 1999 · Debut", "Alpha", "1999", "Debut", "mp3", 0, 3},
		{"blank", "Blank Folder", "", "", "", "mp3", 0, 1},
	}
	for _, a := range albums {
		_, err = db.Exec(`INSERT INTO albums (folder_path, folder_name, artist, year, title, format, file_count, has_cover)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			filepath.Join(root, a.folder), a.name, a.artist, a.year, a.title, a.format, a.count, a.cover)
		if err != nil {
			t.Fatal(err)
		}
	}
	tracks := []struct {
		albumID                    int64
		file, artist, title, album string
		disc, number               int
		duration                   float64
	}{
		{1, "b.flac", "Zebra", "Second", "Self Titled", 1, 2, 180},
		{1, "a.flac", "Zebra", "First", "Self Titled", 1, 1, 200},
		{2, "c.mp3", "Alpha", "", "Debut", 1, 0, 210},
		{2, "a.mp3", "Alpha", "Opening", "Debut", 1, 2, 150},
		{2, "b.mp3", "Alpha", "Middle", "Debut", 1, 1, 160},
		{2, "d.mp3", "Alpha", "Null Track", "Debut", 1, 0, 120},
	}
	for _, tr := range tracks {
		_, err = db.Exec(`INSERT INTO tracks (album_id, file_path, file_name, artist, title, album, disc, track, duration)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tr.albumID, filepath.Join(root, "audio", tr.file), tr.file, tr.artist, tr.title, tr.album, tr.disc, tr.number, tr.duration)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"zebra", "alpha", "blank"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "zebra", "cover.jpg"), []byte("jpg"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "COVER.PNG"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, root
}

func TestOpenCreatesDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "library.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database was not created: %v", err)
	}
	albums, tracks, err := s.Counts()
	if err != nil || albums != 0 || tracks != 0 {
		t.Fatalf("fresh database counts = %d/%d err=%v", albums, tracks, err)
	}
	var mode string
	if err := s.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(mode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
}

func TestAlbumsSortingAndFallback(t *testing.T) {
	s, _ := fixture(t)
	all, err := s.Albums(SortArtist)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("got %d albums, want 3", len(all))
	}
	if all[0].Artist != "Alpha" || all[1].Artist != "Unknown Artist" || all[2].Artist != "Zebra" {
		t.Fatalf("artist order wrong: %+v", []string{all[0].Artist, all[1].Artist, all[2].Artist})
	}
	if all[1].Title != "Blank Folder" {
		t.Fatalf("empty title fell back to %q", all[1].Title)
	}

	byTitle, err := s.Albums(SortTitle)
	if err != nil {
		t.Fatal(err)
	}
	if byTitle[0].Title != "Blank Folder" || byTitle[1].Title != "Debut" || byTitle[2].Title != "Self Titled" {
		t.Fatalf("title order wrong: %+v", byTitle)
	}

	byYear, err := s.Albums(SortYear)
	if err != nil {
		t.Fatal(err)
	}
	if byYear[0].Year != "2001" || byYear[2].Year != "" {
		t.Fatalf("year order wrong: %q %q %q", byYear[0].Year, byYear[1].Year, byYear[2].Year)
	}
}

func TestArtistsAndAlbumsByArtist(t *testing.T) {
	s, _ := fixture(t)
	artists, err := s.Artists()
	if err != nil {
		t.Fatal(err)
	}
	if len(artists) != 3 {
		t.Fatalf("got %d artists, want 3", len(artists))
	}
	if artists[2].Name != "Zebra" || artists[2].AlbumCount != 1 {
		t.Fatalf("unexpected artist row: %+v", artists[2])
	}
	if filepath.Base(artists[0].CoverFolder) != "alpha" {
		t.Fatalf("artist cover folder = %q", artists[0].CoverFolder)
	}
	albums, err := s.AlbumsByArtist("Alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(albums) != 1 || albums[0].Title != "Debut" {
		t.Fatalf("unexpected artist albums: %+v", albums)
	}
}

func TestTrackOrderAndTitleFallback(t *testing.T) {
	s, _ := fixture(t)
	tracks, err := s.Tracks(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 4 {
		t.Fatalf("got %d tracks, want 4", len(tracks))
	}
	// Disc 1 before disc 2; inside disc 1 track 1, track 2, then untracked.
	got := []string{tracks[0].Title, tracks[1].Title, tracks[2].Title, tracks[3].Title}
	want := []string{"Middle", "Opening", "c", "Null Track"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("track order %v, want %v", got, want)
		}
	}
	if tracks[2].Title != "c" {
		t.Fatalf("empty title fallback got %q", tracks[2].Title)
	}
}

func TestSearch(t *testing.T) {
	s, _ := fixture(t)
	res, err := s.Search("  ALPHA ", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 || res.Albums[0].Title != "Debut" {
		t.Fatalf("album results: %+v", res.Albums)
	}
	if len(res.Artists) != 1 || res.Artists[0].Name != "Alpha" {
		t.Fatalf("artist results: %+v", res.Artists)
	}
	if len(res.Tracks) == 0 {
		t.Fatal("expected track matches for alpha")
	}

	res, err = s.Search("first", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tracks) != 1 || res.Tracks[0].Title != "First" {
		t.Fatalf("track search: %+v", res.Tracks)
	}

	res, err = s.Search("", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums)+len(res.Artists)+len(res.Tracks) != 0 {
		t.Fatal("blank query should return nothing")
	}

	res, err = s.Search("%", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums)+len(res.Artists)+len(res.Tracks) != 0 {
		t.Fatalf("wildcard must be treated literally, got %+v", res)
	}
}

func TestCoverDiscovery(t *testing.T) {
	s, root := fixture(t)
	albums, err := s.Albums(SortArtist)
	if err != nil {
		t.Fatal(err)
	}
	byTitle := map[string]Album{}
	for _, a := range albums {
		byTitle[a.Title] = a
	}
	if p := s.CoverPath(byTitle["Self Titled"].FolderPath); filepath.Base(p) != "cover.jpg" {
		t.Fatalf("cover path = %q", p)
	}
	if p := s.CoverPath(byTitle["Debut"].FolderPath); filepath.Base(p) != "COVER.PNG" {
		t.Fatalf("case-insensitive cover path = %q", p)
	}
	if p := s.CoverPath(filepath.Join(root, "blank")); p != "" {
		t.Fatalf("folder without art returned %q", p)
	}
}

func TestInitials(t *testing.T) {
	cases := map[string]string{
		"Lana Del Rey":   "LD",
		"Autechre":       "AU",
		"":               "?",
		"  !!!  ":        "?",
		"2 Minutos":      "2M",
		"Los Punsetes":   "LP",
		"Ärtist Example": "ÄE",
	}
	for in, want := range cases {
		if got := Initials(in); got != want {
			t.Errorf("Initials(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDedupePreferFLAC(t *testing.T) {
	in := []Album{
		{ID: 1, Artist: "2 Minutos", Title: "Valentín Alsina", Format: "mp3", TrackCount: 15, HasCover: true},
		{ID: 2, Artist: "2 Minutos", Title: "Valentín Alsina", Format: "flac", TrackCount: 15, HasCover: false},
		{ID: 3, Artist: "Kissing Spell", Title: "Los Pajaros", Format: "mp3", TrackCount: 11},
		{ID: 4, Artist: "Kissing Spell", Title: "Los pájaros", Format: "mp3", TrackCount: 11, HasCover: true},
		{ID: 5, Artist: "Zebra", Title: "Other", Format: "mp3"},
	}
	got := DedupePreferFLAC(in)
	if len(got) != 3 {
		t.Fatalf("got %d albums, want 3: %+v", len(got), got)
	}
	wantIDs := []int64{2, 4, 5}
	for i, want := range wantIDs {
		if got[i].ID != want {
			t.Fatalf("position %d got ID %d, want %d (%+v)", i, got[i].ID, want, got)
		}
	}
}

func TestStorePreferFLACDefaultAndToggle(t *testing.T) {
	s, root := fixture(t)
	dbPath := filepath.Join(root, "library.db")
	w, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.Exec(`INSERT INTO albums (folder_path, folder_name, artist, year, title, format, file_count, has_cover)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		filepath.Join(root, "zebra-mp3"), "Zebra MP3", "Zebra", "2001", "Self Titled", "mp3", 2, 1)
	if closeErr := w.Close(); err != nil || closeErr != nil {
		t.Fatalf("insert twin: %v / %v", err, closeErr)
	}

	all, err := s.Albums(SortArtist)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("default prefer-FLAC got %d albums, want 3", len(all))
	}
	byZebra, err := s.AlbumsByArtist("Zebra")
	if err != nil || len(byZebra) != 1 || byZebra[0].Format != "flac" {
		t.Fatalf("AlbumsByArtist Zebra = %+v err=%v, want 1 flac", byZebra, err)
	}
	res, err := s.Search("Self Titled", 10)
	if err != nil || len(res.Albums) != 1 || res.Albums[0].Format != "flac" {
		t.Fatalf("Search Self Titled = %+v err=%v, want 1 flac", res.Albums, err)
	}
	single, err := s.Album(1)
	if err != nil || single.Format != "flac" {
		t.Fatalf("Album(1) = %+v err=%v", single, err)
	}

	s.SetPreferFLAC(false)
	raw, err := s.Albums(SortArtist)
	if err != nil || len(raw) != 4 {
		t.Fatalf("SetPreferFLAC(false) got %d albums err=%v, want 4", len(raw), err)
	}
}
