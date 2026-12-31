package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var coverNames = []string{"cover.jpg", "cover.jpeg", "cover.png", "cover.webp"}

// CoverPath probes an album folder for cover art and caches the result.
func (s *Store) CoverPath(folder string) string {
	if cached, ok := s.covers.Load(folder); ok {
		return cached.(string)
	}
	path := FindCover(folder)
	s.covers.Store(folder, path)
	return path
}

// FindCover returns the first matching cover file in folder, or "".
func FindCover(folder string) string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return ""
	}
	found := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		lower := strings.ToLower(e.Name())
		for _, want := range coverNames {
			if lower == want {
				found[want] = e.Name()
			}
		}
	}
	for _, want := range coverNames {
		if name, ok := found[want]; ok {
			return filepath.Join(folder, name)
		}
	}
	return ""
}

// coverState returns the cover file path and a signature of its identity, size
// and modification time, or "" for both when no cover exists.
func coverState(folder string) (string, string) {
	path := FindCover(folder)
	if path == "" {
		return "", ""
	}
	fi, err := os.Stat(path)
	if err != nil {
		return path, path + "|unstatted"
	}
	return path, fmt.Sprintf("%s|%d|%d", path, fi.Size(), fi.ModTime().UnixNano())
}
