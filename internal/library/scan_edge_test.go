package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func flacWith(tags ...[2]string) []byte {
	return minimalFLAC(tags, 60)
}

func openTempStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "data", "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestScanRootsOverlappingDuplicateAndSymlinkRoots(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "music")
	nested := filepath.Join(root, "albums")
	writeTestFile(t, filepath.Join(root, "Alpha · 2001 · One", "01.flac"), flacWith(
		[2]string{"TITLE", "One"}, [2]string{"ARTIST", "Alpha"}, [2]string{"ALBUM", "One"}))
	writeTestFile(t, filepath.Join(nested, "Beta · 2002 · Two", "01.flac"), flacWith(
		[2]string{"TITLE", "Two"}, [2]string{"ARTIST", "Beta"}, [2]string{"ALBUM", "Two"}))

	link := filepath.Join(base, "music-link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}

	s := openTempStore(t)
	roots := []string{root, nested, root + string(os.PathSeparator), "  ", link, nested}
	stats, err := s.ScanRoots(roots, ScanHooks{})
	if err != nil {
		t.Fatalf("overlapping roots scan failed: %v", err)
	}
	if stats.Albums != 2 || stats.Added != 2 || stats.Tracks != 2 {
		t.Fatalf("overlapping roots stats = %+v, want 2 albums/2 tracks", stats)
	}
	if got := s.Meta("scan_root"); got != root {
		t.Fatalf("scan_root meta = %q, want just parent root %q", got, root)
	}

	stats, err = s.ScanRoots([]string{nested, root}, ScanHooks{})
	if err != nil {
		t.Fatalf("second overlapping scan failed: %v", err)
	}
	if stats.Added != 0 || stats.Changed != 0 || stats.Removed != 0 {
		t.Fatalf("second overlapping scan changed data: %+v", stats)
	}
	albums, tracks, err := s.Counts()
	if err != nil || albums != 2 || tracks != 2 {
		t.Fatalf("counts after overlapping rescan = %d/%d err=%v", albums, tracks, err)
	}
}

func TestScanMultiDiscWithExtrasNotSplitOrEmitted(t *testing.T) {
	base := t.TempDir()
	albumDir := filepath.Join(base, "Beta · 2002 · Two CD")
	writeTestFile(t, filepath.Join(albumDir, "CD1", "01.flac"), minimalFLAC([][2]string{
		{"TITLE", "One"}, {"ARTIST", "Beta"}, {"ALBUM", "Two CD"}, {"DISCNUMBER", "1"},
	}, 90))
	writeTestFile(t, filepath.Join(albumDir, "CD2", "01.flac"), minimalFLAC([][2]string{
		{"TITLE", "Two"}, {"ARTIST", "Beta"}, {"ALBUM", "Two CD"}, {"DISCNUMBER", "2"},
	}, 80))
	writeTestFile(t, filepath.Join(albumDir, "Extras", "booklet.pdf"), []byte("%PDF-1.4"))
	writeTestFile(t, filepath.Join(albumDir, "Extras", "artwork.txt"), []byte("notes"))

	s := openTempStore(t)
	stats, err := s.Scan(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Albums != 1 || stats.Tracks != 2 {
		t.Fatalf("multi-disc with Extras stats = %+v, want 1 album / 2 tracks", stats)
	}
	albums, err := s.Albums(SortArtist)
	if err != nil || len(albums) != 1 {
		t.Fatalf("albums = %+v err=%v", albums, err)
	}
	if albums[0].FolderPath != albumDir || albums[0].Title != "Two CD" || albums[0].TrackCount != 2 {
		t.Fatalf("merged album = %+v", albums[0])
	}
	tracks, err := s.Tracks(albums[0].ID)
	if err != nil || len(tracks) != 2 || tracks[0].Disc != 1 || tracks[1].Disc != 2 {
		t.Fatalf("multi-disc tracks = %+v err=%v", tracks, err)
	}
}

func TestScanUnreadableSubfolderContinuesOtherRootsAndSkipsPruneForIt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root bypasses directory permissions")
	}
	base := t.TempDir()
	rootA := filepath.Join(base, "A")
	rootB := filepath.Join(base, "B")
	lockedDir := filepath.Join(rootA, "Locked Album")
	goodA := filepath.Join(rootA, "Alpha · 2001 · GoodA")
	goodB := filepath.Join(rootB, "Beta · 2002 · GoodB")
	writeTestFile(t, filepath.Join(lockedDir, "01.flac"), minimalFLAC([][2]string{
		{"TITLE", "Locked"}, {"ARTIST", "Gamma"}, {"ALBUM", "Locked Album"}}, 30))
	writeTestFile(t, filepath.Join(goodA, "01.flac"), flacWith([2]string{"ALBUM", "GoodA"}, [2]string{"ARTIST", "Alpha"}))
	writeTestFile(t, filepath.Join(goodB, "01.flac"), flacWith([2]string{"ALBUM", "GoodB"}, [2]string{"ARTIST", "Beta"}))

	s := openTempStore(t)
	if _, err := s.ScanRoots([]string{rootA, rootB}, ScanHooks{}); err != nil {
		t.Fatal(err)
	}

	// Add a new album to root B, then make one subfolder of root A unreadable.
	newB := filepath.Join(rootB, "Delta · 2003 · NewB")
	writeTestFile(t, filepath.Join(newB, "01.flac"), flacWith([2]string{"ALBUM", "NewB"}, [2]string{"ARTIST", "Delta"}))
	if err := os.Chmod(lockedDir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(lockedDir, 0o755) })

	stats, err := s.ScanRoots([]string{rootA, rootB}, ScanHooks{})
	if err != nil {
		t.Fatalf("unreadable subfolder must not fail the whole scan: %v", err)
	}
	if stats.Errors == 0 {
		t.Fatalf("unreadable subfolder not counted in stats: %+v", stats)
	}
	albums, err := s.Albums(SortArtist)
	if err != nil {
		t.Fatal(err)
	}
	foundNewB := false
	lockedTracksKept := false
	for _, a := range albums {
		if a.Title == "NewB" {
			foundNewB = true
		}
		if a.Title == "Locked Album" {
			lockedTracksKept = a.TrackCount >= 1
		}
	}
	if !foundNewB {
		t.Fatalf("root B new album was skipped after unreadable subfolder: %+v", albums)
	}
	if !lockedTracksKept {
		t.Fatalf("tracks under unreadable subfolder were pruned: %+v", albums)
	}
}

