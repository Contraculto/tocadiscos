# Tocadiscos

A Linux desktop music player for local MP3 and FLAC collections, built with Go and Fyne and styled after a printed fanzine (Rosa paper and Midnight dark themes, Anton, Space Grotesk, Space Mono).

Tocadiscos is a self-contained music player: it scans your music folders into its own SQLite catalog and decodes and plays MP3 and FLAC with its own built-in Go audio engine inside the app process. It never writes tags, sidecar files or cover art into your music folders. Last.fm scrobbling is optional and off until you connect an account with your own API credentials.

## Screenshots

| Albums (Rosa, grid) | Album page (Midnight) |
|---|---|
| ![Albums shelf in Rosa grid view](docs/screenshots/albums-grid-rosa.png) | ![Album page in Midnight theme](docs/screenshots/album-midnight.png) |

| Expanded now playing (Rosa) | Settings (Midnight) |
|---|---|
| ![Expanded now playing in Rosa theme](docs/screenshots/nowplaying-rosa.png) | ![Settings page in Midnight theme](docs/screenshots/settings-midnight.png) |

`docs/screenshots/` also has list, artist, search and folder-chooser captures.

## What it does

- Browse albums and artists in grid or list view, open album and artist pages, and sort albums by artist, title or year.
- Search albums, artists and tracks locally. Results show `50+` when a group has more matches than the 50 shown.
- Play, pause, next/previous, seek, volume, repeat and shuffle-album, with an expandable queue view that scrolls to the current track.
- Scan several music folders at once. Incremental rescans use file size and mtime, prefer FLAC over MP3 when the same album exists in both formats, and refresh the shelf live while scanning.
- Keep scanning valid folders when another configured drive is disconnected, with per-folder `REMOVE` controls and confirmation before clearing the last folder's local index. Audio files on disk are never deleted.
- Scrobble tracks and send now-playing updates to Last.fm. Failed scrobbles are queued locally and retried later.
- Full keyboard operation: `TAB` moves focus with a visible accent outline and `ENTER` or `SPACE` activates controls. See shortcuts below.

Tocadiscos indexes, decodes and plays **MP3 and FLAC** directly in its binary, with a built-in queue, repeat, volume, seeking and sample-rate conversion. Audio output connects to PulseAudio or PipeWire's PulseAudio-compatible service in pure Go, with ALSA as fallback.

## Install a release build

