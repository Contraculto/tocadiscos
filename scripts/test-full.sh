#!/usr/bin/env bash
# Full gate for tocadiscos: builds ./cmd/tocadiscos into mktemp -d, then runs
# the built binary against a throwaway audio fixture in that temp dir with
# HOME and the XDG directories redirected there. It checks the app scans the
# collection into its own database, renders the album view to a PNG
# screenshot, leaves the collection untouched, and removes the temp tree. It
# never reads the real home directory, touches systemd, audio devices, Last.fm or a
# deployed service.
# Gate contract: step lines, one counts line and a final gate: line.
# 0 = ran and passed · 1 = failed · 2 = could not run.
set -uo pipefail

pasados=0
fallidos=0
fail=0
tmp=""
gui_prefix=()

step() { printf 'step: %s\n' "$*"; }
ok_check() {
    printf 'ok   %s\n' "$*"
    pasados=$((pasados + 1))
}
fail_check() {
    printf 'FAIL %s\n' "$*" >&2
    fallidos=$((fallidos + 1))
    fail=1
}
finish() { # finish <exit-code>
    local code="$1"
    printf 'checks: %d passed, %d failed\n' "$pasados" "$fallidos"
    case "$code" in
        0)
            echo "gate: ok"
            exit 0
            ;;
        2)
            echo "gate: unverified"
            exit 2
            ;;
        *)
            echo "gate: failed"
            exit 1
            ;;
    esac
}
unverified() {
    printf '%s\n' "$*" >&2
    finish 2
}

# shellcheck disable=SC2329  # invoked by the EXIT trap
cleanup() {
    if [[ -n "$tmp" && -d "$tmp" ]]; then
        rm -rf -- "$tmp"
    fi
}
trap cleanup EXIT

cd "$(dirname "${BASH_SOURCE[0]}")/.." ||
    unverified "cd: cannot enter the repository root"

step "check required tools and display"
command -v go >/dev/null 2>&1 ||
    unverified "go: not installed on this workstation (install Go 1.27+ and re-run)"
command -v sqlite3 >/dev/null 2>&1 ||
    unverified "sqlite3: not installed on this workstation (install sqlite3 and re-run)"
command -v base64 >/dev/null 2>&1 ||
    unverified "base64: not installed on this workstation (install coreutils and re-run)"
command -v timeout >/dev/null 2>&1 ||
    unverified "timeout: not installed on this workstation (install coreutils and re-run)"
if [[ -z "${DISPLAY:-}" && -z "${WAYLAND_DISPLAY:-}" ]]; then
    if command -v xvfb-run >/dev/null 2>&1; then
        gui_prefix=(xvfb-run -a)
    else
        unverified "display: no DISPLAY or WAYLAND_DISPLAY and xvfb-run is not installed (run from a graphical session or install xvfb)"
    fi
fi

step "create throwaway collection fixture in temp dir"
tmp="$(mktemp -d)" || unverified "mktemp: could not create a temp directory"
root="$tmp/Música"
audio="$root/alpha/01.flac"
shot="$tmp/album.png"
out="$tmp/smoke.out"
err="$tmp/smoke.err"
home="$tmp/home"
config="$tmp/config"
cache="$tmp/cache"
data="$tmp/data"
runtime="$tmp/runtime"
bin="$tmp/tocadiscos"
db="$data/tocadiscos/library.db"

mkdir -p "$root/alpha" "$home" "$config" "$cache" "$data" "$runtime" ||
    unverified "fixture: could not create directories under $tmp"