func TestScanUnreadableRootSkipsPruneAndReturnsError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root bypasses directory permissions")
	}
	base := t.TempDir()
	root := filepath.Join(base, "root")
	writeTestFile(t, filepath.Join(root, "Alpha · 2001 · Rec", "01.flac"), flacWith([2]string{"ALBUM", "Rec"}))
	writeTestFile(t, filepath.Join(root, "Alpha · 2001 · Rec", "02.flac"), flacWith([2]string{"ALBUM", "Rec"}))
	s := openTempStore(t)
	if _, err := s.Scan(root, nil); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(root, "Alpha · 2001 · Rec", "02.flac")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })

	stats, err := s.ScanRoots([]string{root}, ScanHooks{})
	if err == nil {
		t.Fatal("unreadable root should return a root-level error")
	}
	if stats.Removed != 0 {
		t.Fatalf("root-level error pruned tracks: %+v", stats)
	}
	_, tracks, cErr := s.Counts()
	if cErr != nil || tracks != 2 {
		t.Fatalf("tracks after unreadable root = %d, want 2 preserved (err=%v)", tracks, cErr)
	}
}

func TestScanTransientStatErrorProtectsExistingRow(t *testing.T) {
	s := openTempStore(t)
	root := t.TempDir()
	albumDir := filepath.Join(root, "Alpha · 2001 · Rec")
	p1 := filepath.Join(albumDir, "01.flac")
	writeTestFile(t, p1, flacWith([2]string{"ALBUM", "Rec"}))
	if _, err := s.Scan(root, nil); err != nil {
		t.Fatal(err)
	}

	existing, err := s.loadExistingTracks()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var st ScanStats
	// Simulate a transient stat failure on the existing track: writeAlbum must mark it seen.
	changed, err := s.writeAlbum(tx, albumDir, []scanFileResult{{
		path: p1, base: "01.flac", exists: true, oldID: existing[p1].id, oldAlbumID: existing[p1].albumID,
		err: errors.New("transient stat failure"),
	}}, seen, &st)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("transient stat error marked album content changed")
	}
	if !seen[p1] || st.Errors != 1 {
		t.Fatalf("seen[p1]=%v st.Errors=%d, want seen=true and Errors=1", seen[p1], st.Errors)
	}
	if err := s.pruneMissing(tx, existing, seen, &st); err != nil {
		t.Fatal(err)
	}
	if st.Removed != 0 {
		t.Fatalf("pruneMissing deleted track despite seen mark: %+v", st)
	}
}

