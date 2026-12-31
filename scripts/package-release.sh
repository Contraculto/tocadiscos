#!/usr/bin/env bash
# Package Linux release artifacts into dist/ (tar.gz always; deb/rpm when tools exist).
# Usage: VERSION=v0.1.0 ./scripts/package-release.sh [--tar-only]
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

version="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || true)}"
version="${version:-0.0.0-dev}"
arch="${ARCH:-amd64}"
out_dir="${OUT_DIR:-dist}"
tar_only="${1:-}"

pkg_version="${version#v}"
pkg_version="$(printf '%s' "$pkg_version" | tr '-' '~')"
deb_version="$(printf '%s' "${version#v}" | tr '~' '-')"
deb_version="${deb_version// /}"

stage_root="$(mktemp -d)"
trap 'rm -rf "$stage_root"' EXIT
bundle="tocadiscos-${version}-linux-${arch}"
mkdir -p "$stage_root/$bundle/licenses" "$out_dir"

echo "step: build binary ($version)"
VERSION="$version" ./scripts/build.sh
install -m755 bin/tocadiscos "$stage_root/$bundle/tocadiscos"
install -m755 packaging/install-bundle.sh "$stage_root/$bundle/install.sh"
install -m644 packaging/com.contraculto.tocadiscos.desktop "$stage_root/$bundle/com.contraculto.tocadiscos.desktop"
install -m644 internal/ui/icon.svg "$stage_root/$bundle/tocadiscos.svg"
install -m644 README.md "$stage_root/$bundle/README.md"
install -m644 LICENSE "$stage_root/$bundle/licenses/LICENSE"
install -m644 THIRD_PARTY_LICENSES.txt "$stage_root/$bundle/licenses/THIRD_PARTY_LICENSES.txt"
for lic in internal/ui/fonts/OFL-*.txt; do
    install -m644 "$lic" "$stage_root/$bundle/licenses/$(basename "$lic")"
done

echo "step: create tar.gz archive"
tarball="$out_dir/${bundle}.tar.gz"
tar -C "$stage_root" -czf "$tarball" "$bundle"
artifacts=("$tarball")
echo "ok $tarball"

if [[ "$tar_only" != "--tar-only" ]] && command -v dpkg-deb >/dev/null 2>&1; then
    echo "step: build Debian package (.deb)"
    deb_root="$stage_root/deb"
    mkdir -p "$deb_root/DEBIAN" "$deb_root/usr/bin" "$deb_root/usr/share/applications" \
        "$deb_root/usr/share/icons/hicolor/scalable/apps" "$deb_root/usr/share/doc/tocadiscos"
    install -m755 bin/tocadiscos "$deb_root/usr/bin/tocadiscos"
    install -m644 packaging/com.contraculto.tocadiscos.desktop "$deb_root/usr/share/applications/com.contraculto.tocadiscos.desktop"
    install -m644 internal/ui/icon.svg "$deb_root/usr/share/icons/hicolor/scalable/apps/tocadiscos.svg"
    install -m644 LICENSE "$deb_root/usr/share/doc/tocadiscos/LICENSE"
    install -m644 THIRD_PARTY_LICENSES.txt "$deb_root/usr/share/doc/tocadiscos/THIRD_PARTY_LICENSES.txt"
    for lic in internal/ui/fonts/OFL-*.txt; do
        install -m644 "$lic" "$deb_root/usr/share/doc/tocadiscos/$(basename "$lic")"
    done
    cat > "$deb_root/DEBIAN/control" <<CONTROL
Package: tocadiscos
Version: ${deb_version}
Section: sound
Priority: optional
Architecture: amd64
Maintainer: Contraculto <contraculto@users.noreply.github.com>
Homepage: https://github.com/Contraculto/tocadiscos
Depends: libc6, libasound2, libgl1, libx11-6, libxrandr2, libxinerama1, libxcursor1, libxi6, libxxf86vm1, libwayland-client0, libwayland-cursor0, libwayland-egl1, libxkbcommon0
Description: Desktop music player for local MP3 and FLAC collections
 Tocadiscos scans MP3 and FLAC folders into its own SQLite catalog and plays
 them with its built-in Go audio engine. Last.fm scrobbling is optional.
CONTROL
    deb_file="$out_dir/${bundle}.deb"
    dpkg-deb --build --root-owner-group "$deb_root" "$deb_file" >/dev/null
    artifacts+=("$deb_file")
    echo "ok $deb_file"
fi

if [[ "$tar_only" != "--tar-only" ]] && command -v rpmbuild >/dev/null 2>&1; then
    echo "step: build RPM package (.rpm)"
    top="$stage_root/rpm"
    payload="$stage_root/rpm-payload"
    mkdir -p "$top/BUILD" "$top/RPMS" "$top/SOURCES" "$top/SPECS" "$top/SRPMS"
    mkdir -p "$payload/usr/bin" "$payload/usr/share/applications" \
        "$payload/usr/share/icons/hicolor/scalable/apps" "$payload/usr/share/licenses/tocadiscos"
    install -m755 bin/tocadiscos "$payload/usr/bin/tocadiscos"
    install -m644 packaging/com.contraculto.tocadiscos.desktop "$payload/usr/share/applications/com.contraculto.tocadiscos.desktop"
    install -m644 internal/ui/icon.svg "$payload/usr/share/icons/hicolor/scalable/apps/tocadiscos.svg"
    install -m644 LICENSE "$payload/usr/share/licenses/tocadiscos/LICENSE"
    install -m644 THIRD_PARTY_LICENSES.txt "$payload/usr/share/licenses/tocadiscos/THIRD_PARTY_LICENSES.txt"
    for lic in internal/ui/fonts/OFL-*.txt; do
        install -m644 "$lic" "$payload/usr/share/licenses/tocadiscos/$(basename "$lic")"
    done
    rpm_ver="$(printf '%s' "$pkg_version" | sed 's/[^a-zA-Z0-9._]/./g')"
    cat > "$top/SPECS/tocadiscos.spec" <<SPEC
Name: tocadiscos
Version: ${rpm_ver}
Release: 1
Summary: Desktop music player for local MP3 and FLAC collections
License: MIT AND OFL-1.1 AND Apache-2.0 AND BSD AND Unlicense
URL: https://github.com/Contraculto/tocadiscos
Requires: alsa-lib
BuildRoot: %{_topdir}/BUILDROOT
AutoReq: yes
AutoProv: yes

%description
Tocadiscos scans MP3 and FLAC folders into its own SQLite catalog and plays
them with its built-in Go audio engine. Last.fm scrobbling is optional.

%install
rm -rf %{buildroot}
mkdir -p %{buildroot}
cp -a %{payload}/. %{buildroot}/

%clean
rm -rf %{buildroot}

%files
/usr/bin/tocadiscos
/usr/share/applications/com.contraculto.tocadiscos.desktop
/usr/share/icons/hicolor/scalable/apps/tocadiscos.svg
%license /usr/share/licenses/tocadiscos/LICENSE
%license /usr/share/licenses/tocadiscos/THIRD_PARTY_LICENSES.txt
/usr/share/licenses/tocadiscos/OFL-*.txt
SPEC
    if ! rpmbuild -bb "$top/SPECS/tocadiscos.spec" \
        --define "_topdir $top" \
        --define "payload $payload" \
        --define "debug_package %{nil}" >"$stage_root/rpmbuild.log" 2>&1; then
        cat "$stage_root/rpmbuild.log" >&2
        echo "verdict: rpm build failed" >&2
        exit 1
    fi
    mapfile -t built_rpms < <(find "$top/RPMS" -name '*.rpm' -type f)
    if [[ "${#built_rpms[@]}" -ne 1 ]]; then
        echo "expected 1 built rpm, found ${#built_rpms[@]}" >&2
        echo "verdict: rpm build failed" >&2
        exit 1
    fi
    rpm_file="$out_dir/${bundle}.rpm"
    cp "${built_rpms[0]}" "$rpm_file"
    artifacts+=("$rpm_file")
    echo "ok $rpm_file"
fi

echo "step: write SHA256SUMS"
(cd "$out_dir" && sha256sum $(printf '%s\n' "${artifacts[@]}" | xargs -n1 basename) > SHA256SUMS)
cat "$out_dir/SHA256SUMS"
echo "verdict: release packages written to $out_dir ($version)"