chmod 700 "$runtime" || unverified "fixture: could not lock down $runtime"
# Minimal FLAC: STREAMINFO (150 s) and Vorbis comments for Alpha / Debut /
# Opening / 1999, enough for the scanner to index without external tools.
base64 -d >"$audio" <<'B64' || unverified "fixture: could not write $audio"
ZkxhQwAAACIAAAAAAAAAAAAACsRA8ABk79gAAAAAAAAAAAAAAAAAAAAAhAAAawAAAAAGAAAADQAAAFRJVExFPU9wZW5pbmcMAAAAQVJUSVNUPUFscGhhEQAAAEFMQlVNQVJUSVNUPUFscGhhCwAAAEFMQlVNPURlYnV0CQAAAERBVEU9MTk5OQ0AAABUUkFDS05VTUJFUj0xAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA==
B64
cp "$audio" "$tmp/audio.before" || unverified "fixture: could not snapshot $audio"
before_tree="$(cd "$root" && find . -type f | sort)" ||
    unverified "fixture: could not list $root"

step "build ./cmd/tocadiscos into temp dir"
if CGO_ENABLED=1 go build -tags migrated_fynedo -trimpath -o "$bin" ./cmd/tocadiscos >"$out" 2>&1; then
    ok_check "go build ./cmd/tocadiscos into $tmp"
else
    fail_check "go build ./cmd/tocadiscos"
    sed 's/^/  | /' "$out" >&2
    finish 1
fi

run_smoke() {
    local runtime_dir="$runtime"
    if [[ -z "${DISPLAY:-}" && -n "${WAYLAND_DISPLAY:-}" && -n "${XDG_RUNTIME_DIR:-}" ]]; then
        runtime_dir="$XDG_RUNTIME_DIR"
    fi
    local -a envopts=(-u TOCADISCOS_ROOT -u LASTFM_API_KEY -u LASTFM_API_SECRET)
    local -a envassign=(
        HOME="$home"
        XDG_CONFIG_HOME="$config"
        XDG_CACHE_HOME="$cache"
        XDG_DATA_HOME="$data"
        XDG_RUNTIME_DIR="$runtime_dir"
        TMPDIR="$tmp"
    )
    if [[ -n "${DISPLAY:-}" ]]; then
        envopts+=(-u WAYLAND_DISPLAY)
        envassign+=(DISPLAY="$DISPLAY")
        if [[ -n "${XAUTHORITY:-}" ]]; then
            envassign+=(XAUTHORITY="$XAUTHORITY")
        fi
    elif [[ -n "${WAYLAND_DISPLAY:-}" ]]; then
        envassign+=(WAYLAND_DISPLAY="$WAYLAND_DISPLAY")
    else
        envopts+=(-u WAYLAND_DISPLAY)
    fi
    local -a cmd=(
        env "${envopts[@]}" "${envassign[@]}"
        "$bin" -root "$root" -view album -album 1
        -shot "$shot" -shot-delay 1200ms
    )
    if [[ "${#gui_prefix[@]}" -gt 0 ]]; then
        timeout 30 "${gui_prefix[@]}" "${cmd[@]}" >"$out" 2>"$err"
    else
        timeout 30 "${cmd[@]}" >"$out" 2>"$err"
    fi
}

step "run built binary against temp collection"
if run_smoke; then
    rc=0
else
    rc=$?
fi
if [[ "$rc" -eq 0 ]]; then
    ok_check "tocadiscos -view album -album 1 -shot exited 0"
else
    fail_check "tocadiscos -view album -album 1 -shot exited $rc"
fi
if [[ -s "$err" ]]; then
    sed 's/^/  | /' "$err" >&2
fi
if grep -Eq 'Fyne error|panic:|open library database|collection folder' "$err"; then
    fail_check "binary stderr reports no Fyne, panic, database or collection error"
else
    ok_check "binary stderr reports no Fyne, panic, database or collection error"
fi

step "check rendered screenshot"
png_ok=0
if [[ -s "$shot" ]]; then
    magic="$(head -c 8 "$shot" | od -An -tx1 | tr -d ' \n')"
    bytes="$(wc -c <"$shot" | tr -d ' ')"
    if [[ "$magic" == "89504e470d0a1a0a" && "$bytes" -gt 4096 ]]; then
        read -r b1 b2 b3 b4 b5 b6 b7 b8 < <(od -An -tu1 -j16 -N8 "$shot")
        if [[ -n "${b8:-}" ]]; then
            width=$(( (b1 << 24) | (b2 << 16) | (b3 << 8) | b4 ))
            height=$(( (b5 << 24) | (b6 << 16) | (b7 << 8) | b8 ))
            if (( width >= 640 && height >= 480 )); then
                png_ok=1
            fi
        fi
    fi
