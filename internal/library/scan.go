package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ScanStats reports what one scan changed.
type ScanStats struct {
	Albums  int
	Tracks  int
	Added   int
	Changed int
	Removed int
	Errors  int
}

// ScanProgress is called after each album folder is processed.
type ScanProgress func(done, total int, album string)

// ScanBatch reports the albums committed in one transaction.
type ScanBatch struct {
	Stats   ScanStats
	Folders []string
}

// ScanHooks receive live scan progress and committed batches.
type ScanHooks struct {
	Progress ScanProgress
	Batch    func(ScanBatch)
}

type existingTrack struct {
	id          int64
	albumID     int64
	fileName    string
	artist      string
	albumArtist string
	title       string
	album       string
	disc        int
	track       int
	duration    float64
	fileSize    int64
	modifiedAt  int64
}

type scanFileResult struct {
	path       string
	base       string
	size       int64
	mtime      int64
	info       tagInfo
	format     string
	err        error
	added      bool
	changed    bool
	exists     bool
	oldID      int64
	oldAlbumID int64
}

type albumJob struct {
	dir   string
	files []string
}

type albumResult struct {
	dir     string
	results []scanFileResult
}

const (
	scanBatchAlbums = 50
	scanBatchWindow = 250 * time.Millisecond
)

var errScanStopped = errors.New("scan stopped")

// Scan walks root and synchronizes the app's library database with the audio
// files it finds. Only files whose size or modification time changed are read.
// The collection folder is never modified.
func (s *Store) Scan(root string, progress ScanProgress) (ScanStats, error) {
	return s.ScanWithHooks(root, ScanHooks{Progress: progress})
}

// ScanWithHooks scans with live progress updates and batch commit callbacks.
func (s *Store) ScanWithHooks(root string, hooks ScanHooks) (ScanStats, error) {
	return s.ScanRoots([]string{root}, hooks)
}

// ScanRoots scans one or more library roots into the same database.
func (s *Store) ScanRoots(roots []string, hooks ScanHooks) (ScanStats, error) {
	return s.ScanRootsContext(context.Background(), roots, hooks)
}

type walkOutcome struct {
	rootErr      error
	subErrCount  int
	protectedDir []string
}

func normalizeRoots(roots []string) ([]string, error) {
	type candidate struct {
		abs      string
		resolved string
	}
	cands := make([]candidate, 0, len(roots))
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		abs = filepath.Clean(abs)
		fi, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("collection folder: %w", err)
		}
		if !fi.IsDir() {
			return nil, fmt.Errorf("collection path is not a directory: %s", abs)
		}
		resolved := abs
		if r, err := filepath.EvalSymlinks(abs); err == nil && r != "" {
			resolved = filepath.Clean(r)
		}
		cands = append(cands, candidate{abs: abs, resolved: resolved})
	}

	rootsAbs := make([]string, 0, len(cands))
	for i, c := range cands {
		nested := false
		for j, other := range cands {
			if i == j {
				continue
			}
			if c.resolved == other.resolved && j < i {
				nested = true
				break
			}
			if i != j && pathWithin(c.resolved, other.resolved) && (c.resolved != other.resolved || j < i) {
				nested = true
				break
			}
		}
		if !nested {
			rootsAbs = append(rootsAbs, c.abs)
		}
	}
	return rootsAbs, nil
}

