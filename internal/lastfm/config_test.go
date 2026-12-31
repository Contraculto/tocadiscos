package lastfm

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLoadCredentialsEnvFileAndProcessEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	if err := os.WriteFile(filepath.Join(dir, "env"), []byte("# comment\nLASTFM_API_KEY=filekey\nLASTFM_API_SECRET='filesecret'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	key, secret := LoadCredentials(dir)
	if key != "filekey" || secret != "filesecret" {
		t.Fatalf("credentials = %q %q", key, secret)
	}
	t.Setenv("LASTFM_API_KEY", "envkey")
	key, _ = LoadCredentials(dir)
	if key != "envkey" {
		t.Fatalf("process env should win, got %q", key)
	}
}

func TestConfigRoundTripAndPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tocadiscos")
	if err := SaveConfig(dir, Config{SessionKey: "sess", Username: "rod"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "lastfm.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	cfg := LoadConfig(dir)
	if cfg.SessionKey != "sess" || cfg.Username != "rod" {
		t.Fatalf("config = %+v", cfg)
	}
	if cfg := LoadConfig(filepath.Join(t.TempDir(), "missing")); cfg.SessionKey != "" {
		t.Fatalf("missing config = %+v", cfg)
	}
	infoDir, err := os.Stat(dir)
	if err != nil || infoDir.Mode().Perm() != 0o700 {
		t.Fatalf("config dir mode = %v, %v", infoDir, err)
	}
}

func TestConfigDirFallbackIsPrivatePerProcess(t *testing.T) {
	if os.Getenv("TOCA_CONFIG_FALLBACK_CHILD") == "1" {
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", "")
		dir := ConfigDir()
		if dir == "" || dir == filepath.Join(os.TempDir(), "tocadiscos") {
			t.Fatalf("unsafe fallback dir %q", dir)
		}
		if dir != ConfigDir() {
			t.Fatalf("fallback dir changed between calls: %q vs %q", dir, ConfigDir())
		}
		info, err := os.Stat(dir)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("fallback dir mode = %v, %v", info, err)
		}
		t.Setenv("LASTFM_API_KEY", "")
		t.Setenv("LASTFM_API_SECRET", "")
		if err := os.WriteFile(filepath.Join(dir, "env"), []byte("LASTFM_API_KEY=k\nLASTFM_API_SECRET=s\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if k, s := LoadCredentials(dir); k != "k" || s != "s" {
			t.Fatalf("credentials from fallback dir = %q %q", k, s)
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestConfigDirFallbackIsPrivatePerProcess$")
	cmd.Env = append(os.Environ(), "TOCA_CONFIG_FALLBACK_CHILD=1", "HOME=", "XDG_CONFIG_HOME=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fallback child failed: %v\n%s", err, out)
	}
}

func TestSaveConfigTightensExistingDirAndEmptyDirGuard(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared-mode")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(dir, Config{SessionKey: "s", Username: "u"}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("existing dir mode not tightened: %v %v", info, err)
	}
	if err := SaveConfig("", Config{}); err == nil {
		t.Fatal("SaveConfig with empty dir must fail")
	}
	if LoadConfig("") != (Config{}) || PendingPath("") != "" {
		t.Fatal("empty config dir must not resolve relative files")
	}
	t.Setenv("LASTFM_API_KEY", "")
	t.Setenv("LASTFM_API_SECRET", "")
	if k, s := LoadCredentials(""); k != "" || s != "" {
		t.Fatalf("empty dir read unexpected credentials: %q %q", k, s)
	}
}