fi
if [[ "$png_ok" -eq 1 ]]; then
    cat >"$tmp/checkpng.go" <<'GOEOF'
package main

import (
	"fmt"
	"image/png"
	"os"
)

func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		panic(err)
	}
	b := img.Bounds()
	colors := map[[3]uint32]int{}
	for y := b.Min.Y; y < b.Max.Y; y += 3 {
		for x := b.Min.X; x < b.Max.X; x += 3 {
			r, g, bl, _ := img.At(x, y).RGBA()
			colors[[3]uint32{r >> 8, g >> 8, bl >> 8}]++
		}
	}
	if len(colors) < 20 {
		fmt.Fprintf(os.Stderr, "screenshot looks blank: only %d distinct sampled colors\n", len(colors))
		os.Exit(1)
	}
}
GOEOF
    if (cd "$tmp" && GO111MODULE=off GOTOOLCHAIN=local go build -o checkpng checkpng.go && "$tmp/checkpng" "$shot"); then
        ok_check "album view rendered to PNG (${width}x${height}, ${bytes} bytes, non-blank content verified)"
    else
        fail_check "album view rendered to a non-blank PNG (decoded pixel variety check failed)"
    fi
else
    fail_check "album view rendered to a valid PNG of at least 640x480"
fi

step "check scanned library database"
if [[ -s "$db" ]]; then
    ok_check "app created its library database at $db"
else
    fail_check "app created its library database at $db"
fi
album_row="$(sqlite3 "$db" "SELECT artist||'|'||title||'|'||year||'|'||format FROM albums;" 2>/dev/null || true)"
if [[ "$album_row" == "Alpha|Debut|1999|flac" ]]; then
    ok_check "scanner indexed the album tags from the FLAC fixture"
else
    fail_check "scanner indexed the album tags from the FLAC fixture (got: $album_row)"
fi
track_row="$(sqlite3 "$db" "SELECT artist||'|'||title||'|'||track||'|'||CAST(duration AS INTEGER) FROM tracks;" 2>/dev/null || true)"
if [[ "$track_row" == "Alpha|Opening|1|150" ]]; then
    ok_check "scanner indexed the track tags and duration from the FLAC fixture"
else
    fail_check "scanner indexed the track tags and duration from the FLAC fixture (got: $track_row)"
fi

step "check temp fixture isolation and read-only collection"
home_empty=0
if [[ -z "$(find "$home" -mindepth 1 -print -quit)" ]]; then
    home_empty=1
fi
if [[ "$home_empty" -eq 1 ]]; then
    ok_check "temp HOME stayed empty"
else
    fail_check "temp HOME stayed empty"
    find "$home" -mindepth 1 -maxdepth 3 -print >&2
fi

xdg_used=0
if [[ -n "$(find "$config" -mindepth 1 -print -quit)" &&
    -n "$(find "$cache" -mindepth 1 -print -quit)" ]]; then
    xdg_used=1
fi
if [[ "$xdg_used" -eq 1 ]]; then
    ok_check "Fyne config and cache stayed under temp XDG dirs"
else
    fail_check "Fyne config and cache stayed under temp XDG dirs"
fi

after_tree="$(cd "$root" && find . -type f | sort)"
if [[ "$before_tree" == "$after_tree" ]] &&
    cmp -s "$audio" "$tmp/audio.before"; then
    ok_check "collection folder and track file unchanged, no sidecar files"
else
    fail_check "collection folder and track file unchanged, no sidecar files"
fi

step "clean up temp fixture"
rm -rf -- "$tmp"
if [[ ! -e "$tmp" ]]; then
    ok_check "removed temp dir $tmp"
    tmp=""
else
    fail_check "removed temp dir $tmp"
fi

if [[ "$fail" -ne 0 ]]; then
    finish 1
fi
finish 0
