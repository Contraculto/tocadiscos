package ui

import (
	"testing"

	"contraculto.com/tocadiscos/internal/library"
)

func TestRecycledWidgetsClearHoverOnIdentityChange(t *testing.T) {
	cr := &coverTile{folder: "/a", hover: true}
	cr.set("/b", "Other", "Meta", "OT", nil)
	if cr.hover {
		t.Fatal("coverTile kept hover across folder recycle")
	}

	tr := &trackRow{path: "/a.mp3", hover: true}
	tr.set("01", "Other", "1:00", "/b.mp3", false)
	if tr.hover {
		t.Fatal("trackRow kept hover across track recycle")
	}

	ar := &albumRow{album: library.Album{FolderPath: "/a"}, hover: true}
	ar.set(library.Album{FolderPath: "/b"}, 0)
	if ar.hover {
		t.Fatal("albumRow kept hover across album recycle")
	}

	rr := &artistRow{artist: library.Artist{Name: "Alpha"}, hover: true}
	rr.set(library.Artist{Name: "Beta"}, 0)
	if rr.hover {
		t.Fatal("artistRow kept hover across artist recycle")
	}

	fr := &folderRow{path: "/a", hover: true}
	fr.set("b", "/b", nil)
	if fr.hover {
		t.Fatal("folderRow kept hover across folder recycle")
	}
}