// pathWithin reports whether child is inside parent (not equal to parent).
func pathWithin(child, parent string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil || rel == "." || rel == ".." {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// ScanRootsContext scans roots into the database, stopping promptly when ctx
// is cancelled. Batches already committed stay valid; an empty or nil root list
// is a safe no-op and never wipes or prunes the library. Only ClearLibrary wipes.
func (s *Store) ScanRootsContext(ctx context.Context, roots []string, hooks ScanHooks) (ScanStats, error) {
	var st ScanStats
	if err := ctx.Err(); err != nil {
		return st, err
	}
	rootsAbs, err := normalizeRoots(roots)
	if err != nil {
		return st, err
	}
	if len(rootsAbs) == 0 {
		return st, nil
	}

	existing, err := s.loadExistingTracks()
	if err != nil {
		return st, err
	}
	seen := make(map[string]bool, len(existing)+1024)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	workers := 4
	if n := runtime.NumCPU(); n < workers {
		workers = n
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan albumJob, workers*2)
	results := make(chan albumResult, 64)
	walkDoneCh := make(chan walkOutcome, 1)

	var discovered atomic.Int64
	go func() {
		defer close(jobs)
		out := walkOutcome{}
		emitted := make(map[string]bool)
		for _, rootAbs := range rootsAbs {
			if ctx.Err() != nil {
				break
			}
			err := walkAlbumDirRec(ctx, rootAbs, func(dir string, files []string) error {
				if ctx.Err() != nil {
					return errScanStopped
				}
				dir = filepath.Clean(dir)
				if emitted[dir] {
					return nil
				}
				emitted[dir] = true
				discovered.Add(1)
				select {
				case jobs <- albumJob{dir: dir, files: files}:
					return nil
				case <-ctx.Done():
					return errScanStopped
				}
			}, true, func(path string, _ error) {
				out.subErrCount++
				out.protectedDir = append(out.protectedDir, path)
			})
			if err != nil {
				if errors.Is(err, errScanStopped) || ctx.Err() != nil {
					break
				}
				out.rootErr = err
			}
		}
		walkDoneCh <- out
	}()

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case job, ok := <-jobs:
					if !ok {
						return
					}
					res := albumResult{dir: job.dir, results: scanAlbumFilesContext(ctx, job.files, existing)}
					select {
					case results <- res:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	drainAndStop := func() {
		cancel()
		for range results {
		}
	}

	var batch []albumResult
	var timer *time.Timer
	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
		}
	}
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		folders := make([]string, 0, len(batch))
		scanned := make([]string, 0, len(batch))
		for _, item := range batch {
			changed, err := s.writeAlbum(tx, item.dir, item.results, seen, &st)
			if err != nil {
				_ = tx.Rollback()
				return err
			}
			scanned = append(scanned, item.dir)
			if changed {
				folders = append(folders, item.dir)
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		for _, dir := range scanned {
			s.covers.Delete(dir)
			_, sig := coverState(dir)
			s.coverSigs.Store(dir, sig)
		}
		batch = batch[:0]
		if hooks.Batch != nil && (len(folders) > 0 || st.Added > 0 || st.Changed > 0) {
			hooks.Batch(ScanBatch{Stats: st, Folders: folders})
		}
		return nil
	}

	done := 0
	for {
		var timerC <-chan time.Time
		if timer != nil {
			timerC = timer.C
		}
		select {
		case <-ctx.Done():
			err := ctx.Err()
			stopTimer()
			drainAndStop()
			return st, err
		case res, ok := <-results:
			if !ok {
				stopTimer()
				out := <-walkDoneCh
				st.Errors += out.subErrCount
				if err := ctx.Err(); err != nil {
					return st, err
				}
				if err := flush(); err != nil {
					drainAndStop()
					return st, err
				}
				if out.rootErr != nil {
					return st, fmt.Errorf("scan library root: %w", out.rootErr)
				}
				for _, dir := range out.protectedDir {
					prefix := dir + string(os.PathSeparator)
					for p := range existing {
						if strings.HasPrefix(p, prefix) {
							seen[p] = true
						}
					}
				}
				if err := ctx.Err(); err != nil {
					return st, err
				}
				tx, err := s.db.BeginTx(ctx, nil)
				if err != nil {
					return st, err
				}
				if err := s.pruneMissing(tx, existing, seen, &st); err != nil {
					_ = tx.Rollback()
					return st, err
				}
				if err := setMetaTx(tx, "last_scan", time.Now().UTC().Format(time.RFC3339)); err != nil {
					_ = tx.Rollback()
					return st, err
				}
				if err := setMetaTx(tx, "scan_root", strings.Join(rootsAbs, "\n")); err != nil {
					_ = tx.Rollback()
					return st, err
				}
				if err := tx.Commit(); err != nil {
					return st, err
				}
				if hooks.Batch != nil {
					hooks.Batch(ScanBatch{Stats: st})
				}
				return st, nil
			}
			batch = append(batch, res)
			done++
			if hooks.Progress != nil {
				hooks.Progress(done, int(discovered.Load()), res.dir)
			}
			if timer == nil {
				timer = time.NewTimer(scanBatchWindow)
			}
			if len(batch) >= scanBatchAlbums {
				if err := flush(); err != nil {
					drainAndStop()
					return st, err
				}
				stopTimer()
			}
		case <-timerC:
			timer = nil
			if err := flush(); err != nil {
				drainAndStop()
				return st, err
			}
		}
	}
}

func isAudioFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".mp3" || ext == ".flac"
}

// walkAlbums streams album folders during a depth-first walk. An album folder
// is a directory with direct audio files, or a directory whose subdirectories
// are disc folders holding its audio.
func walkAlbums(root string, emit func(dir string, files []string) error) error {
	return walkAlbumDir(root, emit)
}

func walkAlbumDir(dir string, emit func(dir string, files []string) error) error {
	return walkAlbumDirRec(context.Background(), dir, emit, true, nil)
}

func walkAlbumDirRec(ctx context.Context, dir string, emit func(string, []string) error, isRoot bool, onErr func(string, error)) error {
	if err := ctx.Err(); err != nil {
		return errScanStopped
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if isRoot {
			return err
		}
		if onErr != nil {
			onErr(dir, err)
		}
		return nil
	}
	var directAudio, discDirs, otherDirs []string
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			if isDiscDir(e.Name()) {
				discDirs = append(discDirs, p)
			} else {
				otherDirs = append(otherDirs, p)
			}
		} else if isAudioFile(p) {
			directAudio = append(directAudio, p)
		}
	}
	if len(directAudio) > 0 || len(discDirs) > 0 {
		files := append([]string{}, directAudio...)
		for _, d := range discDirs {
			files = append(files, collectAudio(d)...)
		}
		if len(files) > 0 {
			sort.Strings(files)
			if err := emit(dir, files); err != nil {
				return err
			}
		}
		for _, d := range otherDirs {
			if err := walkAlbumDirRec(ctx, d, emit, false, onErr); err != nil {
				return err
			}
		}
		return nil
	}
	for _, d := range otherDirs {
		if err := walkAlbumDirRec(ctx, d, emit, false, onErr); err != nil {
			return err
		}
	}
	return nil
}