func TestScanRootsEmptyRootsNeverWipesLibrary(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "Alpha · 2001 · Rec", "01.flac"), flacWith([2]string{"ALBUM", "Rec"}))
	s := openTempStore(t)
	if _, err := s.Scan(root, nil); err != nil {
		t.Fatal(err)
	}
	for _, empty := range [][]string{nil, {}, {"", "  "}} {
		if _, err := s.ScanRoots(empty, ScanHooks{}); err != nil {
			t.Fatalf("ScanRoots(%v) error: %v", empty, err)
		}
		albums, tracks, err := s.Counts()
		if err != nil || albums != 1 || tracks != 1 {
			t.Fatalf("ScanRoots(%v) wiped library: %d/%d err=%v", empty, albums, tracks, err)
		}
	}
	if err := s.ClearLibrary(); err != nil {
		t.Fatal(err)
	}
	if albums, tracks, err := s.Counts(); err != nil || albums != 0 || tracks != 0 {
		t.Fatalf("ClearLibrary counts = %d/%d err=%v", albums, tracks, err)
	}
}

func TestScanRootsContextCancellation(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "music")
	for i := 0; i < 80; i++ {
		album := filepath.Join(root, "Artist · 2001 · Album "+itoaTest(i))
		writeTestFile(t, filepath.Join(album, "01.flac"), minimalFLAC([][2]string{
			{"TITLE", "T"}, {"ARTIST", "Artist"}, {"ALBUM", "Album " + itoaTest(i)},
		}, 30))
	}
	s := openTempStore(t)

	// Pre-cancelled context returns promptly and does not prune.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.ScanRootsContext(ctx, []string{root}, ScanHooks{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-cancelled scan error = %v, want context.Canceled", err)
	}

	// Mid-scan cancellation stops promptly and leaves DB usable and consistent.
	midCtx, midCancel := context.WithCancel(context.Background())
	doneCh := make(chan error, 1)
	go func() {
		_, err := s.ScanRootsContext(midCtx, []string{root}, ScanHooks{
			Progress: func(done, _ int, _ string) {
				if done == 2 {
					midCancel()
				}
			},
		})
		doneCh <- err
	}()
	select {
	case err := <-doneCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("mid-scan cancellation error = %v, want context.Canceled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancelled scan did not return promptly")
	}
	if _, err := s.Albums(SortArtist); err != nil {
		t.Fatalf("DB unusable after cancellation: %v", err)
	}

	// Full rescan afterwards succeeds cleanly.
	stats, err := s.Scan(root, nil)
	if err != nil || stats.Albums != 80 {
		t.Fatalf("post-cancel full scan stats=%+v err=%v", stats, err)
	}
}

func TestPreferFLACConcurrentAccessRace(t *testing.T) {
	s, _ := fixture(t)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			for n := 0; n < 50; n++ {
				s.SetPreferFLAC(n%2 == 0)
			}
		}(i)
		go func() {
			defer wg.Done()
			for n := 0; n < 30; n++ {
				_, _ = s.Albums(SortArtist)
				_, _ = s.Artists()
				_, _ = s.AlbumsByArtist("Zebra")
				_, _, _ = s.Counts()
				_, _ = s.Search("Zebra", 5)
			}
		}()
	}
	wg.Wait()
}

