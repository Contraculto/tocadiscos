package lastfm

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

var (
	fallbackDirOnce sync.Once
	fallbackDir     string
)

// ConfigDir is the app config folder: ~/.config/tocadiscos. When no user config
// directory is available it creates a private per-process 0700 directory
// instead of a predictable path in the shared temp directory.
func ConfigDir() string {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "tocadiscos")
	}
	fallbackDirOnce.Do(func() {
		dir, err := os.MkdirTemp("", "tocadiscos-config-*")
		if err != nil {
			return
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			_ = os.RemoveAll(dir)
			return
		}
		fallbackDir = dir
	})
	return fallbackDir
}

// Config is the non-secret auth state saved to lastfm.json.
type Config struct {
	SessionKey string `json:"session_key,omitempty"`
	Username   string `json:"username,omitempty"`
}

// LoadCredentials reads the API key and secret from the process env first,
// then from <dir>/env (KEY=VALUE lines). Missing values are empty.
func LoadCredentials(dir string) (key, secret string) {
	values := map[string]string{}
	if dir != "" {
		if f, err := os.Open(filepath.Join(dir, "env")); err == nil {
			data, readErr := io.ReadAll(io.LimitReader(f, 256<<10))
			_ = f.Close()
			if readErr == nil {
				for _, line := range strings.Split(string(data), "\n") {
					line = strings.TrimSpace(line)
					if line == "" || strings.HasPrefix(line, "#") {
						continue
					}
					k, v, ok := strings.Cut(line, "=")
					if !ok {
						continue
					}
					v = strings.TrimSpace(v)
					v = strings.Trim(v, `"'`)
					values[strings.TrimSpace(k)] = v
				}
			}
		}
	}
	key = os.Getenv("LASTFM_API_KEY")
	if key == "" {
		key = values["LASTFM_API_KEY"]
	}
	secret = os.Getenv("LASTFM_API_SECRET")
	if secret == "" {
		secret = values["LASTFM_API_SECRET"]
	}
	return strings.TrimSpace(key), strings.TrimSpace(secret)
}

// LoadConfig reads the saved session state; a missing or corrupt file is "not connected".
func LoadConfig(dir string) Config {
	var cfg Config
	if dir == "" {
		return cfg
	}
	data, err := readFileLimited(filepath.Join(dir, "lastfm.json"), 1<<20)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	return cfg
}

func ensurePrivateDir(dir string) error {
	if dir == "" {
		return errors.New("config directory unavailable")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("config path %s is not a directory", dir)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid != uint32(os.Getuid()) {
		return fmt.Errorf("config directory %s is owned by another user", dir)
	}
	return os.Chmod(dir, 0o700)
}

// SaveConfig writes lastfm.json atomically with 0600 permissions inside a 0700 directory.
func SaveConfig(dir string, cfg Config) error {
	if err := ensurePrivateDir(dir); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, "lastfm-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, filepath.Join(dir, "lastfm.json")); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// PendingPath is the retry queue file in the config dir.
func PendingPath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "pending_scrobbles.json")
}

func readFileLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, limit))
}