func collectAudio(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if isAudioFile(path) {
			out = append(out, path)
		}
		return nil
	})
	return out
}

// ClearLibrary removes every indexed album and track from the database.
func (s *Store) ClearLibrary() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM tracks`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM albums`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM meta WHERE key IN ('last_scan', 'scan_root')`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.covers.Range(func(key, _ any) bool {
		s.covers.Delete(key)
		return true
	})
	s.coverSigs.Range(func(key, _ any) bool {
		s.coverSigs.Delete(key)
		return true
	})
	return nil
}

func (s *Store) loadExistingTracks() (map[string]existingTrack, error) {
	rows, err := s.db.Query(`
		SELECT id, album_id, file_path, COALESCE(file_name, ''),
			COALESCE(artist, ''), COALESCE(album_artist, ''),
			COALESCE(title, ''), COALESCE(album, ''),
			COALESCE(disc, 0), COALESCE(track, 0), COALESCE(duration, 0),
			COALESCE(file_size, 0), COALESCE(modified_at, 0)
		FROM tracks`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]existingTrack{}
	for rows.Next() {
		var t existingTrack
		var path string
		if err := rows.Scan(&t.id, &t.albumID, &path, &t.fileName,
			&t.artist, &t.albumArtist, &t.title, &t.album,
			&t.disc, &t.track, &t.duration, &t.fileSize, &t.modifiedAt); err != nil {
			return nil, err
		}
		out[path] = t
	}
	return out, rows.Err()
}

func scanAlbumFiles(files []string, existing map[string]existingTrack) []scanFileResult {
	return scanAlbumFilesContext(context.Background(), files, existing)
}

func scanAlbumFilesContext(ctx context.Context, files []string, existing map[string]existingTrack) []scanFileResult {
	results := make([]scanFileResult, len(files))
	for i, path := range files {
		if ctx.Err() != nil {
			return results[:i]
		}
		results[i] = scanOneFile(path, existing)
	}
	return results
}

func scanOneFile(path string, existing map[string]existingTrack) scanFileResult {
	r := scanFileResult{path: path, base: filepath.Base(path)}
	old, ok := existing[path]
	r.exists = ok
	if ok {
		r.oldID = old.id
		r.oldAlbumID = old.albumID
	}
	fi, err := os.Stat(path)
	if err != nil {
		r.err = err
		return r
	}
	r.size = fi.Size()
	r.mtime = fi.ModTime().Unix()
	if ok && old.fileSize == r.size && old.modifiedAt == r.mtime {
		r.info = tagInfo{
			Artist:      old.artist,
			AlbumArtist: old.albumArtist,
			Album:       old.album,
			Title:       old.title,
			Track:       old.track,
			Disc:        old.disc,
			Duration:    old.duration,
		}
		r.format = strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
		return r
	}
	info, format, err := readTags(path)
	if err != nil {
		r.err = err
		return r
	}
	if info.Duration == 0 && ok {
		info.Duration = old.duration
	}
	r.info = info
	r.format = format
	if r.format == "" {
		r.format = strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	}
	if ok {
		r.changed = true
	} else {
		r.added = true
	}
	return r
}

func (s *Store) writeAlbum(tx *sql.Tx, dir string, results []scanFileResult, seen map[string]bool, st *ScanStats) (bool, error) {
	valid := make([]scanFileResult, 0, len(results))
	for _, r := range results {
		if r.err != nil {
			st.Errors++
			if r.exists {
				// Keep the indexed row when a stat/read fails transiently.
				seen[r.path] = true
			}
			continue
		}
		valid = append(valid, r)
		seen[r.path] = true
	}

	var albumID int64
	err := tx.QueryRow(`SELECT id FROM albums WHERE folder_path = ?`, dir).Scan(&albumID)
	if errors.Is(err, sql.ErrNoRows) {
		if _, insErr := tx.Exec(`INSERT INTO albums (folder_path, folder_name, format, created_at)
			VALUES (?, ?, ?, datetime('now'))
			ON CONFLICT(folder_path) DO NOTHING`, dir, filepath.Base(dir), pickFormat(valid)); insErr != nil {
			return false, insErr
		}
		err = tx.QueryRow(`SELECT id FROM albums WHERE folder_path = ?`, dir).Scan(&albumID)
	}
	if err != nil {
		return false, err
	}

	changed := false
	for _, r := range valid {
		if r.exists && !r.changed && r.oldAlbumID == albumID {
			// Unchanged row already belongs to this album.
			continue
		}
		_, err = tx.Exec(`INSERT INTO tracks (album_id, file_path, file_name, artist, album_artist,
			title, album, disc, track, duration, file_size, modified_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(file_path) DO UPDATE SET
				album_id = excluded.album_id, file_name = excluded.file_name,
				artist = excluded.artist, album_artist = excluded.album_artist,
				title = excluded.title, album = excluded.album, disc = excluded.disc,
				track = excluded.track, duration = excluded.duration,
				file_size = excluded.file_size, modified_at = excluded.modified_at`,
			albumID, r.path, r.base, r.info.Artist, r.info.AlbumArtist,
			r.info.Title, r.info.Album, r.info.Disc, r.info.Track,
			r.info.Duration, r.size, r.mtime)
		if err != nil {
			return false, err
		}
		if r.added {
			st.Added++
		}
		if r.changed {
			st.Changed++
		}
		changed = true
	}

	var oldYear string
	oldHasCover := 0
	_ = tx.QueryRow(`SELECT COALESCE(year, ''), COALESCE(has_cover, 0) FROM albums WHERE id = ?`, albumID).Scan(&oldYear, &oldHasCover)
	artist, year, title := summarizeAlbum(dir, valid)
	if year == "" {
		year = oldYear
	}
	format := pickFormat(valid)
	coverPath, sig := coverState(dir)
	hasCover := 0
	if coverPath != "" {
		hasCover = 1
	}
	if hasCover != oldHasCover {
		changed = true
	}
	if prev, ok := s.coverSigs.Load(dir); ok && prev.(string) != sig {
		changed = true
	}
	if _, err := tx.Exec(`UPDATE albums SET folder_name = ?, artist = ?, year = ?, title = ?,
		format = ?, file_count = ?, has_cover = ? WHERE id = ?`,
		filepath.Base(dir), artist, year, title, format, len(valid), hasCover, albumID); err != nil {
		return false, err
	}
	st.Albums++
	st.Tracks += len(valid)
	return changed, nil
}

func summarizeAlbum(dir string, results []scanFileResult) (artist, year, title string) {
	var artists, albumArtists, albums, years []string
	for _, r := range results {
		if r.info.Artist != "" {
			artists = append(artists, r.info.Artist)
		}
		if r.info.AlbumArtist != "" {
			albumArtists = append(albumArtists, r.info.AlbumArtist)
		}
		if r.info.Album != "" {
			albums = append(albums, r.info.Album)
		}
		if r.info.Year != "" {
			years = append(years, r.info.Year)
		}
	}
	artist = majority(albumArtists)
	if artist == "" {
		artist = majority(artists)
	}
	title = majority(albums)
	year = majority(years)
	fa, fy, ft := parseFolder(filepath.Base(dir))
	if artist == "" {
		artist = fa
	}
	if title == "" {
		title = ft
	}
	if title == "" {
		title = filepath.Base(dir)
	}
	if year == "" {
		year = fy
	}
	return artist, year, title
}

func pickFormat(results []scanFileResult) string {
	counts := map[string]int{}
	for _, r := range results {
		if r.format != "" {
			counts[r.format]++
		}
	}
	best := ""
	bestN := 0
	for _, name := range []string{"flac", "mp3"} {
		if counts[name] > bestN {
			best, bestN = name, counts[name]
		}
	}
	if best == "" {
		return "mp3"
	}
	return best
}

func (s *Store) pruneMissing(tx *sql.Tx, existing map[string]existingTrack, seen map[string]bool, st *ScanStats) error {
	for path, old := range existing {
		if seen[path] {
			continue
		}
		if _, err := tx.Exec(`DELETE FROM tracks WHERE id = ?`, old.id); err != nil {
			return err
		}
		st.Removed++
	}
	if _, err := tx.Exec(`DELETE FROM albums WHERE id NOT IN (SELECT DISTINCT album_id FROM tracks)`); err != nil {
		return err
	}
	return nil
}

func setMetaTx(tx *sql.Tx, key, value string) error {
	_, err := tx.Exec(`INSERT INTO meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// Meta reads one scanner metadata value.
func (s *Store) Meta(key string) string {
	var value string
	if err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&value); err != nil {
		return ""
	}
	return value
}