Release pages on GitHub ([`github.com/Contraculto/tocadiscos`](https://github.com/Contraculto/tocadiscos/releases)) publish three Linux `x86_64` formats plus `SHA256SUMS`, built on Ubuntu 22.04 (glibc 2.35 baseline):

- **`tocadiscos-<version>-linux-amd64.deb`** (Debian / Ubuntu and derivatives): `sudo apt install ./tocadiscos-*.deb`. Pulls the GL, X11, Wayland and ALSA client libraries through `Depends`.
- **`tocadiscos-<version>-linux-amd64.rpm`** (Fedora / RHEL family): `sudo dnf install ./tocadiscos-*.rpm`.
- **`tocadiscos-<version>-linux-amd64.tar.gz`** (portable archive): extract, then run:

```bash
tar -xzf tocadiscos-*-linux-amd64.tar.gz
cd tocadiscos-*-linux-amd64
./install.sh                      # installs to ~/.local (default)
./tocadiscos                      # or run directly from the folder without installing
```

For the tarball installer, `PREFIX` overrides the install prefix (`PREFIX=/usr/local ./install.sh`). `./install.sh --uninstall` removes the installed binary, launcher, icon and license files; your catalog database and settings stay in place. When installed to `~/.local`, make sure `~/.local/bin` is on your `PATH` for terminal launches.

At runtime tocadiscos needs a working desktop sound server (`pipewire-pulse` or PulseAudio on most desktops, or ALSA directly). It talks to the PulseAudio-compatible socket in pure Go and uses ALSA directly as fallback, with no external audio engine to install. If no audio output is available, playback reports an `Audio output unavailable` error and browsing, search and Settings keep working.

## Build from source

Requirements:

- Go **1.27** and a C toolchain with OpenGL, X11 and Wayland headers (Fyne uses cgo).
- `sqlite3` and `xvfb` (`xauth` for `xvfb-run`) only if you run `scripts/test-full.sh`. Audio tests run in-process without external tools.

Install build headers:

```bash
# Debian / Ubuntu
sudo apt install golang-go build-essential libgl1-mesa-dev libx11-dev \
  libxrandr-dev libxinerama-dev libxcursor-dev libxi-dev libxxf86vm-dev \
  libwayland-dev libxkbcommon-dev

# Fedora
sudo dnf install golang gcc libX11-devel libXrandr-devel libXinerama-devel \
  libXcursor-devel libXi-devel libXxf86vm-devel wayland-devel libxkbcommon-devel \
  mesa-libGL-devel

# Arch
sudo pacman -S go base-devel libgl libx11 libxrandr libxinerama libxcursor \
  libxi libxxf86vm wayland libxkbcommon
```

On Debian/Ubuntu check the `go version` provided by apt; use the official Go toolchain tarball if the distro package is older than 1.27.

Then:

```bash
./scripts/test.sh                       # gofmt, vet, lint, race tests, coverage floor (needs golangci-lint)
./scripts/build.sh                      # writes bin/tocadiscos
./scripts/install.sh                    # fresh build + install under ~/.local
PREFIX=/usr DESTDIR=/tmp/pkg ./scripts/install.sh   # staged package install
./scripts/install.sh --uninstall
```

Or clone the source and build it into `./bin/tocadiscos`:

```bash
git clone https://github.com/Contraculto/tocadiscos.git
cd tocadiscos
./scripts/build.sh
```

The canonical Go module path is `contraculto.com/tocadiscos`; the GitHub repository is a delivery mirror. For a source install including the desktop launcher, icon and licenses, use `./scripts/install.sh`.

## Usage and flags

Launch from your desktop app menu (`Tocadiscos`) or terminal:

```bash
./bin/tocadiscos -root /path/to/music            # one folder, or colon-separated folders
./bin/tocadiscos -root "/music:/second/music"    # quote paths with spaces; separate with colon
./bin/tocadiscos -db /path/to/library.db         # custom database file
./bin/tocadiscos -scan=false                     # open without a startup scan
./bin/tocadiscos -theme dark                     # session-only theme: light or dark
./bin/tocadiscos -version                        # print version and exit
```

`TOCADISCOS_ROOT` sets the default music folder list for a run; `-root` takes precedence. When neither is set, the app uses saved folders from Settings, then `~/Music` or `~/Música` if either exists, otherwise it opens the folder chooser setup screen.

Where files live:

| Data | Location |
|---|---|
| Library catalog | `$XDG_DATA_HOME/tocadiscos/library.db` (default `~/.local/share/tocadiscos/library.db`) |
| Saved folders, theme, view mode, volume | Fyne preferences (`~/.config/tocadiscos/`) |
| Cover thumbnails | `$XDG_CACHE_HOME/tocadiscos/covers` (default `~/.cache/tocadiscos/covers`) |
| Last.fm session | `~/.config/tocadiscos/lastfm.json` (`0600` inside a `0700` directory) |
| Last.fm API keys | Process env or `~/.config/tocadiscos/env` |
| Pending scrobbles | `~/.config/tocadiscos/pending_scrobbles.json` |

## Keyboard shortcuts

| Key | Action |
|---|---|
| `Tab` / `Shift+Tab` | Move focus between controls (2px accent outline) |
| `Enter` / `Space` | Activate the focused control or row |
| `Space` | Play / pause (outside text fields and the folder chooser) |
| `Ctrl+F` or `/` | Open search and focus the query field (`/` outside text fields) |
| `Left` / `Right` | Seek 5 seconds (outside text fields, while a track is loaded) |
| `Esc` | Close folder chooser, leave expanded Now Playing, or go back |

Settings also lists these shortcuts in the app.

## Last.fm setup

Last.fm needs an API key and shared secret from your own Last.fm account. Register a free API account at [last.fm/api/account/create](https://www.last.fm/api/account/create), then either export them in your shell or write two lines to `~/.config/tocadiscos/env`:

```bash
mkdir -p ~/.config/tocadiscos
printf 'LASTFM_API_KEY=your_key_here\nLASTFM_API_SECRET=your_secret_here\n' > ~/.config/tocadiscos/env
chmod 600 ~/.config/tocadiscos/env
```

`LASTFM_API_KEY` and `LASTFM_API_SECRET` environment variables take precedence over the file. In **Settings -> Last.fm**, click **Connect**. The app requests a token over HTTPS, tries `xdg-open` to open Last.fm's approval page, and keeps polling for 90 seconds. If no browser opens, select and copy the displayed authorization URL with **Copy URL**, or click **Cancel** to stop waiting. After you approve access, the session key is saved with `0600` permissions. **Sync Now** retries queued scrobbles and **Disconnect** removes the saved session.

Tracks of at least 30 seconds scrobble at 50% or 4 minutes, whichever comes first, with a now-playing update when playback starts. Tracks skipped before the threshold do not scrobble. Only track metadata (artist, title, album, duration, start timestamp) is sent to Last.fm's HTTPS API when connected.

## Privacy and data safety

- No telemetry, analytics or update daemon. The app has no self-updater; update by installing a newer package or rerunning the release installer.
- Music folders are opened read-only. Removing a folder in Settings changes only the app's catalog database after confirmation.
- Album covers are decoded from your folders with a 40-megapixel pre-decode limit and cached as thumbnails outside the collection.
- Audio decoding and playback run inside the app process with no external player daemon or control socket. Network requests go only to Last.fm's HTTPS API when you connect Last.fm.

## Updates and dependencies

Dependencies are pinned in `go.mod`/`go.sum` and checked weekly by Dependabot plus `govulncheck` in CI. Desktop packages and the tarball are versioned releases: there is no in-app self-updater replacing binaries on disk. Reinstall a newer release to upgrade; your database, preferences and Last.fm session remain in the paths listed above.

## Development and release

```bash
./scripts/test.sh                  # local gate (coverage floor 75%)
./scripts/test-full.sh             # built binary scans a temp FLAC fixture and renders a screenshot
TOCA_AUDIO_TEST=1 go test -race -tags migrated_fynedo -run TestLiveAudioOutputPlaysAndSeeks ./internal/player   # local audio output smoke (plays a quiet tone)
VERSION=v0.1.0 ./scripts/package-release.sh   # build dist/ tar.gz plus deb/rpm when packaging tools exist
```

GitHub Actions runs tests and `govulncheck` on pushes and pull requests to `main`. Pushing a version tag `vX.Y.Z` runs the release workflow on `ubuntu-22.04`, builds the `.tar.gz`, `.deb` and `.rpm` assets with `SHA256SUMS`, verifies them, and uploads them to the GitHub Release for that tag.

Tokens for the visual system live in `docs/design/DESIGN.md` and generate `internal/ui/tokens_gen.go`; the generated file is committed so building or testing does not require a design-token generator.

## License and bundled fonts

Tocadiscos is licensed under the MIT License (see `LICENSE`). Bundled fonts are distributed under the SIL Open Font License 1.1: Anton, Space Grotesk and Space Mono, each with its license text in `internal/ui/fonts/OFL-*.txt` and in every release package. Built-in audio decoding and output use permissive Go libraries (Oto, beep, go-mp3, mewkiz/flac and pulse), each covered with full notices in `THIRD_PARTY_LICENSES.txt` and in every release package's license folder.