func TestCoverCacheAndBatchFoldersInvalidatedOnCoverChange(t *testing.T) {
	base := t.TempDir()
	albumDir := filepath.Join(base, "Alpha · 2001 · Rec")
	writeTestFile(t, filepath.Join(albumDir, "01.flac"), flacWith([2]string{"ALBUM", "Rec"}, [2]string{"ARTIST", "Alpha"}))
	s := openTempStore(t)
	if _, err := s.Scan(base, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.CoverPath(albumDir); got != "" {
		t.Fatalf("expected no cover initially, got %q", got)
	}

	// Add cover: next scan must report the folder in batch.Folders and clear negative cache.
	coverJPG := filepath.Join(albumDir, "cover.jpg")
	writeTestFile(t, coverJPG, []byte("first-image"))
	var batchFolders []string
	collect := ScanHooks{Batch: func(b ScanBatch) {
		batchFolders = append(batchFolders, b.Folders...)
	}}
	if _, err := s.ScanWithHooks(base, collect); err != nil {
		t.Fatal(err)
	}
	if !containsStr(batchFolders, albumDir) {
		t.Fatalf("batch.Folders did not include album after cover added: %v", batchFolders)
	}
	if got := s.CoverPath(albumDir); got != coverJPG {
		t.Fatalf("CoverPath after adding cover = %q, want %q", got, coverJPG)
	}

	// Replace cover art with new mtime/size: CoverPath cache and batch folders refresh.
	batchFolders = nil
	if err := os.WriteFile(coverJPG, []byte("second-image-larger"), 0o644); err != nil {
		t.Fatal(err)
	}
	newTime := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(coverJPG, newTime, newTime); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ScanWithHooks(base, collect); err != nil {
		t.Fatal(err)
	}
	if !containsStr(batchFolders, albumDir) {
		t.Fatalf("batch.Folders missing album after cover replacement: %v", batchFolders)
	}

	// Replace cover file type: cached old filename must not stick.
	batchFolders = nil
	if err := os.Remove(coverJPG); err != nil {
		t.Fatal(err)
	}
	coverPNG := filepath.Join(albumDir, "cover.png")
	writeTestFile(t, coverPNG, []byte("png-image"))
	if _, err := s.ScanWithHooks(base, collect); err != nil {
		t.Fatal(err)
	}
	if got := s.CoverPath(albumDir); got != coverPNG {
		t.Fatalf("CoverPath after switching cover.jpg to cover.png = %q, want %q", got, coverPNG)
	}
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestArtistsCaseInsensitiveCountsAndSearchDedupeLimit(t *testing.T) {
	s := openTempStore(t)
	rows := []struct {
		folder, name, artist, year, title, format string
		cover, tracks                             int
	}{
		{"/m/a1", "A1", "Alpha", "2001", "Record", "mp3", 1, 10},
		{"/m/a2", "A2", "ALPHA", "2001", "Record", "flac", 0, 10},
		{"/m/a3", "A3", "alpha", "2002", "Other", "flac", 1, 5},
		{"/m/b1", "B1", "Beta", "1990", "Blue", "mp3", 1, 8},
		{"/m/e1", "E1", "Élodie", "2010", "Un", "flac", 1, 4},
		{"/m/e2", "E2", "ÉLODIE", "2012", "Deux", "flac", 1, 6},
	}
	for _, r := range rows {
		res, err := s.db.Exec(`INSERT INTO albums (folder_path, folder_name, artist, year, title, format, file_count, has_cover)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, r.folder, r.name, r.artist, r.year, r.title, r.format, r.tracks, r.cover)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		for n := 0; n < r.tracks; n++ {
			_, err := s.db.Exec(`INSERT INTO tracks (album_id, file_path, file_name) VALUES (?, ?, ?)`,
				id, filepath.Join(r.folder, itoaTest(n)+filepath.Ext(r.format)), "t"+itoaTest(n))
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	artists, err := s.Artists()
	if err != nil {
		t.Fatal(err)
	}
	if len(artists) != 3 {
		t.Fatalf("Artists returned %d entries, want 3 case-insensitive groups: %+v", len(artists), artists)
	}
	alpha := artists[0]
	if strings.ToLower(alpha.Name) != "alpha" {
		t.Fatalf("first artist = %+v, want alpha group", alpha)
	}
	if alpha.AlbumCount != 2 {
		t.Fatalf("Alpha AlbumCount = %d, want 2 deduped albums", alpha.AlbumCount)
	}
	artistAlbums, err := s.AlbumsByArtist(alpha.Name)
	if err != nil || len(artistAlbums) != alpha.AlbumCount {
		t.Fatalf("AlbumsByArtist(%q) = %d err=%v, want %d matching Artists count", alpha.Name, len(artistAlbums), err, alpha.AlbumCount)
	}
	if rawCaseAlbums, err := s.AlbumsByArtist("ALPHA"); err != nil || len(rawCaseAlbums) != 2 {
		t.Fatalf("AlbumsByArtist case variant = %d err=%v", len(rawCaseAlbums), err)
	}
	for _, ar := range artists {
		byAr, err := s.AlbumsByArtist(ar.Name)
		if err != nil || len(byAr) != ar.AlbumCount {
			t.Fatalf("artist %q count %d != AlbumsByArtist %d (err=%v)", ar.Name, ar.AlbumCount, len(byAr), err)
		}
	}

	shelf, err := s.Albums(SortArtist)
	if err != nil {
		t.Fatal(err)
	}
	countAlbums, countTracks, err := s.Counts()
	if err != nil || countAlbums != len(shelf) || countAlbums != 5 || countTracks != 43 {
		t.Fatalf("Counts = %d/%d err=%v, want 5/43 (shelf %d)", countAlbums, countTracks, err, len(shelf))
	}

	// Search dedupes before limit: "Record" mp3+flac pair must not hide "Other" at limit 2.
	res, err := s.Search("Alpha", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 2 {
		t.Fatalf("Search limit 2 returned %d albums after dedupe, want 2: %+v", len(res.Albums), res.Albums)
	}
	titles := map[string]string{}
	for _, a := range res.Albums {
		titles[a.Title] = a.Format
	}
	if titles["Record"] != "flac" {
		t.Fatalf("deduped search Record kept format %q, want flac (all: %v)", titles["Record"], titles)
	}
	if _, ok := titles["Other"]; !ok {
		t.Fatalf("Search limit 2 missed distinct album after duplicate pair: %v", titles)
	}

	// PreferFLAC off: raw counts and per-artist raw counts agree too.
	s.SetPreferFLAC(false)
	countAlbums, _, _ = s.Counts()
	artistsOff, _ := s.Artists()
	albumsOff, _ := s.AlbumsByArtist(alpha.Name)
	if countAlbums != 6 || artistsOff[0].AlbumCount != 3 || len(albumsOff) != 3 {
		t.Fatalf("preferFLAC off counts: total=%d artist=%d byArtist=%d, want 6/3/3", countAlbums, artistsOff[0].AlbumCount, len(albumsOff))
	}
}

func TestDBDirectoryPermissionsAndFallbackAndSafeDSN(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_DATA_HOME", xdg)
	appDir := filepath.Join(xdg, "tocadiscos")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := Open(DefaultDBPath())
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	fi, err := os.Stat(appDir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Fatalf("default app dir mode = %o, want 700", fi.Mode().Perm())
	}

	// Custom user-chosen -db parent keeps its own permissions.
	customDir := filepath.Join(t.TempDir(), "custom")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(customDir, 0o755); err != nil {
		t.Fatal(err)
	}
	s, err = Open(filepath.Join(customDir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	fi, _ = os.Stat(customDir)
	if fi.Mode().Perm() != 0o755 {
		t.Fatalf("custom db parent mode changed to %o, want 755", fi.Mode().Perm())
	}

	// Paths with spaces, ? and # encode safely in the SQLite DSN.
	specialPath := filepath.Join(t.TempDir(), "weird dir ?#%", "my library.db")
	s, err = Open(specialPath)
	if err != nil {
		t.Fatalf("Open with special chars path: %v", err)
	}
	if _, err := s.Albums(SortArtist); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if _, err := os.Stat(specialPath); err != nil {
		t.Fatalf("special path db not created at expected path: %v", err)
	}

	// Fallback when neither XDG_DATA_HOME nor HOME is available: private 0700 dir, stable in-process.
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "")
	p1 := DefaultDBPath()
	p2 := DefaultDBPath()
	if p1 != p2 {
		t.Fatalf("fallback DefaultDBPath changed between calls: %q vs %q", p1, p2)
	}
	if p1 == filepath.Join(os.TempDir(), "tocadiscos", "library.db") ||
		!strings.HasPrefix(filepath.Base(filepath.Dir(p1)), "tocadiscos-data-") {
		t.Fatalf("fallback still uses shared predictable temp dir: %q", p1)
	}
	pfi, err := os.Stat(filepath.Dir(p1))
	if err != nil || pfi.Mode().Perm() != 0o700 {
		t.Fatalf("fallback dir mode/err = %v / %v, want 0700", pfi, err)
	}
}

func TestWalkerAndScanFileWrappers(t *testing.T) {
	base := t.TempDir()
	d1 := filepath.Join(base, "Alpha · 2001 · One")
	writeTestFile(t, filepath.Join(d1, "01.flac"), minimalFLAC([][2]string{{"TITLE", "Song"}, {"ARTIST", "Alpha"}}, 42))
	var dirs []string
	if err := walkAlbums(base, func(dir string, files []string) error {
		dirs = append(dirs, dir)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := walkAlbumDir(base, func(dir string, _ []string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 1 || dirs[0] != d1 {
		t.Fatalf("walkAlbums emitted %v, want [%s]", dirs, d1)
	}
	existing := map[string]existingTrack{}
	res := scanAlbumFiles([]string{filepath.Join(d1, "01.flac")}, existing)
	if len(res) != 1 || res[0].err != nil || res[0].info.Title != "Song" {
		t.Fatalf("scanAlbumFiles = %+v", res)
	}
}