func isDiscDir(name string) bool {
	s := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{"disc", "disk", "cd"} {
		if strings.HasPrefix(s, prefix) {
			rest := strings.TrimSpace(strings.Trim(s[len(prefix):], " _-.•·*"))
			if rest == "" || allDigits(rest) || isRoman(rest) || (len(rest) == 1 && rest[0] >= 'a' && rest[0] <= 'z') {
				return true
			}
		}
	}
	return false
}

func isRoman(s string) bool {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("IVXLCDM", r) {
			return false
		}
	}
	return true
}

func parseFolder(name string) (artist, year, album string) {
	if strings.Contains(name, "·") {
		parts := strings.Split(name, "·")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		switch {
		case len(parts) >= 3:
			return parts[0], parts[1], strings.Join(parts[2:], " · ")
		case len(parts) == 2:
			if isYear(parts[1]) {
				return parts[0], parts[1], ""
			}
			return parts[0], "", parts[1]
		}
	}
	if y := folderYear(name); y != "" {
		clean := strings.ReplaceAll(name, "("+y+")", " ")
		clean = strings.ReplaceAll(clean, y, " ")
		if parts := dashParts(clean); len(parts) >= 2 {
			return parts[0], y, strings.Join(parts[1:], " - ")
		}
	}
	if a, al, ok := strings.Cut(name, " - "); ok {
		a = strings.TrimSpace(a)
		if isYear(a) {
			return "", a, strings.TrimSpace(al)
		}
		return a, "", strings.TrimSpace(al)
	}
	return "", "", strings.TrimSpace(name)
}

func dashParts(s string) []string {
	var out []string
	for _, p := range strings.Split(s, " - ") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func folderYear(name string) string {
	for i := 0; i+4 <= len(name); i++ {
		chunk := name[i : i+4]
		if (strings.HasPrefix(chunk, "19") || strings.HasPrefix(chunk, "20")) && allDigits(chunk) {
			if i > 0 && isDigit(name[i-1]) {
				continue
			}
			if i+4 < len(name) && isDigit(name[i+4]) {
				continue
			}
			return chunk
		}
	}
	return ""
}

func isYear(s string) bool {
	return len(s) == 4 && allDigits(s) && (strings.HasPrefix(s, "19") || strings.HasPrefix(s, "20"))
}

func allDigits(s string) bool {
	for _, c := range s {
		if !isDigit(byte(c)) {
			return false
		}
	}
	return true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func majority(vals []string) string {
	counts := map[string]int{}
	best, bestN := "", 0
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		counts[v]++
		if counts[v] > bestN || (counts[v] == bestN && v < best) {
			best, bestN = v, counts[v]
		}
	}
	return best
}
