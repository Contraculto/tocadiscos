#!/usr/bin/env bash
# Standalone installer shipped as install.sh inside the release tarball.
# Run from the extracted folder. Optional env: PREFIX (default ~/.local), DESTDIR.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

prefix="${PREFIX:-${HOME}/.local}"
destdir="${DESTDIR:-}"
bin_dir="${destdir}${prefix}/bin"
apps_dir="${destdir}${prefix}/share/applications"
icon_dir="${destdir}${prefix}/share/icons/hicolor/scalable/apps"
license_dir="${destdir}${prefix}/share/licenses/tocadiscos"
desktop="com.contraculto.tocadiscos.desktop"

if [[ "${1:-}" == "--uninstall" ]]; then
    echo "step: uninstall tocadiscos from ${prefix}"
    rm -f "${bin_dir}/tocadiscos" "${apps_dir}/${desktop}" "${apps_dir}/tocadiscos.desktop" "${icon_dir}/tocadiscos.svg"
    rm -rf "${license_dir}"
    if [[ -z "$destdir" ]] && command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database "${apps_dir}" >/dev/null 2>&1 || true
    fi
    echo "verdict: removed tocadiscos files from ${prefix} (library database and settings kept)"
    exit 0
fi

[[ $# -eq 0 ]] || { echo "usage: ./install.sh [--uninstall]" >&2; echo "verdict: usage error" >&2; exit 2; }
[[ -f tocadiscos ]] || { echo "tocadiscos binary missing next to install.sh" >&2; echo "verdict: failed" >&2; exit 1; }

echo "step: install prebuilt tocadiscos under ${prefix}"
install -Dm755 tocadiscos "${bin_dir}/tocadiscos"
install -Dm644 tocadiscos.svg "${icon_dir}/tocadiscos.svg"
install -Dm644 "${desktop}" "${apps_dir}/${desktop}"
for lic in licenses/*; do
    install -Dm644 "$lic" "${license_dir}/$(basename "$lic")"
done
rm -f "${apps_dir}/tocadiscos.desktop"
sed -i "s|^Exec=.*|Exec=${prefix}/bin/tocadiscos|" "${apps_dir}/${desktop}"
if [[ -z "$destdir" ]] && command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "${apps_dir}" >/dev/null 2>&1 || true
fi
echo "ok installed ${bin_dir}/tocadiscos, launcher, icon and licenses"
echo "verdict: installed tocadiscos. Run it from your app menu or with: ${prefix}/bin/tocadiscos"
