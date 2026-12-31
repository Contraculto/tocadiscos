package library

import (
	"math"
	"path/filepath"
	"testing"
)

func TestReadTagsFLAC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "track.flac")
	data := minimalFLAC([][2]string{
		{"TITLE", "Opening"},
		{"ARTIST", "Alpha"},
		{"ALBUMARTIST", "Alpha"},
		{"ALBUM", "Debut"},
		{"DATE", "1999-04-01"},
		{"TRACKNUMBER", "2/12"},
		{"DISCNUMBER", "1"},
		{"DISCTOTAL", "2"},
	}, 150)
	writeTestFile(t, path, data)
	info, format, err := readTags(path)
	if err != nil {
		t.Fatal(err)
	}
	if format != "flac" || info.Title != "Opening" || info.Artist != "Alpha" ||
		info.AlbumArtist != "Alpha" || info.Album != "Debut" || info.Year != "1999" ||
		info.Track != 2 || info.TrackTotal != 12 || info.Disc != 1 || info.DiscTotal != 2 {
		t.Fatalf("flac tags = %+v format=%q", info, format)
	}
	if math.Abs(info.Duration-150) > 0.01 {
		t.Fatalf("flac duration = %v, want 150", info.Duration)
	}
}

func TestReadTagsMP3(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "track.mp3")
	id3 := id3v23([][2]string{
		{"TIT2", "Song"},
		{"TPE1", "Artist"},
		{"TPE2", "Album Artist"},
		{"TALB", "Record"},
		{"TYER", "2001"},
		{"TRCK", "3/9"},
		{"TPOS", "2/2"},
	})
	writeTestFile(t, path, minimalMP3(id3, 16000))
	info, format, err := readTags(path)
	if err != nil {
		t.Fatal(err)
	}
	if format != "mp3" || info.Title != "Song" || info.Artist != "Artist" ||
		info.AlbumArtist != "Album Artist" || info.Album != "Record" || info.Year != "2001" ||
		info.Track != 3 || info.TrackTotal != 9 || info.Disc != 2 || info.DiscTotal != 2 {
		t.Fatalf("mp3 tags = %+v format=%q", info, format)
	}
	if math.Abs(info.Duration-1.0) > 0.05 {
		t.Fatalf("mp3 duration = %v, want 1.0", info.Duration)
	}

	v1 := filepath.Join(dir, "v1.mp3")
	writeTestFile(t, v1, minimalID3v1("Old Title", "Old Artist", "Old Album", "1988", 7))
	info, format, err = readTags(v1)
	if err != nil {
		t.Fatal(err)
	}
	if format != "mp3" || info.Title != "Old Title" || info.Artist != "Old Artist" ||
		info.Album != "Old Album" || info.Year != "1988" || info.Track != 7 {
		t.Fatalf("id3v1 tags = %+v format=%q", info, format)
	}
}

func TestReadTagsID3PrependedFLAC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hybrid.flac")
	id3 := id3v23([][2]string{{"TIT2", "From ID3"}})
	flac := minimalFLAC([][2]string{{"ARTIST", "From Vorbis"}}, 30)
	writeTestFile(t, path, append(id3, flac...))
	info, format, err := readTags(path)
	if err != nil {
		t.Fatal(err)
	}
	if format != "flac" || info.Title != "From ID3" || info.Artist != "From Vorbis" {
		t.Fatalf("hybrid tags = %+v format=%q", info, format)
	}
	if math.Abs(info.Duration-30) > 0.01 {
		t.Fatalf("hybrid duration = %v", info.Duration)
	}
}

func TestReadTagsMissingFile(t *testing.T) {
	if _, _, err := readTags(filepath.Join(t.TempDir(), "missing.mp3")); err == nil {
		t.Fatal("expected an error for an unreadable file")
	}
}
