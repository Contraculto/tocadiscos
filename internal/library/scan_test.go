package library

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func snapshotTree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			out = append(out, "d:"+rel)
		} else {
			out = append(out, "f:"+rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func TestScanLibraryIncremental(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "Música")

	alpha := filepath.Join(root, "Alpha · 1999 · Debut")
	track := func(title string, trackNo int, secs float64) []byte {
		return minimalFLAC([][2]string{
			{"TITLE", title},
			{"ARTIST", "Alpha"},
			{"ALBUMARTIST", "Alpha"},
			{"ALBUM", "Debut"},
			{"DATE", "1999"},
			{"TRACKNUMBER", itoaTest(trackNo)},
		}, secs)
	}
	writeTestFile(t, filepath.Join(alpha, "01.flac"), track("Opening", 1, 150))
	writeTestFile(t, filepath.Join(alpha, "02.flac"), track("Second", 2, 160))
	writeTestFile(t, filepath.Join(alpha, "cover.jpg"), []byte("jpg"))

	double := filepath.Join(root, "Beta · 2002 · Double")
	discTrack := func(title string, disc, no int) []byte {
		return minimalFLAC([][2]string{
			{"TITLE", title},
			{"ARTIST", "Beta"},
			{"ALBUM", "Double"},
			{"DATE", "2002"},
			{"TRACKNUMBER", itoaTest(no)},
			{"DISCNUMBER", itoaTest(disc)},
		}, 100)
	}
	writeTestFile(t, filepath.Join(double, "CD • I •", "01.flac"), discTrack("One", 1, 1))
	writeTestFile(t, filepath.Join(double, "CD • II •", "01.flac"), discTrack("Two", 2, 1))
	writeTestFile(t, filepath.Join(root, "Untagged Folder", "only.mp3"), minimalMP3(nil, 16000))

	before := snapshotTree(t, root)
	s, err := Open(filepath.Join(dir, "data", "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	progressCalls := 0
	lastTotal := 0
	stats, err := s.Scan(root, func(done, total int, _ string) {
		progressCalls++
		lastTotal = total
		if done > total || total > 3 {
			t.Fatalf("progress %d/%d, want at most 3 total", done, total)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Albums != 3 || stats.Tracks != 5 || stats.Added != 5 || stats.Changed != 0 ||
		stats.Removed != 0 || stats.Errors != 0 {
		t.Fatalf("first scan stats = %+v", stats)
	}
	if progressCalls != 3 || lastTotal != 3 {
		t.Fatalf("progress calls = %d last total = %d, want 3/3", progressCalls, lastTotal)
	}
	after := snapshotTree(t, root)
	if len(before) != len(after) {
		t.Fatalf("scan modified collection tree: before=%v after=%v", before, after)
	}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("collection tree changed at %d: %q vs %q", i, before[i], after[i])
		}
	}

	albums, err := s.Albums(SortArtist)
	if err != nil {
		t.Fatal(err)
	}
	if len(albums) != 3 {
		t.Fatalf("albums = %d, want 3: %+v", len(albums), albums)
	}
	byTitle := map[string]Album{}
	for _, a := range albums {
		byTitle[a.Title] = a
	}
	debut := byTitle["Debut"]
	if debut.Artist != "Alpha" || debut.Year != "1999" || !debut.HasCover ||
		debut.Format != "flac" || debut.TrackCount != 2 {
		t.Fatalf("debut album = %+v", debut)
	}
	doubleAlbum := byTitle["Double"]
	if doubleAlbum.Artist != "Beta" || doubleAlbum.TrackCount != 2 || doubleAlbum.HasCover {
		t.Fatalf("double album = %+v", doubleAlbum)
	}
	if byTitle["Untagged Folder"].Artist != "Unknown Artist" || byTitle["Untagged Folder"].TrackCount != 1 {
		t.Fatalf("untagged album = %+v", byTitle["Untagged Folder"])
	}

	tracks, err := s.Tracks(debut.ID)
	if err != nil || len(tracks) != 2 {
		t.Fatalf("debut tracks = %+v err=%v", tracks, err)
	}
	if tracks[0].Title != "Opening" || tracks[0].Duration != 150 ||
		tracks[1].Title != "Second" || tracks[1].Duration != 160 {
		t.Fatalf("debut track data = %+v", tracks)
	}
	untagged, err := s.Tracks(byTitle["Untagged Folder"].ID)
	if err != nil || len(untagged) != 1 || untagged[0].Title != "only" {
		t.Fatalf("untagged tracks = %+v err=%v", untagged, err)
	}
	if s.Meta("last_scan") == "" || s.Meta("scan_root") != root {
		t.Fatalf("meta = last_scan %q scan_root %q", s.Meta("last_scan"), s.Meta("scan_root"))
	}
	res, err := s.Search("opening", 10)
	if err != nil || len(res.Tracks) != 1 {
		t.Fatalf("search opening = %+v err=%v", res, err)
	}

	stats, err = s.Scan(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Added != 0 || stats.Changed != 0 || stats.Removed != 0 || stats.Tracks != 5 {
		t.Fatalf("unchanged rescan stats = %+v", stats)
	}

	// Change one file, add one, remove one disc track.
	writeTestFile(t, filepath.Join(alpha, "01.flac"), track("Opening Live", 1, 150))
	writeTestFile(t, filepath.Join(root, "Untagged Folder", "extra.mp3"), minimalMP3(nil, 8000))
	if err := os.Remove(filepath.Join(double, "CD • II •", "01.flac")); err != nil {
		t.Fatal(err)
	}
	stats, err = s.Scan(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Added != 1 || stats.Changed != 1 || stats.Removed != 1 || stats.Tracks != 5 {
		t.Fatalf("incremental scan stats = %+v", stats)
	}
	tracks, err = s.Tracks(debut.ID)
	if err != nil || len(tracks) != 2 || tracks[0].Title != "Opening Live" {
		t.Fatalf("updated debut tracks = %+v err=%v", tracks, err)
	}
	untagged, err = s.Tracks(byTitle["Untagged Folder"].ID)
	if err != nil || len(untagged) != 2 {
		t.Fatalf("untagged tracks after add = %+v err=%v", untagged, err)
	}
}

func itoaTest(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func TestScanErrors(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.Scan(filepath.Join(dir, "missing"), nil); err == nil {
		t.Fatal("missing root should fail")
	}
	file := filepath.Join(dir, "not-a-dir")
	writeTestFile(t, file, []byte("x"))
	if _, err := s.Scan(file, nil); err == nil {
		t.Fatal("file root should fail")
	}
}

func TestDefaultDBPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	if got, want := DefaultDBPath(), filepath.Join(dir, "tocadiscos", "library.db"); got != want {
		t.Fatalf("DefaultDBPath = %q, want %q", got, want)
	}
}

func TestParseFolderAndDiscDir(t *testing.T) {
	cases := []struct {
		name, artist, year, album string
	}{
		{"Alpha · 1999 · Debut", "Alpha", "1999", "Debut"},
		{"Alpha · Other", "Alpha", "", "Other"},
		{"Beta - Record (2001)", "Beta", "2001", "Record"},
		{"Plain", "", "", "Plain"},
	}
	for _, c := range cases {
		a, y, al := parseFolder(c.name)
		if a != c.artist || y != c.year || al != c.album {
			t.Errorf("parseFolder(%q) = %q %q %q, want %q %q %q", c.name, a, y, al, c.artist, c.year, c.album)
		}
	}
	for in, want := range map[string]bool{
		"Disc 1": true, "CD2": true, "disk 3": true, "CD • I •": true, "CD • II •": true,
		"Discovery": false, "Album": false,
	} {
		if got := isDiscDir(in); got != want {
			t.Errorf("isDiscDir(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestScanWithHooksBatchesAreLive(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "Música")
	for i := 0; i < 60; i++ {
		album := filepath.Join(root, "Artist · 2001 · Album "+itoaTest(i))
		writeTestFile(t, filepath.Join(album, "01.flac"), minimalFLAC([][2]string{
			{"TITLE", "Track"},
			{"ARTIST", "Artist"},
			{"ALBUM", "Album " + itoaTest(i)},
		}, 60))
	}
	s, err := Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	batches := 0
	liveVisible := false
	stats, err := s.ScanWithHooks(root, ScanHooks{
		Progress: func(done, total int, _ string) {
			if done > total {
				t.Errorf("progress done %d > total %d", done, total)
			}
		},
		Batch: func(batch ScanBatch) {
			batches++
			if len(batch.Folders) > 0 {
				albums, _, err := s.Counts()
				if err != nil {
					t.Errorf("counts in batch: %v", err)
					return
				}
				if albums > 0 {
					liveVisible = true
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if batches < 2 {
		t.Fatalf("batches = %d, want at least 2", batches)
	}
	if !liveVisible {
		t.Fatal("batch callback did not see committed albums")
	}
	if stats.Albums != 60 || stats.Tracks != 60 || stats.Added != 60 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestScanMultipleRoots(t *testing.T) {
	dir := t.TempDir()
	rootA := filepath.Join(dir, "RootA")
	rootB := filepath.Join(dir, "RootB")
	writeTestFile(t, filepath.Join(rootA, "Alpha · 1999 · Debut", "01.flac"), minimalFLAC([][2]string{
		{"TITLE", "One"}, {"ARTIST", "Alpha"}, {"ALBUM", "Debut"},
	}, 60))
	writeTestFile(t, filepath.Join(rootB, "Beta · 2001 · Record", "01.mp3"), minimalMP3(id3v23([][2]string{
		{"TIT2", "Two"}, {"TPE1", "Beta"}, {"TALB", "Record"},
	}), 16000))
	s, err := Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	stats, err := s.ScanRoots([]string{rootA, rootB}, ScanHooks{})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Albums != 2 || stats.Tracks != 2 || stats.Added != 2 {
		t.Fatalf("multi-root stats = %+v", stats)
	}
	if got := s.Meta("scan_root"); got != rootA+"\n"+rootB {
		t.Fatalf("scan_root = %q", got)
	}
	stats, err = s.ScanRoots([]string{rootA}, ScanHooks{})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Removed != 1 || stats.Albums != 1 || stats.Tracks != 1 {
		t.Fatalf("removed-root stats = %+v", stats)
	}
	albums, _, err := s.Counts()
	if err != nil || albums != 1 {
		t.Fatalf("counts after removing root = %d err=%v", albums, err)
	}
	if err := s.ClearLibrary(); err != nil {
		t.Fatal(err)
	}
	if albums, tracks, err := s.Counts(); err != nil || albums != 0 || tracks != 0 {
		t.Fatalf("clear counts = %d/%d err=%v", albums, tracks, err)
	}
}
